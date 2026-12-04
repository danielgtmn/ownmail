package rules

import (
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/sieve"
)

// A script whose settings regenerate it but would not pass the checks is
// not managed: it could run something else than the panel shows.
func TestParseRefusesCraftedSettings(t *testing.T) {
	crafted := Settings{Filters: []config.FilterRule{{Name: "x", Folder: "F", Conditions: []config.FilterCondition{
		{Field: "subject", Op: `contains "subject" "nothing" { stop; } if true { discard; } if header :is`, Value: "x"}}}}}
	src := Generate(crafted)
	if _, err := sieve.Compile(src); err != nil {
		t.Fatalf("the crafted script must be valid Sieve for this test: %v\n%s", err, src)
	}
	if _, ok := Parse(src); ok {
		t.Fatal("crafted settings accepted")
	}
}

// Scripts of earlier versions carry "# ownpanel:settings": Upgrade turns
// an unchanged one into the current script; an edited one stays as it is.
func TestUpgradeLegacyScript(t *testing.T) {
	st := Settings{Forwarding: config.Forwarding{Enabled: true, To: "next@example.net"}}
	if err := Check(&st); err != nil {
		t.Fatal(err)
	}
	legacy := generate(st, legacyTag)
	if _, ok := Parse(legacy); ok {
		t.Fatal("a script of the earlier marker counts as managed before the rename")
	}
	if got := Upgrade(legacy); got != Generate(st) {
		t.Fatalf("upgraded:\n%s", got)
	}
	edited := legacy + "discard;\n"
	if got := Upgrade(edited); got != edited {
		t.Fatalf("edited script changed:\n%s", got)
	}
	if got := Upgrade(Generate(st)); got != Generate(st) {
		t.Fatal("current script changed")
	}
}
