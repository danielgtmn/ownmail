package control

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"github.com/ownlabs-dev/ownmail/internal/dns"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// The mail host's certificate. With -tls acme it comes from a public CA
// through autocert, answering the HTTP-01 challenge on the main HTTP
// listener (MailChallengeHandler; the reverse proxy passes port 80 of the
// mail host on to it); with -tls internal a self-signed one is made; with
// -tls files it is read from -tls-cert and -tls-key (and read again when
// they change); with -tls auto the files are used while they are usable
// and ACME otherwise (a reverse proxy that shares its certificate, like
// Traefik on Coolify through a helper, or one that does not, like Caddy).
// For ACME both an ECDSA and an RSA certificate are obtained,
// for old clients. Certificates and the ACME account are kept in
// <data>/tls.
//
// OwnMail never serves port 443 itself (it is the reverse proxy's), so the
// TLS-ALPN-01 challenge, which autocert always tries first and has no
// switch for, cannot succeed. The ACME client's transport (http01Only)
// removes it from the authorizations the CA sends, so only HTTP-01 is
// tried and no validation fails for nothing. The back-off keeps repeated
// failures well inside the CA's limits.

const (
	// mailCertCheck is how often a certificate in place is looked at again
	// (autocert renews it in the background; a new one is then pushed).
	mailCertCheck = 24 * time.Hour
	// mailCertBackoffMin and Max bound the wait after a failed issuance.
	mailCertBackoffMin = 10 * time.Minute
	mailCertBackoffMax = 24 * time.Hour
	// mailCertDNSRetry is how soon a mail host that does not point here
	// yet is looked up again (no CA is asked meanwhile).
	mailCertDNSRetry = 10 * time.Minute
	// mailCertTick is how often the certificate loop wakes up.
	mailCertTick = time.Minute
	// selfSignedLife is the validity of a self-signed certificate; it is
	// made again 30 days before it ends.
	selfSignedLife = 2 * 365 * 24 * time.Hour
)

// tlsAutoWait is how long -tls auto waits for the files after a start (or
// a new mail host) before it asks the CA: a helper that copies them may
// need a moment. A variable for tests.
var tlsAutoWait = 10 * time.Minute

// Where the mail host's certificate in use comes from (-tls auto).
const (
	certSourceFiles = "files"
	certSourceACME  = "acme"
)

// mailCerts holds the mail host's certificates.
type mailCerts struct {
	dir  string
	mode string
	// certFile and keyFile are read in TLSFiles mode.
	certFile, keyFile string
	// directory is the ACME directory URL ("" means Let's Encrypt).
	directory string

	mu sync.Mutex
	// own are the certificates of the domains' own names for mail
	// programs (clienthost.go), by name; only names in it are allowed.
	own      map[string]*ownCert
	host     string // what certs and mgr are for
	email    string
	mgr      *autocert.Manager
	certs    []config.Certificate
	loaded   bool
	nextTry  time.Time
	backoff  time.Duration
	lastGood time.Time
	// With -tls auto: source is where certs come from (certSource*, ""
	// for none yet), since when the files were looked for (waitFrom) and
	// whether ACME's cache was looked at (acmeLoaded).
	source     string
	waitFrom   time.Time
	acmeLoaded bool
}

func newMailCerts(dir, mode, certFile, keyFile string) *mailCerts {
	if dir == "" {
		return nil
	}
	return &mailCerts{dir: dir, mode: mode, certFile: certFile, keyFile: keyFile}
}

// ownCert is the certificate of one domain's own name for mail programs.
type ownCert struct {
	certs []config.Certificate
	// fromFiles: certs are the files' (-tls auto).
	fromFiles bool
	notAfter  time.Time
	nextTry   time.Time
	backoff   time.Duration
}

// allowed: name is the mail host or a domain's own name (for the CA's
// challenges and autocert's host policy).
func (c *mailCerts) allowed(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if name == "" {
		return false
	}
	_, ok := c.own[name]
	return name == c.host || ok
}

// mailOtherCertificates are the certificates of the domains' own names to
// push, sorted by name (nil if none).
func (s *Service) mailOtherCertificates() []config.Certificate {
	if s.certs == nil {
		return nil
	}
	s.certs.mu.Lock()
	defer s.certs.mu.Unlock()
	names := make([]string, 0, len(s.certs.own))
	for n := range s.certs.own {
		names = append(names, n)
	}
	slices.Sort(names)
	var out []config.Certificate
	for _, n := range names {
		out = append(out, s.certs.own[n].certs...)
	}
	return out
}

