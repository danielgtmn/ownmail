package dns

import "net/netip"

// cloudflareRanges are the addresses of Cloudflare's proxy, as published at
// https://www.cloudflare.com/ips/ (checked 2026-12-03). A name whose record
// is proxied at Cloudflare ("orange cloud") answers with these instead of
// the server's own addresses. The proxy only passes web traffic, so a
// proxied mail server name breaks receiving mail and mail programs.
var cloudflareRanges = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"173.245.48.0/20",
		"103.21.244.0/22",
		"103.22.200.0/22",
		"103.31.4.0/22",
		"141.101.64.0/18",
		"108.162.192.0/18",
		"190.93.240.0/20",
		"188.114.96.0/20",
		"197.234.240.0/22",
		"198.41.128.0/17",
		"162.158.0.0/15",
		"104.16.0.0/13",
		"104.24.0.0/14",
		"172.64.0.0/13",
		"131.0.72.0/22",
		"2400:cb00::/32",
		"2606:4700::/32",
		"2803:f800::/32",
		"2405:b500::/32",
		"2405:8100::/32",
		"2a06:98c0::/29",
		"2c0f:f248::/32",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// IsCloudflareProxy tells whether addr belongs to Cloudflare's proxy.
func IsCloudflareProxy(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	for _, p := range cloudflareRanges {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// AnyCloudflareProxy tells whether one of the addresses (as text, values
// that do not parse are skipped) belongs to Cloudflare's proxy.
func AnyCloudflareProxy(addrs []string) bool {
	for _, s := range addrs {
		if a, err := netip.ParseAddr(s); err == nil && IsCloudflareProxy(a) {
			return true
		}
	}
	return false
}
