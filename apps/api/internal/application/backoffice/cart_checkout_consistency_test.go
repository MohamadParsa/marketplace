package backoffice_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestCheckoutCartVersionRejectsStalePreviewAndAcceptWithoutFinancialSideEffects(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.coupon(t, couponDraft())
	h.approve(t, h.deposit(t, h.buyer, "", "card-transfer", "1000000", "cart-consistency-funding"))
	h.add(t, h.buyer, "offer1", 1)
	input := h.v2Input(t, h.buyer)
	input.CouponCode, input.WalletToman = "TEST10", "50000"
	q := h.v2Quote(t, h.buyer, input)
	prepared, err := h.s.PrepareCheckout(ctx, h.buyer)
	if err != nil || q.CartID != prepared.Cart.ID || q.CartVersion != prepared.Cart.Version {
		t.Fatalf("cart identity missing from quote: %v", err)
	}
	newer := h.add(t, h.buyer, "offer2", 1)
	before, _ := h.repo.Snapshot(ctx)
	walletBefore := h.wallet(t, h.buyer)
	if _, err = h.s.PreviewCheckout(ctx, h.buyer, input); !errors.Is(err, backoffice.ErrCheckoutChanged) {
		t.Fatalf("stale preview: %v", err)
	}
	if _, err = h.s.CreateQuote(ctx, h.buyer, input, "stale-create"); !errors.Is(err, backoffice.ErrCheckoutChanged) {
		t.Fatalf("stale quote: %v", err)
	}
	accept := backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}
	for i := 0; i < 2; i++ {
		if _, err = h.s.AcceptQuote(ctx, h.buyer, accept, "stale-accept"); !errors.Is(err, backoffice.ErrCheckoutChanged) {
			t.Fatalf("stale accept/retry: %v", err)
		}
	}
	after, _ := h.repo.Snapshot(ctx)
	if len(after.Commerce.Purchases) != len(before.Commerce.Purchases) || len(after.Commerce.Quotes) != len(before.Commerce.Quotes) {
		t.Fatal("stale checkout persisted purchase/quote")
	}
	if !reflect.DeepEqual(after.Commerce.Coupons, before.Commerce.Coupons) || !reflect.DeepEqual(after.Commerce.CreditLots, before.Commerce.CreditLots) || !reflect.DeepEqual(after.Commerce.ShippingReservations, before.Commerce.ShippingReservations) || !reflect.DeepEqual(after.Commerce.Entries, before.Commerce.Entries) {
		t.Fatal("stale checkout changed coupon quota, credit lots, shipping holds or financial ledger")
	}
	for i, offer := range after.Offers {
		if offer.Reserved != before.Offers[i].Reserved || offer.Stock != before.Offers[i].Stock {
			t.Fatal("stale checkout changed inventory")
		}
	}
	walletAfter := h.wallet(t, h.buyer)
	if walletAfter.BalanceToman != walletBefore.BalanceToman || walletAfter.AvailableToman != walletBefore.AvailableToman {
		t.Fatal("stale checkout changed wallet")
	}
	input.CartVersion = newer.Version
	input.Shipping["store2"] = "post"
	fresh := h.v2Quote(t, h.buyer, input)
	if len(fresh.Lines) != 2 || len(fresh.Shipments) != 2 || fresh.CartVersion != newer.Version {
		t.Fatal("fresh checkout lost line or group")
	}
	purchase := h.v2Accept(t, h.buyer, fresh)
	retry := backoffice.AcceptQuoteInput{QuoteID: fresh.ID, AcceptedTotalToman: fresh.TotalToman, TermsDigest: fresh.TermsDigest}
	raw, err := h.s.AcceptQuote(ctx, h.buyer, retry, "fresh-replay")
	replay := decodeCommerce[backoffice.PurchaseView](t, raw, err)
	if purchase.ID != replay.ID || len(replay.OrderIDs) != 2 {
		t.Fatal("replay duplicated purchase or lost a shipment")
	}
}
