package bootstrap_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestCancellationPolicyHTTPAccessAndSnapshot(t *testing.T) {
	for _, pg := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "postgres-reopen"}[pg], func(t *testing.T) {
			ctx := context.Background()
			var repo backoffice.Repository = backofficememory.New(commerceSeed())
			var reopen func() backoffice.Repository
			if pg {
				r, db := cachePostgres(t)
				if e := r.Update(ctx, func(w *backoffice.Workspace) error { *w = commerceSeed(); return nil }); e != nil {
					t.Fatal(e)
				}
				repo = r
				reopen = func() backoffice.Repository {
					r, e := reviewpostgres.New(ctx, db, backoffice.EmptyWorkspace())
					if e != nil {
						t.Fatal(e)
					}
					return r
				}
			}
			h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
			admin := login(t, h, "09000000001")
			buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
			seller := sellerLogin(t, h, "09120000012")
			cmd := backoffice.Command{Action: backoffice.CancellationPolicyWrite, PolicyLevel: "category", Target: "regular", Value: "on", Version: 0, IdempotencyKey: "policy-on"}
			commerceHTTP(t, h, seller, "", "POST", "/seller/commands", cmd, "", 403)
			commerceHTTP(t, h, buyer, "", "POST", "/backoffice/commands", cmd, "", 401)
			commerceHTTP(t, h, admin, "", "POST", "/backoffice/commands", cmd, "", 204)
			p, q := placeHTTPTestPurchase(t, h, buyer, []string{"offer"})
			if !q.Lines[0].Cancellation.RestrictsWithdrawal() {
				t.Fatal("HTTP quote missing policy")
			}
			cmd.Value = "off"
			cmd.Version = 1
			cmd.IdempotencyKey = "policy-off"
			commerceHTTP(t, h, admin, "", "POST", "/backoffice/commands", cmd, "", 204)
			if reopen != nil {
				repo = reopen()
				h = bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
				buyer = loginAt(t, h, "storefront", "09000000005")["token"].(string)
			}
			w, e := repo.Snapshot(ctx)
			if e != nil || !w.Orders[0].Items[0].Cancellation.RestrictsWithdrawal() || w.Categories[0].WithdrawalBlocked == nil || *w.Categories[0].WithdrawalBlocked {
				t.Fatal("snapshot/policy lost after read", e)
			}
			row := readJSON[backoffice.PurchaseView](t, commerceHTTP(t, h, buyer, "", "GET", "/storefront/account/orders/"+p.ID, nil, "", 200))
			if !row.Quote.Lines[0].Cancellation.RestrictsWithdrawal() {
				t.Fatal("old order policy changed")
			}
			response := commerceHTTP(t, h, buyer, "", "POST", "/storefront/account/orders/"+p.ID+"/cancel", map[string]string{"reason": "انصراف اختیاری"}, "policy-cancel", 409)
			if !strings.Contains(string(response), "voluntary_cancellation_restricted") {
				t.Fatal(string(response))
			}
		})
	}
}
