package dns

import (
	"net/netip"
	"testing"
)

func TestCloudflareProxy(t *testing.T) {
	for _, s := range []string{"104.21.32.1", "172.67.1.1", "188.114.97.3", "2606:4700:3030::6815:2001", "::ffff:104.16.0.1"} {
		if !IsCloudflareProxy(netip.MustParseAddr(s)) {
			t.Errorf("%s is Cloudflare's proxy", s)
		}
	}
	for _, s := range []string{"198.51.100.7", "1.1.1.1", "2001:db8::1", "127.0.0.1"} {
		if IsCloudflareProxy(netip.MustParseAddr(s)) {
			t.Errorf("%s is not Cloudflare's proxy", s)
		}
	}
	if !AnyCloudflareProxy([]string{"198.51.100.7", "not an address", "104.21.32.1"}) {
		t.Error("one of them is the proxy")
	}
	if AnyCloudflareProxy([]string{"198.51.100.7", ""}) || AnyCloudflareProxy(nil) {
		t.Error("none of them is the proxy")
	}
}
