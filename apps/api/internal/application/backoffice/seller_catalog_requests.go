package backoffice

import (
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// A proposal is private until reviewed. Pending variants never enter Variants,
// so every existing purchase/resolution path continues to see approved variants only.
type VariantRequest struct {
	ID          string                   `json:"id"`
	ProductID   string                   `json:"product_id"`
	StoreID     string                   `json:"store_id"`
	State       string                   `json:"state"`
	Values      []catalog.AttributeValue `json:"values"`
	VariantID   string                   `json:"variant_id,omitempty"`
	Version     int                      `json:"version"`
	SubmittedBy string                   `json:"submitted_by"`
	SubmittedAt time.Time                `json:"submitted_at"`
	ReviewedBy  string                   `json:"reviewed_by,omitempty"`
	ReviewedAt  *time.Time               `json:"reviewed_at,omitempty"`
	Reason      string                   `json:"reason,omitempty"`
}

func isCatalogRequestAction(action string) bool {
	return action == "product.request.create" || action == "product.request.save" || action == "product.request.cancel" || action == "product.request.link" || strings.HasPrefix(action, "variant.request.")
}

func canRequestCatalog(w Workspace, a identity.User, storeID, category string) bool {
	validCategory := false
	for _, c := range w.Categories {
		if c.ID == category && !c.Archived {
			validCategory = true
		}
	}
	if !validCategory {
		return false
	}
	for _, st := range w.Stores {
		if st.ID == storeID && st.Active && StoreAllowsCategory(w, st, category) {
			return hasContentStoreAccess(w, a, storeID) || canStore(w, a, storeID, "create")
		}
	}
	return false
}

func sellerCatalogCategory(w Workspace, a identity.User, category string) bool {
	for _, st := range w.Stores {
		if st.Active && StoreAllowsCategory(w, st, category) && (canStore(w, a, st.ID, "read") || hasContentStoreAccess(w, a, st.ID)) {
			return true
		}
	}
	return false
}

func sellerRequestEditable(w Workspace, a identity.User, p catalog.Product) bool {
	return p.RequestStoreID != "" && p.Status != "published" && p.Status != "withdrawn" && p.LinkedProductID == "" && canRequestCatalog(w, a, p.RequestStoreID, p.CategoryID)
}

func authorizeCatalogRequest(w Workspace, a identity.User, c Command) error {
	if c.Action == "product.request.link" || c.Action == "variant.request.approve" || c.Action == "variant.request.reject" {
		if a.Surface != identity.SurfaceBackoffice || !allowsAction(a, "product.content.review") {
			return ErrForbidden
		}
		return nil
	}
	if a.Surface != identity.SurfaceSeller {
		return ErrForbidden
	}
	if c.Action == "product.request.save" {
		return authorizeContentSubmission(w, a, c.Target)
	}
	if c.Action == "product.request.cancel" {
		p, err := findProduct(&w, c.Target)
		if err != nil || p.RequestStoreID == "" || !canRequestCatalog(w, a, p.RequestStoreID, p.CategoryID) {
			return ErrForbidden
		}
		return nil
	}
	if c.Action == "product.request.create" {
		if c.Catalog == nil {
			return ErrInvalid
		}
		if !canRequestCatalog(w, a, c.StoreID, c.Catalog.CategoryID) {
			return ErrForbidden
		}
		return nil
	}
	productID := c.Target
	storeID := c.StoreID
	if c.Action != "variant.request.create" {
		found := false
		for _, r := range w.VariantRequests {
			if r.ID == c.Target {
				productID, storeID, found = r.ProductID, r.StoreID, true
				break
			}
		}
		if !found {
			return ErrForbidden
		}
	}
	p, err := findProduct(&w, productID)
	if err != nil || !visibleProduct(w, a, *p) || !canRequestCatalog(w, a, storeID, p.CategoryID) {
		return ErrForbidden
	}
	return nil
}

func applyCatalogRequest(w *Workspace, a identity.User, c Command, id string, now time.Time) error {
	switch c.Action {
	case "product.request.cancel":
		p, err := findProduct(w, c.Target)
		if err != nil {
			return err
		}
		if p.Version != c.Version || p.RequestStoreID == "" || p.LinkedProductID != "" ||
			(p.Status != "draft" && p.Status != "pending" && p.Status != "rejected") {
			return ErrConflict
		}
		if p.Status == "pending" {
			p.Status = "draft"
			if p.ContentRevision != nil {
				p.ContentRevision.State = "draft"
			}
		} else {
			p.Status = "withdrawn"
			if p.ContentRevision != nil {
				p.ContentRevision.State = "withdrawn"
			}
		}
		p.Version++
		return nil
	case "product.request.save":
		p, err := findProduct(w, c.Target)
		if err != nil {
			return err
		}
		if p.RequestStoreID == "" || p.Status == "published" || p.Status == "withdrawn" || p.LinkedProductID != "" {
			return ErrForbidden
		}
		if err := submitProductContent(w, c, id, a.ID, now); err != nil {
			return err
		}
		p.Status = "draft"
		p.ContentRevision.State = "draft"
		candidate := contentCandidate(*p, *p.ContentRevision)
		*p = candidate
		return nil
	case "product.request.create":
		if c.Catalog == nil || c.Catalog.Model != "" && c.Catalog.Model != "shared" || c.Catalog.OwnerStoreID != "" || c.Catalog.Active != nil || c.Catalog.Published {
			return ErrInvalid
		}
		c.Action = "catalog.product.create"
		if err := applyHomeCatalog(w, c, id, now); err != nil {
			return err
		}
		p, _ := findProduct(w, id)
		p.RequestStoreID = c.StoreID
		return nil
	case "product.request.link":
		p, err := findProduct(w, c.Target)
		if err != nil {
			return err
		}
		if p.Version != c.Version || p.RequestStoreID == "" || p.Status == "published" || p.Status == "withdrawn" || p.LinkedProductID != "" {
			return ErrConflict
		}
		dest, err := findProduct(w, c.Value)
		if err != nil || dest.ID == p.ID || dest.Model != "shared" || dest.Status != "published" || dest.CategoryID != p.CategoryID {
			return ErrInvalid
		}
		if strings.TrimSpace(c.Reason) == "" {
			return ErrInvalid
		}
		p.LinkedProductID, p.Status = dest.ID, "linked"
		if p.ContentRevision != nil {
			p.ContentRevision.State, p.ContentRevision.Reason = "linked", c.Reason
			p.ContentRevision.ReviewedBy, p.ContentRevision.ReviewedAt = a.ID, &now
		}
		p.Version++
		return nil
	case "variant.request.create":
		p, err := findProduct(w, c.Target)
		if err != nil {
			return err
		}
		if c.Variant == nil || c.Variant.ProductID != p.ID || c.Version != p.VariantVersion || p.LinkedProductID != "" || p.Status == "withdrawn" {
			return ErrConflict
		}
		if _, err := canonicalSelection(productAxes(*w, *p), c.Variant.Values); err != nil {
			return err
		}
		state := "draft"
		if c.Value == "submit" {
			state = "pending"
		} else if c.Value != "" && c.Value != "draft" {
			return ErrInvalid
		}
		w.VariantRequests = append(w.VariantRequests, VariantRequest{ID: id, ProductID: p.ID, StoreID: c.StoreID, State: state, Values: append([]catalog.AttributeValue{}, c.Variant.Values...), Version: 1, SubmittedBy: a.ID, SubmittedAt: now})
		return nil
	}
	for i := range w.VariantRequests {
		r := &w.VariantRequests[i]
		if r.ID != c.Target {
			continue
		}
		if r.Version != c.Version {
			return ErrConflict
		}
		p, err := findProduct(w, r.ProductID)
		if err != nil {
			return err
		}
		switch c.Action {
		case "variant.request.cancel":
			switch r.State {
			case "pending":
				r.State = "draft"
			case "draft", "rejected":
				r.State = "withdrawn"
			default:
				return ErrConflict
			}
		case "variant.request.submit":
			if r.State != "draft" && r.State != "rejected" {
				return ErrConflict
			}
			if c.Variant != nil {
				if c.Variant.ProductID != p.ID {
					return ErrInvalid
				}
				r.Values = append([]catalog.AttributeValue{}, c.Variant.Values...)
			}
			if _, err := canonicalSelection(productAxes(*w, *p), r.Values); err != nil {
				return err
			}
			r.State, r.Reason, r.SubmittedAt, r.SubmittedBy = "pending", "", now, a.ID
		case "variant.request.reject":
			if r.State != "pending" {
				return ErrConflict
			}
			if strings.TrimSpace(c.Reason) == "" {
				return ErrInvalid
			}
			r.State, r.Reason, r.ReviewedAt, r.ReviewedBy = "rejected", c.Reason, &now, a.ID
		case "variant.request.approve":
			if r.State != "pending" || p.LinkedProductID != "" {
				return ErrConflict
			}
			key, err := canonicalSelection(productAxes(*w, *p), r.Values)
			if err != nil {
				return err
			}
			resolved := ""
			for _, v := range w.Variants {
				if v.ProductID == p.ID {
					k, err := canonicalSelection(productAxes(*w, *p), v.Values)
					if err == nil && k == key {
						resolved = v.ID
						break
					}
				}
			}
			if resolved == "" {
				resolved = id
				w.Variants = append(w.Variants, catalog.Variant{ID: id, ProductID: p.ID, SKU: variantCode(w, id), Values: append([]catalog.AttributeValue{}, r.Values...), Version: 1})
				p.VariantVersion++
			}
			r.State, r.VariantID, r.Reason, r.ReviewedAt, r.ReviewedBy = "approved", resolved, c.Reason, &now, a.ID
		default:
			return ErrInvalid
		}
		r.Version++
		return nil
	}
	return ErrNotFound
}

func categoryOf(w Workspace, id string) string {
	for _, p := range w.Products {
		if p.ID == id {
			return p.CategoryID
		}
	}
	return ""
}
