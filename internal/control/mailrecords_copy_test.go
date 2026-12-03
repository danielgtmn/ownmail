package control

import (
	"context"
	"strings"
	"testing"
)

func TestTXTStrings(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", `""`},
		{"v=spf1 mx -all", `"v=spf1 mx -all"`},
		{`say "hi" \ there`, `"say \"hi\" \\ there"`},
		{"tab\there", `"tab\009here"`},
		{"ü", `"\195\188"`},
	}
	for _, c := range cases {
		if got := txtStrings(c.in); got != c.want {
			t.Errorf("txtStrings(%q) = %s, want %s", c.in, got, c.want)
		}
	}

	// Long values: strings of at most 255 bytes, together the value.
	long := "v=DKIM1; k=rsa; p=" + strings.Repeat("A", 600)
	got := txtStrings(long)
	parts := strings.Split(got, `" "`)
	if len(parts) != 3 {
		t.Fatalf("%d parts: %s", len(parts), got)
	}
	joined := ""
	for i, p := range parts {
		p = strings.Trim(p, `"`)
		if len(p) > maxTXTString {
			t.Fatalf("part %d has %d bytes", i, len(p))
		}
		joined += p
	}
	if joined != long {
		t.Fatalf("parts do not make up the value")
	}
	if len(strings.Trim(parts[0], `"`)) != maxTXTString {
		t.Fatalf("first part not filled: %d", len(parts[0]))
	}

	// An escaped quote at a boundary is never torn apart.
	edge := strings.Repeat("a", 254) + `"b`
	if got := txtStrings(edge); got != `"`+strings.Repeat("a", 254)+`\"" "b"` {
		t.Fatalf("edge %s", got)
	}
}

func TestZoneName(t *testing.T) {
	cases := []struct {
		fqdn, domain, want string
		in                 bool
	}{
		{"example.org", "example.org", "@", true},
		{"_dmarc.example.org", "example.org", "_dmarc", true},
		{"mail.example.org.", "Example.org", "mail", true},
		{"mail.host.test", "example.org", "mail.host.test.", false},
		{"badexample.org", "example.org", "badexample.org.", false},
	}
	for _, c := range cases {
		got, in := zoneName(c.fqdn, c.domain)
		if got != c.want || in != c.in {
			t.Errorf("zoneName(%q, %q) = %q %v", c.fqdn, c.domain, got, in)
		}
	}
}

// copyRecords is a list with every kind of state.
func copyRecords() MailRecords {
	dkim := "v=DKIM1; k=rsa; p=" + strings.Repeat("B", 400)
	return MailRecords{
		Domain:   "example.org",
		MailHost: "mail.example.org",
		Records: []MailRecord{
			{Kind: MailRecordMX, Type: "MX", Name: "@", FQDN: "example.org", Want: "10 mail.example.org.", TTL: 3600, Found: []string{"10 mx.other.net."}, Status: RecordDifferent, Note: "Mail goes elsewhere."},
			{Kind: MailRecordSPF, Type: "TXT", Name: "@", FQDN: "example.org", Want: "v=spf1 mx include:_spf.google.com ~all", TTL: 3600, Found: []string{"v=spf1 include:_spf.google.com ~all"}, Status: RecordDifferent},
			{Kind: MailRecordDKIM, Type: "TXT", Name: "s1._domainkey", FQDN: "s1._domainkey.example.org", Want: dkim, TTL: 3600, Found: []string{}, Status: RecordMissing},
			{Kind: MailRecordDMARC, Type: "TXT", Name: "_dmarc", FQDN: "_dmarc.example.org", Want: "v=DMARC1; p=reject", TTL: 3600, Found: []string{"v=DMARC1; p=reject"}, Status: RecordOK},
			{Kind: MailRecordSRVSubmissions, Type: "SRV", Name: "_submissions._tcp", FQDN: "_submissions._tcp.example.org", Want: "0 1 465 mail.example.org.", TTL: 3600, Found: []string{}, Status: RecordUnknown, Optional: true},
			{Kind: MailRecordSRVIMAPS, Type: "SRV", Name: "_imaps._tcp", FQDN: "_imaps._tcp.example.org", Want: "0 1 993 mail.example.org.", TTL: 3600, Found: []string{}, Status: RecordMissing, Optional: true},
			{Kind: MailRecordAutoconfig, Type: "CNAME", Name: "autoconfig", FQDN: "autoconfig.example.org", Want: "mail.example.org.", TTL: 3600, Found: []string{"104.16.1.1"}, Status: RecordDifferent, Optional: true},
			{Kind: MailRecordHostA, Type: "A", Name: "mail.example.org", FQDN: "mail.example.org", Want: "192.0.2.1, 192.0.2.2", TTL: 3600, Found: []string{}, Status: RecordMissing},
			{Kind: MailRecordHostAAAA, Type: "AAAA", Name: "mail.example.org", FQDN: "mail.example.org", Want: "", TTL: 3600, Found: []string{"2001:db8::9"}, Status: RecordDifferent},
			{Kind: MailRecordHostSPF, Type: "TXT", Name: "mail.example.org", FQDN: "mail.example.org", Want: "v=spf1 +all", TTL: 3600, Found: []string{"v=spf1 +all"}, Status: RecordDifferent, Note: "allows every server"},
		},
	}
}

