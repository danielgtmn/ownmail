package control

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// testCert makes a certificate for name valid from..until and returns the
// chain and key as PEM; rsaKey makes an RSA key, else ECDSA, in the PEM
// forms autocert's cache uses.
func testCert(t *testing.T, name string, from, until time.Time, rsaKey bool) (certPEM, keyPEM []byte) {
	t.Helper()
	var signer crypto.Signer
	var keyDER []byte
	var keyType string
	if rsaKey {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		signer, keyDER, keyType = k, x509.MarshalPKCS1PrivateKey(k), "RSA PRIVATE KEY"
	} else {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		signer, keyDER, keyType = k, der, "EC PRIVATE KEY"
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name},
		DNSNames: []string{name}, NotBefore: from, NotAfter: until,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, signer.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: keyType, Bytes: keyDER})
}

type autoWorld struct {
	*mailWorld
	t              *testing.T
	dir, cert, key string
	acmeCache      string
}

// newAutoWorld: the mail world with -tls auto, files in a folder of their
// own, and a resolver that never points the mail host here (so the CA is
// never asked).
func newAutoWorld(t *testing.T) *autoWorld {
	t.Helper()
	w := &autoWorld{mailWorld: newMailWorld(t), t: t}
	w.dir = t.TempDir()
	files := t.TempDir()
	w.cert, w.key = filepath.Join(files, "cert.pem"), filepath.Join(files, "key.pem")
	w.acmeCache = filepath.Join(w.dir, "acme")
	w.svc.certs = newMailCerts(w.dir, TLSAuto, w.cert, w.key)
	w.svc.opts.TLSMode = TLSAuto
	return w
}

