package backoffice_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func TestSellerCatalogNewProductsReviewAndScope(t *testing.T) {
	s, repo := testService()
	ctx := context.Background()
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Categories {
			w.Categories[i].Published = true
		}
		w.Categories = append(w.Categories, catalog.Category{ID: "mobile-child", ParentID: "mobile", Name: "زیرشاخه آزمون", Published: true, Version: 1})
		for i := range w.Stores {
			if w.Stores[i].ID == "s1" {
				w.Stores[i].Eligibility = &store.Eligibility{CategoryMode: "selected", AllowedCategories: []string{"mobile"}, Methods: []store.SalePermission{{MethodID: "cash"}}}
			}
			if w.Stores[i].ID == "s2" {
				w.Stores[i].Eligibility = &store.Eligibility{CategoryMode: "selected", AllowedCategories: []string{"c2"}, Methods: []store.SalePermission{{MethodID: "cash"}}}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a := sellerActor()
	b := identity.User{ID: "catalog-seller-b", Surface: identity.SurfaceSeller, Active: true}
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		seller, other   identity.User
		store, category string
	}{{a, b, "s1", "mobile-child"}, {b, a, "s2", "c2"}} {
		for n := 0; n < 3; n++ {
			name := fmt.Sprintf("محصول پیشنهادی %s %d", tc.store, n)
			in := &backoffice.CatalogInput{Name: name, CategoryID: tc.category, Model: "shared"}
			cmd := backoffice.Command{Action: "product.request.create", StoreID: tc.store, Catalog: in, IdempotencyKey: name}
			if err := s.Execute(ctx, tc.seller, cmd); err != nil {
				t.Fatal(err)
			}
			if err := s.Execute(ctx, tc.seller, cmd); err != nil {
				t.Fatal("idempotent create", err)
			}
			state, _ := repo.Snapshot(ctx)
			var p catalog.Product
			count := 0
			for _, x := range state.Products {
				if x.Name == name {
					p = x
					count++
				}
			}
			if count != 1 || p.Status != "draft" || p.Model != "shared" {
				t.Fatal("draft/duplicate", p, count)
			}
			if _, err := s.ReadProductWorkspace(ctx, tc.other, p.ID); !errors.Is(err, backoffice.ErrForbidden) {
				t.Fatal("other seller saw draft", err)
			}
			otherView, err := s.Read(ctx, tc.other)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range otherView.Products {
				if x.ID == p.ID {
					t.Fatal("workspace leaked proposal")
				}
			}
			if err := s.SetCatalogIcon(ctx, tc.other, "product", p.ID, p.Version, "other-media-"+name, photo.Bytes()); !errors.Is(err, backoffice.ErrForbidden) {
				t.Fatal("other seller changed photo", err)
			}
			if err := s.SetCatalogIcon(ctx, tc.seller, "product", p.ID, p.Version, "photo-"+name, photo.Bytes()); err != nil {
				t.Fatal(err)
			}
			w, err := s.ReadProductWorkspace(ctx, tc.seller, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(w.Permissions.CreateOfferStores) != 0 {
				t.Fatal("pending product allows offer")
			}
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.content.submit", Target: p.ID, Version: w.Product.Version, Catalog: in, IdempotencyKey: "submit-" + name}); err != nil {
				t.Fatal(err)
			}
			w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.content.submit", Target: p.ID, Version: w.Product.Version - 1, Catalog: in, IdempotencyKey: "submit-" + name}); err != nil {
				t.Fatal("submission retry", err)
			}
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.request.save", Target: p.ID, Version: w.Product.Version, Catalog: in, IdempotencyKey: "pending-rewrite-" + name}); !errors.Is(err, backoffice.ErrConflict) {
				t.Fatal("pending request was rewritten", err)
			}
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.content.approve", Target: p.ID, Version: w.Product.Version, IdempotencyKey: "self-approve-" + name}); !errors.Is(err, backoffice.ErrForbidden) {
				t.Fatal("seller self approved", err)
			}
			if n == 2 {
				cancel := backoffice.Command{Action: "product.request.cancel", Target: p.ID, Version: w.Product.Version, IdempotencyKey: "withdraw-" + name}
				if err := s.Execute(ctx, tc.other, cancel); !errors.Is(err, backoffice.ErrForbidden) {
					t.Fatal("other seller withdrew this request", err)
				}
				if err := s.Execute(ctx, tc.seller, cancel); err != nil {
					t.Fatal(err)
				}
				w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
				if w.Product.Status != "draft" {
					t.Fatalf("pending request did not return to draft: %s", w.Product.Status)
				}
				cancel.Version, cancel.IdempotencyKey = w.Product.Version, "cancel-draft-"+name
				if err := s.Execute(ctx, tc.seller, cancel); err != nil {
					t.Fatal(err)
				}
				w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
				if w.Product.Status != "withdrawn" || w.Permissions.EditContent {
					t.Fatalf("cancelled draft can still be edited: %+v", w.Product)
				}
				continue
			}
			if n == 0 {
				if err := s.Execute(ctx, actor(identity.RoleOperations), backoffice.Command{Action: "product.content.reject", Target: p.ID, Version: w.Product.Version, Reason: "اصلاح نام", IdempotencyKey: "reject-" + name}); err != nil {
					t.Fatal(err)
				}
				w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
				if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.request.save", Target: p.ID, Version: w.Product.Version, Catalog: in, IdempotencyKey: "draft-again-" + name}); err != nil {
					t.Fatal(err)
				}
				w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
				if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.content.submit", Target: p.ID, Version: w.Product.Version, Catalog: in, IdempotencyKey: "resubmit-" + name}); err != nil {
					t.Fatal(err)
				}
				w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
			}
			if err := s.Execute(ctx, actor(identity.RoleOperations), backoffice.Command{Action: "product.content.approve", Target: p.ID, Version: w.Product.Version, IdempotencyKey: "approve-" + name}); err != nil {
				t.Fatal(err)
			}
			w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
			if w.Product.Status != "published" || w.Permissions.EditContent {
				t.Fatal("shared publication permission", w.Permissions)
			}
			beforeVariants := len(w.Variants)
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "variant.request.create", Target: p.ID, StoreID: tc.store, Version: w.Product.VariantVersion, Value: "submit", Variant: &backoffice.VariantInput{ProductID: p.ID, Values: []catalog.AttributeValue{}}, IdempotencyKey: "new-variant-" + name}); err != nil {
				t.Fatal("new product variant request", err)
			}
			w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
			r := w.VariantRequests[0]
			if len(w.Variants) != beforeVariants {
				t.Fatal("unapproved variant became available")
			}
			if err := s.Execute(ctx, actor(identity.RoleOperations), backoffice.Command{Action: "variant.request.approve", Target: r.ID, Version: r.Version, IdempotencyKey: "new-variant-approval-" + name}); err != nil {
				t.Fatal("new product variant approval", err)
			}
			w, _ = s.ReadProductWorkspace(ctx, tc.seller, p.ID)
			price, stock := int64(1000000), 10
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "offer.create", Target: p.ID, Version: w.Product.VariantVersion, Offer: &backoffice.OfferInput{PurchaseCost: pricePtr(7000), ProductID: p.ID, VariantID: w.Variants[0].ID, StoreID: tc.store, Price: &price, Stock: &stock}, IdempotencyKey: "new-offer-" + name}); err != nil {
				t.Fatal("approved product/variant offer", err)
			}
			if err := s.Execute(ctx, tc.seller, backoffice.Command{Action: "product.content.submit", Target: p.ID, Version: w.Product.Version, Catalog: in, IdempotencyKey: "edit-shared-" + name}); !errors.Is(err, backoffice.ErrForbidden) {
				t.Fatal("shared direct content edit", err)
			}
		}
	}
	if err := s.Execute(ctx, a, backoffice.Command{Action: "product.request.create", StoreID: "s2", Catalog: &backoffice.CatalogInput{Name: "غیرمجاز", CategoryID: "c2"}, IdempotencyKey: "wrong-store"}); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal(err)
	}
	if err := s.Execute(ctx, a, backoffice.Command{Action: "product.request.create", StoreID: "s1", Catalog: &backoffice.CatalogInput{Name: "غیرمجاز", CategoryID: "c2"}, IdempotencyKey: "wrong-category"}); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal(err)
	}
	view, _ := s.Read(ctx, a)
	for _, p := range view.Products {
		if p.CategoryID == "c2" {
			t.Fatal("outside category in seller catalog")
		}
	}
}

