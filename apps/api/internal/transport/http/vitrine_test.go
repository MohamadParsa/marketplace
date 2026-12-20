package httptransport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestVerifiedVitrineHostAliasesAndUnknownHost(t *testing.T) {
	repo := backofficememory.New(backoffice.Workspace{})
	svc := backoffice.NewService(repo, nil, nil)
	_, err := repo.SaveVitrine(context.Background(), backoffice.Vitrine{
		VitrinePublic: backoffice.VitrinePublic{ID: "gold", Name: "چریوا", Kind: "category", Theme: "gold", CanonicalHost: "cherrivagold.test"},
		Published:     true,
		Domains: []backoffice.VitrineDomain{
			{Host: "cherrivagold.test", Verified: true}, {Host: "gold.cherriva.test", Verified: true},
			{Host: "pending.cherriva.test"},
		},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Site-ID", backoffice.VitrineFromContext(r.Context()).ID)
		w.WriteHeader(200)
	})
	router := VitrineMiddleware(svc, "www.cherriva.test,localhost", next)
	for _, tc := range []struct {
		host, path, method, site, redirect string
		status                             int
	}{
		{"www.cherriva.test", "/", "GET", "", "", 200},
		{"CHERRIVAGOLD.test.", "/category/gold", "GET", "gold", "", 200},
		{"gold.cherriva.test", "/category/gold?sort=newest", "GET", "", "https://cherrivagold.test/category/gold?sort=newest", 308},
		{"gold.cherriva.test", "/storefront/cart", "POST", "gold", "", 200},
		{"pending.cherriva.test", "/", "GET", "", "", 404},
		{"unknown.cherriva.test", "/storefront/catalog", "GET", "", "", 404},
		{"unregistered.test", "/health/live", "GET", "", "", 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Host = tc.host
		req.Header.Set("X-Forwarded-Host", "www.cherriva.test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.status || w.Header().Get("Site-ID") != tc.site || w.Header().Get("Location") != tc.redirect {
			t.Fatalf("%s %s => %d %#v", tc.host, tc.path, w.Code, w.Header())
		}
	}
	for _, tc := range []struct {
		origin, allow string
	}{
		{"https://backoffice.example.test", "https://backoffice.example.test"},
		{"https://attacker.example.test", ""},
	} {
		router := VitrineMiddleware(svc, "www.cherriva.test,localhost", next, "https://backoffice.example.test")
		req := httptest.NewRequest(http.MethodGet, "/.well-known/cherriva-vitrine", nil)
		req.Host = "cherrivagold.test"
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != tc.allow {
			t.Fatalf("origin %s => %d %#v", tc.origin, w.Code, w.Header())
		}
	}
}
