package sched

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/davobj"
	"github.com/ownlabs-dev/ownmail/internal/mail/mailtest"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// zoneCal is an event at start..end in a custom zone with two STANDARD
// definitions, first and second: the zone is read from the first one.
func zoneCal(uid, first, second, start, end string) string {
	std := func(off string) string {
		return "BEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:" + off + "\r\nTZOFFSETTO:" + off + "\r\nEND:STANDARD\r\n"
	}
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\n" +
		"BEGIN:VTIMEZONE\r\nTZID:Zone\r\n" + std(first) + std(second) + "END:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T000000Z\r\nSEQUENCE:0\r\nDTSTART;TZID=Zone:" + start + "\r\nDTEND;TZID=Zone:" + end +
		"\r\nSUMMARY:S\r\nORGANIZER:mailto:alice@example.org\r\nATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:" + roomAddr + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

// Reordering a zone's definitions changes when an event takes place, so
// timeData differs and the room checks the booking again.
func TestTimeDataKeepsZoneOrder(t *testing.T) {
	data := func(s string) string {
		c, err := davobj.DecodeCalendar([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return timeData(c)
	}
	a := zoneCal("u", "+0500", "+0000", "20261210T090000", "20261210T100000")
	if data(a) != data(a) {
		t.Fatal("not stable")
	}
	if data(a) == data(zoneCal("u", "+0000", "+0500", "20261210T090000", "20261210T100000")) {
		t.Error("STANDARD children swapped: same time data")
	}
	twoOffsets := func(first, second string) string {
		return strings.Replace(a, "TZOFFSETTO:+0500\r\n", "TZOFFSETTO:"+first+"\r\nTZOFFSETTO:"+second+"\r\n", 1)
	}
	if data(twoOffsets("+0500", "+0100")) == data(twoOffsets("+0100", "+0500")) {
		t.Error("TZOFFSETTO values swapped: same time data")
	}
}

// An accepted booking whose update only reorders the zone's definitions
// (moving it onto another booking) is checked again and declined.
func TestRebookOnZoneReorder(t *testing.T) {
	now := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	r, _, c := bookRunner(t, nil, now)
	ctx := context.Background()
	book := func(org, uid, body string, create bool) string {
		t.Helper()
		j := storage.SchedJob{Kind: storage.SchedBook, OrganiserSID: org, UID: uid, ActorSID: org, SourceSID: org,
			Method: MethodRequest, Body: []byte(body), Recipients: []storage.SchedRecipient{{Address: roomAddr, SID: mailtest.ID('8'), Result: storage.ResultPending, Create: create}}}
		if err := r.Store.AddSchedJobs(ctx, j); err != nil {
			t.Fatal(err)
		}
		if ok, err := r.RunOnce(ctx); !ok || err != nil {
			t.Fatal(ok, err)
		}
		list, _ := r.Store.SchedJobs(ctx, org, uid)
		return list[len(list)-1].Recipients[0].Result
	}
	partStat := func(uid string) string {
		objs, err := r.Store.DAVObjects(ctx, c, now.Unix(), now.AddDate(0, 1, 0).Unix())
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range objs {
			if o.UID == uid {
				data, _ := r.Store.ReadDAVObject(o)
				cal, _ := davobj.DecodeCalendar(data)
				return attendeePartStat(cal, roomAddr)
			}
		}
		return ""
	}
	alice, bob := mailtest.ID('a'), mailtest.ID('b')
	book(bob, "bob-1", strings.ReplaceAll(roomCal("bob-1", "20261210T090000Z", "20261210T100000Z", ""), "alice@", "bob@"), true)
	// 09:00 at +0500 is 04:00Z: free.
	book(alice, "a-1", zoneCal("a-1", "+0500", "+0000", "20261210T090000", "20261210T100000"), true)
	if ps := partStat("a-1"); ps != "ACCEPTED" {
		t.Fatalf("first booking %q", ps)
	}
	// The same text with the definitions swapped is 09:00Z: bob's slot.
	book(alice, "a-1", zoneCal("a-1", "+0000", "+0500", "20261210T090000", "20261210T100000"), false)
	if ps := partStat("a-1"); ps == "ACCEPTED" {
		t.Fatalf("moved onto bob's booking without a check: %q", ps)
	}
	if ps := partStat("bob-1"); ps != "ACCEPTED" {
		t.Fatalf("bob's booking %q", ps)
	}
}
