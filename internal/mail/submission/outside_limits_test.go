package submission

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/deliver"
	"github.com/ownlabs-dev/ownmail/internal/mail/directory"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// Outside mail that makes a mailbox send (here out-of-office replies to
// many senders) is limited, but on counters of its own: it never refuses
// the mailbox's own sending and never gets the mailbox blocked.
func TestOutsideTriggeredSendsDoNotBlock(t *testing.T) {
	e := start(t)
	cfg := testConfig(t)
	cfg.Mailboxes[1].SendPerHour = 3 // bob
	cfg.Mailboxes[1].SendPerDay = 50
	e.dir.Store(directory.New(cfg))
	ctx := context.Background()
	script := `require "vacation"; vacation :days 7 "I am away";`
	if err := e.store.PutSieveScript(ctx, idBob, "away", script, deliver.MaxScripts, true); err != nil {
		t.Fatal(err)
	}
	d := deliver.New(deliver.Options{Store: e.store, Queue: e.q, Now: e.clock.Now})
	box, ok := e.dir.Load().Mailbox(bob)
	if !ok {
		t.Fatal("no bob")
	}
	n := 0
	outside := func() {
		n++
		from := fmt.Sprintf("s%d@outside.test", n)
		raw := "From: " + from + "\r\nTo: bob@example.org\r\nSubject: q" + fmt.Sprint(n) +
			"\r\nMessage-ID: <out-" + fmt.Sprint(n) + "@outside.test>\r\n\r\nhello\r\n"
		m := &deliver.Message{Dir: e.dir.Load(), Open: func() (io.Reader, error) { return strings.NewReader(raw), nil },
			Size: int64(len(raw)), EnvelopeFrom: from, SenderAuthenticated: true}
		if err := d.Deliver(ctx, m, deliver.Recipient{Mailbox: box, Rcpt: bob}); err != nil {
			t.Fatal(err)
		}
	}
	for hour := 1; hour <= HitsToBlock+1; hour++ {
		for i := 0; i < 5; i++ {
			outside()
		}
		// The replies are still limited.
		if got, _ := e.store.CountMarks(ctx, storage.KeyAutoSends+idBob, e.clock.Now().Add(-time.Hour)); got != 3 {
			t.Fatalf("hour %d: %d replies counted, want the hourly limit", hour, got)
		}
		c := e.client(bob)
		err := send(c, bob, []string{remote}, message(bob, remote, "own mail"))
		c.Close()
		if err != nil {
			t.Fatalf("hour %d: own mail refused: %v", hour, err)
		}
		e.clock.Add(61 * time.Minute)
	}
	if b, _ := e.store.Blocked(ctx, idBob); b.Blocked {
		t.Fatalf("bob blocked: %q", b.Reason)
	}
	// Only bob's own mail counts against the domain's own sending.
	if got, _ := e.store.CountMarks(ctx, storage.KeyDomainSends+"example.org", e.clock.Now().Add(-24*time.Hour)); got != HitsToBlock+1 {
		t.Fatalf("domain counted %d", got)
	}
}
