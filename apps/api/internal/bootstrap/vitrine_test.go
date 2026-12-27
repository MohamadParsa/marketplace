package bootstrap_test

import (
	"context"
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestVitrineCatalogAndCartsInPostgres(t *testing.T) {
	repo, _ := cachePostgres(t)
	verifyVitrineScope(t, repo)
}

func TestVitrineCatalogAndCartsInMemory(t *testing.T) {
	verifyVitrineScope(t, backofficememory.New(homeFixture(t)))
}

type vitrineTestRepo interface {
	backoffice.Repository
	backoffice.VitrineRepository
}

func verifyVitrineScope(t *testing.T, repo vitrineTestRepo) {
	t.Helper()
	ctx := context.Background()
	err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Offers = append(w.Offers, catalog.Offer{ID: "featured-offer", ProductID: "mobile", VariantID: "mobile", StoreID: "fast", Price: 1400, Stock: 4, Version: 1})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seller := backoffice.Vitrine{
		VitrinePublic: backoffice.VitrinePublic{ID: "seller-site", Name: "ویترین نمونه", Kind: backoffice.VitrineSeller, Theme: "digital", CanonicalHost: "seller.test"},
		Domains:       []backoffice.VitrineDomain{{Host: "seller.test", Verified: true}}, StoreID: "fast", Published: true,
	}
	category := backoffice.Vitrine{
		VitrinePublic: backoffice.VitrinePublic{ID: "category-site", Name: "چریوا", Kind: backoffice.VitrineCategory, Theme: "gold", CanonicalHost: "gold.test"},
		Domains:       []backoffice.VitrineDomain{{Host: "gold.test", Verified: true}}, CategoryIDs: []string{"earbuds"}, Published: true,
	}
	for _, site := range []backoffice.Vitrine{seller, category} {
		saved, err := repo.SaveVitrine(ctx, site, 0)
		if err != nil || saved.Version != 1 {
			t.Fatalf("save: %+v %v", saved, err)
		}
	}
	cfg := config.Config{WebSurface: "storefront", Environment: "test", StorefrontPublicBaseURL: "https://shop.test", StorefrontVitrineMainHosts: "shop.test", OperationLogDir: os.TempDir()}
	cache := backoffice.NewPublicCache(&publicMemoryCache{values: map[string][]byte{}})
	httpSite := bootstrap.NewHTTPHandlerWithPublicCache(cfg, repo, cache)
	get := func(host, route string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, route, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		httpSite.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s%s => %d (%s)", host, route, rec.Code, rec.Body)
		}
		return rec
	}
	main := readJSON[backoffice.ListingResult](t, get("shop.test", "/storefront/catalog", 200).Body.Bytes())
	scoped := readJSON[backoffice.ListingResult](t, get("seller.test", "/storefront/catalog", 200).Body.Bytes())
	if len(main.Products) <= 1 || len(scoped.Products) != 1 || scoped.Products[0].Price == nil || *scoped.Products[0].Price != 1400 {
		t.Fatalf("catalog or price escaped site scope: %+v %+v", main.Products, scoped.Products)
	}
	const feedPath = "/iranmarket/feed/products"
	get("shop.test", feedPath, 200)
	feed := readJSON[struct {
		Products []struct {
			PageURL string `json:"page_url"`
			Price   int64  `json:"price"`
		} `json:"products"`
	}](t, get("seller.test", feedPath, 200).Body.Bytes())
	if len(feed.Products) != 1 || feed.Products[0].PageURL != "https://seller.test"+scoped.Products[0].URL+"?utm_campaign=iranmarket_product_feed&utm_medium=referral&utm_source=iranmarket" || feed.Products[0].Price != 140 {
		t.Fatalf("feed catalog, URL or price escaped site scope: %+v", feed.Products)
	}
	detail := readJSON[backoffice.ProductDetail](t, get("seller.test", "/storefront/products/mobile", 200).Body.Bytes())
	if len(detail.Offers) != 1 || !strings.Contains(detail.Offers[0].StoreName, "سریع") {
		t.Fatalf("offers escaped site scope: %+v", detail.Offers)
	}
	get("seller.test", "/storefront/products/earbuds", 404)
	get("gold.test", "/storefront/products/mobile", 404)
	get("gold.test", "/storefront/catalog?category=mobile", 404)
	get("gold.test", "/storefront/products/earbuds", 200)
	if name := readJSON[backoffice.VitrinePublic](t, get("seller.test", "/storefront/vitrine", 200).Body.Bytes()).Name; name != seller.Name {
		t.Fatalf("unexpected identity: %s", name)
	}
	home := readJSON[backoffice.HomePage](t, get("seller.test", "/storefront/home", 200).Body.Bytes())
	if home.Managed == nil || len(*home.Managed) != 0 {
		t.Fatal("empty vitrine inherited main homepage")
	}
	for _, again := range []string{"shop.test", "seller.test", "gold.test"} {
		get(again, "/storefront/catalog", 200)
	}

	service := backoffice.NewService(repo, authmemory.Clock{}, authmemory.Random{})
	registered, err := repo.Vitrine(ctx, seller.ID)
	if err != nil {
		t.Fatal(err)
	}
	scopedCtx := backoffice.WithVitrine(ctx, registered)
	guest, err := service.CreateGuestCart(scopedCtx)
	if err != nil {
		t.Fatal(err)
	}
	token := guest["cart_token"].(string)
	owner := backoffice.CartOwner{GuestToken: token}
	if _, err = service.MutateCart(scopedCtx, owner, backoffice.CartMutation{Action: "add", OfferID: "mobile", Quantity: 1, Version: 1}, "wrong-site"); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("cart accepted foreign offer: %v", err)
	}
	if _, err = service.MutateCart(scopedCtx, owner, backoffice.CartMutation{Action: "add", OfferID: "featured-offer", Quantity: 1, Version: 1}, "right-site"); err != nil {
		t.Fatal(err)
	}
	if cart, err := service.ReadCart(scopedCtx, owner); err != nil || cart.ItemCount != 1 {
		t.Fatalf("cart: %+v %v", cart, err)
	}
	if _, err = service.ReadCart(ctx, owner); err == nil {
		t.Fatal("guest token read from another site")
	}
}

