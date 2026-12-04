package smtpd

import (
	"bufio"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClientKey(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ addr, want string }{
		{"192.0.2.7", "192.0.2.7"},
		{"::ffff:192.0.2.7", "192.0.2.7"},
		{"2001:db8:aa:bb::1", "2001:db8:aa:bb::/64"},
		{"2001:db8:aa:bb:ffff:1:2:3", "2001:db8:aa:bb::/64"},
		{"fe80::1%eth0", "fe80::/64"},
	} {
		ip, zone, _ := strings.Cut(tc.addr, "%")
		a := &net.TCPAddr{IP: net.ParseIP(ip), Zone: zone, Port: 25}
		if got := clientKey(a); got != tc.want {
			t.Errorf("clientKey(%s) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

// fakeConn reports a chosen remote address.
type fakeConn struct {
	net.Conn
	ra net.Addr
}

func (c fakeConn) RemoteAddr() net.Addr { return c.ra }

type fakeListener struct{ ch chan net.Conn }

func (l *fakeListener) Accept() (net.Conn, error) {
	c, ok := <-l.ch
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}
func (l *fakeListener) Close() error   { close(l.ch); return nil }
func (l *fakeListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25} }

// One IPv6 /64 counts as one client: with a limit of two, a third
// address from the same network is refused, while another network and
// IPv4 addresses are not affected.
func TestLimitPerIPv6Network(t *testing.T) {
	t.Parallel()
	fl := &fakeListener{ch: make(chan net.Conn)}
	ll := newLimitListener(fl, 2, 100, 0)
	accepted := make(chan net.Conn)
	go func() {
		for {
			c, err := ll.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	defer fl.Close()
	try := func(ip string) bool {
		t.Helper()
		srv, cli := net.Pipe()
		defer cli.Close()
		fl.ch <- fakeConn{Conn: srv, ra: &net.TCPAddr{IP: net.ParseIP(ip), Port: 40000}}
		refused := make(chan struct{})
		go func() {
			cli.SetReadDeadline(time.Now().Add(2 * time.Second))
			if line, _ := bufio.NewReader(cli).ReadString('\n'); strings.HasPrefix(line, "421 ") {
				close(refused)
			}
		}()
		select {
		case c := <-accepted:
			t.Cleanup(func() { c.Close() })
			return true
		case <-refused:
			return false
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: neither accepted nor refused", ip)
			return false
		}
	}
	for _, ip := range []string{"2001:db8:aa:bb::1", "2001:db8:aa:bb::2"} {
		if !try(ip) {
			t.Fatalf("%s refused below the limit", ip)
		}
	}
	if try("2001:db8:aa:bb::3") {
		t.Fatal("a third address of the same /64 was accepted")
	}
	for _, ip := range []string{"2001:db8:aa:cc::1", "192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		if !try(ip) {
			t.Fatalf("%s refused", ip)
		}
	}
}

// listen returns a limit listener on loopback and a function that
// connects to it and returns both ends.
func listen(t *testing.T, idle, first, max time.Duration) func() (server, client net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ll := newLimitListener(ln, 10, 10, idle)
	ll.setLifetimes(first, max)
	t.Cleanup(func() { ll.Close() })
	return func() (net.Conn, net.Conn) {
		t.Helper()
		cli, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		srv, err := ll.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cli.Close(); srv.Close() })
		return srv, cli
	}
}

// trickle writes a byte every step from the client and reads on the
// server until a read fails; it returns how long the connection lasted.
func trickle(t *testing.T, srv, cli net.Conn, step, limit time.Duration) time.Duration {
	t.Helper()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tk := time.NewTicker(step)
		defer tk.Stop()
		for {
			if _, err := cli.Write([]byte{'x'}); err != nil {
				return
			}
			select {
			case <-tk.C:
			case <-stop:
				return
			}
		}
	}()
	start := time.Now()
	buf := make([]byte, 1)
	for time.Since(start) < limit {
		// The protocol code asks for a fresh deadline with every command,
		// as go-imap does; that must not extend the lifetime either.
		srv.SetReadDeadline(time.Now().Add(time.Hour))
		if _, err := srv.Read(buf); err != nil {
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("read: %v", err)
			}
			return time.Since(start)
		}
	}
	t.Fatalf("a byte every %v held the connection for %v", step, limit)
	return 0
}

