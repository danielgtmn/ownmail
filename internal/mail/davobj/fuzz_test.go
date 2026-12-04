package davobj

import (
	"strings"
	"testing"
)

// calendarSeeds are calendar objects as calendar programs send them.
var calendarSeeds = []string{
	string(cal(ev("DTSTART:20240101T090000Z\r\nDTEND:20240101T100000Z\r\nSUMMARY:Planning\r\n"))),
	string(cal(ev("DTSTART;TZID=Europe/Berlin:20240701T090000\r\nDURATION:PT2H\r\n"))),
	string(cal(ev("DTSTART:20240101T090000Z\r\nRRULE:FREQ=WEEKLY;UNTIL=20240115T090000Z\r\nEXDATE:20240108T090000Z\r\n"))),
	string(cal(ev("DTSTART;VALUE=DATE:20240101\r\nORGANIZER:mailto:a@example.org\r\nATTENDEE;PARTSTAT=NEEDS-ACTION;CN=\"B, b\":mailto:b@example.org\r\n") +
		"BEGIN:VEVENT\r\nUID:u\r\nDTSTAMP:20240101T000000Z\r\nRECURRENCE-ID;VALUE=DATE:20240102\r\nDTSTART;VALUE=DATE:20240103\r\nEND:VEVENT\r\n")),
	string(cal("BEGIN:VTIMEZONE\r\nTZID:My Zone\r\nX-LIC-LOCATION:Asia/Tokyo\r\nBEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:+0900\r\nTZOFFSETTO:+0900\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
		ev("DTSTART;TZID=My Zone:20240101T090000\r\nRRULE:FREQ=MONTHLY;BYDAY=-1FR;COUNT=12\r\n"))),
	string(cal("BEGIN:VTODO\r\nUID:t\r\nDTSTAMP:20240101T000000Z\r\nDUE:20240105T000000Z\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VTODO\r\n")),
	string(cal(ev("SUMMARY:folded\r\n  line äöü\r\n"))),
	string(cal(ev("DTSTART:20240101T090000Z\r\n") + "BEGIN:VEVENT\r\nUID:v\r\nEND:VEVENT\r\n")),
	"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nEND:VCALENDAR\r\n",
}

// cardSeeds are vCards as address book programs send them.
var cardSeeds = []string{
	"BEGIN:VCARD\r\nVERSION:3.0\r\nUID:a\r\nFN:Alice\r\nEMAIL;TYPE=work:alice@example.org\r\nEND:VCARD\r\n",
	"BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:1\r\nFN:B\r\nN:B;;;;\r\nPHOTO;ENCODING=b:\r\n QUJD\r\nitem1.TEL:+1\r\nEND:VCARD\r\n",
	"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:no uid\r\nEND:VCARD\r\n",
	"BEGIN:VCARD\r\nVERSION:3.0\r\nUID:a\r\nEND:VCARD\r\nBEGIN:VCARD\r\nUID:b\r\nEND:VCARD\r\n",
}

// FuzzParseCalendar checks calendar objects as CalDAV clients PUT them. An
// accepted object has a storable UID and one kind of component, and what
// is stored of it (EncodeCalendar) is accepted again with the same index
// entry.
func FuzzParseCalendar(f *testing.F) {
	for _, s := range calendarSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		info, c, err := ParseCalendar(data, nil)
		if err != nil {
			if !IsInvalid(err) {
				t.Fatalf("not a precondition error: %v", err)
			}
			return
		}
		if !ValidUID(info.UID) || (info.Component != CompEvent && info.Component != CompToDo) || info.Start > info.End {
			t.Fatalf("info %+v", info)
		}
		again, _, err := ParseCalendar(EncodeCalendar(c), nil)
		if err != nil {
			t.Fatalf("written object refused: %v\n%s", err, EncodeCalendar(c))
		}
		if again != info {
			t.Fatalf("info changed after writing: %+v, then %+v", info, again)
		}
	})
}

// FuzzParseCard checks vCards as CardDAV clients PUT them.
func FuzzParseCard(f *testing.F) {
	for _, s := range cardSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		info, _, err := ParseCard(data)
		if err != nil {
			if !IsInvalid(err) {
				t.Fatalf("not a precondition error: %v", err)
			}
			return
		}
		if !ValidUID(info.UID) || info.Component != CompCard {
			t.Fatalf("info %+v", info)
		}
	})
}

// FuzzSplitCalendars reads uploaded .ics files: every object it returns
// is one ParseCalendar accepts.
func FuzzSplitCalendars(f *testing.F) {
	f.Add([]byte(strings.Join(calendarSeeds, "")))
	for _, s := range calendarSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		objects, skipped, err := SplitCalendars(data)
		if err != nil {
			if !IsInvalid(err) || len(objects) != 0 {
				t.Fatalf("%d objects with error %v", len(objects), err)
			}
			return
		}
		if skipped < 0 {
			t.Fatalf("skipped %d", skipped)
		}
		for _, o := range objects {
			if _, _, err := ParseCalendar(o, nil); err != nil {
				t.Fatalf("object refused: %v\n%s", err, o)
			}
		}
	})
}

// FuzzSplitCards reads uploaded .vcf files: every card it returns is one
// ParseCard accepts.
func FuzzSplitCards(f *testing.F) {
	f.Add([]byte(strings.Join(cardSeeds, "")))
	for _, s := range cardSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		cards, skipped, err := SplitCards(data)
		if err != nil {
			if !IsInvalid(err) || len(cards) != 0 {
				t.Fatalf("%d cards with error %v", len(cards), err)
			}
			return
		}
		if skipped < 0 {
			t.Fatalf("skipped %d", skipped)
		}
		for _, c := range cards {
			if _, _, err := ParseCard(c); err != nil {
				t.Fatalf("card refused: %v\n%s", err, c)
			}
		}
	})
}
