package httptransport

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
	"github.com/golang-jwt/jwt/v5"
)

const torobTestOrigin = "https://shop.example"

type torobTestClock struct{}

func (torobTestClock) Now() time.Time { return time.Now() }

func torobTestFeed(t *testing.T) (torobFeedHandler, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	w := backoffice.Workspace{
		Categories: []catalog.Category{{ID: "accessories", Published: true, Name: "لوازم جانبی", Bindings: []catalog.AttributeBinding{{AttributeID: "color", Axis: true}}}},
		Attributes: []catalog.AttributeDefinition{{ID: "color", Name: "رنگ", Kind: "text"}},
		Stores:     []store.Store{{ID: "shop", Name: "فروشگاه آزمایشی", Active: true}, {ID: "disabled", Name: "فروشگاه غیرفعال"}},
		IconMedia:  []catalog.IconMedia{{ID: "main", Stored: true}, {ID: "blue", Stored: true}},
	}
	for i := range 104 {
		w.Products = append(w.Products, catalog.Product{
			ID: fmt.Sprintf("p-%03d", i), PublicCode: fmt.Sprintf("chr-%04d", 1000+i),
			CategoryID: "accessories", Name: fmt.Sprintf("کالای آزمایشی %d", i), Status: "published", ImageID: "main",
			CreatedAt: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC),
		})
	}
	w.Products = append(w.Products,
		catalog.Product{ID: "draft", CategoryID: "accessories", Name: "پیش‌نویس", Status: "draft", ImageID: "main"},
		catalog.Product{ID: "hidden", CategoryID: "accessories", Name: "پنهان", Status: "published", ImageID: "main", Content: &catalog.ProductContent{NoIndex: true}},
	)
	w.Variants = []catalog.Variant{
		{ID: "blue", ProductID: "p-000", ImageID: "blue", Values: []catalog.AttributeValue{{AttributeID: "color", Value: "آبی"}}},
		{ID: "white", ProductID: "p-000", Values: []catalog.AttributeValue{{AttributeID: "color", Value: "سفید"}}},
	}
	w.Offers = []catalog.Offer{
		{ID: "buy", ProductID: "p-000", VariantID: "blue", StoreID: "shop", Price: 1000000, RegularPrice: 1250000, Stock: 2},
		{ID: "reserved", ProductID: "p-000", VariantID: "white", StoreID: "shop", Price: 800000, Stock: 1, Reserved: 1},
		{ID: "hidden-seller", ProductID: "p-000", VariantID: "blue", StoreID: "disabled", Price: 500000, Stock: 2},
	}
	return torobFeedHandler{service: backoffice.NewService(backofficememory.New(w), torobTestClock{}, nil), seo: NewStorefrontSEO(torobTestOrigin, false), loadKey: func(context.Context) (ed25519.PublicKey, error) { return public, nil }}, private
}

