package queue

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/mailtest"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// testRelay is a relay that wants TLS (implicit or STARTTLS, or none
// offered) and a sign-in, and keeps what it was given.
type testRelay struct {
	port int
	cas  *x509.CertPool

	mu     sync.Mutex
	users  []string
	helos  []string
	tls    []bool
	from   []string
	to     []string
	data   []string
	noAuth bool
}

type relayMode int

const (
	relayStartTLS relayMode = iota
	relayImplicit
	relayNoTLS
)

func newTestRelay(t *testing.T, mode relayMode) *testRelay {
	t.Helper()
	r := &testRelay{}
	c := mailtest.Cert(t, "relay.test", false)
	kp, err := tls.X509KeyPair([]byte(c.CertPEM), []byte(c.KeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	r.cas = x509.NewCertPool()
	r.cas.AppendCertsFromPEM([]byte(c.CertPEM))
	srv := smtp.NewServer(relayBackend{r})
	srv.Domain = "relay.test"
	srv.ReadTimeout, srv.WriteTimeout = 5*time.Second, 5*time.Second
	tc := &tls.Config{Certificates: []tls.Certificate{kp}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	switch mode {
	case relayStartTLS:
		srv.TLSConfig = tc
	case relayImplicit:
		srv.TLSConfig = tc
		ln = tls.NewListener(ln, tc)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	r.port = ln.Addr().(*net.TCPAddr).Port
	return r
}

type relayBackend struct{ r *testRelay }

func (b relayBackend) NewSession(c *smtp.Conn) (smtp.Session, error) {
	_, isTLS := c.TLSConnectionState()
	b.r.mu.Lock()
	b.r.helos = append(b.r.helos, c.Hostname())
	b.r.mu.Unlock()
	return &relaySession{r: b.r, conn: c, tls: isTLS}, nil
}

type relaySession struct {
	r      *testRelay
	conn   *smtp.Conn
	tls    bool
	authed bool
}

func (s *relaySession) AuthMechanisms() []string { return []string{sasl.Plain} }
func (s *relaySession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, user, pass string) error {
		if user != "ownmail" || pass != "relay-pw" {
			return errors.New("wrong user name or password")
		}
		s.authed = true
		s.r.mu.Lock()
		s.r.users = append(s.r.users, user)
		s.r.mu.Unlock()
		return nil
	}), nil
}
func (s *relaySession) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authed {
		return &smtp.SMTPError{Code: 530, EnhancedCode: smtp.EnhancedCode{5, 7, 0}, Message: "sign in first"}
	}
	_, isTLS := s.conn.TLSConnectionState()
	s.r.mu.Lock()
	s.r.from = append(s.r.from, from)
	s.r.tls = append(s.r.tls, isTLS)
	s.r.mu.Unlock()
	return nil
}
func (s *relaySession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.r.mu.Lock()
	s.r.to = append(s.r.to, to)
	s.r.mu.Unlock()
	return nil
}
func (s *relaySession) Data(r io.Reader) error {
	b, _ := io.ReadAll(r)
	s.r.mu.Lock()
	s.r.data = append(s.r.data, string(b))
	s.r.mu.Unlock()
	return nil
}
func (s *relaySession) Reset()        {}
func (s *relaySession) Logout() error { return nil }

func (r *testRelay) got() (from, to, data []string, isTLS []bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.from...), append([]string(nil), r.to...), append([]string(nil), r.data...), append([]bool(nil), r.tls...)
}

// relayEnv is the queue env pushing a relay at r.
func relayEnv(t *testing.T, r *testRelay, password string, implicit bool) *env {
	t.Helper()
	e := newEnv(t, mailtest.SinkPlain)
	e.close()
	e.relay = &config.Relay{Host: "relay.test", Port: r.port, Username: "ownmail", Password: password}
	e.relayCAs = r.cas
	if implicit {
		e.relayImplicit = r.port
	}
	e.open()
	return e
}

// TestRelayDelivers: with a relay, mail for other servers goes to it over
// TLS (STARTTLS or from the start), signed in, never to the MX hosts.
func TestRelayDelivers(t *testing.T) {
	for _, implicit := range []bool{false, true} {
		t.Run("implicit="+strconv.FormatBool(implicit), func(t *testing.T) {
			mode := relayStartTLS
			if implicit {
				mode = relayImplicit
			}
			r := newTestRelay(t, mode)
			e := relayEnv(t, r, "relay-pw", implicit)
			e.enqueue("alice@example.org", "bob@remote.test", "carol@other.test")
			e.q.Flush()
			from, to, data, isTLS := r.got()
			if len(data) != 2 || len(e.sink.Messages()) != 0 || e.length() != 0 {
				t.Fatalf("relay got %d messages, MX sink %d, queued %d", len(data), len(e.sink.Messages()), e.length())
			}
			if from[0] != "alice@example.org" || !strings.Contains(strings.Join(to, ","), "bob@remote.test") ||
				!strings.Contains(strings.Join(to, ","), "carol@other.test") || !isTLS[0] || !isTLS[1] || !strings.Contains(data[0], "Hi there.") {
				t.Fatalf("relay got from %v to %v tls %v", from, to, isTLS)
			}
			r.mu.Lock()
			users, helos := r.users, r.helos
			r.mu.Unlock()
			if len(users) != 2 || helos[0] != "mail.example.net" {
				t.Fatalf("users %v helos %v", users, helos)
			}
			if err := e.q.CheckRelay(context.Background(), *e.relay); err != nil {
				t.Fatalf("check: %v", err)
			}
		})
	}
}

// TestRelayFailuresAreTemporary: a wrong password, a relay without
// STARTTLS and a certificate that cannot be checked keep the message in
// the queue (nothing is sent in plain text), and the check says why.
func TestRelayFailuresAreTemporary(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mode     relayMode
		password string
		noCAs    bool
		want     string
	}{
		{"wrong password", relayStartTLS, "nope", false, "refused the sign-in"},
		{"no STARTTLS", relayNoTLS, "relay-pw", false, "STARTTLS"},
		{"unknown certificate", relayStartTLS, "relay-pw", true, "TLS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRelay(t, tc.mode)
			e := relayEnv(t, r, tc.password, false)
			if tc.noCAs {
				e.close()
				e.relayCAs = x509.NewCertPool()
				e.open()
			}
			e.enqueue("alice@example.org", "bob@remote.test")
			e.q.Flush()
			m := e.queued(1)
			if m.Rcpts[0].State != storage.RcptPending || m.Rcpts[0].Attempts != 1 || !strings.Contains(m.Rcpts[0].LastError, tc.want) ||
				!strings.Contains(m.Rcpts[0].LastError, "the relay relay.test") {
				t.Fatalf("rcpt %+v", m.Rcpts[0])
			}
			if from, _, _, _ := r.got(); len(from) != 0 || len(e.sink.Messages()) != 0 {
				t.Fatalf("sent anyway: relay %v, MX %d", from, len(e.sink.Messages()))
			}
			if err := e.q.CheckRelay(context.Background(), *e.relay); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("check: %v", err)
			}
		})
	}
}
