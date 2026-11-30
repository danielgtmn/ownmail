package dns

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"testing"
)

type fakeResolver struct {
	addrs []netip.Addr
	err   error
	host  string
}

func (f *fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	f.host = host
	return f.addrs, f.err
}

func TestCheckDomain(t *testing.T) {
	a4 := netip.MustParseAddr("198.51.100.1")
	a6 := netip.MustParseAddr("2001:db8::1")
	other := netip.MustParseAddr("203.0.113.9")
	server := []netip.Addr{a4, a6}
	tests := []struct {
		name  string
		r     fakeResolver
		state State
		found []string
	}{
		{"here v4", fakeResolver{addrs: []netip.Addr{a4}}, PointsHere, []string{"198.51.100.1"}},
		{"here both", fakeResolver{addrs: []netip.Addr{a4, a6}}, PointsHere, []string{"198.51.100.1", "2001:db8::1"}},
		{"mapped v4", fakeResolver{addrs: []netip.Addr{netip.AddrFrom16(a4.As16())}}, PointsHere, []string{"198.51.100.1"}},
		{"mixed", fakeResolver{addrs: []netip.Addr{a4, other}}, PointsElsewhere, []string{"203.0.113.9"}},
		{"elsewhere", fakeResolver{addrs: []netip.Addr{other}}, PointsElsewhere, []string{"203.0.113.9"}},
		{"empty", fakeResolver{}, NoRecord, nil},
		{"nxdomain", fakeResolver{err: &net.DNSError{Err: "no such host", IsNotFound: true}}, NoRecord, nil},
		{"timeout", fakeResolver{err: &net.DNSError{Err: "timeout", IsTimeout: true}}, LookupFailed, nil},
		{"other error", fakeResolver{err: errors.New("boom")}, LookupFailed, nil},
	}
	for _, tc := range tests {
		r := tc.r
		c := CheckDomain(context.Background(), &r, "Example.com.", server)
		if c.State != tc.state || !reflect.DeepEqual(c.Found, tc.found) || c.Domain != "Example.com." {
			t.Errorf("%s: got %+v, want state %v found %v", tc.name, c, tc.state, tc.found)
		}
		if r.host != "example.com" {
			t.Errorf("%s: resolved host %q", tc.name, r.host)
		}
	}
}

func TestStateString(t *testing.T) {
	for _, s := range []State{PointsHere, PointsElsewhere, NoRecord, LookupFailed} {
		if s.String() == "unknown" {
			t.Errorf("state %d has no name", s)
		}
	}
}
