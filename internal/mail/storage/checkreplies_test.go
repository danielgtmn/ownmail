package storage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

func TestCheckReplies(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir(), 0)
	ctx := context.Background()
	now := time.Now().UTC()
	add := func(token, domain string, at time.Time, from string) {
		t.Helper()
		if err := s.AddCheckReply(ctx, config.CheckReply{Token: token, Domain: domain, Received: at, From: from, Checks: []config.CheckResult{}}); err != nil {
			t.Fatal(err)
		}
	}
	add("old", "example.org", now.Add(-config.CheckReplyKeep-time.Hour), "a")
	for i := range config.CheckReplyMax + 3 {
		add(fmt.Sprintf("t%02d", i), "example.org", now.Add(time.Duration(i)*time.Second), "a")
	}
	add("t22", "example.org", now.Add(time.Hour), "second answer")
	add("n1", "example.net", now, "a")
	got, err := s.CheckReplies(ctx, "example.org")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != config.CheckReplyMax || got[0].Token != "t22" || got[0].From != "a" || got[len(got)-1].Token != "t03" {
		t.Fatalf("%d answers, first %+v", len(got), got[0])
	}
	if other, _ := s.CheckReplies(ctx, "example.net"); len(other) != 1 {
		t.Fatalf("other domain: %+v", other)
	}
}