func signTorobTestToken(t *testing.T, private ed25519.PrivateKey, audience string, expires, validAfter time.Time) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.RegisteredClaims{Audience: jwt.ClaimStrings{audience},
		ExpiresAt: jwt.NewNumericDate(expires), NotBefore: jwt.NewNumericDate(validAfter)})
	token.Header["v"] = 1
	signed, err := token.SignedString(private)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func requestTorobTestFeed(h http.Handler, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, torobTestOrigin+torobFeedPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Torob-Token", token)
	req.Header.Set("X-Torob-Token-Version", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestTorobFeedPaginationLookupAndProductTracking(t *testing.T) {
	h, key := torobTestFeed(t)
	now := time.Now()
	token := signTorobTestToken(t, key, "shop.example", now.Add(time.Hour), now.Add(-time.Hour))
	request := func(input string) backoffice.TorobFeedResult {
		t.Helper()
		w := requestTorobTestFeed(h, token, input)
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("torob response %d: %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), `\u0026utm_`) {
			t.Fatal("a copied Torob URL should contain literal query separators")
		}
		var out backoffice.TorobFeedResult
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		if out.Version != "torob_api_v3" || out.Products == nil {
			t.Fatal("invalid feed envelope")
		}
		return out
	}
	one := request(`{"page":1,"sort":"date_added_desc"}`)
	two := request(`{"page":2,"sort":"date_added_desc"}`)
	if one.Total == nil || *one.Total != 105 || one.MaxPages == nil || *one.MaxPages != 2 ||
		len(one.Products) != 100 || len(two.Products) != 5 || one.Products[0].Title != "کالای آزمایشی 103" {
		t.Fatal("wrong total, chronological order or page slice")
	}
	cursor := request(`{"sort":"product_id_desc"}`)
	if cursor.NextCursor == nil || cursor.Total != nil || cursor.Page != nil || len(cursor.Products) != 100 {
		t.Fatal("invalid cursor page")
	}
	last := request(fmt.Sprintf(`{"sort":"product_id_desc","cursor":%q}`, *cursor.NextCursor))
	if last.NextCursor != nil || len(last.Products) != 5 || last.Products[0].UniqueID >= *cursor.NextCursor {
		t.Fatal("wrong final cursor page")
	}
	blueID := backoffice.PublicReference("v", "blue")
	whiteID := backoffice.PublicReference("v", "white")
	lookup := request(fmt.Sprintf(`{"page_uniques":[%q,%q,%q]}`, blueID, whiteID, backoffice.PublicReference("p", "hidden")))
	if *lookup.Total != 2 || len(lookup.Products) != 2 {
		t.Fatal("non-discoverable product included")
	}
	blue, white := lookup.Products[0], lookup.Products[1]
	if !blue.Available || blue.CurrentPrice != 100000 || blue.OldPrice != 125000 || blue.Seller != "فروشگاه آزمایشی" ||
		len(blue.Images) != 2 || !strings.Contains(blue.Images[0], backoffice.PublicReference("m", "blue")) ||
		blue.Specifications["رنگ"] != "آبی" || blue.DateAdded.IsZero() || white.Available || white.CurrentPrice != 0 || white.GroupID != blue.GroupID {
		t.Fatalf("variant projection mismatch: %+v %+v", blue, white)
	}
	productURL, err := url.Parse(blue.URL)
	if err != nil {
		t.Fatal(err)
	}
	params := productURL.Query()
	if productURL.Host != "shop.example" || params.Get("variant") != blueID ||
		params.Get("utm_source") != "torob" || params.Get("utm_medium") != "referral" || params.Get("utm_campaign") != "torob_product_feed" {
		t.Fatal("wrong link attribution", blue.URL)
	}
	exact := request(fmt.Sprintf(`{"page_urls":[%q,"https://outside.example/product/chr-1000"]}`, blue.URL))
	if len(exact.Products) != 1 || exact.Products[0].URL != blue.URL || exact.Products[0].UniqueID != blueID {
		t.Fatal("tracked URL did not resolve back to its variant")
	}
	copiedURL := strings.ReplaceAll(blue.URL, "&", `\u0026`)
	copied := request(fmt.Sprintf(`{"page_urls":[%q]}`, copiedURL))
	if len(copied.Products) != 1 || copied.Products[0].UniqueID != blueID {
		t.Fatal("a URL copied from older feed JSON did not resolve back to its variant")
	}
	missing := request(`{"page_uniques":["deleted"]}`)
	if len(missing.Products) != 0 || *missing.Total != 0 || *missing.MaxPages != 1 {
		t.Fatal("missing product did not return an empty response")
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(`<!doctype html><html><head><!--cherriva-page-meta:start--><title>Fixture</title><!--cherriva-page-meta:end--></head><body><div id="root"></div></body></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	pdp := NewProductDetailHandler(h.service, root, false, h.seo)
	router := http.NewServeMux()
	router.HandleFunc("GET /product/{id}", publicCatalogHandler("p", pdp.Page))
	router.HandleFunc("GET /storefront/products/{id}", publicCatalogHandler("p", pdp.Read))
	for _, path := range []string{blue.URL, torobTestOrigin + "/storefront/products/chr-1000?" + productURL.RawQuery} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("tracking parameters broke product navigation: %d %s %s", w.Code, w.Header().Get("Location"), w.Body.String())
		}
		if strings.Contains(w.Body.String(), `rel="canonical"`) && !strings.Contains(w.Body.String(), `rel="canonical" href="https://shop.example/product/chr-1000"`) {
			t.Fatal("UTM entered canonical metadata")
		}
	}
	alias := httptest.NewRecorder()
	router.ServeHTTP(alias, httptest.NewRequest(http.MethodGet, torobTestOrigin+"/product/p-000?"+productURL.RawQuery, nil))
	target, err := url.Parse(alias.Header().Get("Location"))
	if alias.Code != http.StatusMovedPermanently || err != nil || target.Path != "/product/chr-1000" ||
		target.Query().Get("utm_campaign") != "torob_product_feed" || target.Query().Get("variant") != blueID {
		t.Fatal("canonical redirect lost attribution or the selected variant", alias.Code, target, err)
	}
}

func TestTorobFeedAuthAndBadRequests(t *testing.T) {
	h, key := torobTestFeed(t)
	now := time.Now()
	valid := signTorobTestToken(t, key, "shop.example", now.Add(time.Hour), now.Add(-time.Hour))
	_, foreign, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", signTorobTestToken(t, foreign, "shop.example", now.Add(time.Hour), now.Add(-time.Hour)),
		signTorobTestToken(t, key, "wrong.example", now.Add(time.Hour), now.Add(-time.Hour)),
		signTorobTestToken(t, key, "shop.example", now.Add(-time.Second), now.Add(-time.Hour)),
		signTorobTestToken(t, key, "shop.example", now.Add(time.Hour), now.Add(time.Minute))} {
		w := requestTorobTestFeed(h, token, `{"page":1,"sort":"date_added_desc"}`)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("invalid token returned %d", w.Code)
		}
	}
	wrongMethod := httptest.NewRecorder()
	h.ServeHTTP(wrongMethod, httptest.NewRequest(http.MethodGet, torobTestOrigin+torobFeedPath, nil))
	if wrongMethod.Code != http.StatusMethodNotAllowed || wrongMethod.Header().Get("Allow") != "POST" {
		t.Fatal("GET passed the feed endpoint")
	}
	if response := requestTorobTestFeed(h, valid, `{"page":1}`); response.Code != http.StatusOK {
		t.Fatalf("the page-only request from Torob's token guide returned %d %s", response.Code, response.Body)
	}
	for _, input := range []string{``, `{}`, `{"page":0,"sort":"date_added_desc"}`,
		`{"page":1,"sort":"product_id_desc"}`, `{"sort":"product_id_desc","cursor":""}`, `{"page_urls":["/product/chr-1000"]}`,
		`{"page_uniques":[]}`, `{"page_urls":["https://shop.example/product/chr-1000"],"page_uniques":["id"]}`, `{"sort":"product_id_desc"}{}`} {
		w := requestTorobTestFeed(h, valid, input)
		var e map[string]string
		if w.Code != http.StatusBadRequest || json.Unmarshal(w.Body.Bytes(), &e) != nil || len(e) != 1 || e["error"] == "" {
			t.Fatalf("invalid input %s produced %d %s", input, w.Code, w.Body.String())
		}
	}
}

func TestTorobFeedAuthDiagnosticsAndVersionHeader(t *testing.T) {
	h, key := torobTestFeed(t)
	now := time.Now()
	var reasons []string
	h.logAuth = func(_ context.Context, reason string, _ int) { reasons = append(reasons, reason) }
	valid := signTorobTestToken(t, key, "shop.example", now.Add(time.Hour), now.Add(-time.Hour))
	for _, tc := range []struct {
		name, token, reason string
		want                int
	}{
		{"official-alternate-version-header", valid, "", http.StatusOK},
		{"missing-token", "", "token_missing_with_version_header", http.StatusUnauthorized},
		{"foreign-audience", signTorobTestToken(t, key, "another.example", now.Add(time.Hour), now.Add(-time.Hour)), "audience_mismatch", http.StatusUnauthorized},
		{"expired-token", signTorobTestToken(t, key, "shop.example", now.Add(-time.Second), now.Add(-time.Hour)), "token_expired", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reasons = nil
			request := httptest.NewRequest(http.MethodPost, torobTestOrigin+torobFeedPath, strings.NewReader(`{"page":1}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("C-Torob-Token-Version", "1")
			if tc.token != "" {
				request.Header.Set("X-Torob-Token", tc.token)
			}
			response := httptest.NewRecorder()
			h.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status %d, want %d", response.Code, tc.want)
			}
			if tc.reason == "" && len(reasons) != 0 || tc.reason != "" && (len(reasons) != 1 || reasons[0] != tc.reason) {
				t.Fatalf("reasons %q, want %q", reasons, tc.reason)
			}
		})
	}
}

