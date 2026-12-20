package httptransport

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"golang.org/x/crypto/bcrypt"
)

func TestStaffSessionRestoreRevalidatesAndDoesNotExtendSession(t *testing.T) {
	for _, mode := range []string{"valid", "expired", "other-surface", "inactive", "revoked-access", "temporary-password", "logout"} {
		t.Run(mode, func(t *testing.T) {
			user := identity.User{ID: "staff", Phone: "09000000001", Surface: identity.SurfaceBackoffice, Active: true, AccessVersion: 2, PasswordHash: "private-hash"}
			snapshot := user
			expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
			switch mode {
			case "expired":
				expires = time.Now().Add(-time.Hour)
			case "other-surface":
				snapshot.Surface = identity.SurfaceSeller
			case "inactive":
				user.Active = false
			case "revoked-access":
				snapshot.AccessVersion = 1
			case "temporary-password":
				user.PasswordChangeRequired = true
			}
			storage := authmemory.NewStore([]identity.User{user})
			_ = storage.Put(context.Background(), identity.Session{Token: "session-token", User: snapshot, Expires: expires})
			notifier := authmemory.NewNotifier()
			service := auth.NewService(storage, storage, storage, notifier, authmemory.Clock{}, authmemory.Random{})
			router := NewRouter(RouterConfig{Auth: NewAuthHandler(service, notifier, true)})
			if mode == "logout" {
				_ = service.Logout(context.Background(), "session-token")
			}
			req := httptest.NewRequest(http.MethodGet, "/backoffice/auth/session", nil)
			req.Header.Set("Authorization", "Bearer session-token")
			result := httptest.NewRecorder()
			router.ServeHTTP(result, req)
			allowed := mode == "valid" || mode == "temporary-password"
			if allowed && result.Code != 200 || !allowed && result.Code != 401 {
				t.Fatalf("status=%d %s", result.Code, result.Body.String())
			}
			if result.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(result.Body.String(), "private-hash") {
				t.Fatal("private response must not cache/leak hash")
			}
			if allowed && !strings.Contains(result.Body.String(), expires.Format(time.RFC3339)) {
				t.Fatal("restore extended expiry")
			}
			if mode == "temporary-password" {
				if !strings.Contains(result.Body.String(), `"PasswordChangeRequired":true`) {
					t.Fatal("restriction lost")
				}
				if _, e := service.Authenticate(context.Background(), "session-token", identity.SurfaceBackoffice); e != identity.ErrPasswordChangeRequired {
					t.Fatal("restore bypassed password restriction", e)
				}
			}
		})
	}
}

func TestStaffTabsRestoreSeparateSessions(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("fixture-staff-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	storage := authmemory.NewStore([]identity.User{
		{ID: "staff", Phone: "09000000001", Surface: identity.SurfaceBackoffice, Active: true, PasswordHash: string(hash)},
		{ID: "seller", Phone: "09000000002", Surface: identity.SurfaceSeller, Active: true, PasswordHash: string(hash)},
	})
	notifier := authmemory.NewNotifier()
	service := auth.NewService(storage, storage, storage, notifier, authmemory.Clock{}, authmemory.Random{})
	server := httptest.NewTLSServer(NewRouter(RouterConfig{Auth: NewAuthHandler(service, notifier, true)}))
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := *server.Client()
	client.Jar = jar
	call := func(client *http.Client, method, path, body string, cookies []*http.Cookie, bearerToken string, want int) {
		t.Helper()
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		if bearerToken != "" {
			request.Header.Set("Authorization", "Bearer "+bearerToken)
		}
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, response.StatusCode, want)
		}
	}

	call(&client, http.MethodPost, "/backoffice/auth/password-login", `{"phone":"09000000001","password":"fixture-staff-password"}`, nil, "", http.StatusOK)
	call(&client, http.MethodGet, "/seller/auth/session", "", nil, "", http.StatusUnauthorized)
	call(&client, http.MethodPost, "/seller/auth/password-login", `{"phone":"09000000002","password":"fixture-staff-password"}`, nil, "", http.StatusOK)
	call(&client, http.MethodGet, "/backoffice/auth/session", "", nil, "", http.StatusOK)
	call(&client, http.MethodGet, "/seller/auth/session", "", nil, "", http.StatusOK)

	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	var staffToken string
	for _, cookie := range jar.Cookies(origin) {
		if cookie.Name == secureSessionCookieName+"-backoffice" {
			staffToken = cookie.Value
		}
	}
	if staffToken == "" {
		t.Fatal("missing backoffice cookie after seller signed in")
	}

	legacy := []*http.Cookie{{Name: secureSessionCookieName, Value: staffToken}}
	call(server.Client(), http.MethodGet, "/backoffice/auth/session", "", legacy, "", http.StatusOK)
	call(server.Client(), http.MethodGet, "/seller/auth/session", "", legacy, "", http.StatusUnauthorized)

	call(&client, http.MethodPost, "/backoffice/auth/logout", "", nil, staffToken, http.StatusNoContent)
	call(&client, http.MethodGet, "/backoffice/auth/session", "", nil, "", http.StatusUnauthorized)
	call(server.Client(), http.MethodGet, "/backoffice/auth/session", "", legacy, "", http.StatusUnauthorized)
	call(&client, http.MethodGet, "/seller/auth/session", "", nil, "", http.StatusOK)
}