// ownCertValid: there is a certificate for the domain's own name that has
// not expired, so mail programs can be told to use the name.
func (s *Service) ownCertValid(name string) bool {
	if s.certs == nil || name == "" {
		return false
	}
	s.certs.mu.Lock()
	defer s.certs.mu.Unlock()
	o, ok := s.certs.own[name]
	return ok && len(o.certs) > 0 && s.now().Before(o.notAfter)
}

// ownCertNotAfter is when the certificate of a domain's own name ends
// (zero without one).
func (s *Service) ownCertNotAfter(name string) time.Time {
	if s.certs == nil || name == "" {
		return time.Time{}
	}
	s.certs.mu.Lock()
	defer s.certs.mu.Unlock()
	o, ok := s.certs.own[name]
	if !ok || len(o.certs) == 0 {
		return time.Time{}
	}
	return o.notAfter
}

// mailCertificates are the certificates to push (nil if none yet).
func (s *Service) mailCertificates() []config.Certificate {
	if s.certs == nil {
		return nil
	}
	s.certs.mu.Lock()
	defer s.certs.mu.Unlock()
	if s.certs.host != s.MailHost() {
		return nil
	}
	return append([]config.Certificate(nil), s.certs.certs...)
}

// mailCertsLoaded: the certificates for the current mail host were looked
// for at least once (or there is nothing to look for).
func (s *Service) mailCertsLoaded() bool {
	if s.certs == nil || s.MailHost() == "" {
		return true
	}
	s.certs.mu.Lock()
	defer s.certs.mu.Unlock()
	return s.certs.loaded && s.certs.host == s.MailHost()
}

