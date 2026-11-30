package store

import (
	"errors"
	"slices"
	"testing"
)

// TestGroupMailDomain: a domain joins and leaves an organisation.
func TestGroupMailDomain(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		for _, d := range []string{"a.example", "b.example"} {
			if _, err := s.CreateMailDomain(ctx, d, dkim("op202611"), 0); err != nil {
				t.Fatal(err)
			}
		}
		org, err := s.CreateOrganisation(ctx, "org-1", "Team", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateOrganisation(ctx, "org-2", "Two", 1); !errors.Is(err, ErrConflict) {
			t.Fatalf("over the limit: %v", err)
		}
		before, err := s.GroupMailDomain(ctx, "b.example", org.ID)
		if err != nil || len(before.Domains) != 0 || before.Name != "Team" {
			t.Fatalf("%+v %v", before, err)
		}
		if _, err := s.GroupMailDomain(ctx, "a.example", org.ID); err != nil {
			t.Fatal(err)
		}
		if o, _ := s.Organisation(ctx, org.ID); !slices.Equal(o.Domains, []string{"a.example", "b.example"}) {
			t.Fatalf("domains %v", o.Domains)
		}
		if d, _ := s.MailDomain(ctx, "a.example"); d.OrganisationID != org.ID || d.OrganisationName != "Team" {
			t.Fatalf("domain %+v", d)
		}
		if _, err := s.GroupMailDomain(ctx, "a.example", "org-missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing organisation: %v", err)
		}
		if _, err := s.GroupMailDomain(ctx, "missing.example", org.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing domain: %v", err)
		}
		if _, err := s.GroupMailDomain(ctx, "a.example", ""); err != nil {
			t.Fatal(err)
		}
		if d, _ := s.MailDomain(ctx, "a.example"); d.OrganisationID != "" {
			t.Fatal("still grouped")
		}
		if err := s.DeleteOrganisation(ctx, org.ID); err != nil {
			t.Fatal(err)
		}
		if d, _ := s.MailDomain(ctx, "b.example"); d.OrganisationID != "" {
			t.Fatal("organisation gone, domain still in it")
		}
	})
}
