package oauth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/oauth"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// A program whose connections all ended (revoked by the program or
// removed by the person) makes room in a full table like one never
// authorised; programs still connected are kept.
func TestStoreRevokedClientsMakeRoom(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	st := e.srv.Store()
	ctx := context.Background()
	now := time.Now()
	put := func(id string, at time.Time) error {
		return st.PutMCPClient(ctx, storage.MCPClient{ID: id, Kind: storage.MCPClientRegistered, RedirectURIs: []string{redirect}, Created: at}, 2)
	}
	grants := map[string]string{}
	for i, id := range []string{"a", "b"} {
		if err := put(id, now.Add(time.Duration(i-2)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		g := storage.MCPGrant{ClientID: id, StorageID: idAlice, Created: now}
		if err := st.CreateMCPGrant(ctx, &g, "code-"+id, now.Add(time.Minute), 20); err != nil {
			t.Fatal(err)
		}
		if _, err := st.RedeemMCPCode(ctx, "code-"+id, now, func(storage.MCPGrant) error { return nil },
			storage.MCPTokens{Access: "a-" + id, Refresh: "r-" + id, AccessExpires: now.Add(time.Hour), RefreshExpires: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		grants[id] = g.ID
	}
	if err := put("c", now); err != storage.ErrMCPClientsFull {
		t.Fatalf("both connected: %v", err)
	}
	// b's connection ends: b, authorised once, makes room; a stays.
	if _, ok, err := st.DeleteMCPGrant(ctx, idAlice, grants["b"]); err != nil || !ok {
		t.Fatalf("delete grant: %v %v", ok, err)
	}
	if err := put("c", now); err != nil {
		t.Fatalf("after the connection ended: %v", err)
	}
	if _, ok, _ := st.MCPClient(ctx, "b"); ok {
		t.Fatal("program without connections kept")
	}
	if _, ok, _ := st.MCPClient(ctx, "a"); !ok {
		t.Fatal("connected program evicted")
	}
	// A never authorised program goes before one authorised once.
	if _, ok, err := st.DeleteMCPGrant(ctx, idAlice, grants["a"]); err != nil || !ok {
		t.Fatalf("delete grant: %v %v", ok, err)
	}
	if err := put("d", now); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := st.MCPClient(ctx, "c"); ok {
		t.Fatal("never authorised program kept")
	}
	if _, ok, _ := st.MCPClient(ctx, "a"); !ok {
		t.Fatal("program authorised once evicted before a never authorised one")
	}
}

// A table full of programs that were connected once and whose
// connections ended (here: revoked) still takes new programs.
func TestRevokedClientsDoNotFillTable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	st := e.srv.Store()
	ctx := context.Background()
	now := time.Now()
	// One program connected and revoked through the public endpoints.
	id, tk := e.connect("p", "read")
	resp, _ := e.do("POST", oauth.RevokePath, "application/x-www-form-urlencoded",
		url.Values{"token": {tk.Refresh}, "client_id": {id}}.Encode(), nil)
	if resp.StatusCode != 200 {
		t.Fatalf("revoke: %d", resp.StatusCode)
	}
	if c, ok, _ := st.MCPClient(ctx, id); !ok || c.Authorised.IsZero() {
		t.Fatalf("revoked program: %v %+v", ok, c)
	}
	// The rest of the table the same way, directly in the store.
	for i := 1; i < oauth.MaxClients; i++ {
		cid := "fill-" + itoa(i)
		if err := st.PutMCPClient(ctx, storage.MCPClient{ID: cid, Kind: storage.MCPClientRegistered,
			RedirectURIs: []string{redirect}, Created: now}, oauth.MaxClients); err != nil {
			t.Fatal(err)
		}
		g := storage.MCPGrant{ClientID: cid, StorageID: idAlice, Created: now}
		if err := st.CreateMCPGrant(ctx, &g, "code-"+cid, now.Add(time.Minute), oauth.MaxGrants); err != nil {
			t.Fatal(err)
		}
		if _, err := st.RedeemMCPCode(ctx, "code-"+cid, now, func(storage.MCPGrant) error { return nil },
			storage.MCPTokens{Access: "a-" + cid, Refresh: "r-" + cid, AccessExpires: now.Add(time.Hour), RefreshExpires: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := st.DeleteMCPGrant(ctx, idAlice, g.ID); err != nil || !ok {
			t.Fatalf("delete grant: %v %v", ok, err)
		}
	}
	b, _ := json.Marshal(map[string]any{"redirect_uris": []string{"https://other.example/cb"}})
	e.clk.add(oauth.RateWindow)
	resp, body := e.do("POST", oauth.RegisterPath, "application/json", string(b), nil)
	if resp.StatusCode != 201 {
		t.Fatalf("registration with a table of revoked programs: %d %s", resp.StatusCode, body)
	}
}

// Authorization requests need no sign-in: started for every program in a
// full table from many networks, they must not keep the table full.
func TestPendingRequestsDoNotProtectAll(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	st := e.srv.Store()
	ctx := context.Background()
	orig := e.client
	use := func(ip string) {
		e.client = &http.Client{Transport: hostTransport{ip}, CheckRedirect: orig.CheckRedirect}
	}
	var ids []string
	for i := 0; i < oauth.MaxClients; i++ {
		id := "fill-" + itoa(i)
		if err := st.PutMCPClient(ctx, storage.MCPClient{ID: id, Kind: storage.MCPClientRegistered,
			RedirectURIs: []string{redirect}, Created: time.Now()}, oauth.MaxClients); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// One request per program, MaxPendingPerNetwork per network.
	for i, id := range ids {
		n := i / oauth.MaxPendingPerNetwork
		use(fmt.Sprintf("10.%d.%d.1", n/250, n%250))
		e.authorize(id, newPKCE("z"))
	}
	use("203.0.113.9")
	b, _ := json.Marshal(map[string]any{"redirect_uris": []string{"https://other.example/cb"}})
	resp, body := e.do("POST", oauth.RegisterPath, "application/json", string(b), nil)
	if resp.StatusCode != 201 {
		t.Fatalf("registration with every program pending: %d %s", resp.StatusCode, body)
	}
}