// MailChallengeHandler answers the ACME HTTP-01 challenges for the mail
// host (which the reverse proxy passes on from port 80) and hands every
// other request to next.
func (s *Service) MailChallengeHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.certs != nil && strings.HasPrefix(r.URL.Path, "/.well-known/acme-challenge/") {
			host := strings.ToLower(r.Host)
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if s.certs.allowed(host) {
				if mgr := s.certs.manager(); mgr != nil {
					mgr.HTTPHandler(http.NotFoundHandler()).ServeHTTP(w, r)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (c *mailCerts) manager() *autocert.Manager {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mgr
}

// fingerprint identifies a set of certificates.
func fingerprint(certs []config.Certificate) string {
	h := sha256.New()
	for _, c := range certs {
		h.Write([]byte(c.CertPEM))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// runMailCerts keeps the certificates current and pushes the configuration
// when they change.
func (s *Service) runMailCerts(ctx context.Context) {
	for {
		if s.refreshMailCerts(ctx, true) {
			if err := s.mailSync(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("mail server not in sync after a certificate change", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(mailCertTick):
		}
	}
}

// refreshMailCerts loads, obtains or renews the certificates (the mail
// host's and the domains' own names') when due and reports whether they
// changed. Without issue, the CA is never asked (only cached or
// self-signed certificates are used), so it returns quickly.
func (s *Service) refreshMailCerts(ctx context.Context, issue bool) bool {
	changed := s.refreshMailHostCert(ctx, issue)
	return s.refreshOwnCerts(ctx, issue) || changed
}

func (s *Service) refreshMailHostCert(ctx context.Context, issue bool) bool {
	c := s.certs
	if c == nil {
		return false
	}
	host, email := s.MailHost(), s.acmeEmail()
	isACME := c.mode == TLSACME || c.mode == TLSAuto
	c.mu.Lock()
	if host != c.host || (isACME && email != c.email) {
		c.host, c.email, c.certs, c.loaded = host, email, nil, false
		c.nextTry, c.backoff, c.lastGood, c.mgr = time.Time{}, 0, time.Time{}, nil
		c.source, c.waitFrom, c.acmeLoaded = "", time.Time{}, false
		if host != "" && isACME {
			c.mgr = &autocert.Manager{
				Prompt: autocert.AcceptTOS,
				Cache:  autocert.DirCache(filepath.Join(c.dir, "acme")),
				HostPolicy: func(_ context.Context, name string) error {
					if c.allowed(name) {
						return nil
					}
					return fmt.Errorf("no certificate for %q here", name)
				},
				Email: email,
			}
			// An empty DirectoryURL means Let's Encrypt, as without Client.
			c.mgr.Client = &acme.Client{
				DirectoryURL: c.directory,
				HTTPClient:   &http.Client{Transport: http01Only{http.DefaultTransport}},
			}
			// autocert offers HTTP-01 only once HTTPHandler has been called;
			// MailChallengeHandler calls it only when a challenge comes in,
			// which never happens before the CA is offered HTTP-01. Without
			// this, only TLS-ALPN-01 is tried, which cannot succeed here.
			c.mgr.HTTPHandler(nil)
		}
	}
	before := fingerprint(c.certs)
	c.mu.Unlock()
	if host == "" {
		c.mu.Lock()
		c.loaded = true
		c.mu.Unlock()
		return before != fingerprint(nil)
	}
	if c.mode == TLSFiles {
		certs, err := certFromFiles(c.certFile, c.keyFile, host, s.now())
		c.mu.Lock()
		defer c.mu.Unlock()
		c.loaded = true
		if err != nil {
			if c.lastGood.IsZero() || s.now().Sub(c.lastGood) > mailCertCheck {
				slog.Error("could not read the certificate of the mail host", "host", host, "err", err)
				c.lastGood = s.now()
			}
			return false
		}
		c.certs = certs
		return fingerprint(certs) != before
	}
	if c.mode == TLSAuto {
		return s.refreshAuto(ctx, c, host, before, issue)
	}
	if !isACME {
		certs, err := selfSigned(c.dir, host, s.now())
		c.mu.Lock()
		defer c.mu.Unlock()
		c.loaded = true
		if err != nil {
			slog.Error("could not make a certificate for the mail host", "host", host, "err", err)
			return false
		}
		c.certs = certs
		return fingerprint(certs) != before
	}
	return s.refreshACME(ctx, c, host, before, issue)
}

// refreshAuto (-tls auto) uses the files while they are usable for host.
// Once they are not (missing, broken, for another name, expired), the
// certificate from them stays in use while it is valid, and after
// tlsAutoWait the ACME path (with its checks and back-off) takes over as
// soon as it has a certificate; the files win again once usable. Expired
// certificates are never kept.
func (s *Service) refreshAuto(ctx context.Context, c *mailCerts, host, before string, issue bool) bool {
	now := s.now()
	files, err := certFromFiles(c.certFile, c.keyFile, host, now)
	c.mu.Lock()
	c.loaded = true
	if err == nil {
		c.certs, c.waitFrom = files, time.Time{}
		c.setSource(host, certSourceFiles, nil)
		defer c.mu.Unlock()
		return fingerprint(files) != before
	}
	if c.waitFrom.IsZero() {
		// Since when the files are not usable (or since the start).
		c.waitFrom = now
	}
	kept := ""
	if c.source == certSourceFiles {
		if !now.Before(notAfterOf(c.certs)) {
			c.certs, c.source = nil, ""
		} else {
			kept = fingerprint(c.certs)
		}
		// ACME's certificates are read from its cache again.
		c.acmeLoaded = false
	}
	if now.Sub(c.waitFrom) < tlsAutoWait {
		defer c.mu.Unlock()
		return fingerprint(c.certs) != before
	}
	c.mu.Unlock()
	changed := s.refreshACME(ctx, c, host, before, issue)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.certs) > 0 && fingerprint(c.certs) != kept {
		c.setSource(host, certSourceACME, err)
	}
	return changed
}

// setSource records where the mail host's certificate comes from and logs
// a change once; why is why the files are not used. c.mu held.
func (c *mailCerts) setSource(host, source string, why error) {
	if c.source == source {
		return
	}
	c.source = source
	if source == certSourceFiles {
		slog.Info("the mail host's certificate now comes from the certificate files", "host", host, "cert", c.certFile)
		return
	}
	slog.Warn("the mail host's certificate now comes from the certificate authority, since the certificate files are missing or not usable", "host", host, "cert", c.certFile, "err", why)
}

// MailCertSource is where the mail host's certificate in use comes from
// with -tls auto: "files", "acme" or "" (none yet, or another mode).
func (s *Service) MailCertSource() string {
	if s.certs == nil || s.certs.mode != TLSAuto {
		return ""
	}
	s.certs.mu.Lock()
	defer s.certs.mu.Unlock()
	return s.certs.source
}

func (s *Service) refreshACME(ctx context.Context, c *mailCerts, host, before string, issue bool) bool {
	c.mu.Lock()
	mgr, loaded := c.mgr, c.loaded
	if c.mode == TLSAuto {
		// c.loaded is set by refreshAuto already.
		loaded, c.acmeLoaded = c.acmeLoaded, true
	}
	c.mu.Unlock()
	now := s.now()
	if !loaded {
		// Certificates in the cache are used at once, without asking the CA.
		_, e1 := mgr.Cache.Get(ctx, host)
		_, e2 := mgr.Cache.Get(ctx, host+"+rsa")
		if e1 == nil && e2 == nil {
			if certs, err := obtainBoth(mgr, host); err == nil {
				c.mu.Lock()
				c.certs, c.lastGood, c.nextTry = certs, now, now.Add(mailCertCheck)
				c.mu.Unlock()
			} else {
				slog.Warn("the cached certificates of the mail host cannot be used", "host", host, "err", err)
			}
		}
		c.mu.Lock()
		c.loaded = true
		c.mu.Unlock()
	}
	c.mu.Lock()
	due := issue && !now.Before(c.nextTry)
	c.mu.Unlock()
	if !due {
		c.mu.Lock()
		defer c.mu.Unlock()
		return fingerprint(c.certs) != before
	}
	// Only ask the CA once the mail host has an address: a failed
	// validation counts against the CA's limits. When the server's
	// addresses are known, it must point to them.
	lctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	pointsHere := s.resolvesHere(lctx, host)
	cancel()
	if !pointsHere {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.nextTry = now.Add(mailCertDNSRetry)
		return fingerprint(c.certs) != before
	}
	certs, err := obtainBoth(mgr, host)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.backoff = min(max(2*c.backoff, mailCertBackoffMin), mailCertBackoffMax)
		c.nextTry = now.Add(c.backoff)
		slog.Warn("could not obtain a certificate for the mail host", "host", host, "retry_in", c.backoff, "err", err)
		return fingerprint(c.certs) != before
	}
	c.certs, c.backoff, c.lastGood, c.nextTry = certs, 0, now, now.Add(mailCertCheck)
	return fingerprint(certs) != before
}

// maxACMEResponse bounds a CA response that http01Only reads to look at.
const maxACMEResponse = 1 << 20

// http01Only drops the tls-alpn-01 challenge from the CA's responses (only
// authorizations have challenges), so autocert goes straight to HTTP-01.
type http01Only struct{ next http.RoundTripper }

func (t http01Only) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil || req.Method == http.MethodHead || resp.StatusCode/100 != 2 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return resp, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxACMEResponse+1))
	if err != nil {
		resp.Body.Close()
		return nil, err
	}
	if len(body) > maxACMEResponse {
		// Not an authorization; hand it on unchanged.
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
		return resp, nil
	}
	resp.Body.Close()
	body = withoutTLSALPN(body)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return resp, nil
}

// withoutTLSALPN removes the tls-alpn-01 entries from a JSON object's
// "challenges"; anything else comes back unchanged.
func withoutTLSALPN(body []byte) []byte {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil {
		return body
	}
	var chals []json.RawMessage
	if raw, ok := obj["challenges"]; !ok || json.Unmarshal(raw, &chals) != nil {
		return body
	}
	kept := make([]json.RawMessage, 0, len(chals))
	for _, raw := range chals {
		var c struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &c) == nil && c.Type == "tls-alpn-01" {
			continue
		}
		kept = append(kept, raw)
	}
	if len(kept) == len(chals) {
		return body
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return body
	}
	obj["challenges"] = raw
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}

// Client hellos that make autocert pick an ECDSA or an RSA certificate.
func helloFor(host string, ecdsaOK bool) *tls.ClientHelloInfo {
	if ecdsaOK {
		return &tls.ClientHelloInfo{
			ServerName:        host,
			CipherSuites:      []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
			SignatureSchemes:  []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
			SupportedCurves:   []tls.CurveID{tls.CurveP256},
			SupportedVersions: []uint16{tls.VersionTLS12},
		}
	}
	return &tls.ClientHelloInfo{
		ServerName:        host,
		CipherSuites:      []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256},
		SignatureSchemes:  []tls.SignatureScheme{tls.PKCS1WithSHA256},
		SupportedCurves:   []tls.CurveID{tls.CurveP256},
		SupportedVersions: []uint16{tls.VersionTLS12},
	}
}

