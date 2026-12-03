package control

import (
	"context"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

func TestTurnOffMailboxTwoFactor(t *testing.T) {
	ctx := context.Background()
	w := newDomWorld(t)
	sid := w.mailboxStorageID(t, w.bobBox)
	w.mail.mu.Lock()
	w.mail.usage = []config.MailboxStatus{{StorageID: sid, TwoFactor: true}}
	w.mail.mu.Unlock()
	if m, err := w.svc.MailboxOf(ctx, admin, w.bobBox); err != nil || m.Usage == nil || !m.Usage.TwoFactor {
		t.Fatalf("mailbox %+v %v", m.Usage, err)
	}

	// Never with an access token, nor read-only; others' domains are not
	// there; shared mailboxes don't sign in.
	for _, c := range []struct {
		name string
		a    Actor
		id   string
		want Kind
	}{
		{"nobody", nobody, w.bobBox, Unauthenticated},
		{"token", w.domToken, w.bobBox, Forbidden},
		{"read-only token", w.domReader, w.bobBox, Forbidden},
		{"other domain", w.dom, w.rootBox, NotFound},
		{"shared mailbox", w.dom, w.bobShared, Conflict},
	} {
		if _, err := w.svc.TurnOffMailboxTwoFactor(ctx, c.a, c.id); KindOf(err) != c.want {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if got := w.pushedTwoFactorOff(t, sid); got != 0 {
		t.Fatalf("pushed %d before anyone turned it off", got)
	}

	// A domain admin may, for a mailbox of their domain.
	if _, err := w.svc.TurnOffMailboxTwoFactor(ctx, w.dom, w.bobBox); err != nil {
		t.Fatal(err)
	}
	if got := w.pushedTwoFactorOff(t, sid); got != w.now.Unix() {
		t.Fatalf("pushed %d, want %d", got, w.now.Unix())
	}
	if len(w.activity(t, "mail.mailbox.two-factor-reset")) != 1 {
		t.Fatal("not in the activity log")
	}
	// An admin of everything too, for any mailbox.
	if _, err := w.svc.TurnOffMailboxTwoFactor(ctx, admin, w.rootBox); err != nil {
		t.Fatal(err)
	}
}

// pushedTwoFactorOff is TwoFactorOffAt of the mailbox in the last push.
func (w *mailWorld) pushedTwoFactorOff(t *testing.T, sid string) int64 {
	t.Helper()
	cfg := w.mail.last()
	if cfg == nil {
		t.Fatal("nothing pushed")
	}
	for _, m := range cfg.Mailboxes {
		if m.StorageID == sid {
			return m.TwoFactorOffAt
		}
	}
	t.Fatalf("mailbox %s not pushed", sid)
	return 0
}
