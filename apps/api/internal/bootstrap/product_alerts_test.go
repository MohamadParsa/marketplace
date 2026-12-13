package bootstrap_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestProductComparisonRequiresDirectCategoryOnServer(t *testing.T) {
	w := homeFixture(t)
	for _, item := range []catalog.Product{
		{ID: "same", Name: "مدل نمونه هم‌رده", CategoryID: "mobile", Status: "published"},
		{ID: "child-product", Name: "مدل نمونه زیرشاخه", CategoryID: "child", Status: "published"},
		{ID: "draft-product", Name: "مدل نمونه پیش‌نویس", CategoryID: "mobile", Status: "draft"},
	} {
		w.Products = append(w.Products, item)
	}
	w.Categories = append(w.Categories, catalog.Category{ID: "child", Name: "زیرشاخه", ParentID: "mobile", Published: true})
	handler := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, backofficememory.New(w))
	path := "/storefront/catalog/compare?product=" + backoffice.PublicReference("p", "mobile")
	res := cacheRequest(handler, path+"&q="+"%D9%86%D9%85%D9%88%D9%86%D9%87", "")
	if res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	out := readJSON[backoffice.ProductComparison](t, res.Body.Bytes())
	if len(out.Products) != 1 || len(out.Suggestions) != 1 || out.Suggestions[0].ProductID != backoffice.PublicReference("p", "same") {
		t.Fatalf("unexpected product/category matches: %+v", out)
	}
	for id, want := range map[string]int{"same": 200, "child-product": 409, "mobile": 400} {
		res := cacheRequest(handler, path+"&product="+id, "")
		if res.Code != want {
			t.Fatal(id, res.Code, res.Body.String())
		}
	}
}

type productTestMailer struct {
	messages []backoffice.ProductAlertEmail
	result   string
}

func (s *productTestMailer) SendProductEmail(_ context.Context, m backoffice.ProductAlertEmail) string {
	s.messages = append(s.messages, m)
	if s.result != "" {
		return s.result
	}
	return "accepted"
}

func TestProductAlertPostgresVerificationVariantAndDelivery(t *testing.T) {
	repo, pool := cachePostgres(t)
	ctx := context.Background()
	clock := &salesTestClock{now: time.Now().UTC()}
	s := backoffice.NewService(repo, clock, salesTestIDs{})
	other := backoffice.NewService(repo, clock, salesTestIDs{})
	sender := &productTestMailer{}
	for _, service := range []*backoffice.Service{s, other} {
		if err := service.ConfigureProductAlerts(sender, "https://shop.example.test", false); err != nil {
			t.Fatal(err)
		}
	}
	actor := identity.User{Surface: identity.SurfaceCustomer, Email: "shopper@example.test", Active: true}
	setOffer := func(stock int, price, regular int64) {
		t.Helper()
		err := repo.Update(ctx, func(w *backoffice.Workspace) error {
			for i := range w.Users {
				if actor.ID == "" || w.Users[i].ID == actor.ID {
					actor.ID = w.Users[i].ID
					w.Users[i].Email = actor.Email
					break
				}
			}
			w.Offers[0].Stock, w.Offers[0].Price, w.Offers[0].RegularPrice = stock, price, regular
			w.Offers[0].Version++
			if len(w.Variants) == 4 {
				w.Variants = append(w.Variants, catalog.Variant{ID: "other-variant", ProductID: "mobile", Version: 1})
				w.Offers = append(w.Offers, catalog.Offer{ID: "other-offer", ProductID: "mobile", VariantID: "other-variant", StoreID: "slow", Stock: 2, Price: 100, Version: 1})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(service *backoffice.Service) {
		t.Helper()
		if err := service.RunProductAlertsOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	setOffer(0, 1000, 0)
	stock := backoffice.ProductAlertChoices{Stock: true}
	state, err := s.SaveProductAlert(ctx, actor, "mobile", "mobile", stock)
	if err != nil || state.Available || state.Verified {
		t.Fatal("wrong variant/contact state", state, err)
	}
	run(s)
	if len(sender.messages) != 1 || sender.messages[0].Challenge == "" {
		t.Fatal("verification delivery missing")
	}
	token := strings.Split(sender.messages[0].Body, "#token=")[1]
	setOffer(2, 1000, 0)
	clock.now = clock.now.Add(3 * time.Minute)
	run(s)
	if len(sender.messages) != 1 {
		t.Fatal("unverified alert sent")
	}
	if err := other.ConfirmProductAlertEmail(ctx, token); err != nil {
		t.Fatal(err)
	}
	if err := other.ConfirmProductAlertEmail(ctx, token); err != backoffice.ErrNotFound {
		t.Fatal("confirmation replay", err)
	}
	run(s)
	run(other)
	if len(sender.messages) != 2 || !strings.Contains(sender.messages[1].Body, "موجود شد") {
		t.Fatal("restock notification missing or duplicated")
	}
	state, err = s.SaveProductAlert(ctx, actor, "mobile", "mobile", backoffice.ProductAlertChoices{Discount: true, Cheaper: true})
	if err != nil || !state.Available || !state.Verified {
		t.Fatal("verified contact was not reused", state, err)
	}
	setOffer(2, 900, 1000)
	clock.now = clock.now.Add(3 * time.Minute)
	run(other)
	run(s)
	if len(sender.messages) != 3 || !strings.Contains(sender.messages[2].Body, "تخفیف") || !strings.Contains(sender.messages[2].Body, "ارزان‌تر شد") {
		t.Fatal("price and discount should produce a single email")
	}
	state, err = s.GetProductAlert(ctx, actor, "mobile", "mobile")
	if err != nil || state.ProductAlertChoices.Any() {
		t.Fatal("fired choices persisted", state, err)
	}
	var n, history int
	if err = pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(jsonb_array_length(history)),0) FROM catalog_alert_emails
		WHERE status='accepted' AND body=''`).Scan(&n, &history); err != nil || n != 3 || history != 3 {
		t.Fatal(fmt.Sprintf("SMTP history/body: %d / %d", n, history), err)
	}
	views, err := repo.ProductAlertMessageViews(ctx)
	if err != nil || len(views) != 3 || views[0].Channel != "email" || len(views[0].History) != 1 {
		t.Fatal("email delivery not present in the operations report", views, err)
	}
	if _, err = s.SaveProductAlert(ctx, actor, "mobile", "mobile", backoffice.ProductAlertChoices{Cheaper: true}); err != nil {
		t.Fatal(err)
	}
	sender.result = "retry"
	setOffer(2, 800, 1000)
	clock.now = clock.now.Add(3 * time.Minute)
	run(s)
	if len(sender.messages) != 4 {
		t.Fatal("first attempt missing")
	}
	if _, err = s.SaveProductAlert(ctx, actor, "mobile", "mobile", backoffice.ProductAlertChoices{}); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(3 * time.Minute)
	run(other)
	if len(sender.messages) != 4 {
		t.Fatal("cancelled alert retried")
	}
}
