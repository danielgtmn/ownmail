package main

import (
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// cleanHostname makes the mail server's name of -hostname from what people
// enter: the name alone (mail.example.com) or, as platforms like Coolify
// show it, a URL (https://mail.example.com/). The scheme (http or https), a
// trailing "/" and a trailing dot are dropped and the name is lower-cased.
// A port, a path, a query, user info or anything else that is not a host
// name is refused. "" stays "" (the name is then set in the settings).
func cleanHostname(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	name := v
	if scheme, rest, ok := strings.Cut(v, "://"); ok {
		switch strings.ToLower(scheme) {
		case "http", "https":
		default:
			return "", fmt.Errorf("%q is not a host name: only http:// or https:// may come before the name, e.g. mail.example.com", v)
		}
		u, err := url.Parse(strings.ToLower(scheme) + "://" + rest)
		if err != nil {
			return "", fmt.Errorf("%q is not a host name: give the name alone, e.g. mail.example.com", v)
		}
		switch {
		case u.User != nil:
			return "", fmt.Errorf("%q is not a host name: it has a user name; give the name alone, e.g. mail.example.com", v)
		case u.Port() != "":
			return "", fmt.Errorf("%q is not a host name: it has a port; give the name alone, e.g. mail.example.com", v)
		case u.Path != "" && u.Path != "/", u.RawQuery != "", u.Fragment != "", u.Opaque != "":
			return "", fmt.Errorf("%q is not a host name: it has a path; give the name alone, e.g. mail.example.com", v)
		}
		name = u.Hostname()
	} else {
		name = strings.TrimSuffix(name, "/")
		if strings.ContainsAny(name, "/:@?#") {
			return "", fmt.Errorf("%q is not a host name: give the name alone, e.g. mail.example.com", v)
		}
	}
	if _, err := netip.ParseAddr(strings.TrimSuffix(name, ".")); err == nil {
		return "", fmt.Errorf("%q is an address, not a name: the mail server needs a name that points to it, e.g. mail.example.com", v)
	}
	d, err := store.NormalizeDomain(name)
	if err != nil {
		return "", fmt.Errorf("%q is not a host name: give the name alone, e.g. mail.example.com", v)
	}
	return d, nil
}
