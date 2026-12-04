package filter

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/mailtest"
)

func TestSenderZones(t *testing.T) {
	got := SenderZones([]string{"bl.example", "abcdefghijklmnopqrstuvwxyz.zen.dq.spamhaus.net"})
	want := append([]string{"abcdefghijklmnopqrstuvwxyz.zen.dq.spamhaus.net"}, config.SenderBlocklists...)
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	if got := SenderZones(nil); got[0] != "zen.spamhaus.org" || len(got) != 1+len(config.SenderBlocklists) {
		t.Fatalf("%v", got)
	}
}

func TestReverseName(t *testing.T) {
	if got := reverseName(netip.MustParseAddr("192.0.2.1")); got != "1.2.0.192" {
		t.Fatal(got)
	}
	got := reverseName(netip.MustParseAddr("2001:db8::1"))
	if !strings.HasPrefix(got, "1.0.0.0.0.0.0.0.") || !strings.HasSuffix(got, ".8.b.d.0.1.0.0.2") || len(got) != 63 {
		t.Fatal(got)
	}
}

func TestListed(t *testing.T) {
	v6 := reverseName(netip.MustParseAddr("2001:db8::1"))
	f := New(Options{Resolver: &mailtest.Resolver{
		IP: map[string][]net.IPAddr{
			"1.2.0.192.zen.spamhaus.org": ip4("127.0.0.11"),
			"1.2.0.192.bl.spamcop.net":   ip4("127.255.255.254"),
			v6 + ".zen.spamhaus.org":     ip4("127.0.0.3"),
		},
		Fail: map[string]bool{"1.2.0.192.bl.mailspike.net": true},
	}})
	zones := SenderZones(nil)
	got := f.Listed(context.Background(), []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("2001:db8::1")}, zones)
	var lines []string
	for _, r := range got {
		lines = append(lines, r.Address+" "+r.Zone+" "+r.State+" "+strings.Join(r.Codes, ","))
	}
	want := []string{
		"192.0.2.1 zen.spamhaus.org listed 127.0.0.11",
		"192.0.2.1 bl.spamcop.net refused ",
		"192.0.2.1 psbl.surriel.com clean ",
		"192.0.2.1 bl.mailspike.net unknown ",
		"2001:db8::1 zen.spamhaus.org listed 127.0.0.3",
		"2001:db8::1 bl.spamcop.net skipped ",
		"2001:db8::1 psbl.surriel.com skipped ",
		"2001:db8::1 bl.mailspike.net skipped ",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("got\n%s", strings.Join(lines, "\n"))
	}
}
