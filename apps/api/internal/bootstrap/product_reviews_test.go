package bootstrap_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

const storefrontReviews = "/storefront/products/product/reviews"
const backofficeReviews = "/backoffice/product-reviews"

var reviewBuyerPhones = []string{
	"09110000001", "09110000002", "09110000003", "09110000004",
	"09110000005", "09110000006", "09110000007",
}

func seedReviewBuyers(t *testing.T, repo backoffice.Repository) {
	t.Helper()
	err := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		for i, phone := range reviewBuyerPhones {
			id := fmt.Sprintf("review-buyer-%d", i+1)
			w.Users = append(w.Users, backoffice.User{ID: id, Phone: phone, Name: fmt.Sprintf("خریدار آزمون %d", i+1), Role: identity.RoleViewer, Active: true})
			purchaseID := fmt.Sprintf("REVIEW-PURCHASE-%d", i+1)
			orderID := fmt.Sprintf("REVIEW-ORDER-%d", i+1)
			w.Commerce.Purchases = append(w.Commerce.Purchases, commerce.Purchase{ID: purchaseID, UserID: id, OrderIDs: []string{orderID}, Status: "confirmed"})
			w.Orders = append(w.Orders, orders.Order{ID: orderID, PurchaseID: purchaseID, Status: "delivered", Items: []orders.Item{{ID: orderID + "-ITEM", ProductID: "product", Quantity: 1, Status: "delivered"}}})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func seedUnconfirmedReviewBuyer(t *testing.T, repo backoffice.Repository) {
	t.Helper()
	err := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		const userID = "review-buyer-pending"
		w.Users = append(w.Users, backoffice.User{ID: userID, Phone: "09110000008", Name: "خریدار در انتظار", Role: identity.RoleViewer, Active: true})
		w.Commerce.Purchases = append(w.Commerce.Purchases, commerce.Purchase{ID: "REVIEW-PURCHASE-PENDING", UserID: userID, OrderIDs: []string{"REVIEW-ORDER-PENDING"}, Status: "awaiting-confirmation"})
		w.Orders = append(w.Orders, orders.Order{ID: "REVIEW-ORDER-PENDING", PurchaseID: "REVIEW-PURCHASE-PENDING", Status: "awaiting-payment", Items: []orders.Item{{ID: "REVIEW-ORDER-PENDING-ITEM", ProductID: "product", Quantity: 1, Status: "awaiting-payment"}}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func reviewRequest(handler http.Handler, token, method, path string, input any) *httptest.ResponseRecorder {
	var body string
	if input != nil {
		raw, _ := json.Marshal(input)
		body = string(raw)
	}
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func ensureReviewStatus(t *testing.T, response *httptest.ResponseRecorder, want int) []byte {
	t.Helper()
	if response.Code != want {
		t.Fatalf("got %d, want %d (%s)", response.Code, want, response.Body)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("review response must not be cached")
	}
	return response.Body.Bytes()
}

func changeReviewFlag(t *testing.T, handler http.Handler, repo backoffice.Repository, token string, enabled bool) {
	t.Helper()
	state, err := repo.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p := state.Products[0]
	raw, err := json.Marshal(backoffice.Command{
		Action: "catalog.product.update", Target: p.ID, Version: p.Version,
		IdempotencyKey: fmt.Sprintf("reviews-settings-%d", p.Version),
		Catalog: &backoffice.CatalogInput{Name: p.Name, CategoryID: p.CategoryID, Published: true,
			Content: &catalog.ProductContent{ReviewsEnabled: enabled, QAEnabled: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	requestAs(t, handler, token, http.MethodPost, "/backoffice/commands", string(raw), http.StatusNoContent)
}

func TestProductReviewsHTTP(t *testing.T) {
	testProductReviewsHTTP(t, backofficememory.New(commerceSeed()))
}

func TestProductReviewEditRequiresFreshApproval(t *testing.T) {
	repo := backofficememory.New(commerceSeed())
	seedReviewBuyers(t, repo)
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	admin := login(t, h, "09000000001")
	buyer := loginAt(t, h, "storefront", reviewBuyerPhones[0])["token"].(string)
	otherBuyer := loginAt(t, h, "storefront", reviewBuyerPhones[1])["token"].(string)
	changeReviewFlag(t, h, repo, admin, true)
	input := backoffice.ProductReviewInput{Name: "نام ورودی", Text: "نظر اولیه", Rating: 5, IdempotencyKey: "review-edit-original"}
	ensureReviewStatus(t, reviewRequest(h, buyer, "POST", storefrontReviews, input), 204)
	state, err := repo.Snapshot(context.Background())
	if err != nil || len(state.ProductReviews) != 1 {
		t.Fatalf("missing submitted review: %v", err)
	}
	review := state.ProductReviews[0]
	approve := backoffice.ProductReviewDecision{Action: "approve", Version: review.Version, IdempotencyKey: "review-edit-approve"}
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", backofficeReviews+"/"+review.ID+"/decisions", approve), 204)
	editPath := storefrontReviews + "/" + review.ID
	edited := input
	edited.Text = "نظر ویرایش‌شده"
	edited.IdempotencyKey = "review-edit-replacement"
	ensureReviewStatus(t, reviewRequest(h, buyer, "PATCH", editPath, edited), 204)
	ensureReviewStatus(t, reviewRequest(h, buyer, "PATCH", editPath, edited), 204)
	ensureReviewStatus(t, reviewRequest(h, otherBuyer, "PATCH", editPath, edited), 404)
	public := readJSON[backoffice.ProductReviewPage[backoffice.PublicProductReview]](t, ensureReviewStatus(t, reviewRequest(h, "", "GET", storefrontReviews, nil), 200))
	if len(public.Reviews) != 0 {
		t.Fatalf("edited review must remain unpublished: %+v", public.Reviews)
	}
	pending := readJSON[backoffice.ProductReviewPage[backoffice.AdminProductReview]](t, ensureReviewStatus(t, reviewRequest(h, admin, "GET", backofficeReviews, nil), 200))
	if len(pending.Reviews) != 1 || pending.Reviews[0].Text != edited.Text {
		t.Fatalf("edited review was not queued for moderation: %+v", pending.Reviews)
	}
	rejected := readJSON[backoffice.ProductReviewPage[backoffice.AdminProductReview]](t, ensureReviewStatus(t, reviewRequest(h, admin, "GET", backofficeReviews+"?status=rejected", nil), 200))
	if len(rejected.Reviews) != 1 || rejected.Reviews[0].RejectionReason != "edited_pending" {
		t.Fatalf("original review history was not preserved: %+v", rejected.Reviews)
	}
}

func TestProductReviewsPostgresHTTP(t *testing.T) {
	repo, _ := cachePostgres(t)
	if err := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		*w = commerceSeed()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	testProductReviewsHTTP(t, repo)
}

func testProductReviewsHTTP(t *testing.T, repo backoffice.Repository) {
	t.Helper()
	seedReviewBuyers(t, repo)
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	admin := login(t, h, "09000000001")
	buyers := make([]string, len(reviewBuyerPhones))
	for i, phone := range reviewBuyerPhones {
		buyers[i] = loginAt(t, h, "storefront", phone)["token"].(string)
	}
	ops := login(t, h, "09000000002")
	seller := loginAt(t, h, "seller", "09120000002")["token"].(string)
	guestReview := backoffice.ProductReviewInput{
		Name: "نام محرمانه", Text: "نظر بدون نام", Rating: 5, Anonymous: true,
		IdempotencyKey: "review-anonymous-guest",
	}
	ensureReviewStatus(t, reviewRequest(h, "", "POST", storefrontReviews, guestReview), 401)
	changeReviewFlag(t, h, repo, admin, true)
	seedUnconfirmedReviewBuyer(t, repo)
	pendingBuyer := loginAt(t, h, "storefront", "09110000008")["token"].(string)
	ensureReviewStatus(t, reviewRequest(h, pendingBuyer, "POST", storefrontReviews, guestReview), 403)
	noRating := guestReview
	noRating.Rating = 0
	ensureReviewStatus(t, reviewRequest(h, buyers[0], "POST", storefrontReviews, noRating), 400)
	ensureReviewStatus(t, reviewRequest(h, buyers[0], "POST", storefrontReviews, guestReview), 204)
	ensureReviewStatus(t, reviewRequest(h, buyers[0], "POST", storefrontReviews, guestReview), 204)
	conflicting := guestReview
	conflicting.Rating = 4
	ensureReviewStatus(t, reviewRequest(h, buyers[0], "POST", storefrontReviews, conflicting), 409)
	for i := 1; i <= 6; i++ {
		input := backoffice.ProductReviewInput{Name: "مهمان", Text: fmt.Sprintf("نظر آزمایشی %d", i), Rating: i%5 + 1, IdempotencyKey: fmt.Sprintf("review-guest-extra-%d", i)}
		ensureReviewStatus(t, reviewRequest(h, buyers[i], "POST", storefrontReviews, input), 204)
	}
	public := func(path string) backoffice.ProductReviewPage[backoffice.PublicProductReview] {
		raw := ensureReviewStatus(t, reviewRequest(h, "", "GET", path, nil), 200)
		if strings.Contains(string(raw), guestReview.Name) || strings.Contains(string(raw), guestReview.IdempotencyKey) {
			t.Fatal("private data in public review")
		}
		return readJSON[backoffice.ProductReviewPage[backoffice.PublicProductReview]](t, raw)
	}
	if initial := public(storefrontReviews); !initial.SubmissionsEnabled || len(initial.Reviews) != 0 {
		t.Fatalf("pending reviews leaked: %+v", initial)
	}
	ensureReviewStatus(t, reviewRequest(h, "", "GET", backofficeReviews, nil), 401)
	ensureReviewStatus(t, reviewRequest(h, seller, "GET", backofficeReviews, nil), 401)
	ensureReviewStatus(t, reviewRequest(h, ops, "GET", backofficeReviews, nil), 403)
	if raw := requestAs(t, h, admin, "GET", "/backoffice/workspace", "", 200); strings.Contains(string(raw), guestReview.Text) {
		t.Fatal("reviews should be read only via the dedicated moderation endpoint")
	}
	raw := ensureReviewStatus(t, reviewRequest(h, admin, "GET", backofficeReviews, nil), 200)
	pending := readJSON[backoffice.ProductReviewPage[backoffice.AdminProductReview]](t, raw)
	if len(pending.Reviews) != 7 {
		t.Fatalf("expected 7 unique reviews, got %d", len(pending.Reviews))
	}
	matched := ensureReviewStatus(t, reviewRequest(h, admin, "GET", backofficeReviews+"?q=PRODUCT&category=regular", nil), 200)
	if len(readJSON[backoffice.ProductReviewPage[backoffice.AdminProductReview]](t, matched).Reviews) != 7 {
		t.Fatal("product search excluded matching reviews")
	}
	mismatched := ensureReviewStatus(t, reviewRequest(h, admin, "GET", backofficeReviews+"?q=PRODUCT&category=unknown", nil), 200)
	if len(readJSON[backoffice.ProductReviewPage[backoffice.AdminProductReview]](t, mismatched).Reviews) != 0 {
		t.Fatal("review category filter ignored")
	}
	if private := pending.Reviews[6]; private.Anonymous || private.Name == "" {
		t.Fatal("administrator must see the verified buyer identity")
	}
	rejected := pending.Reviews[0]
	approve := backoffice.ProductReviewDecision{Action: "approve", Version: rejected.Version, IdempotencyKey: "approve-review-for-test"}
	ensureReviewStatus(t, reviewRequest(h, ops, "POST", backofficeReviews+"/"+rejected.ID+"/decisions", approve), 403)
	reject := backoffice.ProductReviewDecision{Action: "reject", Text: "دلیل داخلی رد", Version: rejected.Version, IdempotencyKey: "reject-review-for-test"}
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", backofficeReviews+"/"+rejected.ID+"/decisions", reject), 204)
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", backofficeReviews+"/"+rejected.ID+"/decisions", approve), 409)
	for _, review := range pending.Reviews[1:] {
		decision := backoffice.ProductReviewDecision{Action: "approve", Version: review.Version, IdempotencyKey: "review-approve-" + review.ID}
		ensureReviewStatus(t, reviewRequest(h, admin, "POST", backofficeReviews+"/"+review.ID+"/decisions", decision), 204)
	}
	first := public(storefrontReviews)
	if len(first.Reviews) != 5 || first.NextCursor == "" || first.Reviews[0].ID == rejected.ID {
		t.Fatalf("invalid first group: %+v", first)
	}
	secondPath := storefrontReviews + "?cursor=" + first.NextCursor
	second := public(secondPath)
	if len(second.Reviews) != 1 || second.NextCursor != "" || second.Reviews[0].Text != guestReview.Text || second.Reviews[0].Name == "" || !second.Reviews[0].VerifiedBuyer {
		t.Fatalf("invalid second group or buyer projection: %+v", second)
	}
	changeReviewFlag(t, h, repo, admin, false)
	ensureReviewStatus(t, reviewRequest(h, "", "POST", storefrontReviews, guestReview), 401)
	pdp, _ := pdpRequest(t, h, "/storefront/products/product", 200)
	if !pdp.Content.QAEnabled || !pdp.Interactions.QA || pdp.Interactions.Reviews {
		t.Fatal("disabling reviews must preserve the enabled Q&A service and block new reviews")
	}
	reply := backoffice.ProductReviewDecision{Action: "publish_reply", Text: "پاسخ آزمون چریوا", Version: 2, IdempotencyKey: "publication-reply-test"}
	path := backofficeReviews + "/" + second.Reviews[0].ID + "/decisions"
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", path, reply), 204)
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", path, reply), 204)
	disabled := public(secondPath)
	if disabled.SubmissionsEnabled || len(disabled.Reviews) != 1 || disabled.Reviews[0].Reply != reply.Text {
		t.Fatalf("toggle affected approved history or reply: %+v", disabled)
	}
	withdraw := backoffice.ProductReviewDecision{Action: "reject", Text: "اصلاح تصمیم انتشار", Version: 3, IdempotencyKey: "withdraw-published-review"}
	ensureReviewStatus(t, reviewRequest(h, ops, "POST", path, withdraw), 403)
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", path, withdraw), 204)
	ensureReviewStatus(t, reviewRequest(h, admin, "POST", path, withdraw), 204)
	removed := public(secondPath)
	if len(removed.Reviews) != 0 || removed.RatingSummary == nil || removed.RatingSummary.Count != 5 {
		t.Fatalf("Withdrawing a review must update publication and rating: %+v", removed)
	}
	ensureReviewStatus(t, reviewRequest(h, "", "PATCH", storefrontReviews, guestReview), 405)
	if err := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		w.Products[0].Status = "draft"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ensureReviewStatus(t, reviewRequest(h, "", "GET", storefrontReviews, nil), 404)
}

func TestProductReviewsConcurrentSubmissionsAndToggle(t *testing.T) {
	w := commerceSeed()
	w.Products[0].Content = &catalog.ProductContent{ReviewsEnabled: true}
	repo := backofficememory.New(w)
	seedReviewBuyers(t, repo)
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	admin := login(t, h, "09000000001")
	buyer := loginAt(t, h, "storefront", reviewBuyerPhones[0])["token"].(string)
	input := backoffice.ProductReviewInput{Anonymous: true, Text: "نظر هم‌زمان", Rating: 3, IdempotencyKey: "same-review-concurrency"}
	responses := make(chan int, 8)
	var requests sync.WaitGroup
	for i := 0; i < cap(responses); i++ {
		requests.Add(1)
		go func() {
			defer requests.Done()
			responses <- reviewRequest(h, buyer, "POST", storefrontReviews, input).Code
		}()
	}
	changeReviewFlag(t, h, repo, admin, false)
	requests.Wait()
	close(responses)
	accepted := false
	for code := range responses {
		switch code {
		case 204:
			accepted = true
		case 403:
		case 429:
		default:
			t.Fatalf("unexpected HTTP status %d", code)
		}
	}
	state, err := repo.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.ProductReviews) > 1 || (len(state.ProductReviews) == 1) != accepted {
		t.Fatalf("responses and unique persisted review disagree: accepted %t, saved %d", accepted, len(state.ProductReviews))
	}
	input.IdempotencyKey = "request-after-shutdown"
	ensureReviewStatus(t, reviewRequest(h, "", "POST", storefrontReviews, input), 401)
}