func TestTorobFeedAuthReasonPersistsWithRequestID(t *testing.T) {
	h, key := torobTestFeed(t)
	h.seo = NewStorefrontSEO("https://www.shop.example", false)
	var console bytes.Buffer
	h.logAuth = newTorobFeedAuthLogger(slog.New(slog.NewJSONHandler(&console, nil)))
	var events []operationlog.Event
	store := operationlog.New(operationlog.SinkFunc(func(event operationlog.Event) error {
		events = append(events, event)
		return nil
	}), "api", "test", "storefront")
	now := time.Now()
	// A token issued for the apex is not valid on the www endpoint.
	actual := signTorobTestToken(t, key, "shop.example", now.Add(time.Minute), now.Add(-time.Minute))
	request := httptest.NewRequest(http.MethodPost, "https://www.shop.example"+torobFeedPath, strings.NewReader(`{"page":1}`))
	request.Header.Set("X-Torob-Token", actual)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	OperationMiddleware(store, h).ServeHTTP(response, request)
	id := response.Header().Get("X-Request-ID")
	if response.Code != http.StatusUnauthorized || id == "" || strings.Contains(response.Body.String(), "audience") {
		t.Fatalf("unexpected public response: %d %q", response.Code, response.Body)
	}
	found := false
	for _, event := range events {
		if event.EventName == "torob.feed.authentication" {
			found = true
			if event.ErrorCode != "audience_apex_for_www" || event.HTTPStatus != 401 || event.RequestID != id {
				t.Fatalf("incorrect stored authentication event: %+v", event)
			}
		}
	}
	logged := console.String()
	if !found || !strings.Contains(logged, id) || !strings.Contains(logged, "audience_apex_for_www") ||
		strings.Contains(logged, actual) || strings.Contains(logged, "shop.example") {
		t.Fatal("authentication diagnostics did not safely preserve the cause and request ID")
	}
}

