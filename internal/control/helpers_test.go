package control

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"

	"github.com/ownlabs-dev/ablage/memstore"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// The actors of the tests: every signed-in admin may do everything.
var (
	admin  = Actor{UserID: "1", Name: "root@example.org", Admin: true, Via: ViaSession}
	bob    = Actor{UserID: "2", Name: "bob@example.org", Admin: true, Via: ViaSession}
	nobody = Actor{}
	// all: an admin who manages the whole server.
	all = AdminAccess{AllDomains: true}
)

// ok is the expected kind of an operation that succeeds.
const ok Kind = -1

// noAddrs answers every address lookup with "no such host", so nothing
// goes to the network.
type noAddrs struct{}

func (noAddrs) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

// newService returns a service on a store in memory without a mail
// service, DNS or interfaces.
func newService(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(memstore.New())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(context.Background(), Config{Store: st, Resolver: noAddrs{},
		Interfaces: func() ([]netip.Addr, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

type world struct {
	svc *Service
}

func newWorld(t *testing.T) world {
	t.Helper()
	return world{svc: newService(t)}
}

var (
	serverV4 = netip.MustParseAddr("203.0.113.5")
	serverV6 = netip.MustParseAddr("2001:db8::5")
)

// fakeResolver answers address lookups from a map; other names do not
// exist.
type fakeResolver struct {
	mu      sync.Mutex
	answers map[string][]netip.Addr
	errs    map[string]error
	calls   int
}

func (r *fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if err := r.errs[host]; err != nil {
		return nil, err
	}
	if a, ok := r.answers[host]; ok {
		return a, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func (r *fakeResolver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func wantKind(t *testing.T, err error, want Kind) {
	t.Helper()
	if err == nil {
		t.Fatalf("want %v error, got nil", want)
	}
	if got := KindOf(err); got != want {
		t.Fatalf("kind = %v, want %v (err: %v)", got, want, err)
	}
}
