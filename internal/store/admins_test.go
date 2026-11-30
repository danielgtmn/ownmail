package store

import (
	"errors"
	"testing"
	"time"
)

func TestAdminsAndSessions(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		if n, _ := s.CountAdmins(ctx); n != 0 {
			t.Fatalf("admins at start: %d", n)
		}
		a, err := s.CreateAdmin(ctx, " Admin@Example.COM ", "h1", true)
		if err != nil || a.Email != "admin@example.com" || a.ID == "" {
			t.Fatalf("%+v %v", a, err)
		}
		if _, err := s.CreateAdmin(ctx, "other@example.com", "h", true); !errors.Is(err, ErrConflict) {
			t.Fatalf("second first admin: %v", err)
		}
		if _, err := s.CreateAdmin(ctx, "admin@example.com", "h", false); !errors.Is(err, ErrConflict) {
			t.Fatalf("same address: %v", err)
		}
		b, err := s.CreateAdmin(ctx, "b@example.com", "h", false)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Unix(1_800_000_000, 0).UTC()
		for _, id := range []string{"s1", "s2"} {
			if err := s.CreateSession(ctx, Session{ID: id, AdminID: a.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.CreateSession(ctx, Session{ID: "s3", AdminID: "nobody", CreatedAt: now, LastSeenAt: now, ExpiresAt: now}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("session of nobody: %v", err)
		}
		if got, err := s.Session(ctx, "s1"); err != nil || got.AdminID != a.ID || !got.ExpiresAt.Equal(now.Add(time.Hour)) {
			t.Fatalf("%+v %v", got, err)
		}
		// A new password ends the other sessions.
		if err := s.SetAdminPassword(ctx, a.ID, "h2", "s1"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Session(ctx, "s2"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("other session kept: %v", err)
		}
		if got, _ := s.AdminByEmail(ctx, "ADMIN@example.com"); got.PasswordHash != "h2" {
			t.Fatalf("hash %q", got.PasswordHash)
		}
		if err := s.DeleteExpiredSessions(ctx, now.Add(2*time.Hour), now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Session(ctx, "s1"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired session kept: %v", err)
		}
		if err := s.DeleteAdmin(ctx, b.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteAdmin(ctx, a.ID); !errors.Is(err, ErrConflict) {
			t.Fatalf("last admin removed: %v", err)
		}
	})
}