func TestTorobFeedValidatesAudienceForRequestHost(t *testing.T) {
	h, key := torobTestFeed(t)
	now := time.Now()
	for _, tc := range []struct {
		host, audience string
		want           int
	}{
		{"shop.example", "shop.example", http.StatusOK},
		{"SHOP.example", "SHOP.example", http.StatusOK},
		{"other.example", "other.example", http.StatusUnauthorized},
		{"SHOP.example", "shop.example", http.StatusUnauthorized},
	} {
		request := httptest.NewRequest(http.MethodPost, "https://"+tc.host+torobFeedPath, strings.NewReader(`{"page":1}`))
		request.Header.Set("X-Torob-Token", signTorobTestToken(t, key, tc.audience, now.Add(time.Minute), now.Add(-time.Minute)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != tc.want {
			t.Fatalf("host %s audience %s returned %d, want %d", tc.host, tc.audience, response.Code, tc.want)
		}
	}
}

func TestTorobFeedAliasRequiresTheAudienceOfEachHost(t *testing.T) {
	h, key := torobTestFeed(t)
	h.seo = NewStorefrontSEO("https://www.shop.example", false).
		WithTorobFeedAlias("www.shop.example,shop.example")
	now := time.Now()
	for _, tc := range []struct {
		host, audience string
		want           int
	}{
		{"www.shop.example", "www.shop.example", http.StatusOK},
		{"shop.example", "shop.example", http.StatusOK},
		{"www.shop.example", "shop.example", http.StatusUnauthorized},
		{"shop.example", "www.shop.example", http.StatusUnauthorized},
		{"other.example", "other.example", http.StatusUnauthorized},
	} {
		t.Run(tc.host+"/"+tc.audience, func(t *testing.T) {
			body := `{"page_urls":["https://shop.example/product/chr-1000"]}`
			request := httptest.NewRequest(http.MethodPost, "https://"+tc.host+torobFeedPath, strings.NewReader(body))
			request.Header.Set("X-Torob-Token", signTorobTestToken(t, key, tc.audience, now.Add(time.Minute), now.Add(-time.Minute)))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			h.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("got %d, want %d", response.Code, tc.want)
			}
			if tc.want == http.StatusOK {
				var feed backoffice.TorobFeedResult
				if err := json.Unmarshal(response.Body.Bytes(), &feed); err != nil || len(feed.Products) != 1 ||
					!strings.HasPrefix(feed.Products[0].URL, "https://www.shop.example/product/chr-1000?") {
					t.Fatalf("unexpected feed for the storefront alias: %s (%v)", response.Body.String(), err)
				}
			}
		})
	}
}