func TestZoneFile(t *testing.T) {
	z := zoneFileOf(copyRecords())
	for _, want := range []string{
		"$ORIGIN example.org.\n",
		"@                        3600 IN MX    10 mail.example.org.\n",
		"; Replaces what is there now: 10 mx.other.net.\n",
		`@                        3600 IN TXT   "v=spf1 mx include:_spf.google.com ~all"` + "\n",
		`s1._domainkey            3600 IN TXT   "v=DKIM1; k=rsa; p=` + strings.Repeat("B", 255-len("v=DKIM1; k=rsa; p=")) + `" "`,
		"mail                     3600 IN A     192.0.2.1\n",
		"mail                     3600 IN A     192.0.2.2\n",
		"; Optional: for setting up mail, calendar and contacts programs\n",
		"_imaps._tcp              3600 IN SRV   0 1 993 mail.example.org.\n",
		"autoconfig               3600 IN CNAME mail.example.org.\n",
		`; At Cloudflare, set this record to "DNS only" (not proxied).`,
		"; Remove by hand: mail AAAA 2001:db8::9\n",
		"; Needs a decision at your DNS provider: mail TXT",
		"replace the whole zone",
	} {
		if !strings.Contains(z, want) {
			t.Errorf("zone file lacks %q:\n%s", want, z)
		}
	}
	for _, not := range []string{"DMARC1", "_submissions", "+all", "\nmail                     3600 IN TXT"} {
		if strings.Contains(z, not) {
			t.Errorf("zone file has %q:\n%s", not, z)
		}
	}
	// Every line that is not a comment or a directive is a full record.
	for _, l := range strings.Split(strings.TrimSpace(z), "\n") {
		if l == "" || strings.HasPrefix(l, ";") || strings.HasPrefix(l, "$") {
			continue
		}
		if f := strings.Fields(l); len(f) < 5 || f[1] != "3600" || f[2] != "IN" {
			t.Errorf("record line %q", l)
		}
	}
	// Needed records come before the optional ones.
	if strings.Index(z, "IN A ") > strings.Index(z, "_imaps") {
		t.Errorf("optional before needed:\n%s", z)
	}

	// Nothing to do: no zone file.
	ok := MailRecords{Domain: "example.org", MailHost: "mail.example.org", Records: []MailRecord{{Kind: MailRecordMX, Type: "MX", FQDN: "example.org", Want: "10 mail.example.org.", Status: RecordOK}}}
	if z := zoneFileOf(ok); z != "" {
		t.Fatalf("zone file for records in place: %q", z)
	}
}

