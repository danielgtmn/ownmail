package imapd

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func shortWaits(o *Options) {
	o.HandshakeTimeout = 300 * time.Millisecond
	o.SignInWait = 800 * time.Millisecond
}

// A client that connects and never starts TLS loses its slot after the
// handshake timeout.
func TestHandshakeTimeout(t *testing.T) {
	// Not parallel: it measures time limits of a fraction of a second.
	e := start(t, shortWaits)
	c, err := net.Dial("tcp", e.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start := time.Now()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	io.Copy(io.Discard, c) // returns when the server closes
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("silent connection held for %v", d)
	}
}

// noops sends NOOP every 50 ms until the server ends the connection and
// returns how long that took.
func noops(t *testing.T, c net.Conn, br *bufio.Reader, limit time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	for i := 0; time.Since(start) < limit; i++ {
		c.SetDeadline(time.Now().Add(5 * time.Second))
		tag := "n" + strings.Repeat("x", i%3)
		if _, err := c.Write([]byte(tag + " NOOP\r\n")); err != nil {
			return time.Since(start)
		}
		for {
			line, err := br.ReadString('\n')
			if err != nil || strings.HasPrefix(line, "* BYE") {
				return time.Since(start)
			}
			if strings.HasPrefix(line, tag+" ") {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("NOOP every 50 ms held the connection for %v", limit)
	return 0
}

func tlsConn(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(c)
	if line, err := br.ReadString('\n'); err != nil || !strings.HasPrefix(line, "* OK") {
		t.Fatalf("greeting: %q, %v", line, err)
	}
	return c, br
}

// Commands before sign-in do not extend the time to sign in; after
// sign-in it no longer applies.
func TestSignInWait(t *testing.T) {
	// Not parallel: it measures time limits of a fraction of a second.
	e := start(t, shortWaits)
	c, br := tlsConn(t, e.addr)
	if d := noops(t, c, br, 5*time.Second); d > 2*time.Second {
		t.Fatalf("connection without sign-in lasted %v", d)
	}

	c, br = tlsConn(t, e.addr)
	c.Write([]byte(`a LOGIN "` + alice + `" "` + password + `"` + "\r\n"))
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "a ") {
			if !strings.HasPrefix(line, "a OK") {
				t.Fatalf("LOGIN: %q", line)
			}
			break
		}
	}
	start := time.Now()
	for time.Since(start) < 1500*time.Millisecond {
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := c.Write([]byte("b NOOP\r\n")); err != nil {
			t.Fatalf("signed in, after %v: %v", time.Since(start), err)
		}
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				t.Fatalf("signed in, after %v: %v", time.Since(start), err)
			}
			if strings.HasPrefix(line, "b ") {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
}