// A client sending a byte now and then, well within the idle timeout,
// loses its connection when the lifetime ends.
func TestLifetimeNotExtendedByReads(t *testing.T) {
	// Not parallel: it measures time limits of a fraction of a second.
	dial := listen(t, 300*time.Millisecond, 500*time.Millisecond, 0)
	srv, cli := dial()
	if d := trickle(t, srv, cli, 50*time.Millisecond, 3*time.Second); d < 400*time.Millisecond {
		t.Fatalf("ended after %v, before the lifetime", d)
	}
}

// SetLifetime moves the first end (sign-in, a transaction), but never past
// the listener's maximum.
func TestSetLifetimeKeepsMaximum(t *testing.T) {
	// Not parallel: it measures time limits of a fraction of a second.
	dial := listen(t, 0, 200*time.Millisecond, 800*time.Millisecond)
	srv, cli := dial()
	if !SetLifetime(srv, 0) {
		t.Fatal("SetLifetime: not a limited connection")
	}
	if d := trickle(t, srv, cli, 50*time.Millisecond, 3*time.Second); d < 600*time.Millisecond {
		t.Fatalf("ended after %v, the first end was not lifted", d)
	}
}

// The idle timeout still applies: a silent client is cut off early.
func TestIdleTimeoutStillApplies(t *testing.T) {
	// Not parallel: it measures time limits of a fraction of a second.
	dial := listen(t, 100*time.Millisecond, time.Minute, 0)
	srv, _ := dial()
	start := time.Now()
	_, err := io.ReadAll(srv)
	if !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatalf("silent client: %v after %v", err, time.Since(start))
	}
}

// sessionLasts sends NOOP every 50 ms on c until the server closes the
// connection and returns how long that took.
func sessionLasts(t *testing.T, conn net.Conn, br *bufio.Reader, limit time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	for time.Since(start) < limit {
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write([]byte("NOOP\r\n")); err != nil {
			return time.Since(start)
		}
		line, err := br.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "250") {
			return time.Since(start)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("NOOP every 50 ms held the session for %v", limit)
	return 0
}

func smtpConn(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	cmd := func(line, want string) {
		t.Helper()
		if line != "" {
			conn.Write([]byte(line + "\r\n"))
		}
		for {
			l, err := br.ReadString('\n')
			if err != nil || !strings.HasPrefix(l, want) {
				t.Fatalf("%q: got %q, %v", line, l, err)
			}
			if len(l) < 4 || l[3] != '-' {
				return
			}
		}
	}
	cmd("", "220")
	cmd("EHLO sender.test", "250")
	return conn, br
}

// A client that never starts a transaction loses its slot after
// TransactionWait, however busy it keeps the connection; one that does may
// go on until SessionLifetime.
func TestSMTPSessionLifetime(t *testing.T) {
	// Not parallel: it measures time limits of a fraction of a second.
	e := start(t, testConfig(t), func(o *Options) {
		o.TransactionWait = 400 * time.Millisecond
		o.SessionLifetime = 1500 * time.Millisecond
	})

	conn, br := smtpConn(t, e.addr)
	if d := sessionLasts(t, conn, br, 5*time.Second); d > 1200*time.Millisecond {
		t.Fatalf("idle session without MAIL lasted %v", d)
	}

	conn, br = smtpConn(t, e.addr)
	conn.Write([]byte("MAIL FROM:<a@sender.test>\r\n"))
	if l, _ := br.ReadString('\n'); !strings.HasPrefix(l, "250") {
		t.Fatalf("MAIL: %q", l)
	}
	d := sessionLasts(t, conn, br, 5*time.Second)
	if d < 800*time.Millisecond || d > 2500*time.Millisecond {
		t.Fatalf("session with a transaction lasted %v, want about 1.5 s", d)
	}
}