func TestGatewayReturnRoutesToVerifiedOriginOfTheRecordedVitrine(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	workspace := commerceSeed()
	workspace.Commerce.Purchases = append(workspace.Commerce.Purchases, commerce.Purchase{ID: "confirmed-order", VitrineID: "gold", Number: 1071, Status: "confirmed"})
	workspace.Commerce.PaymentAttempts = append(workspace.Commerce.PaymentAttempts, commerce.PaymentAttempt{ID: "selected-attempt", PurchaseID: "confirmed-order", Purpose: "gateway-payment", Status: "paid", Gateway: &commerce.GatewayAttempt{Provider: "zibal", ResponseToken: "synthetic", VerifiedAt: &now, ReturnVitrineID: "gold"}})
	repo := backofficememory.New(workspace)
	site := backoffice.Vitrine{
		VitrinePublic: backoffice.VitrinePublic{ID: "gold", Kind: "category", Theme: "gold", Name: "چریوا", CanonicalHost: "new-gold.test"},
		Published:     true, Domains: []backoffice.VitrineDomain{{Host: "new-gold.test", Verified: true}},
	}
	if _, err := repo.SaveVitrine(ctx, site, 0); err != nil {
		t.Fatal(err)
	}
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{WebSurface: "storefront", Environment: "test", StorefrontVitrineMainHosts: "shop.test", PaymentPublicBaseURL: "https://shop.test", OperationLogDir: os.TempDir()}, repo)
	r := httptest.NewRequest("GET", "https://shop.test/payments/zibal/callback?attempt=selected-attempt&trackId=synthetic", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "https://new-gold.test/checkout/payment-result/1071?payment=selected-attempt" {
		t.Fatalf("%d %s %s", w.Code, w.Header().Get("Location"), w.Body)
	}
}