func TestZoneFileMailHostElsewhere(t *testing.T) {
	rs := MailRecords{Domain: "example.org", MailHost: "mail.host.test", Records: []MailRecord{
		{Kind: MailRecordHostA, Type: "A", Name: "mail.host.test", FQDN: "mail.host.test", Want: "192.0.2.1", TTL: 3600, Status: RecordMissing},
	}}
	z := zoneFileOf(rs)
	if !strings.Contains(z, "; mail.host.test.          3600 IN A     192.0.2.1\n") || !strings.Contains(z, "belongs to another zone") {
		t.Fatalf("record of another zone not commented out:\n%s", z)
	}
	if a := agentInstructionsOf(rs); !strings.Contains(a, "belongs to another zone") || !strings.Contains(a, "not part of example.org") || !strings.Contains(a, "  dig +short A mail.host.test. @NAMESERVER") {
		t.Fatalf("instructions:\n%s", a)
	}
}

func TestAgentInstructions(t *testing.T) {
	a := agentInstructionsOf(copyRecords())
	for _, want := range []string{
		"domain example.org",
		"mail server is mail.example.org",
		"Never delete or change any other record",
		"never add a second one",
		"at most 255 characters",
		"1. Replace MX record example.org. (MX: where mail for the domain is delivered)\n   There now: 10 mx.other.net.\n   New value: 10 mail.example.org.\n   TTL: 3600\n   Why: Mail goes elsewhere.\n",
		"2. Replace TXT record example.org. (SPF",
		"New value: v=spf1 mx include:_spf.google.com ~all",
		"3. Add TXT record s1._domainkey.example.org.",
		"   Split as: \"v=DKIM1",
		"Values: 192.0.2.1 | 192.0.2.2",
		"Remove AAAA record mail.example.org.",
		"Recommended, optional",
		"Add SRV record _imaps._tcp.example.org.",
		"Replace CNAME record autoconfig.example.org.",
		"Needs a decision by a person",
		"TXT mail.example.org. (SPF of the mail server's own name",
		"Why: allows every server",
		"Could not be checked",
		"SRV _submissions._tcp.example.org.: 0 1 465 mail.example.org. (TTL 3600)",
		"dig +short NS example.org",
		"dig +short MX example.org. @NAMESERVER",
		"dig +short TXT s1._domainkey.example.org. @NAMESERVER",
	} {
		if !strings.Contains(a, want) {
			t.Errorf("instructions lack %q:\n%s", want, a)
		}
	}
	for _, not := range []string{"_dmarc", "p=reject", "belongs to another zone", "not part of"} {
		if strings.Contains(a, not) {
			t.Errorf("instructions have %q:\n%s", not, a)
		}
	}
	// Needed records come before the optional ones.
	if strings.Index(a, "Remove AAAA") > strings.Index(a, "Recommended, optional") {
		t.Errorf("order:\n%s", a)
	}
	if got := agentInstructionsOf(MailRecords{Domain: "example.org", Records: []MailRecord{{Status: RecordOK, Want: "x"}}}); got != "" {
		t.Fatalf("instructions for records in place: %q", got)
	}
}

// TestMailRecordsCopyTexts: the answer of MailRecords carries both texts,
// built from its own records.
func TestMailRecordsCopyTexts(t *testing.T) {
	w := newRecordsWorld(t)
	r, err := w.svc.MailRecords(context.Background(), bob, "bobzone.org")
	if err != nil {
		t.Fatal(err)
	}
	if r.ZoneFile == "" || r.ZoneFile != zoneFileOf(r) || r.AgentInstructions != agentInstructionsOf(r) {
		t.Fatalf("texts not built from the records:\n%s", r.ZoneFile)
	}
	if !strings.Contains(r.ZoneFile, "10 mail.host.test.") || strings.Contains(r.ZoneFile, "DMARC1") {
		t.Fatalf("zone file:\n%s", r.ZoneFile)
	}
}
