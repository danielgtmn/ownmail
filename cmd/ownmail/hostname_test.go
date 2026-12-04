package main

import (
	"strings"
	"testing"
)

func TestCleanHostname(t *testing.T) {
	for in, want := range map[string]string{
		"":                           "",
		"  ":                         "",
		"mail.example.com":           "mail.example.com",
		" Mail.Example.COM ":         "mail.example.com",
		"mail.example.com.":          "mail.example.com",
		"mail.example.com/":          "mail.example.com",
		"https://mail.example.com":   "mail.example.com",
		"https://mail.example.com/":  "mail.example.com",
		"HTTPS://Mail.Example.com/":  "mail.example.com",
		"http://mail.example.com":    "mail.example.com",
		"https://mail.example.com./": "mail.example.com",
		"mail.localhost":             "mail.localhost",
	} {
		got, err := cleanHostname(in)
		if err != nil || got != want {
			t.Errorf("cleanHostname(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for in, why := range map[string]string{
		"https://mail.example.com:8443":      "it has a port",
		"mail.example.com:8443":              "give the name alone",
		"https://mail.example.com/admin":     "it has a path",
		"https://mail.example.com/?x=1":      "it has a path",
		"https://mail.example.com/#top":      "it has a path",
		"mail.example.com/admin":             "give the name alone",
		"https://admin@mail.example.com":     "it has a user name",
		"admin@mail.example.com":             "give the name alone",
		"ftp://mail.example.com":             "only http:// or https://",
		"https://":                           "give the name alone",
		"https://[::1]/":                     "an address, not a name",
		"203.0.113.5":                        "an address, not a name",
		"localhost":                          "give the name alone",
		"mail_server.example.com":            "give the name alone",
		"https://mail.example.com https://x": "give the name alone",
	} {
		_, err := cleanHostname(in)
		if err == nil || !strings.Contains(err.Error(), why) || !strings.Contains(err.Error(), "e.g. mail.example.com") {
			t.Errorf("cleanHostname(%q): %v, want an error saying %q", in, err, why)
		}
	}
}

// TestServeRefusesBadHostname: the message names the flag and its variable,
// and comes before anything is touched.
func TestServeRefusesBadHostname(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OWNMAIL_HOSTNAME", "https://mail.example.com:8443")
	err := runServe([]string{"-data", dir})
	if err == nil || !strings.Contains(err.Error(), "-hostname (OWNMAIL_HOSTNAME): ") || !strings.Contains(err.Error(), "it has a port") {
		t.Fatalf("err %v", err)
	}
}