// obtainBoth gets the ECDSA and the RSA certificate (from the cache or the
// CA) as PEM.
func obtainBoth(mgr *autocert.Manager, host string) ([]config.Certificate, error) {
	var out []config.Certificate
	for _, ecdsaOK := range []bool{true, false} {
		cert, err := mgr.GetCertificate(helloFor(host, ecdsaOK))
		if err != nil {
			return nil, err
		}
		c, err := certPEM(cert)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// certPEM encodes a chain and its key.
func certPEM(cert *tls.Certificate) (config.Certificate, error) {
	var chain strings.Builder
	for _, der := range cert.Certificate {
		chain.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return config.Certificate{}, err
	}
	return config.Certificate{CertPEM: chain.String(), KeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))}, nil
}

// selfSigned returns a self-signed ECDSA certificate for host from dir,
// making (and storing) a new one when there is none for host or it ends
// within 30 days.
func selfSigned(dir, host string, now time.Time) ([]config.Certificate, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "self-signed-"+host+".pem")
	if b, err := os.ReadFile(file); err == nil {
		if c, ok := parseSelfSigned(b, host, now); ok {
			return []config.Certificate{c}, nil
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(selfSignedLife),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	c := config.Certificate{
		CertPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		KeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder})),
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, []byte(c.CertPEM+c.KeyPEM), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, file); err != nil {
		return nil, err
	}
	return []config.Certificate{c}, nil
}

