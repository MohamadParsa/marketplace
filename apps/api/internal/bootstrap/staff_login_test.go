package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"golang.org/x/crypto/bcrypt"
)

func staffLoginFixture(t *testing.T) backoffice.Workspace {
	t.Helper()
	w := backofficememory.Fixture()
	hash, err := bcrypt.GenerateFromPassword([]byte("staff-fixture-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	w.Users = append(w.Users,
		backoffice.User{ID: "route-admin", Phone: "09120000701", Name: "کارمند آزمون", Role: identity.RoleViewer, Active: true, PasswordHash: string(hash)},
		backoffice.User{ID: "route-seller", Phone: "09120000702", Name: "عضو فروشگاه آزمون", SellerOnly: true, Active: true, PasswordHash: string(hash)},
		backoffice.User{ID: "route-both", Phone: "09120000703", Name: "کاربر دو دسترسی", Role: identity.RoleViewer, Active: true, PasswordHash: string(hash)},
		backoffice.User{ID: "route-inactive", Phone: "09120000704", Name: "کاربر غیرفعال", Role: identity.RoleViewer, PasswordHash: string(hash)},
		backoffice.User{ID: "route-customer", Phone: "09120000705", Name: "مشتری آزمون", Active: true, PasswordHash: string(hash)},
	)
	w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: "route-seller", StoreID: "s1"}, identity.StoreMembership{UserID: "route-both", StoreID: "s1"})
	return w
}

func TestStaffLoginRoutingHTTPWithRealAccessAdapter(t *testing.T) {
	repo := backofficememory.New(staffLoginFixture(t))
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	for _, tc := range []struct{ phone, preferred, want string }{
		{"09120000701", "seller", "backoffice"}, {"09120000702", "backoffice", "seller"},
		{"09120000703", "seller", "seller"}, {"09120000703", "backoffice", "backoffice"},
		{"09120000704", "seller", "seller"}, {"09120000705", "seller", "seller"}, {"09120000799", "seller", "seller"},
	} {
		response := httptest.NewRecorder()
		h.ServeHTTP(response, httptest.NewRequest("POST", "/backoffice/auth/resolve-login", strings.NewReader(`{"phone":"`+tc.phone+`","surface":"`+tc.preferred+`"}`)))
		want := `{"surface":"` + tc.want + `"}`
		if response.Code != 200 || strings.TrimSpace(response.Body.String()) != want || !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%+v got %d %s", tc, response.Code, response.Body)
		}
	}
	// Routing does not turn a seller credential into a backoffice credential.
	requestAs(t, h, "", "POST", "/backoffice/auth/password-login", `{"phone":"09120000702","password":"staff-fixture-password"}`, 401)
	requestAs(t, h, "", "POST", "/seller/auth/password-login", `{"phone":"09120000702","password":"staff-fixture-password"}`, 200)
	// OTP is still issued/consumed against its own surface, and only on request.
	challenge := readJSON[map[string]any](t, requestAs(t, h, "", "POST", "/backoffice/auth/request-otp", `{"phone":"09120000701"}`, 202))
	body, _ := json.Marshal(map[string]any{"request_id": challenge["request_id"], "code": challenge["test_code"]})
	requestAs(t, h, "", "POST", "/seller/auth/verify-otp", string(body), 401)
	requestAs(t, h, "", "POST", "/backoffice/auth/verify-otp", string(body), 200)
	for i := 0; i < 11; i++ {
		r := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/backoffice/auth/resolve-login", bytes.NewBufferString(`{"phone":"09120000666","surface":"seller"}`))
		req.Header.Set("X-Forwarded-For", string(rune('a'+i)))
		h.ServeHTTP(r, req)
		if i == 10 && (r.Code != 429 || r.Header().Get("Retry-After") != "60") {
			t.Fatalf("rate limit=%d", r.Code)
		}
	}
	requestAs(t, h, "", "POST", "/backoffice/auth/resolve-login", `{"phone":"09120000701","surface":"storefront"}`, 400)
	// A valid hint cannot keep membership alive after it is revoked.
	if err := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		var kept []identity.StoreMembership
		for _, membership := range w.StoreMemberships {
			if membership.UserID != "route-seller" {
				kept = append(kept, membership)
			}
		}
		w.StoreMemberships = kept
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	requestAs(t, h, "", "POST", "/seller/auth/password-login", `{"phone":"09120000702","password":"staff-fixture-password"}`, 401)
}

func TestStaffLoginBrowserHarness(t *testing.T) {
	if os.Getenv("CHERRIVA_STAFF_LOGIN_BROWSER") != "1" {
		t.Skip("isolated staff login browser fixture")
	}
	root := filepath.Join("..", "..", "..", "backoffice-web", "build")
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", WebSurface: "backoffice", WebRoot: root}, backofficememory.New(staffLoginFixture(t)))
	server := &http.Server{Addr: "127.0.0.1:8096", Handler: h, ReadHeaderTimeout: 5 * time.Second}
	t.Cleanup(func() { server.Close() })
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			t.Error(err)
		}
	}()
	t.Log("Staff login fixture: http://127.0.0.1:8096")
	time.Sleep(10 * time.Minute)
}
