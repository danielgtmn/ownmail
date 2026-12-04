package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

func testCert(t *testing.T, name string) config.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return config.Certificate{
		CertPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		KeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder})),
	}
}

func TestPickBySNI(t *testing.T) {
	t.Parallel()
	set, err := parseCerts(
		[]config.Certificate{testCert(t, "mail.example.net")},
		[]config.Certificate{testCert(t, "mail.example.com"), testCert(t, "imap.example.org")},
	)
	if err != nil {
		t.Fatal(err)
	}
	hello := func(name string) *tls.ClientHelloInfo {
		return &tls.ClientHelloInfo{
			ServerName:        name,
			CipherSuites:      []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
			SignatureSchemes:  []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
			SupportedCurves:   []tls.CurveID{tls.CurveP256},
			SupportedVersions: []uint16{tls.VersionTLS12},
		}
	}
	for sni, want := range map[string]string{
		"":                 "mail.example.net",
		"mail.example.net": "mail.example.net",
		"Mail.Example.com": "mail.example.com",
		"imap.example.org": "imap.example.org",
		"other.example":    "mail.example.net",
	} {
		c, err := set.pick(hello(sni))
		if err != nil || c.Leaf.Subject.CommonName != want {
			t.Errorf("%q: %v %v, want %s", sni, c.Leaf.Subject.CommonName, err, want)
		}
	}
	if _, err := (&certSet{other: set.other}).pick(hello("mail.example.com")); err == nil {
		t.Fatal("no mail host certificate: want an error")
	}
}
