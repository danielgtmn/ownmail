package storage

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Passed triplets kept for Valid never lock new senders out: one network
// cannot hold more than PerNetworkAll triplets, and a table full of passed
// triplets makes room by dropping the oldest. Only waiting triplets refuse.
func TestGreylistPassedMakeRoom(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir(), 0)
	ctx := context.Background()
	t0 := time.Unix(1_800_000_000, 0)
	g := Greylist{Delay: 5 * time.Minute, Retry: 24 * time.Hour, Valid: 30 * 24 * time.Hour,
		PerNetwork: 3, PerNetworkAll: 6, Max: 9}
	check := func(key, net string, at time.Time) bool {
		t.Helper()
		ok, err := s.GreylistCheck(ctx, key, net, at, g)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	count := func(where string, args ...any) int {
		var n int
		s.rdb.QueryRow(`SELECT count(*) FROM greylist `+where, args...).Scan(&n)
		return n
	}
	// pass records key from net as passed at the given time.
	at := t0
	pass := func(key, net string) {
		t.Helper()
		check(key, net, at)
		at = at.Add(6 * time.Minute)
		if !check(key, net, at) {
			t.Fatalf("%s did not pass", key)
		}
	}
	// One network cycles batches of new triplets through to passed.
	for i := 0; i < 20; i++ {
		pass(fmt.Sprintf("a%d", i), "n1")
	}
	if n := count(`WHERE net = ?`, "n1"); n != 6 {
		t.Fatalf("n1 holds %d triplets, want PerNetworkAll", n)
	}
	// Its newest triplets are the ones kept.
	if !check("a19", "n1", at) || count(`WHERE id = 'a0'`) != 0 {
		t.Fatal("oldest passed triplet of n1 kept")
	}
	// Many networks fill the table with passed triplets.
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			pass(fmt.Sprintf("b%d-%d", i, j), fmt.Sprintf("m%d", i))
		}
	}
	if n := count(``); n != 9 {
		t.Fatalf("table holds %d triplets, want Max", n)
	}
	// A new sender from another network is recorded and passes after Delay.
	if check("new", "other", at) {
		t.Fatal("new triplet passed at once")
	}
	if count(`WHERE id = 'new'`) != 1 || count(``) != 9 {
		t.Fatalf("new triplet not recorded: %d rows", count(``))
	}
	if !check("new", "other", at.Add(6*time.Minute)) {
		t.Fatal("new triplet refused after the delay")
	}
	// A table of nothing but waiting triplets still refuses.
	s2 := open(t, t.TempDir(), 0)
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if _, err := s2.GreylistCheck(ctx, fmt.Sprintf("w%d-%d", i, j), fmt.Sprintf("w%d", i), t0, g); err != nil {
				t.Fatal(err)
			}
		}
	}
	if ok, err := s2.GreylistCheck(ctx, "late", "w9", t0, g); err != nil || ok {
		t.Fatalf("full of waiting: %v %v", ok, err)
	}
	if ok, _ := s2.GreylistCheck(ctx, "late", "w9", t0.Add(6*time.Minute), g); ok {
		t.Fatal("refused triplet was recorded")
	}
}
