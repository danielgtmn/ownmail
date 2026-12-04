package sched

import (
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-ical"
)

// Events stored by earlier versions carry the server's own values as
// X-OWNPANEL-…: they are read like the current names and written back
// under those.

func TestLegacyReplyStamp(t *testing.T) {
	legacyOut := "ATTENDEE;PARTSTAT=ACCEPTED;SCHEDULE-STATUS=2.0;X-OWNPANEL-REPLY-STAMP=20261202T000000Z:mailto:Friend@Remote.test\n"
	stored := parse(t, event(attBob+legacyOut))
	// The stamp of the earlier name still orders replies.
	if ApplyReply(stored, parse(t, reply("friend@remote.test", "DECLINED", "0", "20261201T000000Z")), "friend@remote.test", later) {
		t.Error("applied a reply older than the stored one")
	}
	// A program that read the event before the reply keeps it, now under
	// the current name.
	stale := parse(t, event(attBob+attOut))
	if !Reconcile(stored, stale) {
		t.Fatal("nothing carried over")
	}
	at := attendeeIn(master(stale), "friend@remote.test")
	if partStat(at) != "ACCEPTED" || at.Params.Get(paramReplyStamp) != "20261202T000000Z" {
		t.Fatalf("reply lost: %v", at.Params)
	}
	if out := string(Encode(stale)); strings.Contains(out, "X-OWNPANEL") {
		t.Errorf("earlier name kept:\n%s", out)
	}
	// A newer reply replaces the stamp under the current name.
	if !ApplyReply(stored, parse(t, reply("friend@remote.test", "DECLINED", "0", "20261203T000000Z")), "friend@remote.test", later) {
		t.Fatal("newer reply not applied")
	}
	at = attendeeIn(master(stored), "friend@remote.test")
	if partStat(at) != "DECLINED" || at.Params.Get(paramReplyStamp) != "20261203T000000Z" || at.Params.Get(legacyName(paramReplyStamp)) != "" {
		t.Fatalf("after the newer reply: %v", at.Params)
	}
}

func TestLegacyOwnValuesForged(t *testing.T) {
	// A program cannot set them under the earlier name either.
	forged := parse(t, event(strings.Replace(attOut, "ATTENDEE;", "ATTENDEE;X-OWNPANEL-NOT-INVITED=TRUE;X-OWNPANEL-REPLY-STAMP=20991231T000000Z;", 1)))
	if !Reconcile(nil, forged) || strings.Contains(string(Encode(forged)), "X-OWNPANEL") {
		t.Errorf("own parameters of the earlier name kept:\n%s", Encode(forged))
	}
}

func TestLegacyNotInvited(t *testing.T) {
	legacyCarol := "ATTENDEE;X-OWNPANEL-NOT-INVITED=TRUE:mailto:carol@example.de\n"
	cur := parse(t, event(attBob+legacyCarol))
	resched := parse(t, strings.Replace(event(attBob+legacyCarol), "SUMMARY:Planning", "SUMMARY:New title", 1))
	if got := methods(PlanOrganizer(cur, resched, now)); !slices.Equal(got[MethodRequest], []string{"bob@example.org"}) {
		t.Fatalf("mailed someone marked under the earlier name: %v", got)
	}
}

func TestLegacyOwnValuesNeverLeave(t *testing.T) {
	stored := parse(t, event(weeklyRule+attBob+"X-OWNPANEL-REPLY-OVERRIDE:1\n"))
	for _, c := range events(stored) {
		for i := range c.Props[ical.PropAttendee] {
			c.Props[ical.PropAttendee][i].Params.Set("X-OWNPANEL-REPLY-STAMP", "20261202T000000Z")
		}
	}
	if out := string(Encode(CopyFor(stored, "bob@example.org"))); strings.Contains(out, "X-OWNPANEL") {
		t.Errorf("attendee copy carries values of the earlier name:\n%s", out)
	}
}

func TestLegacyOverrideMark(t *testing.T) {
	c := ical.NewComponent(ical.CompEvent)
	c.Props.Set(&ical.Prop{Name: "X-OWNPANEL-REPLY-OVERRIDE", Params: ical.Params{}, Value: "1"})
	if !marked(c) {
		t.Error("mark of the earlier name not seen")
	}
}

func TestOwnParamNames(t *testing.T) {
	ps := ical.Params{}
	ps.Set("X-OWNPANEL-DECLINED", "TRUE")
	if ownParam(ps, paramDeclined) != "TRUE" {
		t.Fatal("earlier name not read")
	}
	setOwnParam(ps, paramDeclined, "TRUE")
	if ps.Get("X-OWNPANEL-DECLINED") != "" || ps.Get(paramDeclined) != "TRUE" {
		t.Fatalf("not written under the current name: %v", ps)
	}
	ps.Set("X-OWNPANEL-DECLINED", "TRUE")
	delOwnParam(ps, paramDeclined)
	if len(ps) != 0 {
		t.Fatalf("left over: %v", ps)
	}
	for name, want := range map[string]string{"x-ownpanel-declined": "X-OWNMAIL-DECLINED", "X-OWNMAIL-DECLINED": "X-OWNMAIL-DECLINED"} {
		if got := ownName(name); got != want || !isOwn(name) {
			t.Errorf("ownName(%q) = %q", name, got)
		}
	}
	if isOwn("X-OTHER") {
		t.Error("foreign name taken as own")
	}
}
