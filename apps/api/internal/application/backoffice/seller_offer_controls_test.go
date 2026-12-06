package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func toleranceService(t *testing.T, price, discount int) (*backoffice.Service, *backofficememory.Repository) {
	t.Helper()
	s, repo := testService()
	err := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		w.SellerOfferControls = &backoffice.SellerOfferControls{Version: 1, PriceToleranceBPS: price, DiscountToleranceBPS: discount}
		for i := range w.Products {
			if w.Products[i].ID == "mobile-sample" {
				w.Products[i].Status = "published"
			}
		}
		for i := range w.Categories {
			w.Categories[i].Published = true
		}
		for i := range w.Offers {
			if w.Offers[i].VariantID == "mobile-black-18" {
				w.Offers[i].Price = 10000
				w.Offers[i].RegularPrice = 0
				w.Offers[i].Stock = 10
				w.Offers[i].Reserved = 0
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, repo
}
func toleranceCommand(price, regular int64, key string) backoffice.Command {
	return backoffice.Command{Action: "offer.price.update", Target: "mob-a-black", Version: 1, Offer: &backoffice.OfferInput{PurchaseCost: pricePtr(7000), Price: &price, RegularPrice: &regular}, IdempotencyKey: key}
}
func TestSellerOfferToleranceExactBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name           string
		price, regular int64
		pt, dt         int
		pending        bool
	}{
		{"lower-bound", 9000, 0, 1000, 200, false},
		{"upper-bound", 11000, 0, 1000, 200, false},
		{"below-bound", 8999, 0, 1000, 200, true},
		{"above-bound", 11001, 0, 1000, 200, true},
		{"discount-bound", 9800, 10000, 1000, 200, false},
		{"discount-over", 9799, 10000, 1000, 200, true},
		{"zero-price-only", 100000, 0, 0, 200, false},
		{"zero-discount-only", 1000, 10000, 1000, 0, false},
		{"zero-both", 1000, 100000, 0, 0, false},
		{"base-bypass", 9900, 20000, 1000, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, repo := toleranceService(t, tc.pt, tc.dt)
			cmd := toleranceCommand(tc.price, tc.regular, "boundary")
			for range 2 {
				if e := s.Execute(context.Background(), sellerActor(), cmd); e != nil {
					t.Fatal(e)
				}
			}
			w, _ := repo.Snapshot(context.Background())
			if len(w.OfferRevisions) != 1 {
				t.Fatal("missing idempotent evaluation history")
			}
			pending := w.OfferRevisions[0].State == "pending"
			if pending != tc.pending {
				t.Fatalf("pending %v want %v", pending, tc.pending)
			}
			for _, o := range w.Offers {
				if o.ID == cmd.Target {
					want := tc.price
					if tc.pending {
						want = 10000
					}
					if o.Price != want || o.Version != 2 {
						t.Fatalf("effective %+v", o)
					}
				}
			}
			if pending {
				r := w.OfferRevisions[0]
				if r.Evaluation.ReferenceSum != "10000" || r.Evaluation.ReferenceCount != 1 {
					t.Fatal(r.Evaluation)
				}
			}
		})
	}
}
func TestSellerOfferMeanUsesOtherPurchasableBasePrices(t *testing.T) {
	s, repo := toleranceService(t, 1000, 200)
	if e := repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		w.Offers = append(w.Offers,
			catalog.Offer{ID: "third", ProductID: "mobile-sample", VariantID: "mobile-black-18", StoreID: "s4", Price: 20000, RegularPrice: 30000, Stock: 3, Version: 1},
			catalog.Offer{ID: "inactive", ProductID: "mobile-sample", VariantID: "mobile-black-18", StoreID: "s3", Price: 90000, Stock: 3, Version: 1},
			catalog.Offer{ID: "own-second", ProductID: "mobile-sample", VariantID: "mobile-black-18", StoreID: "s1", Price: 50000, Stock: 3, Version: 1},
			catalog.Offer{ID: "reserved", ProductID: "mobile-sample", VariantID: "mobile-black-18", StoreID: "s4", Price: 80000, Stock: 3, Reserved: 3, Version: 1},
		)
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e := s.Execute(context.Background(), sellerActor(), toleranceCommand(22001, 0, "mean")); e != nil {
		t.Fatal(e)
	}
	w, _ := repo.Snapshot(context.Background())
	r := w.OfferRevisions[0]
	if r.Evaluation.ReferenceSum != "40000" || r.Evaluation.ReferenceCount != 2 || !r.Evaluation.PriceReview {
		t.Fatal(r.Evaluation)
	}
}
func TestSellerFirstPendingOfferNotPurchasableAndZeroNeedsNoApproval(t *testing.T) {
	for _, pt := range []int{0, 1000} {
		t.Run(string(rune('a'+pt/1000)), func(t *testing.T) {
			s, repo := toleranceService(t, pt, 0)
			ctx := context.Background()
			if e := repo.Update(ctx, func(w *backoffice.Workspace) error {
				out := []catalog.Offer{}
				for _, o := range w.Offers {
					if o.VariantID != "mobile-white-24" {
						out = append(out, o)
					}
				}
				w.Offers = out
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			price, stock := int64(10000), 10
			cmd := backoffice.Command{Action: "offer.create", Target: "mobile-sample", Version: 1, Offer: &backoffice.OfferInput{PurchaseCost: pricePtr(7000), ProductID: "mobile-sample", VariantID: "mobile-white-24", StoreID: "s1", Price: &price, Stock: &stock}, IdempotencyKey: "first"}
			if e := s.Execute(ctx, sellerActor(), cmd); e != nil {
				t.Fatal(e)
			}
			w, _ := s.ReadProductWorkspace(ctx, sellerActor(), "mobile-sample")
			if pt == 0 {
				if len(w.OfferRevisions) != 1 || w.OfferRevisions[0].State != "applied" {
					t.Fatal("zero asked for review")
				}
				return
			}
			if len(w.OfferRevisions) != 1 {
				t.Fatal("missing request")
			}
			r := w.OfferRevisions[0]
			for _, o := range w.Offers {
				if o.ID == r.OfferID && o.Price != 0 {
					t.Fatal("initial pending effective price")
				}
			}
			resolved, e := s.ResolveVariant(ctx, sellerActor(), "mobile-sample", selection("سفید", "۲۴ ماهه"))
			if e != nil {
				t.Fatal(e)
			}
			if len(resolved.Offers) != 0 {
				t.Fatal("pending resolved as available")
			}
			buyer := identity.User{ID: "admin", Active: true, Surface: identity.SurfaceCustomer}
			owner := backoffice.CartOwner{Actor: buyer}
			cart, e := s.ReadCart(ctx, owner)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = s.MutateCart(ctx, owner, backoffice.CartMutation{Action: "add", OfferID: "mob-a-black", Quantity: 1, Version: cart.Version}, "available-cart"); e != nil {
				t.Fatal("valid purchase control", e)
			}
			cart, e = s.ReadCart(ctx, owner)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = s.MutateCart(ctx, owner, backoffice.CartMutation{Action: "add", OfferID: r.OfferID, Quantity: 1, Version: cart.Version}, "pending-cart"); e == nil {
				t.Fatal("initial pending offer entered cart")
			}
			for _, v := range []int{11, 12} {
				stock = v
				if e := s.Execute(ctx, sellerActor(), backoffice.Command{Action: "offer.stock.update", Target: r.OfferID, Version: v - 10, Offer: &backoffice.OfferInput{Stock: &stock}, IdempotencyKey: string(rune('a' + v))}); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}
func TestOfferReviewReevaluationScopeAndImmutablePublishedPrice(t *testing.T) {
	s, repo := toleranceService(t, 1000, 200)
	ctx := context.Background()
	a := sellerActor()
	admin := actor(identity.RoleSuperAdmin)
	cmd := toleranceCommand(13000, 0, "pending")
	if e := s.Execute(ctx, a, cmd); e != nil {
		t.Fatal(e)
	}
	view, _ := s.Read(ctx, admin)
	r := view.OfferRevisions[0]
	pendingCosts, _ := repo.Snapshot(ctx)
	if r.PurchaseCost == nil || *r.PurchaseCost != 7000 || pendingCosts.Procurement.Offers[r.OfferID] != 0 {
		t.Fatal("pending purchase cost not visible to reviewer or already applied")
	}
	approve := backoffice.Command{Action: "offer.review.approve", Target: r.ID, Version: r.Version, Value: r.CurrentEvaluation.Fingerprint, Reason: "بررسی قیمت پایه", IdempotencyKey: "approval"}
	if e := s.Execute(ctx, a, approve); !errors.Is(e, backoffice.ErrForbidden) {
		t.Fatal("self review", e)
	}
	b := identity.User{ID: "catalog-seller-b", Surface: identity.SurfaceSeller, Active: true}
	other, _ := s.Read(ctx, b)
	if len(other.OfferRevisions) != 0 {
		t.Fatal("other store request leaked")
	}
	if e := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Offers {
			if w.Offers[i].ID == "mob-b-black" {
				w.Offers[i].Price = 12000
				w.Offers[i].Version++
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e := s.Execute(ctx, admin, approve); !errors.Is(e, backoffice.ErrConflict) {
		t.Fatal("changed reference approved from stale screen", e)
	}
	market, _ := repo.Snapshot(ctx)
	if market.OfferRevisions[0].State != "pending" {
		t.Fatal("market change auto approved")
	}
	settings := backoffice.Command{Action: "settings.seller-offers.set", Version: 1, SellerOfferControls: &backoffice.SellerOfferControls{}, IdempotencyKey: "settings-zero"}
	if e := s.Execute(ctx, a, settings); !errors.Is(e, backoffice.ErrForbidden) {
		t.Fatal(e)
	}
	if e := s.Execute(ctx, admin, settings); e != nil {
		t.Fatal(e)
	}
	state, _ := repo.Snapshot(ctx)
	if state.OfferRevisions[0].State != "pending" {
		t.Fatal("settings auto approved")
	}
	if state.Audit[len(state.Audit)-1].Before["price_tolerance_bps"] != "1000" {
		t.Fatal("missing setting history")
	}
	if e := s.Execute(ctx, admin, approve); !errors.Is(e, backoffice.ErrConflict) {
		t.Fatal("stale evaluation approved", e)
	}
	view, _ = s.Read(ctx, admin)
	r = view.OfferRevisions[0]
	approve.Value = r.CurrentEvaluation.Fingerprint
	for range 2 {
		if e := s.Execute(ctx, admin, approve); e != nil {
			t.Fatal(e)
		}
	}
	state, _ = repo.Snapshot(ctx)
	if state.OfferRevisions[0].ApprovedEvaluation == nil || state.OfferRevisions[0].State != "approved" {
		t.Fatal("missing review")
	}
	if state.Procurement.Offers[r.OfferID] != 7000 || len(state.Procurement.OfferHistory[r.OfferID]) != 1 || state.Procurement.OfferHistory[r.OfferID][0].Approver != admin.ID {
		t.Fatal("purchase cost must apply with the reviewed price exactly once")
	}
	for _, o := range state.Offers {
		if o.ID == "mob-a-black" && o.Price != 13000 {
			t.Fatal(o)
		}
	}
	// Settings and market changes never rewrite the published price or historical order snapshots.
	settings.Version = 2
	settings.SellerOfferControls.PriceToleranceBPS = 1
	settings.IdempotencyKey = "tighten"
	if e := s.Execute(ctx, admin, settings); e != nil {
		t.Fatal(e)
	}
	after, _ := repo.Snapshot(ctx)
	for _, o := range after.Offers {
		if o.ID == "mob-a-black" && o.Price != 13000 {
			t.Fatal(o)
		}
	}
	if after.Orders[0].Items[0].UnitPrice != state.Orders[0].Items[0].UnitPrice {
		t.Fatal("order rewritten")
	}
}

func TestOfferReviewRejectResubmitConflictAndRevocation(t *testing.T) {
	s, repo := toleranceService(t, 1000, 200)
	ctx := context.Background()
	admin := actor(identity.RoleSuperAdmin)
	if e := s.Execute(ctx, sellerActor(), toleranceCommand(13000, 0, "first")); e != nil {
		t.Fatal(e)
	}
	w, _ := s.Read(ctx, admin)
	r := w.OfferRevisions[0]
	reject := backoffice.Command{Action: "offer.review.reject", Target: r.ID, Version: r.Version, IdempotencyKey: "reject"}
	if e := s.Execute(ctx, admin, reject); !errors.Is(e, backoffice.ErrInvalid) {
		t.Fatal("missing reason", e)
	}
	reject.Reason = "قیمت اصلاح شود"
	for range 2 {
		if e := s.Execute(ctx, admin, reject); e != nil {
			t.Fatal(e)
		}
	}
	cmd := toleranceCommand(14000, 0, "resubmit")
	cmd.Version = 2
	if e := s.Execute(ctx, sellerActor(), cmd); e != nil {
		t.Fatal(e)
	}
	stock := 15
	if e := s.Execute(ctx, sellerActor(), backoffice.Command{Action: "offer.stock.update", Target: cmd.Target, Version: 3, Offer: &backoffice.OfferInput{Stock: &stock}, IdempotencyKey: "stock"}); e != nil {
		t.Fatal(e)
	}
	w, _ = s.Read(ctx, admin)
	r = w.OfferRevisions[1]
	if !r.Stale {
		t.Fatal("missing stale indication")
	}
	approve := backoffice.Command{Action: "offer.review.approve", Target: r.ID, Version: r.Version, Value: r.CurrentEvaluation.Fingerprint, Reason: "بررسی", IdempotencyKey: "stale-approval"}
	if e := s.Execute(ctx, admin, approve); !errors.Is(e, backoffice.ErrConflict) {
		t.Fatal("concurrent stock ignored", e)
	}
	cmd.Version = 4
	cmd.IdempotencyKey = "new-current"
	if e := s.Execute(ctx, sellerActor(), cmd); e != nil {
		t.Fatal(e)
	}
	w, _ = s.Read(ctx, admin)
	if w.OfferRevisions[1].State != "superseded" {
		t.Fatal("older pending request remains")
	}
	r = w.OfferRevisions[2]
	approve.Target, approve.Value, approve.IdempotencyKey = r.ID, r.CurrentEvaluation.Fingerprint, "revoked-approval"
	if e := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Stores {
			if w.Stores[i].ID == "s1" {
				w.Stores[i].Active = false
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e := s.Execute(ctx, admin, approve); !errors.Is(e, backoffice.ErrForbidden) {
		t.Fatal("inactive store approved", e)
	}
}

func TestSellerOfferFractionalMeanDoesNotRoundIntoBoundary(t *testing.T) {
	s, repo := toleranceService(t, 1000, 0)
	ctx := context.Background()
	if e := repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Offers = append(w.Offers, catalog.Offer{ID: "fractional-reference", ProductID: "mobile-sample", VariantID: "mobile-black-18", StoreID: "s4", Price: 10001, Stock: 2, Version: 1})
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e := s.Execute(ctx, sellerActor(), toleranceCommand(9000, 0, "fractional")); e != nil {
		t.Fatal(e)
	}
	w, _ := repo.Snapshot(ctx)
	r := w.OfferRevisions[0]
	if r.State != "pending" || r.Evaluation.ReferenceSum != "20001" || r.Evaluation.ReferenceCount != 2 {
		t.Fatal("fractional lower bound was rounded down", r)
	}
}
