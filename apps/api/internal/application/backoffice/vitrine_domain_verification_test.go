package backoffice

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type verificationRepository struct {
	Repository
	VitrineRepository
	site  Vitrine
	saves int
}

func (*verificationRepository) Snapshot(context.Context) (Workspace, error) {
	return Workspace{Users: []User{
		{ID: "admin", Active: true, Role: identity.RoleSuperAdmin},
		{ID: "viewer", Active: true, Role: identity.RoleViewer},
	}}, nil
}

func (r *verificationRepository) Vitrine(_ context.Context, id string) (Vitrine, error) {
	if id != r.site.ID {
		return Vitrine{}, ErrNotFound
	}
	site := r.site
	site.Domains = slices.Clone(site.Domains)
	return site, nil
}

func (r *verificationRepository) SaveVitrine(_ context.Context, site Vitrine, version int) (Vitrine, error) {
	if version != r.site.Version {
		return Vitrine{}, ErrConflict
	}
	site.Version++
	r.site = site
	r.saves++
	return site, nil
}

func TestVitrineVerificationRequiresMatchingTXTAndCurrentAdmin(t *testing.T) {
	ctx := context.Background()
	repo := &verificationRepository{site: Vitrine{
		VitrinePublic: VitrinePublic{ID: "site", CanonicalHost: "shop.example.test"},
		Version:       2,
		Domains: []VitrineDomain{
			{Host: "shop.example.test", Verified: true},
			{Host: "custom.example.test", Custom: true, Challenge: "test-proof"},
		},
	}}
	service := &Service{repository: repo}
	admin := identity.User{ID: "admin", Surface: identity.SurfaceBackoffice}
	viewer := identity.User{ID: "viewer", Surface: identity.SurfaceBackoffice}
	var answer string
	var lookups int
	lookup := func(_ context.Context, hostname string) ([]string, error) {
		lookups++
		if hostname != "_cherriva-vitrine.custom.example.test." {
			t.Fatalf("Unexpected DNS name %q", hostname)
		}
		return []string{answer}, nil
	}
	if _, err := service.verifyVitrineDomain(ctx, viewer, "site", 2, lookup); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := service.verifyVitrineDomain(ctx, admin, "site", 1, lookup); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if lookups != 0 {
		t.Fatal("Rejected requests must not resolve DNS")
	}
	answer = "wrong-proof"
	if _, err := service.verifyVitrineDomain(ctx, admin, "site", 2, lookup); !errors.Is(err, ErrVitrineDNS) || repo.saves != 0 {
		t.Fatalf("Incorrect proof accepted: %v", err)
	}
	answer = "test-proof"
	verified, err := service.verifyVitrineDomain(ctx, admin, "site", 2, lookup)
	if err != nil || !verified.Domains[1].Verified || verified.Version != 3 || repo.saves != 1 {
		t.Fatalf("Verification was not saved: %+v, %v", verified, err)
	}
	if _, err := service.verifyVitrineDomain(ctx, admin, "site", 3, lookup); err != nil || repo.saves != 1 || lookups != 2 {
		t.Fatalf("An already verified domain was resolved or saved again: %v", err)
	}
}
