package control

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// rowsOf are the records of kind.
func rowsOf(r MailRecords, kind string) []MailRecord {
	var out []MailRecord
	for _, x := range r.Records {
		if x.Kind == kind {
			out = append(out, x)
		}
	}
	return out
}

// pushedKeys are the DKIM keys of domain in the newest pushed configuration.
func pushedKeys(t *testing.T, w *mailWorld, domain string) []config.DKIMKey {
	t.Helper()
	cfg := w.mail.last()
	if cfg == nil {
		t.Fatal("nothing pushed")
	}
	for _, d := range cfg.Domains {
		if d.Name == domain {
			return d.DKIM
		}
	}
	t.Fatalf("%s not pushed", domain)
	return nil
}

// TestDKIMKeyChange: a new key waits for its record without signing; once
// the record is visible it signs and the old one is retired; the old
// record is to be kept for a week, then it may go.
func TestDKIMKeyChange(t *testing.T) {
	w := newRecordsWorld(t)
	ctx := context.Background()
	const domain = "bobsite.example.com"
	start := w.now

	before, err := w.svc.MailDomainOf(ctx, bob, domain)
	if err != nil || before.DKIMChange != nil || before.DKIMSelector == "" {
		t.Fatalf("before: %+v %v", before, err)
	}
	oldSel := before.DKIMSelector

	// Read-only tokens cannot start it.
	reader := Actor{UserID: bob.UserID, Name: bob.Name, Admin: true, Via: ViaToken, ReadOnly: true}
	if _, err := w.svc.StartDKIMKeyChange(ctx, reader, domain); KindOf(err) != Forbidden {
		t.Fatalf("read-only: %v", err)
	}
	md, err := w.svc.StartDKIMKeyChange(ctx, bob, domain)
	if err != nil || md.DKIMChange == nil || md.DKIMSelector != oldSel {
		t.Fatalf("start: %+v %v", md, err)
	}
	next := md.DKIMChange
	if next.Selector != "op"+start.UTC().Format("20060102") || !strings.HasPrefix(next.Record, "v=DKIM1; k=rsa; p=") {
		t.Fatalf("new key %+v", next)
	}
	if _, err := w.svc.StartDKIMKeyChange(ctx, bob, domain); KindOf(err) != Conflict {
		t.Fatalf("second change: %v", err)
	}
	// Pushed, but only the old key signs.
	keys := pushedKeys(t, w.mailWorld, domain)
	if len(keys) != 2 || !keys[0].Active || keys[0].Selector != oldSel || keys[1].Active || keys[1].Selector != next.Selector {
		t.Fatalf("pushed %+v", keys)
	}

	// The records ask for the new key's record.
	r, err := w.svc.MailRecords(ctx, bob, domain)
	if err != nil {
		t.Fatal(err)
	}
	nx := rowsOf(r, MailRecordDKIMNext)
	if len(nx) != 1 || nx[0].Status != RecordMissing || nx[0].Optional || nx[0].Want != next.Record ||
		nx[0].FQDN != next.Selector+"._domainkey."+domain || !strings.Contains(nx[0].Note, "Once this record is visible") {
		t.Fatalf("next row %+v", nx)
	}
	if !strings.Contains(r.ZoneFile, next.Selector+"._domainkey") {
		t.Fatalf("zone file lacks the new record:\n%s", r.ZoneFile)
	}

	// Visible: a read-only look does not switch; the background does.
	w.dns.put(next.Selector+"._domainkey."+domain, "TXT", next.Record)
	if _, err := w.svc.MailRecords(ctx, reader, domain); err != nil {
		t.Fatal(err)
	}
	if md, _ := w.svc.MailDomainOf(ctx, bob, domain); md.DKIMChange == nil {
		t.Fatal("a read-only look switched the key")
	}
	w.now = start.Add(dkimCheckEvery)
	w.svc.finishDKIMKeyChanges(ctx)
	md, err = w.svc.MailDomainOf(ctx, bob, domain)
	if err != nil || md.DKIMChange != nil || md.DKIMSelector != next.Selector {
		t.Fatalf("after the switch: %+v %v", md, err)
	}
	keys = pushedKeys(t, w.mailWorld, domain)
	if len(keys) != 1 || !keys[0].Active || keys[0].Selector != next.Selector {
		t.Fatalf("pushed after the switch %+v", keys)
	}
	acts, _ := w.svc.store.Activities(ctx, 5)
	if len(acts) == 0 || acts[0].Action != "mail.domain.dkim-switch" || acts[0].Target != domain {
		t.Fatalf("activity %+v", acts)
	}

	// The old record: keep it a week; then it may go, and once it is gone
	// the row is too.
	w.dns.put(oldSel+"._domainkey."+domain, "TXT", before.DKIMRecord)
	r, _ = w.svc.MailRecords(ctx, bob, domain)
	old := rowsOf(r, MailRecordDKIMOld)
	if len(old) != 1 || !old[0].Optional || old[0].Status != RecordOK || !strings.Contains(old[0].Note, "Keep this record until") {
		t.Fatalf("old row %+v", old)
	}
	if d := rowsOf(r, MailRecordDKIM); len(d) != 1 || d[0].Status != RecordOK || d[0].Want != next.Record {
		t.Fatalf("current row %+v", d)
	}
	w.now = start.Add(8 * 24 * time.Hour)
	r, _ = w.svc.MailRecords(ctx, bob, domain)
	if old := rowsOf(r, MailRecordDKIMOld); len(old) != 1 || !strings.Contains(old[0].Note, "You can remove this record") {
		t.Fatalf("old row after a week %+v", old)
	}
	w.dns.put(oldSel+"._domainkey."+domain, "TXT")
	r, _ = w.svc.MailRecords(ctx, bob, domain)
	if old := rowsOf(r, MailRecordDKIMOld); len(old) != 0 {
		t.Fatalf("removed record still listed %+v", old)
	}

	// Another change the same day gets a selector of its own; it can be
	// cancelled once.
	w.now = start.Add(8*24*time.Hour + time.Hour)
	md, err = w.svc.StartDKIMKeyChange(ctx, bob, domain)
	if err != nil || md.DKIMChange == nil || md.DKIMChange.Selector == next.Selector {
		t.Fatalf("second change: %+v %v", md, err)
	}
	if md, err = w.svc.CancelDKIMKeyChange(ctx, bob, domain); err != nil || md.DKIMChange != nil {
		t.Fatalf("cancel: %+v %v", md, err)
	}
	if _, err := w.svc.CancelDKIMKeyChange(ctx, bob, domain); KindOf(err) != NotFound {
		t.Fatalf("cancel again: %v", err)
	}
}

// TestDKIMSelectorsOfOneDay: a selector taken already gets a letter.
func TestDKIMSelectorsOfOneDay(t *testing.T) {
	w := newMailWorld(t)
	keys, err := w.svc.store.DKIMKeys(context.Background(), "bobsite.example.com")
	if err != nil {
		t.Fatal(err)
	}
	day := "op" + w.now.UTC().Format("20060102")
	keys[0].Selector = day
	if got := w.svc.newSelector(keys); got != day+"b" {
		t.Fatalf("selector %s", got)
	}
}