func parseSelfSigned(b []byte, host string, now time.Time) (config.Certificate, bool) {
	var c config.Certificate
	for rest := b; ; {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		switch block.Type {
		case "CERTIFICATE":
			c.CertPEM += string(pem.EncodeToMemory(block))
		case "PRIVATE KEY":
			c.KeyPEM = string(pem.EncodeToMemory(block))
		}
	}
	pair, err := tls.X509KeyPair([]byte(c.CertPEM), []byte(c.KeyPEM))
	if err != nil {
		return c, false
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.VerifyHostname(host) != nil || now.Add(30*24*time.Hour).After(leaf.NotAfter) {
		return c, false
	}
	return c, true
}

// resolvesHere: host has address records, and when the server's addresses
// are known, only those.
func (s *Service) resolvesHere(ctx context.Context, host string) bool {
	ips := s.effectiveServerIPs()
	if len(ips) > 0 {
		return dns.CheckDomain(ctx, s.resolver, host, ips).State == dns.PointsHere
	}
	addrs, err := s.resolver.LookupNetIP(ctx, "ip", host)
	return err == nil && len(addrs) > 0
}

// certFromFiles reads the certificate chain and key of -tls-cert and
// -tls-key. The certificate must be valid for host and not expired.
func certFromFiles(certFile, keyFile, host string, now time.Time) ([]config.Certificate, error) {
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	if err := leaf.VerifyHostname(host); err != nil {
		return nil, err
	}
	if now.After(leaf.NotAfter) {
		return nil, fmt.Errorf("the certificate expired on %s", leaf.NotAfter.UTC().Format("2006-01-02"))
	}
	c, err := certPEMOf(pair)
	if err != nil {
		return nil, err
	}
	return []config.Certificate{c}, nil
}

// certPEMOf encodes a parsed pair like certPEM.
func certPEMOf(pair tls.Certificate) (config.Certificate, error) {
	return certPEM(&pair)
}

// refreshOwnCerts keeps the certificates of the domains' own names for
// mail programs (active domains only) and reports whether they changed.
// Like the mail host's, the CA is only asked with issue, once the name
// points here, with its own back-off. With -tls files a name gets the
// files' certificate when it is valid for the name; with -tls internal a
// self-signed one.
func (s *Service) refreshOwnCerts(ctx context.Context, issue bool) bool {
	c := s.certs
	if c == nil {
		return false
	}
	names, err := s.ownNames(ctx)
	if err != nil {
		slog.Warn("could not list the domains' own names for mail programs", "err", err)
		return false
	}
	c.mu.Lock()
	before := c.ownFingerprint()
	if c.own == nil {
		c.own = map[string]*ownCert{}
	}
	for n := range c.own {
		if !slices.Contains(names, n) {
			delete(c.own, n)
		}
	}
	for _, n := range names {
		if c.own[n] == nil {
			c.own[n] = &ownCert{}
		}
	}
	mgr := c.mgr
	c.mu.Unlock()

	now := s.now()
	for _, n := range names {
		switch c.mode {
		case TLSFiles:
			// Only when the files' certificate is valid for the name too.
			certs, err := certFromFiles(c.certFile, c.keyFile, n, now)
			if err != nil {
				certs = nil
			}
			c.setOwn(n, certs)
		case TLSAuto:
			// The files when they are valid for the name; a certificate
			// from them stays while it is valid; else ACME.
			if certs, err := certFromFiles(c.certFile, c.keyFile, n, now); err == nil {
				c.setOwn(n, certs)
				c.mu.Lock()
				if o := c.own[n]; o != nil {
					o.fromFiles = true
				}
				c.mu.Unlock()
				continue
			}
			c.mu.Lock()
			o := c.own[n]
			keep := o != nil && o.fromFiles && now.Before(o.notAfter)
			if o != nil && o.fromFiles && !keep {
				o.certs, o.notAfter, o.fromFiles = nil, time.Time{}, false
			}
			c.mu.Unlock()
			if keep {
				continue
			}
			if mgr != nil {
				s.refreshOwnACME(ctx, c, mgr, n, issue)
			}
		case TLSACME:
			if mgr != nil {
				s.refreshOwnACME(ctx, c, mgr, n, issue)
			}
		default:
			certs, err := selfSigned(c.dir, n, now)
			if err != nil {
				slog.Error("could not make a certificate for a domain's own name", "name", n, "err", err)
				continue
			}
			c.setOwn(n, certs)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ownFingerprint() != before
}

// ownNames are the own names for mail programs of the active domains.
func (s *Service) ownNames(ctx context.Context) ([]string, error) {
	all, err := s.store.MailDomains(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range all {
		if d.Active && d.ClientHost != "" {
			out = append(out, d.ClientHost)
		}
	}
	slices.Sort(out)
	return out, nil
}

// ownFingerprint identifies the certificates of all own names; c.mu held.
func (c *mailCerts) ownFingerprint() string {
	names := make([]string, 0, len(c.own))
	for n := range c.own {
		names = append(names, n)
	}
	slices.Sort(names)
	var all []config.Certificate
	for _, n := range names {
		all = append(all, config.Certificate{CertPEM: n})
		all = append(all, c.own[n].certs...)
	}
	return fingerprint(all)
}

// setOwn keeps certs for name (when name is still one of the own names).
func (c *mailCerts) setOwn(name string, certs []config.Certificate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.own[name]
	if !ok {
		return
	}
	o.certs, o.notAfter = certs, notAfterOf(certs)
}

// notAfterOf is when the first certificate ends (zero without one).
func notAfterOf(certs []config.Certificate) time.Time {
	if len(certs) == 0 {
		return time.Time{}
	}
	b, _ := pem.Decode([]byte(certs[0].CertPEM))
	if b == nil {
		return time.Time{}
	}
	leaf, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return time.Time{}
	}
	return leaf.NotAfter
}

func (s *Service) refreshOwnACME(ctx context.Context, c *mailCerts, mgr *autocert.Manager, name string, issue bool) {
	now := s.now()
	c.mu.Lock()
	o, ok := c.own[name]
	if !ok {
		c.mu.Unlock()
		return
	}
	have, due := len(o.certs) > 0, issue && !now.Before(o.nextTry)
	c.mu.Unlock()
	if !have {
		// Certificates in the cache are used at once, without asking the CA.
		_, e1 := mgr.Cache.Get(ctx, name)
		_, e2 := mgr.Cache.Get(ctx, name+"+rsa")
		if e1 == nil && e2 == nil {
			if certs, err := obtainBoth(mgr, name); err == nil {
				c.mu.Lock()
				o.certs, o.notAfter, o.nextTry = certs, notAfterOf(certs), now.Add(mailCertCheck)
				c.mu.Unlock()
				return
			}
		}
	}
	if !due {
		return
	}
	lctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	pointsHere := s.resolvesHere(lctx, name)
	cancel()
	if !pointsHere {
		c.mu.Lock()
		o.nextTry = now.Add(mailCertDNSRetry)
		c.mu.Unlock()
		return
	}
	certs, err := obtainBoth(mgr, name)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		o.backoff = min(max(2*o.backoff, mailCertBackoffMin), mailCertBackoffMax)
		o.nextTry = now.Add(o.backoff)
		slog.Warn("could not obtain a certificate for a domain's own name for mail programs", "name", name, "retry_in", o.backoff, "err", err)
		return
	}
	o.certs, o.notAfter, o.backoff, o.nextTry = certs, notAfterOf(certs), 0, now.Add(mailCertCheck)
}
