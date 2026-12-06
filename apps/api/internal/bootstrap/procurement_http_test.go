package bootstrap_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestProcurementHTTPVisibilityAndPostgresRestart(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		name := "memory"
		if postgres {
			name = "postgres"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			seed := commerceSeed()
			var repo backoffice.Repository
			var restart func() backoffice.Repository
			if postgres {
				r, db := cachePostgres(t)
				if e := r.Update(ctx, func(w *backoffice.Workspace) error { *w = seed; return nil }); e != nil {
					t.Fatal(e)
				}
				repo = r
				restart = func() backoffice.Repository {
					next, e := reviewpostgres.New(ctx, db, seed)
					if e != nil {
						t.Fatal(e)
					}
					return next
				}
			} else {
				r := backofficememory.New(seed)
				repo = r
				restart = func() backoffice.Repository { return r }
			}
			build := func(r backoffice.Repository) http.Handler {
				return bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, r)
			}
			h := build(repo)
			admin := login(t, h, "09000000001")
			buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
			seller := loginAt(t, h, "seller", "09000000002")["token"].(string)
			for _, token := range []string{buyer, seller} {
				commerceHTTP(t, h, token, "", "GET", "/backoffice/procurement/missing", nil, "", 401)
			}
			missing := readJSON[backoffice.MissingCostPage](t, commerceHTTP(t, h, admin, "", "GET", "/backoffice/procurement/missing?store_id=s1&active=active", nil, "", 200))
			if missing.Total != 1 || !missing.CanChangePolicy || missing.Required {
				t.Fatal(missing)
			}
			cost, price := int64(8000000), int64(10000000)
			productCall(t, h, "POST", "/backoffice/commands", admin, backoffice.Command{Action: "offer.price.update", Target: "offer", Version: 1,
				Offer: &backoffice.OfferInput{Price: &price, PurchaseCost: &cost}, IdempotencyKey: "procurement-offer"}, 204)
			p, _ := placeHTTPTestPurchase(t, h, buyer, []string{"offer"})
			path := "/backoffice/order-workspace/" + p.ID + "/procurement"
			v := readJSON[backoffice.ProcurementOrderView](t, commerceHTTP(t, h, admin, "", "GET", path, nil, "", 200))
			if len(v.Lines) != 1 || v.Lines[0].PurchaseCost == nil || *v.Lines[0].PurchaseCost != cost {
				t.Fatal(v)
			}
			commerceHTTP(t, h, admin, "", "POST", path, backoffice.ProcurementInput{ItemID: v.Lines[0].ItemID, SupplierID: "s2", Quantity: 1,
				UnitToman: "820000", Reason: "تأمین جایگزین آزمون", Document: "TEST"}, "procurement-actual", 200)
			h = build(restart())
			admin = login(t, h, "09000000001")
			buyer = loginAt(t, h, "storefront", "09000000005")["token"].(string)
			got := readJSON[backoffice.ProcurementOrderView](t, commerceHTTP(t, h, admin, "", "GET", path, nil, "", 200))
			if len(got.Lines) != 1 || len(got.Lines[0].Actual) != 1 || got.Lines[0].Actual[0].UnitCost != 8200000 || *got.Lines[0].PurchaseCost != cost {
				t.Fatal(got)
			}
			for _, route := range []string{
				"/storefront/account/orders/" + p.ID,
				"/storefront/account/orders/" + p.ID + "/shipments/" + p.OrderIDs[0],
			} {
				public := commerceHTTP(t, h, buyer, "", "GET", route, nil, "", 200)
				if bytes.Contains(public, []byte("purchase_cost")) || bytes.Contains(public, []byte("unit_cost")) || bytes.Contains(public, []byte("supplier_store")) {
					t.Fatalf("private cost in %s", route)
				}
			}
			commerceHTTP(t, h, buyer, "", "GET", path, nil, "", 401)
		})
	}
}
