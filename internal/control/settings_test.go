package control

import (
	"context"
	"net/netip"
	"slices"
	"testing"
)

func TestUpdateSettings(t *testing.T) {
	ctx := context.Background()
	w := newMailWorld(t)
	svc := w.svc

	st, err := svc.UpdateSettings(ctx, admin, SettingsUpdate{MailHost: strp(" MX.Example.net. "), PostmasterAddress: strp("PM@Example.org")})
	if err != nil || st.MailHost != "mx.example.net" || st.PostmasterAddress != "pm@example.org" || st.TLSMode != TLSInternal {
		t.Fatalf("%+v %v", st, err)
	}
	if w.mail.last().Hostname != "mx.example.net" || w.mail.last().PostmasterAddress != "pm@example.org" {
		t.Fatal("not pushed")
	}
	// Not a mail domain, an address or a name without a dot.
	for _, bad := range []string{"bobsite.example.com", "203.0.113.5", "nodot", "a b.example"} {
		_, err := svc.UpdateSettings(ctx, admin, SettingsUpdate{MailHost: strp(bad)})
		if err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	_, err = svc.UpdateSettings(ctx, admin, SettingsUpdate{PostmasterAddress: strp("nope")})
	wantKind(t, err, Invalid)

	// Server addresses: parsed, sorted, deduplicated.
	st, err = svc.UpdateSettings(ctx, admin, SettingsUpdate{ServerIPs: &[]string{"2001:db8::5, 203.0.113.5", "203.0.113.5"}})
	if err != nil || !slices.Equal(st.ServerIPs, []string{"203.0.113.5", "2001:db8::5"}) {
		t.Fatalf("%+v %v", st.ServerIPs, err)
	}
	_, err = svc.UpdateSettings(ctx, admin, SettingsUpdate{ServerIPs: &[]string{"not an address"}})
	wantKind(t, err, Invalid)
	// With public certificates, only public addresses.
	svc.opts.TLSMode = TLSACME
	_, err = svc.UpdateSettings(ctx, admin, SettingsUpdate{ServerIPs: &[]string{"10.0.0.1"}})
	wantKind(t, err, Invalid)
	svc.opts.TLSMode = TLSInternal

	// Flags lock their settings.
	svc.mailHostFlag = "mail.flag.example"
	svc.serverIPs = []netip.Addr{serverV4}
	_, err = svc.UpdateSettings(ctx, admin, SettingsUpdate{MailHost: strp("other.example.net")})
	wantKind(t, err, Conflict)
	_, err = svc.UpdateSettings(ctx, admin, SettingsUpdate{ServerIPs: &[]string{"198.51.100.1"}})
	wantKind(t, err, Conflict)
	st, _ = svc.Settings(ctx, bob)
	if st.MailHost != "mail.flag.example" || !st.MailHostLocked || !st.ServerIPsLocked || !slices.Equal(st.ServerIPs, []string{serverV4.String()}) {
		t.Fatalf("locked %+v", st)
	}
	_, err = svc.Settings(ctx, nobody)
	wantKind(t, err, Unauthenticated)
}