func TestSellerVariantProposalsStayPrivateAndResolveDuplicates(t *testing.T) {
	s, repo := testService()
	ctx := context.Background()
	a := sellerActor()
	b := identity.User{ID: "catalog-seller-b", Surface: identity.SurfaceSeller, Active: true}
	request := backoffice.Command{Action: "variant.request.create", Target: "mobile-sample", StoreID: "s1", Version: 1, Value: "draft", Variant: &backoffice.VariantInput{ProductID: "mobile-sample", Values: selection("آبی", "۱۸ ماهه")}, IdempotencyKey: "draft-variant"}
	if err := s.Execute(ctx, a, request); err != nil {
		t.Fatal(err)
	}
	w, _ := repo.Snapshot(ctx)
	r := w.VariantRequests[0]
	before := len(w.Variants)
	if err := s.Execute(ctx, b, backoffice.Command{Action: "variant.request.submit", Target: r.ID, Version: 1, IdempotencyKey: "other-submit"}); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("other request", err)
	}
	for _, action := range []string{"variant.request.approve", "variant.request.reject"} {
		if err := s.Execute(ctx, a, backoffice.Command{Action: action, Target: r.ID, Version: 1, Reason: "رد", IdempotencyKey: action}); !errors.Is(err, backoffice.ErrForbidden) {
			t.Fatal("self review", err)
		}
	}
	if err := s.Execute(ctx, a, backoffice.Command{Action: "variant.request.submit", Target: r.ID, Version: 1, IdempotencyKey: "submit"}); err != nil {
		t.Fatal(err)
	}
	w, _ = repo.Snapshot(ctx)
	if len(w.Variants) != before {
		t.Fatal("pending variant leaked into purchasable definitions")
	}
	bw, _ := s.ReadProductWorkspace(ctx, b, "mobile-sample")
	if len(bw.VariantRequests) != 0 {
		t.Fatal("proposal leaked to another seller")
	}
	if err := s.Execute(ctx, actor(identity.RoleOperations), backoffice.Command{Action: "variant.request.reject", Target: r.ID, Version: 2, Reason: "اصلاح ترکیب", IdempotencyKey: "reject"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Execute(ctx, a, backoffice.Command{Action: "variant.request.submit", Target: r.ID, Version: 3, Variant: request.Variant, IdempotencyKey: "resubmit"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Execute(ctx, actor(identity.RoleOperations), backoffice.Command{Action: "variant.request.approve", Target: r.ID, Version: 4, IdempotencyKey: "approve"}); err != nil {
		t.Fatal(err)
	}
	w, _ = repo.Snapshot(ctx)
	if len(w.Variants) != before+1 || w.VariantRequests[0].VariantID == "" {
		t.Fatal("variant not approved")
	}
	request.Version = 2
	request.Value = "submit"
	request.IdempotencyKey = "duplicate-request"
	if err := s.Execute(ctx, a, request); err != nil {
		t.Fatal(err)
	}
	w, _ = repo.Snapshot(ctx)
	r = w.VariantRequests[1]
	if err := s.Execute(ctx, actor(identity.RoleOperations), backoffice.Command{Action: "variant.request.approve", Target: r.ID, Version: 1, IdempotencyKey: "approve-duplicate"}); err != nil {
		t.Fatal(err)
	}
	w, _ = repo.Snapshot(ctx)
	if len(w.Variants) != before+1 || w.VariantRequests[1].VariantID != w.VariantRequests[0].VariantID {
		t.Fatal("duplicate variant identity")
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { w.Access.Grants = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	request.IdempotencyKey = "after-revoke"
	if err := s.Execute(ctx, a, request); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("revoked seller can propose", err)
	}
}

func TestWarrantyRequestRequiresAuthorizedStoreAndReview(t *testing.T) {
	s, repo := testService()
	ctx := context.Background()
	seller := sellerActor()
	other := identity.User{ID: "catalog-seller-b", Surface: identity.SurfaceSeller, Active: true}
	admin := actor(identity.RoleOperations)
	admin.Surface = identity.SurfaceBackoffice
	create := backoffice.Command{Action: "warranty.request.create", Target: "mobile-sample", StoreID: "s1", WarrantyAttributeID: backoffice.PublicReference("a", "warranty"), Name: "شرکت آزمون ۱۲ ماه", IdempotencyKey: "warranty-create"}
	if err := s.Execute(ctx, other, create); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("out-of-scope warranty request: %v", err)
	}
	if err := s.Execute(ctx, seller, create); err != nil {
		t.Fatal(err)
	}
	w, _ := s.ReadProductWorkspace(ctx, seller, "mobile-sample")
	if len(w.WarrantyRequests) != 1 || w.WarrantyRequests[0].State != "pending" {
		t.Fatal(w.WarrantyRequests)
	}
	for _, a := range w.Axes {
		for _, option := range a.Options {
			if option == create.Name {
				t.Fatal("unreviewed warranty became selectable")
			}
		}
	}
	foreign, _ := s.ReadProductWorkspace(ctx, other, "mobile-sample")
	if len(foreign.WarrantyRequests) != 0 {
		t.Fatal("another store's request was visible")
	}
	r := w.WarrantyRequests[0]
	approve := backoffice.Command{Action: "warranty.request.approve", Target: r.ID, Version: r.Version, Reason: "گارانتی ۱۲ ماه آزمون", IdempotencyKey: "warranty-approve"}
	if err := s.Execute(ctx, seller, approve); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("seller approved own warranty: %v", err)
	}
	if err := s.Execute(ctx, admin, approve); err != nil {
		t.Fatal(err)
	}
	state, _ := repo.Snapshot(ctx)
	if state.WarrantyRequests[0].State != "approved" || state.WarrantyRequests[0].ReviewedBy != admin.ID {
		t.Fatal(state.WarrantyRequests)
	}
	found := false
	for _, a := range state.Attributes {
		for _, group := range a.Groups {
			if group.Name == approve.Reason && len(group.Values) == 1 && group.Values[0] == create.Name {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("review did not add and map the requested option")
	}
}
