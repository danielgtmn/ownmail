package storage

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestTraffic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	var mu sync.Mutex
	now := time.Date(2026, 11, 30, 10, 15, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	setNow := func(t time.Time) { mu.Lock(); now = t; mu.Unlock() }
	s, err := Open(dir, Options{Now: clock})
	if err != nil {
		t.Fatal(err)
	}

	s.CountTraffic(TrafficReceived, 1)
	s.CountTraffic(TrafficReceived, 1)
	s.CountTraffic(TrafficJunk, 1)
	s.CountTraffic(TrafficRejected, 1)
	s.CountTraffic(TrafficSent, 3)
	s.CountTraffic(TrafficSent, 0) // nothing

	// Before writing: the counts in memory are reported.
	got, err := s.Traffic(ctx, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Received != 2 || got[0].Junk != 1 || got[0].Rejected != 1 || got[0].Sent != 3 {
		t.Fatalf("pending = %+v", got)
	}
	if !got[0].At.Equal(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("hour = %v", got[0].At)
	}

	if err := s.FlushTraffic(ctx); err != nil {
		t.Fatal(err)
	}
	// The same hour again, partly written and partly in memory.
	s.CountTraffic(TrafficReceived, 1)
	got, _ = s.Traffic(ctx, now.Add(-24*time.Hour))
	if len(got) != 1 || got[0].Received != 3 {
		t.Fatalf("merged = %+v", got)
	}
	if err := s.FlushTraffic(ctx); err != nil {
		t.Fatal(err)
	}

	// The next hour, then a restart: written counts survive.
	setNow(now.Add(time.Hour))
	s.CountTraffic(TrafficBounced, 2)
	s.CountTraffic(TrafficGreylisted, 1)
	s.CountTraffic(TrafficSubmitted, 1)
	if err := s.FlushTraffic(ctx); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir, Options{Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err = s.Traffic(ctx, clock().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Received != 3 || got[1].Bounced != 2 || got[1].Greylisted != 1 || got[1].Submitted != 1 {
		t.Fatalf("after restart = %+v", got)
	}
	if !got[0].At.Before(got[1].At) {
		t.Fatalf("not oldest first: %+v", got)
	}

	// since leaves earlier hours out.
	got, _ = s.Traffic(ctx, clock())
	if len(got) != 1 || got[0].Bounced != 2 {
		t.Fatalf("since = %+v", got)
	}

	// Older than TrafficKeep: pruned.
	setNow(clock().Add(TrafficKeep + time.Hour))
	if err := s.PruneTraffic(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Traffic(ctx, time.Time{})
	if len(got) != 0 {
		t.Fatalf("after prune = %+v", got)
	}
}

func TestCountTrafficNilStore(t *testing.T) {
	t.Parallel()
	var s *Store
	s.CountTraffic(TrafficReceived, 1) // must not panic
}
