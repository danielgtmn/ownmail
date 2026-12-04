package control

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Rooms and equipment (resources.go): the stored booking policy, the
// check that the mail service knows the kind, and setting the policy with
// its permission checks.

func TestParseBooking(t *testing.T) {
	room := storedBooking{Type: config.ResourceRoom}
	for _, c := range []struct {
		name, raw string
		want      storedBooking
	}{
		{"empty", "", room},
		{"not JSON", "{room", room},
		{"wrong JSON type", `["room"]`, room},
		{"no type", `{"auto":"manual","window_days":5}`, room},
		{"field of the wrong type", `{"type":"equipment","window_days":"five"}`, room},
		{"equipment", `{"type":"equipment"}`, storedBooking{Type: config.ResourceEquipment}},
		{"everything", `{"type":"room","auto":"manual","bookers":["1","2"],"window_days":30,"max_minutes":60,"max_booked_minutes":120,"capacity":8}`,
			storedBooking{Type: config.ResourceRoom, Auto: config.BookManual, Bookers: []string{"1", "2"}, WindowDays: 30,
				MaxMinutes: 60, MaxBookedMinutes: 120, Capacity: 8}},
		{"unknown fields left out", `{"type":"room","colour":"blue"}`, room},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := parseBooking(c.raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("parseBooking(%q) = %+v, want %+v", c.raw, got, c.want)
			}
		})
	}
}

func TestStoredBookingEncode(t *testing.T) {
	// Zero values are left out, so a policy with the defaults stays short
	// and is stored the same however it was set.
	if got := (storedBooking{Type: config.ResourceRoom}).encode(); got != `{"type":"room"}` {
		t.Fatalf("defaults encode to %s", got)
	}
	for _, b := range []storedBooking{
		{Type: config.ResourceRoom},
		{Type: config.ResourceEquipment, Auto: config.BookManual},
		{Type: config.ResourceRoom, Bookers: []string{"7", "9"}, WindowDays: config.MaxWindowDays, MaxMinutes: 1,
			MaxBookedMinutes: config.MaxBookingMinutes, Capacity: config.MaxCapacity},
	} {
		enc := b.encode()
		if got := parseBooking(enc); !reflect.DeepEqual(got, b) {
			t.Fatalf("round trip of %+v through %s gave %+v", b, enc, got)
		}
		if enc2 := parseBooking(enc).encode(); enc2 != enc {
			t.Fatalf("encoding is not stable: %s then %s", enc, enc2)
		}
	}
}

func TestStoredBookingPolicy(t *testing.T) {
	s1, s2, s3 := newStorageID(), newStorageID(), newStorageID()
	byID := map[string]store.Mailbox{
		"1": {ID: "1", StorageID: s1, Kind: config.KindPersonal},
		"2": {ID: "2", StorageID: s2, Kind: config.KindShared},
		"3": {ID: "3", StorageID: s3, Kind: config.KindResource},
	}
	for _, c := range []struct {
		name string
		in   storedBooking
		want config.BookingPolicy
	}{
		{"defaults", storedBooking{Type: config.ResourceRoom}, config.BookingPolicy{Type: config.ResourceRoom}},
		{"accept is pushed as empty", storedBooking{Type: config.ResourceRoom, Auto: config.BookAccept},
			config.BookingPolicy{Type: config.ResourceRoom}},
		{"manual and limits kept", storedBooking{Type: config.ResourceEquipment, Auto: config.BookManual, WindowDays: 10,
			MaxMinutes: 30, MaxBookedMinutes: 90, Capacity: 4},
			config.BookingPolicy{Type: config.ResourceEquipment, Auto: config.BookManual, WindowDays: 10, MaxMinutes: 30,
				MaxBookedMinutes: 90, Capacity: 4}},
		{"bookers as storage ids", storedBooking{Type: config.ResourceRoom, Bookers: []string{"2", "1"}},
			config.BookingPolicy{Type: config.ResourceRoom, Bookers: []string{s2, s1}}},
		{"deleted bookers and resources left out", storedBooking{Type: config.ResourceRoom, Bookers: []string{"9", "3", "1"}},
			config.BookingPolicy{Type: config.ResourceRoom, Bookers: []string{s1}}},
		// Rather than open the resource to everyone, bookings wait.
		{"every booker gone", storedBooking{Type: config.ResourceRoom, Bookers: []string{"9", "3"}},
			config.BookingPolicy{Type: config.ResourceRoom, Auto: config.BookManual}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := c.in.policy(byID)
			if !reflect.DeepEqual(*got, c.want) {
				t.Fatalf("policy = %+v, want %+v", *got, c.want)
			}
			if err := config.CheckBooking(*got); err != nil {
				t.Fatalf("the mail service would refuse %+v: %v", *got, err)
			}
		})
	}
}

