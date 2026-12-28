package bootstrap_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestPaymentRefundHTTPFromPurchaseDetails(t *testing.T) {
	exercisePaymentRefundHTTP(t, backofficememory.New(commerceSeed()))
}

func TestPaymentRefundPostgresQueueAndWallet(t *testing.T) {
	repo, _ := cachePostgres(t)
	ctx := context.Background()
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		*w = commerceSeed()
		if w.Commerce == nil {
			w.Commerce = &commerce.State{Settings: commerce.DefaultSettings()}
		}
		w.Commerce.PaymentRefunds = []commerce.PaymentRefund{{ID: "queue-fixture", PurchaseID: "test-order", Status: "pending"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	keys, err := repo.PendingPaymentRefunds(ctx, "", 2)
	if err != nil || len(keys) != 1 || keys[0].ID != "queue-fixture" || keys[0].PurchaseID != "test-order" {
		t.Fatalf("queue: %v %v", keys, err)
	}
	if err = repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.PaymentRefunds[0].Status = "failed"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	keys, err = repo.PendingPaymentRefunds(ctx, "", 2)
	if err != nil || len(keys) != 0 {
		t.Fatalf("terminal refund queued: %v %v", keys, err)
	}
	exercisePaymentRefundHTTP(t, repo)
}

func exercisePaymentRefundHTTP(t *testing.T, repo backoffice.Repository) {
	t.Helper()
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
	admin := login(t, h, "09000000001")
	p, q := placeHTTPTestPurchase(t, h, buyer, []string{"offer"})
	path := "/backoffice/purchases/" + p.ID + "/payment-refunds"
	pre := readJSON[backoffice.PaymentRefundPreview](t, commerceHTTP(t, h, admin, "", "GET", path, nil, "", 200))
	if pre.Reason == "" {
		t.Fatal("unpaid purchase must not be eligible")
	}
	d := readJSON[backoffice.DepositView](t, commerceHTTP(t, h, buyer, "", "POST", "/storefront/wallet/deposits", backoffice.DepositInput{MethodID: "local", PurchaseID: p.ID, AmountToman: q.TotalToman, Date: time.Now().UTC().Format("2006-01-02"), Reference: "PAYREFUND-LOCAL"}, "wallet-refund-fund", 200))
	commerceHTTP(t, h, admin, "", "POST", "/backoffice/commerce/deposits/review", backoffice.DepositReviewInput{ID: d.ID, Version: d.Version, Approve: true, VerifiedReference: d.Reference, VerifiedAmountToman: d.AmountToman, VerifiedDate: d.Date}, "wallet-refund-fund-review", 200)
	commerceHTTP(t, h, admin, "", "POST", "/backoffice/commerce/orders/confirm", backoffice.PurchaseAdminInput{ID: p.ID, Version: p.Version}, "wallet-refund-pay", 200)
	preview := readJSON[backoffice.PaymentRefundPreview](t, commerceHTTP(t, h, admin, "", "GET", path, nil, "", 200))
	if preview.Reason != "" || preview.RefundableToman != q.TotalToman || preview.OnlineAvailable {
		t.Fatalf("preview: %+v", preview)
	}
	in := backoffice.PaymentRefundInput{Version: preview.Version, Method: "wallet", Reason: "بازگشت آزمایشی", AmountToman: preview.RefundableToman}
	commerceHTTP(t, h, buyer, "", "POST", path, in, "wallet-refund-owner", 401)
	for range 2 {
		res := readJSON[backoffice.PaymentRefundView](t, commerceHTTP(t, h, admin, "", "POST", path, in, "wallet-refund-test", 200))
		if res.Status != "completed" || res.WalletToman != q.TotalToman {
			t.Fatalf("refund: %+v", res)
		}
	}
	purchase := readJSON[backoffice.PurchaseView](t, commerceHTTP(t, h, buyer, "", "GET", "/storefront/account/orders/"+p.ID, nil, "", 200))
	history := purchase.PaymentRefunds
	if len(history) != 1 {
		t.Fatalf("history: %+v", history)
	}
	wallet := readJSON[backoffice.WalletView](t, commerceHTTP(t, h, buyer, "", "GET", "/storefront/wallet", nil, "", 200))
	if wallet.BalanceToman != q.TotalToman || wallet.Entries[len(wallet.Entries)-1].RefundOrigin == nil {
		t.Fatalf("wallet: %+v", wallet)
	}
}