// files writes the certificate files for name, valid until until.
func (w *autoWorld) files(name string, until time.Time) {
	w.t.Helper()
	c, k := testCert(w.t, name, w.now.Add(-time.Hour), until, false)
	if err := os.WriteFile(w.cert, c, 0o600); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(w.key, k, 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// cached puts certificates for the mail host into autocert's cache, as if
// the CA had issued them before.
func (w *autoWorld) cached(until time.Time) {
	w.t.Helper()
	if err := os.MkdirAll(w.acmeCache, 0o700); err != nil {
		w.t.Fatal(err)
	}
	for _, rsaKey := range []bool{false, true} {
		c, k := testCert(w.t, testMailHost, w.now.Add(-time.Hour), until, rsaKey)
		name := testMailHost
		if rsaKey {
			name += "+rsa"
		}
		if err := os.WriteFile(filepath.Join(w.acmeCache, name), append(k, c...), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
}

// refresh runs one round of the certificate loop and returns when the
// first certificate in use ends (zero for none) with its source.
func (w *autoWorld) refresh() (notAfter time.Time, source string) {
	w.t.Helper()
	w.svc.refreshMailCerts(context.Background(), true)
	w.svc.certs.mu.Lock()
	certs := w.svc.certs.certs
	w.svc.certs.mu.Unlock()
	return notAfterOf(certs), w.svc.MailCertSource()
}

// TestTLSAutoUsesFilesThenACME: -tls auto uses usable files at once.
// When they stop being usable, their certificate stays in use while it is
// valid, and after tlsAutoWait ACME takes over (here from the cache, since
// the mail host does not point here and the CA is never asked); the files
// win again once usable. Files for another name or expired ones are never
// used, nor is an expired certificate kept.
func TestTLSAutoUsesFilesThenACME(t *testing.T) {
	w := newAutoWorld(t)
	start := w.now
	fileEnd := start.Add(60 * 24 * time.Hour).Truncate(time.Second)
	acmeEnd := start.Add(80 * 24 * time.Hour).Truncate(time.Second)

	// Nothing at start: nothing is used, and the push is not held back.
	if end, src := w.refresh(); !end.IsZero() || src != "" || !w.svc.mailCertsLoaded() {
		t.Fatalf("without files: %v %q", end, src)
	}

	// Files appear: used at once.
	w.files(testMailHost, fileEnd)
	if end, src := w.refresh(); !end.Equal(fileEnd) || src != certSourceFiles {
		t.Fatalf("with files: %v %q", end, src)
	}

	// Files gone (a helper writing them anew): their certificate stays.
	w.cached(acmeEnd)
	os.Remove(w.cert)
	w.now = start.Add(time.Minute)
	if end, src := w.refresh(); !end.Equal(fileEnd) || src != certSourceFiles {
		t.Fatalf("files gone a moment: %v %q", end, src)
	}

	// Still gone after the wait: ACME (the cache); the status page says so.
	w.now = start.Add(time.Minute + tlsAutoWait)
	if end, src := w.refresh(); !end.Equal(acmeEnd) || src != certSourceACME {
		t.Fatalf("after the wait: %v %q", end, src)
	}
	check := w.svc.healthCertificate(&config.Status{CertificateExpires: acmeEnd})
	if !strings.Contains(check.Detail, "requested from the certificate authority") {
		t.Fatalf("status %+v", check)
	}

	// Files back: used again.
	w.files(testMailHost, fileEnd)
	if end, src := w.refresh(); !end.Equal(fileEnd) || src != certSourceFiles {
		t.Fatalf("files back: %v %q", end, src)
	}
	check = w.svc.healthCertificate(&config.Status{CertificateExpires: fileEnd})
	if !strings.Contains(check.Detail, "It comes from the certificate files.") {
		t.Fatalf("status %+v", check)
	}

	// Files for another name are never used; the wait starts when a look
	// finds them so, and after it, ACME takes over.
	w.files("other.example.org", fileEnd)
	if end, src := w.refresh(); !end.Equal(fileEnd) || src != certSourceFiles {
		t.Fatalf("other name, waiting: %v %q", end, src)
	}
	w.now = w.now.Add(tlsAutoWait + time.Minute)
	if end, src := w.refresh(); !end.Equal(acmeEnd) || src != certSourceACME {
		t.Fatalf("other name: %v %q", end, src)
	}

	// Expired files are never used either.
	w.files(testMailHost, w.now.Add(-time.Minute))
	w.now = w.now.Add(time.Hour)
	if end, src := w.refresh(); !end.Equal(acmeEnd) || src != certSourceACME {
		t.Fatalf("expired files: %v %q", end, src)
	}
}

// TestTLSAutoDropsExpiredKept: a certificate kept from the files is
// dropped once it expires, also when ACME has nothing yet.
func TestTLSAutoDropsExpiredKept(t *testing.T) {
	w := newAutoWorld(t)
	end := w.now.Add(time.Hour).Truncate(time.Second)
	w.files(testMailHost, end)
	if got, src := w.refresh(); !got.Equal(end) || src != certSourceFiles {
		t.Fatalf("with files: %v %q", got, src)
	}
	os.Remove(w.cert)
	w.now = w.now.Add(2 * time.Hour)
	if got, src := w.refresh(); !got.IsZero() || src != "" {
		t.Fatalf("kept an expired certificate: %v %q", got, src)
	}
}

// TestTLSAutoNeedsFiles: -tls auto needs -tls-cert and -tls-key, like
// -tls files.
func TestTLSAutoNeedsFiles(t *testing.T) {
	st := newService(t).store
	if _, err := New(context.Background(), Config{Store: st, TLSMode: TLSAuto}); err == nil || !strings.Contains(err.Error(), "-tls auto needs -tls-cert and -tls-key") {
		t.Fatalf("err %v", err)
	}
}

// TestTLSAutoOwnNames: a domain's own name gets the files' certificate
// while it is valid for the name, keeps it while it is valid when the
// files go, and loses it when it expires.
func TestTLSAutoOwnNames(t *testing.T) {
	w := newAutoWorld(t)
	ctx := context.Background()
	own := "mail.bobsite.example.com"
	if _, err := w.svc.SetMailDomainClientHost(ctx, admin, "bobsite.example.com", own, ClientHostCNAME); err != nil {
		t.Fatal(err)
	}
	end := w.now.Add(30 * 24 * time.Hour).Truncate(time.Second)
	w.files(own, end)
	w.refresh()
	w.svc.certs.mu.Lock()
	got := w.svc.certs.own[own].notAfter
	w.svc.certs.mu.Unlock()
	if !got.Equal(end) || !w.svc.ownCertValid(own) {
		t.Fatalf("own name with files: %v", got)
	}
	os.Remove(w.cert)
	w.refresh()
	if !w.svc.ownCertValid(own) {
		t.Fatal("own name lost a valid certificate when the files went a moment")
	}
	w.now = end.Add(time.Minute)
	w.refresh()
	w.svc.certs.mu.Lock()
	left := len(w.svc.certs.own[own].certs)
	w.svc.certs.mu.Unlock()
	if left != 0 {
		t.Fatal("own name kept an expired certificate")
	}
}
