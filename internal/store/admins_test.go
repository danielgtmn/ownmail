package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ablage"
	"github.com/ownlabs-dev/sesam/v2"
)

// signInUser creates a sesam user on the store, as internal/control does
// before it creates an admin, and returns its id.
func signInUser(t *testing.T, s *Store, email string) string {
	t.Helper()
	auth, err := sesam.New(sesam.Config{Store: s.Ablage(), BaseURL: "http://localhost"})
	if err != nil {
		t.Fatal(err)
	}
	u, err := auth.CreateUser(ctx, sesam.NewUser{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestAdmins(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		if n, _ := s.CountAdmins(ctx); n != 0 {
			t.Fatalf("admins at start: %d", n)
		}
		authA := signInUser(t, s, "admin@example.com")
		a, err := s.CreateAdmin(ctx, " Admin@Example.COM ", authA, true)
		if err != nil || a.Email != "admin@example.com" || a.ID == "" || a.AuthUserID != authA {
			t.Fatalf("%+v %v", a, err)
		}
		if _, err := s.CreateAdmin(ctx, "other@example.com", signInUser(t, s, "other@example.com"), true); !errors.Is(err, ErrConflict) {
			t.Fatalf("second first admin: %v", err)
		}
		if _, err := s.CreateAdmin(ctx, "admin@example.com", signInUser(t, s, "x@example.com"), false); !errors.Is(err, ErrConflict) {
			t.Fatalf("same address: %v", err)
		}
		if _, err := s.CreateAdmin(ctx, "c@example.com", "nobody", false); !errors.Is(err, ErrNotFound) {
			t.Fatalf("without a sign-in user: %v", err)
		}
		b, err := s.CreateAdmin(ctx, "b@example.com", signInUser(t, s, "b@example.com"), false)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.AdminByAuthUserID(ctx, authA); err != nil || got.ID != a.ID {
			t.Fatalf("by sign-in user %+v %v", got, err)
		}
		if _, err := s.AdminByAuthUserID(ctx, ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("empty sign-in user: %v", err)
		}
		later := time.Unix(1_900_000_000, 0).UTC()
		s.Now = func() time.Time { return later }
		if err := s.SetAdminPasswordAt(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Admin(ctx, a.ID); !got.PasswordAt.Equal(later) {
			t.Fatalf("password at %v", got.PasswordAt)
		}
		if err := s.DeleteAdmin(ctx, b.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteAdmin(ctx, a.ID); !errors.Is(err, ErrConflict) {
			t.Fatalf("last admin removed: %v", err)
		}
	})
}

// TestMoveToAuth: admins from before sesam are listed with their hash and
// live sessions until they are linked; linking forgets both.
func TestMoveToAuth(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		now := time.Unix(1_800_000_000, 0).UTC()
		old, err := s.AddUnmovedAdmin(ctx, "Old@example.com", "$argon2id$x")
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range []struct {
			id            string
			expires, seen time.Time
		}{
			{"live", now.Add(time.Hour), now.Add(-time.Minute)},
			{"expired", now.Add(-time.Second), now.Add(-time.Hour)},
			{"idle", now.Add(time.Hour), now.Add(-2 * time.Hour)},
		} {
			o := OldSession{ID: row.id, CreatedAt: now.Add(-3 * time.Hour), LastSeenAt: row.seen, ExpiresAt: row.expires}
			if err := s.AddOldSession(ctx, old.ID, o); err != nil {
				t.Fatal(err)
			}
		}
		authNew, authOld, authOther := signInUser(t, s, "new@example.com"), signInUser(t, s, "old@example.com"), signInUser(t, s, "other@example.com")
		if _, err := s.CreateAdmin(ctx, "new@example.com", authNew, false); err != nil {
			t.Fatal(err)
		}
		un, err := s.UnmovedAdmins(ctx)
		if err != nil || len(un) != 1 || un[0].Email != "old@example.com" || un[0].PasswordHash != "$argon2id$x" {
			t.Fatalf("unmoved %+v %v", un, err)
		}
		list, err := s.OldSessions(ctx, old.ID, now, now.Add(-time.Hour))
		if err != nil || len(list) != 1 || list[0].ID != "live" || !list[0].LastSeenAt.Equal(now.Add(-time.Minute)) {
			t.Fatalf("old sessions %+v %v", list, err)
		}
		if err := s.LinkAuthUser(ctx, old.ID, authOld); err != nil {
			t.Fatal(err)
		}
		if err := s.LinkAuthUser(ctx, old.ID, authOther); !errors.Is(err, ErrConflict) {
			t.Fatalf("second link: %v", err)
		}
		if un, _ := s.UnmovedAdmins(ctx); len(un) != 0 {
			t.Fatalf("still unmoved: %+v", un)
		}
		if row, err := s.r.admins.Get(ctx, old.ID); err != nil || row.PasswordHash != "" {
			t.Fatalf("hash left: %+v %v", row, err)
		}
		if n, err := s.r.sessions.Count(ctx, ablage.All); err != nil || n != 0 {
			t.Fatalf("%d sessions left (%v)", n, err)
		}
		ids, err := s.AuthUserIDs(ctx)
		if err != nil || len(ids) != 2 || !ids[authOld] || !ids[authNew] {
			t.Fatalf("auth ids %v %v", ids, err)
		}
	})
}

func TestDomainAdmins(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		for _, d := range []string{"a.example", "b.example"} {
			if _, err := s.CreateMailDomain(ctx, d, dkim("op202612"), 0); err != nil {
				t.Fatal(err)
			}
		}
		root, err := s.CreateAdmin(ctx, "root@example.com", signInUser(t, s, "root@example.com"), true)
		if err != nil || root.DomainsOnly {
			t.Fatalf("%+v %v", root, err)
		}
		if _, err := s.CreateDomainAdmin(ctx, "x@example.com", signInUser(t, s, "x@example.com"), []string{"nope.example"}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unknown domain: %v", err)
		}
		if _, err := s.AdminByEmail(ctx, "x@example.com"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("half-made admin kept: %v", err)
		}
		dom, err := s.CreateDomainAdmin(ctx, "dom@example.com", signInUser(t, s, "dom@example.com"), []string{"b.example", "a.example"})
		if err != nil || !dom.DomainsOnly {
			t.Fatalf("%+v %v", dom, err)
		}
		got, err := s.AdminDomains(ctx, root.ID, dom.ID)
		if err != nil || len(got) != 1 || strings.Join(got[dom.ID], ",") != "a.example,b.example" {
			t.Fatalf("%v %v", got, err)
		}
		// The last admin who manages everything stays so.
		if _, err := s.SetAdminDomains(ctx, root.ID, []string{"a.example"}); !errors.Is(err, ErrConflict) {
			t.Fatalf("limiting the last full admin: %v", err)
		}
		if err := s.DeleteAdmin(ctx, root.ID); !errors.Is(err, ErrConflict) {
			t.Fatalf("deleting the last full admin: %v", err)
		}
		if a, err := s.SetAdminDomains(ctx, dom.ID, nil); err != nil || a.DomainsOnly {
			t.Fatalf("%+v %v", a, err)
		}
		if got, _ := s.AdminDomains(ctx, dom.ID); len(got) != 0 {
			t.Fatalf("domains kept: %v", got)
		}
		if _, err := s.SetAdminDomains(ctx, root.ID, []string{"a.example"}); err != nil {
			t.Fatalf("limiting with another full admin: %v", err)
		}
		if a, _ := s.Admin(ctx, root.ID); !a.DomainsOnly {
			t.Fatalf("not limited: %+v", a)
		}
		// A domain that goes takes its assignments along.
		if _, err := s.DeleteMailDomain(ctx, "a.example"); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.AdminDomains(ctx, root.ID); len(got[root.ID]) != 0 {
			t.Fatalf("deleted domain kept: %v", got)
		}
		// Organisations remember who made them.
		o, err := s.CreateOrganisationBy(ctx, "org-x", "X", root.ID, 0)
		if err != nil || o.CreatedBy != root.ID {
			t.Fatalf("%+v %v", o, err)
		}
	})
}