func TestBookingDetail(t *testing.T) {
	for _, c := range []struct {
		name    string
		b       storedBooking
		bookers []string
		want    string
	}{
		{"defaults", storedBooking{Type: config.ResourceRoom}, nil,
			fmt.Sprintf("room, bookings are accepted at once; everyone of the organisation may book; up to %d days ahead, at most %d minutes each, %d minutes per organiser",
				config.DefaultWindowDays, config.DefaultMaxMinutes, config.DefaultMaxBookedMinutes)},
		{"manual with bookers and capacity", storedBooking{Type: config.ResourceEquipment, Auto: config.BookManual, WindowDays: 7,
			MaxMinutes: 60, MaxBookedMinutes: 120, Capacity: 3}, []string{"a@example.com", "b@example.com"},
			"equipment, bookings wait for approval; may book: a@example.com, b@example.com; up to 7 days ahead, at most 60 minutes each, 120 minutes per organiser; 3 people"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := bookingDetail(c.b, c.bookers); got != c.want {
				t.Fatalf("detail\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestNeedResourceKind: rooms and equipment are made only once the mail
// service says it knows them, both when creating a mailbox and when
// changing its kind; personal and shared are not held back.
func TestNeedResourceKind(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name     string
		setup    func(w *mailWorld)
		resource bool // rooms and equipment may be made
		kinds    []string
	}{
		{"no mail service", func(w *mailWorld) { w.svc.mail = nil }, false, []string{config.KindPersonal, config.KindShared}},
		{"older service reports nothing", func(w *mailWorld) {}, false, []string{config.KindPersonal, config.KindShared}},
		{"service cannot be asked", func(w *mailWorld) {
			w.mail.set(func(f *fakeMail) { f.kinds = []string{config.KindResource}; f.statusErr = errors.New("down") })
		}, false, []string{config.KindPersonal, config.KindShared}},
		{"service without resources", func(w *mailWorld) {
			w.mail.set(func(f *fakeMail) { f.kinds = []string{config.KindPersonal, config.KindShared, "robot"} })
		}, false, []string{config.KindPersonal, config.KindShared}},
		{"service with resources", func(w *mailWorld) {
			w.mail.set(func(f *fakeMail) { f.kinds = []string{config.KindPersonal, config.KindShared, config.KindResource} })
		}, true, []string{config.KindPersonal, config.KindShared, config.KindResource}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newMailWorld(t)
			c.setup(w)
			if got, err := w.svc.MailboxKinds(ctx, admin); err != nil || !slices.Equal(got, c.kinds) {
				t.Fatalf("kinds = %v %v, want %v", got, err, c.kinds)
			}
			err := w.svc.needResourceKind(ctx)
			if c.resource != (err == nil) {
				t.Fatalf("needResourceKind = %v", err)
			}
			if err != nil {
				wantKind(t, err, Invalid)
			}

			created, err := w.svc.CreateMailbox(ctx, admin, "bobsite.example.com", MailboxInput{LocalPart: "room1", Kind: config.KindResource})
			changed, err2 := w.svc.SetMailboxKind(ctx, admin, w.bobBox, config.KindResource, "")
			if !c.resource {
				wantKind(t, err, Invalid)
				wantKind(t, err2, Invalid)
				if _, err := w.svc.store.MailboxByAddress(ctx, "bobsite.example.com", "room1"); !errors.Is(err, store.ErrNotFound) {
					t.Fatalf("refused room was saved: %v", err)
				}
				if m, _ := w.svc.store.Mailbox(ctx, w.bobBox); m.Kind == config.KindResource {
					t.Fatal("refused kind change was saved")
				}
				// Shared stays possible (saved, even if it cannot be pushed).
				if _, err := w.svc.CreateMailbox(ctx, admin, "bobsite.example.com", MailboxInput{LocalPart: "team", Kind: config.KindShared}); err != nil && KindOf(err) != NotSynced {
					t.Fatalf("shared refused: %v", err)
				}
				return
			}
			if err != nil || err2 != nil {
				t.Fatalf("create %v, change %v", err, err2)
			}
			for _, m := range []Mailbox{created, changed} {
				want := ResourceBooking{Type: config.ResourceRoom, Auto: config.BookAccept, Bookers: []ResourceBooker{},
					WindowDays: config.DefaultWindowDays, MaxMinutes: config.DefaultMaxMinutes, MaxBookedMinutes: config.DefaultMaxBookedMinutes}
				if m.Kind != config.KindResource || m.Booking == nil || !reflect.DeepEqual(*m.Booking, want) {
					t.Fatalf("resource %+v booking %+v", m, m.Booking)
				}
			}
		})
	}
}

// resourceWorld: the domain admin's world where the mail service knows
// rooms and equipment, with a room on bobsite (in the organisation Mixed
// with rootsite).
type resourceWorld struct {
	*domWorld
	room string
}

func newResourceWorld(t *testing.T) *resourceWorld {
	t.Helper()
	w := &resourceWorld{domWorld: newDomWorld(t)}
	w.mail.set(func(f *fakeMail) { f.kinds = []string{config.KindPersonal, config.KindShared, config.KindResource} })
	room, err := w.svc.CreateMailbox(context.Background(), admin, domOne, MailboxInput{LocalPart: "room", Kind: config.KindResource})
	if err != nil {
		t.Fatal(err)
	}
	w.room = room.ID
	return w
}

// pushedBooking is the policy of the room in the last configuration sent
// to the mail service.
func (w *resourceWorld) pushedBooking(t *testing.T) *config.BookingPolicy {
	t.Helper()
	m, err := w.svc.store.Mailbox(context.Background(), w.room)
	if err != nil {
		t.Fatal(err)
	}
	cfg := w.mail.last()
	if cfg == nil {
		t.Fatal("nothing pushed")
	}
	for _, cm := range cfg.Mailboxes {
		if cm.StorageID == m.StorageID {
			if cm.Kind != config.KindResource {
				t.Fatalf("room pushed as %q", cm.Kind)
			}
			return cm.Booking
		}
	}
	t.Fatal("room not pushed")
	return nil
}

func TestSetResourceBooking(t *testing.T) {
	ctx := context.Background()
	w := newResourceWorld(t)
	storage := func(id string) string {
		m, err := w.svc.store.Mailbox(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return m.StorageID
	}
	if p := w.pushedBooking(t); p == nil || !reflect.DeepEqual(*p, config.BookingPolicy{Type: config.ResourceRoom}) {
		t.Fatalf("new room pushed with %+v", p)
	}

	// Everything set, with a booker of the organisation in another domain
	// too; empty entries and a repeated booker are left out.
	loads := w.mail.loadCount()
	v, err := w.svc.SetResourceBooking(ctx, admin, w.room, BookingInput{
		Type: " Equipment ", Auto: "MANUAL", WindowDays: 14, MaxMinutes: 90, MaxBookedMinutes: 600, Capacity: 6,
		Bookers: []string{"Info@BobSite.example.com", "", "root@rootsite.example.com", "info@bobsite.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := ResourceBooking{Type: config.ResourceEquipment, Auto: config.BookManual, WindowDays: 14, MaxMinutes: 90,
		MaxBookedMinutes: 600, Capacity: 6, Bookers: []ResourceBooker{
			{MailboxID: w.bobBox, Address: "info@bobsite.example.com"},
			{MailboxID: w.rootBox, Address: "root@rootsite.example.com"},
		}}
	if v.Booking == nil || !reflect.DeepEqual(*v.Booking, want) {
		t.Fatalf("booking %+v, want %+v", v.Booking, want)
	}
	if w.mail.loadCount() != loads+1 {
		t.Fatal("change not pushed")
	}
	wantPushed := config.BookingPolicy{Type: config.ResourceEquipment, Auto: config.BookManual, WindowDays: 14, MaxMinutes: 90,
		MaxBookedMinutes: 600, Capacity: 6, Bookers: []string{storage(w.bobBox), storage(w.rootBox)}}
	if p := w.pushedBooking(t); !reflect.DeepEqual(*p, wantPushed) {
		t.Fatalf("pushed %+v, want %+v", *p, wantPushed)
	}
	acts, err := w.svc.Activities(ctx, admin, 1)
	if err != nil || len(acts) != 1 || acts[0].Action != "mail.mailbox.booking" || acts[0].Target != "room@bobsite.example.com" ||
		!strings.Contains(acts[0].Detail, "may book: info@bobsite.example.com, root@rootsite.example.com") {
		t.Fatalf("activity %+v %v", acts, err)
	}
	// Reading it back shows the same.
	if got, err := w.svc.MailboxOf(ctx, admin, w.room); err != nil || !reflect.DeepEqual(*got.Booking, want) {
		t.Fatalf("read back %+v %v", got.Booking, err)
	}

	// The same again changes nothing: no push, no entry.
	loads = w.mail.loadCount()
	if _, err := w.svc.SetResourceBooking(ctx, admin, w.room, BookingInput{Type: "equipment", Auto: "manual", WindowDays: 14,
		MaxMinutes: 90, MaxBookedMinutes: 600, Capacity: 6, Bookers: []string{"root@rootsite.example.com", "info@bobsite.example.com"}}); err != nil {
		t.Fatal(err)
	}
	// The order of the bookers is kept as given, so this is a change.
	if w.mail.loadCount() != loads+1 {
		t.Fatal("reordered bookers not saved")
	}
	loads = w.mail.loadCount()
	if _, err := w.svc.SetResourceBooking(ctx, admin, w.room, BookingInput{Type: "equipment", Auto: "manual", WindowDays: 14,
		MaxMinutes: 90, MaxBookedMinutes: 600, Capacity: 6, Bookers: []string{"root@rootsite.example.com", "info@bobsite.example.com"}}); err != nil {
		t.Fatal(err)
	}
	if w.mail.loadCount() != loads {
		t.Fatal("an unchanged policy was pushed again")
	}

	// Back to the defaults: "accept" is stored as nothing.
	v, err = w.svc.SetResourceBooking(ctx, admin, w.room, BookingInput{Type: "room", Auto: "accept"})
	if err != nil || v.Booking.Auto != config.BookAccept || len(v.Booking.Bookers) != 0 {
		t.Fatalf("defaults %+v %v", v.Booking, err)
	}
	if m, _ := w.svc.store.Mailbox(ctx, w.room); m.Booking != `{"type":"room"}` {
		t.Fatalf("stored %s", m.Booking)
	}

	// A booker deleted later is left out of the view; with every booker
	// gone the mail service gets bookings that wait.
	if _, err := w.svc.SetResourceBooking(ctx, admin, w.room, BookingInput{Type: "room", Bookers: []string{"team@bobsite.example.com"}}); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.DeleteMailbox(ctx, admin, w.bobShared); err != nil {
		t.Fatal(err)
	}
	if got, err := w.svc.MailboxOf(ctx, admin, w.room); err != nil || len(got.Booking.Bookers) != 0 {
		t.Fatalf("deleted booker still shown: %+v %v", got.Booking, err)
	}
	if p := w.pushedBooking(t); p.Auto != config.BookManual || len(p.Bookers) != 0 {
		t.Fatalf("pushed after the last booker went: %+v", *p)
	}
}

func TestSetResourceBookingRefused(t *testing.T) {
	ctx := context.Background()
	w := newResourceWorld(t)
	other, err := w.svc.CreateMailbox(ctx, admin, domOne, MailboxInput{LocalPart: "beamer", Kind: config.KindResource})
	if err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, config.MaxBookers+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("p%d@bobsite.example.com", i)
	}
	for _, c := range []struct {
		name string
		id   func() string
		in   BookingInput
		msg  string
	}{
		{"not a resource", func() string { return w.bobBox }, BookingInput{Type: "room"}, "only rooms and equipment"},
		{"no type", nil, BookingInput{}, "room or equipment"},
		{"unknown type", nil, BookingInput{Type: "car"}, "room or equipment"},
		{"unknown answer", nil, BookingInput{Type: "room", Auto: "maybe"}, "approval"},
		{"window below", nil, BookingInput{Type: "room", WindowDays: -1}, "days ahead"},
		{"window above", nil, BookingInput{Type: "room", WindowDays: config.MaxWindowDays + 1}, "days ahead"},
		{"longest booking above", nil, BookingInput{Type: "room", MaxMinutes: config.MaxBookingMinutes + 1}, "longest booking"},
		{"longest booking below", nil, BookingInput{Type: "room", MaxMinutes: -5}, "longest booking"},
		{"per organiser above", nil, BookingInput{Type: "room", MaxBookedMinutes: config.MaxBookingMinutes + 1}, "one organiser"},
		{"capacity below", nil, BookingInput{Type: "room", Capacity: -1}, "capacity"},
		{"capacity above", nil, BookingInput{Type: "room", Capacity: config.MaxCapacity + 1}, "capacity"},
		{"too many bookers", nil, BookingInput{Type: "room", Bookers: tooMany}, "at most"},
		{"booker not an address", nil, BookingInput{Type: "room", Bookers: []string{"not an address"}}, "not a valid"},
		{"booker missing", nil, BookingInput{Type: "room", Bookers: []string{"nobody@bobsite.example.com"}}, "no mailbox"},
		{"booker of another organisation", nil, BookingInput{Type: "room", Bookers: []string{"two@domtwo.example.com"}}, "no mailbox"},
		{"booker is a resource", nil, BookingInput{Type: "room", Bookers: []string{other.Address}}, "no mailbox"},
		{"booker is the room itself", nil, BookingInput{Type: "room", Bookers: []string{"room@bobsite.example.com"}}, "no mailbox"},
	} {
		t.Run(c.name, func(t *testing.T) {
			id := w.room
			if c.id != nil {
				id = c.id()
			}
			before, _ := w.svc.store.Mailbox(ctx, id)
			_, err := w.svc.SetResourceBooking(ctx, admin, id, c.in)
			wantKind(t, err, Invalid)
			if !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("error %q does not say %q", err, c.msg)
			}
			if after, _ := w.svc.store.Mailbox(ctx, id); after.Booking != before.Booking {
				t.Fatalf("refused policy saved: %s", after.Booking)
			}
		})
	}
}

// TestResourceBookingPermissions: who may set a room's booking rules, and
// whose mailboxes they may name as bookers.
func TestResourceBookingPermissions(t *testing.T) {
	ctx := context.Background()
	w := newResourceWorld(t)
	rootRoom, err := w.svc.CreateMailbox(ctx, admin, domOther, MailboxInput{LocalPart: "hall", Kind: config.KindResource})
	if err != nil {
		t.Fatal(err)
	}
	room := BookingInput{Type: "room"}
	for _, c := range []struct {
		name string
		a    func() Actor
		id   func() string
		in   BookingInput
		want Kind
	}{
		{"domain admin, own room", func() Actor { return w.dom }, func() string { return w.room }, room, ok},
		{"their write token, own room", func() Actor { return w.domToken }, func() string { return w.room }, room, ok},
		{"their read token, own room", func() Actor { return w.domReader }, func() string { return w.room }, room, Forbidden},
		// Another domain's room does not exist for them, whatever they send.
		{"domain admin, other domain's room", func() Actor { return w.dom }, func() string { return rootRoom.ID }, room, NotFound},
		{"domain admin, other domain's room, bad input", func() Actor { return w.dom }, func() string { return rootRoom.ID }, BookingInput{Type: "car"}, NotFound},
		{"their write token, other domain's room", func() Actor { return w.domToken }, func() string { return rootRoom.ID }, room, NotFound},
		{"their read token, other domain's room", func() Actor { return w.domReader }, func() string { return rootRoom.ID }, room, NotFound},
		{"missing room", func() Actor { return admin }, func() string { return "999999" }, room, NotFound},
		{"nobody", func() Actor { return nobody }, func() string { return w.room }, room, Unauthenticated},
		{"system", func() Actor { return System }, func() string { return w.room }, room, Forbidden},
		// A booker in the same organisation but in a domain they do not
		// manage answers like one that does not exist.
		{"domain admin names another domain's booker", func() Actor { return w.dom }, func() string { return w.room },
			BookingInput{Type: "room", Bookers: []string{"root@rootsite.example.com"}}, Invalid},
		{"admin of everything names it", func() Actor { return admin }, func() string { return w.room },
			BookingInput{Type: "room", Bookers: []string{"root@rootsite.example.com"}}, ok},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := w.svc.SetResourceBooking(ctx, c.a(), c.id(), c.in)
			expectKind(t, err, c.want)
			if c.want == Invalid && !strings.Contains(err.Error(), "no mailbox root@rootsite.example.com") {
				t.Fatalf("error %q", err)
			}
		})
	}
	if m, _ := w.svc.store.Mailbox(ctx, rootRoom.ID); m.Booking != `{"type":"room"}` {
		t.Fatalf("another domain's room changed: %s", m.Booking)
	}

	// Making a room: the same rule, and refused to read-only tokens.
	_, err = w.svc.CreateMailbox(ctx, w.domReader, domOne, MailboxInput{LocalPart: "r2", Kind: config.KindResource})
	wantKind(t, err, Forbidden)
	_, err = w.svc.CreateMailbox(ctx, w.dom, domOther, MailboxInput{LocalPart: "r2", Kind: config.KindResource})
	wantKind(t, err, NotFound)
	_, err = w.svc.SetMailboxKind(ctx, w.domReader, w.bobBox, config.KindResource, "")
	wantKind(t, err, Forbidden)
	_, err = w.svc.SetMailboxKind(ctx, w.dom, w.rootBox, config.KindResource, "")
	wantKind(t, err, NotFound)
	if _, err := w.svc.CreateMailbox(ctx, w.dom, domOne, MailboxInput{LocalPart: "r2", Kind: config.KindResource}); err != nil {
		t.Fatal(err)
	}
}

func TestValidACMEEmail(t *testing.T) {
	long := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 60) + ".com"
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"you@example.com", "you@example.com", true},
		{"  you@example.com\t", "you@example.com", true},
		{"first.last+tls@mail.example.co.uk", "first.last+tls@mail.example.co.uk", true},
		{"", "", false},
		{"you", "", false},
		{"you@", "", false},
		{"@example.com", "", false},
		{"you@localhost", "", false}, // no dot in the domain
		{"You <you@example.com>", "", false},
		{"<you@example.com>", "", false},
		{"you@example.com, me@example.com", "", false},
		{"you @example.com", "", false},
		{`"you"@example.com`, "", false}, // parsed back without the quotes
		{long, "", false},                // longer than 254
	} {
		t.Run(c.in, func(t *testing.T) {
			got, err := validACMEEmail(c.in)
			if c.ok {
				if err != nil || got != c.want {
					t.Fatalf("validACMEEmail(%q) = %q %v, want %q", c.in, got, err, c.want)
				}
				return
			}
			wantKind(t, err, Invalid)
			if got != "" {
				t.Fatalf("refused but returned %q", got)
			}
		})
	}
	if len(long) <= 254 {
		t.Fatalf("long address has only %d characters", len(long))
	}

	// Through the settings: saved when valid, refused otherwise.
	w := newWorld(t)
	ctx := context.Background()
	s, err := w.svc.UpdateSettings(ctx, admin, SettingsUpdate{ACMEEmail: strp(" tls@example.org ")})
	if err != nil || s.ACMEEmail != "tls@example.org" {
		t.Fatalf("settings %+v %v", s, err)
	}
	_, err = w.svc.UpdateSettings(ctx, admin, SettingsUpdate{ACMEEmail: strp("tls@localhost")})
	wantKind(t, err, Invalid)
	if s, _ := w.svc.Settings(ctx, admin); s.ACMEEmail != "tls@example.org" {
		t.Fatalf("refused address saved: %q", s.ACMEEmail)
	}
}
