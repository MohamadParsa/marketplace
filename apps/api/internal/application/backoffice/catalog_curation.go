package backoffice

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/customer"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

type CatalogCurationPlan struct {
	AdminPhone     string
	DefaultStoreID string
	DefaultName    string
	Sellers        []CatalogCurationSeller
	KeepRoots      []string
	Groups         []CatalogCurationGroup
	Expected       CatalogCurationCounts
}

type CatalogCurationSeller struct {
	UserID, Phone, Name, StoreID, StoreName string
	DeniedCategories                        []string
}

type CatalogCurationGroup struct {
	ID, Name string
	Children []string
}

type CatalogCurationCounts struct {
	Categories, Products, Stores, Orders, Purchases int
}

type CatalogCurationResult struct {
	Before, After                                                                   CatalogCurationCounts
	Offers, Variants, Brands, Attributes, RemovedDuplicateOffers, RemovedMediaCount int
	RemovedCategories, RemovedProducts, RemovedStores, RemovedMedia                 []string `json:"-"`
	removedRecords                                                                  []string
}

func CurationCounts(w Workspace) CatalogCurationCounts {
	c := CatalogCurationCounts{Categories: len(w.Categories), Products: len(w.Products), Stores: len(w.Stores), Orders: len(w.Orders)}
	if w.Commerce != nil {
		c.Purchases = len(w.Commerce.Purchases)
	}
	return c
}

// CurateCatalog builds the replacement live workspace. Both the preview and
// commit use this transformation, so the operator approves the same rules.
func CurateCatalog(w *Workspace, plan CatalogCurationPlan, now time.Time) (CatalogCurationResult, error) {
	out := CatalogCurationResult{Before: CurationCounts(*w)}
	if out.Before != plan.Expected {
		return out, fmt.Errorf("catalog or order totals changed: %+v", out.Before)
	}
	if w.Commerce == nil || w.Commerce.PurchasePolicy == nil || w.Commerce.PurchasePolicy.Mode != "closed" || w.Access == nil {
		return out, fmt.Errorf("catalog curation requires a closed purchase policy and a live access directory")
	}
	admin := slices.IndexFunc(w.Users, func(u User) bool { return u.Phone == plan.AdminPhone && u.Active && u.Role == identity.RoleSuperAdmin })
	if admin < 0 || plan.DefaultStoreID == "" || plan.DefaultName == "" {
		return out, fmt.Errorf("active administrator and default store identity are required")
	}
	if err := removableOrderState(*w); err != nil {
		return out, err
	}
	if len(plan.KeepRoots) == 0 || len(plan.KeepRoots) > len(w.Categories) {
		return out, fmt.Errorf("missing category roots")
	}
	mediaBefore := curationMedia(*w)
	keepCategories, err := curateCategories(w, plan, &out)
	if err != nil {
		return out, err
	}
	keepers, err := curateStores(w, plan, w.Users[admin].ID, keepCategories, &out)
	if err != nil {
		return out, err
	}
	products, offerMap := curateItems(w, plan.DefaultStoreID, keepCategories, &out)
	curateDependentData(w, keepCategories, products, offerMap, keepers, now)
	mediaAfter := curationMedia(*w)
	for id := range mediaBefore {
		if !mediaAfter[id] {
			out.RemovedMedia = append(out.RemovedMedia, id)
		}
	}
	removedMedia := curationSet(out.RemovedMedia)
	w.IconMedia = retain(w.IconMedia, func(item catalog.IconMedia) bool { return !removedMedia[item.ID] })
	removeCatalogRecords(w, out, offerMap)
	w.Users[admin].Version++
	w.Audit = append(w.Audit, Audit{ID: "catalog-curation-" + now.Format("20060102T150405.999999999Z"), Actor: w.Users[admin].ID, Action: "catalog.curate", Target: plan.DefaultStoreID, At: now})
	out.After = CurationCounts(*w)
	out.Offers, out.Variants, out.Attributes, out.Brands = len(w.Offers), len(w.Variants), len(w.Attributes), len(w.Brands)
	out.RemovedMediaCount = len(out.RemovedMedia)
	return out, nil
}

func removableOrderState(w Workspace) error {
	c := w.Commerce
	for _, d := range c.Deposits {
		if d.PurchaseID != "" {
			return fmt.Errorf("order-linked deposit requires a financial reconciliation")
		}
	}
	if len(c.PaymentAttempts)+len(c.OrderRefunds)+len(c.Refunds) != 0 {
		return fmt.Errorf("payment or refund history requires a financial reconciliation")
	}
	if len(w.Cases)+len(w.Assignments)+len(w.Transfers)+len(w.Ledger) != 0 {
		return fmt.Errorf("operational or financial history requires a separate cleanup plan")
	}
	return nil
}

func curateCategories(w *Workspace, plan CatalogCurationPlan, out *CatalogCurationResult) (map[string]bool, error) {
	byID := make(map[string]*catalog.Category, len(w.Categories))
	for i := range w.Categories {
		byID[w.Categories[i].ID] = &w.Categories[i]
	}
	for _, group := range plan.Groups {
		parent := byID[group.ID]
		if parent == nil || parent.ParentID != "" || strings.TrimSpace(group.Name) == "" {
			return nil, fmt.Errorf("invalid catalog group %q", group.ID)
		}
		parent.Name = group.Name
		parent.Version++
		for _, id := range group.Children {
			child := byID[id]
			if child == nil || child == parent || child.ParentID != "" {
				return nil, fmt.Errorf("invalid category move %q", id)
			}
			child.ParentID = group.ID
			child.Version++
		}
	}
	kept := curationSet(plan.KeepRoots)
	for id := range kept {
		c := byID[id]
		if c == nil || c.ParentID != "" || c.Archived || !c.Published {
			return nil, fmt.Errorf("expected published root %q", id)
		}
	}
	for progress := true; progress; {
		progress = false
		for _, c := range w.Categories {
			if kept[c.ParentID] && !kept[c.ID] {
				kept[c.ID], progress = true, true
			}
		}
	}
	w.Categories = retain(w.Categories, func(c catalog.Category) bool {
		if !kept[c.ID] {
			out.RemovedCategories = append(out.RemovedCategories, c.ID)
		}
		return kept[c.ID]
	})
	return kept, nil
}

func curateStores(w *Workspace, plan CatalogCurationPlan, admin string, categories map[string]bool, out *CatalogCurationResult) (map[string]bool, error) {
	const ownerRole = "cherriva-default-store-owner"
	const sellerRoleName = "فروشنده کاتالوگ"
	const newSellerRole = "cherriva-catalog-seller"
	permissions := []string{"offers.create", "offers.price.write", "offers.read", "products.content.write", "stock.write"}
	sellerRole := newSellerRole
	hasSellerRole := false
	for _, role := range w.Access.Roles {
		if role.ID == ownerRole {
			return nil, fmt.Errorf("default store role already exists")
		}
		if role.Scope == identity.ScopeStore && role.Name == sellerRoleName {
			if !slices.Equal(sortedCurationStrings(role.Permissions), permissions) {
				return nil, fmt.Errorf("existing seller role has different permissions")
			}
			sellerRole, hasSellerRole = role.ID, true
		}
	}
	if !hasSellerRole && len(plan.Sellers) != 0 {
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: sellerRole, Name: sellerRoleName, Scope: identity.ScopeStore, Permissions: permissions, Version: 1})
	}
	activeMethods := make([]store.SalePermission, 0, len(salesSettings(*w).Methods))
	for _, method := range salesSettings(*w).Methods {
		if method.Active {
			activeMethods = append(activeMethods, store.SalePermission{MethodID: method.ID})
		}
	}
	kept := map[string]bool{plan.DefaultStoreID: true}
	if len(plan.Sellers) != 0 && len(activeMethods) == 0 {
		return nil, fmt.Errorf("seller stores require an active sale method")
	}
	storeNames := map[string]bool{plan.DefaultName: true}
	phones := map[string]bool{plan.AdminPhone: true}
	for _, s := range plan.Sellers {
		if s.UserID == "" || s.Name == "" || s.StoreID == "" || s.StoreName == "" || !accountPhone.MatchString(s.Phone) || kept[s.StoreID] || storeNames[s.StoreName] || phones[s.Phone] {
			return nil, fmt.Errorf("invalid or duplicate seller account in curation plan")
		}
		kept[s.StoreID], storeNames[s.StoreName], phones[s.Phone] = true, true, true
		for _, id := range s.DeniedCategories {
			if !categories[id] {
				return nil, fmt.Errorf("seller exclusion is outside the retained catalog")
			}
		}
	}
	for _, st := range w.Stores {
		if kept[st.ID] || storeNames[st.Name] {
			return nil, fmt.Errorf("a destination store already exists")
		}
		out.RemovedStores = append(out.RemovedStores, st.ID)
	}
	if len(out.RemovedStores) == 0 {
		return nil, fmt.Errorf("expected legacy stores to consolidate")
	}
	w.Stores = []store.Store{{ID: plan.DefaultStoreID, Name: plan.DefaultName, Owner: admin, Model: "shared", Active: true, Version: 1}}
	w.StoreMemberships = retain(w.StoreMemberships, func(m identity.StoreMembership) bool { return kept[m.StoreID] })
	w.Access.Grants = retain(w.Access.Grants, func(g identity.RoleGrant) bool { return g.StoreID == "" || kept[g.StoreID] })
	w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: ownerRole, Name: "مدیر فروشگاه چریوا", Scope: identity.ScopeStore, Permissions: permissionRegistry()[identity.ScopeStore], Version: 1})
	w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: admin, StoreID: plan.DefaultStoreID})
	w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: admin, RoleID: ownerRole, StoreID: plan.DefaultStoreID})
	for _, s := range plan.Sellers {
		if err := addCurationSeller(w, s, sellerRole, activeMethods); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

func addCurationSeller(w *Workspace, plan CatalogCurationSeller, role string, methods []store.SalePermission) error {
	id := plan.UserID
	found := false
	for i := range w.Users {
		u := &w.Users[i]
		if u.Phone != plan.Phone {
			if u.ID == plan.UserID {
				return fmt.Errorf("seller account identifier already exists")
			}
			continue
		}
		if !u.Active || u.Role != "" {
			return fmt.Errorf("existing seller account requires an access review")
		}
		for _, grant := range w.Access.Grants {
			if grant.UserID == u.ID && grant.StoreID == "" {
				return fmt.Errorf("existing seller account has global staff access")
			}
		}
		id, found = u.ID, true
		u.Version++
	}
	if !found {
		w.Users = append(w.Users, User{ID: id, Phone: plan.Phone, FirstName: plan.Name, Name: plan.Name, Active: true, Version: 1, AccessVersion: 1})
	}
	w.Stores = append(w.Stores, store.Store{
		ID: plan.StoreID, Name: plan.StoreName, Owner: id, Model: "shared", Active: true, Version: 1,
		Eligibility: &store.Eligibility{Version: 1, CategoryMode: "all", AllowedCategories: []string{}, DeniedCategories: plan.DeniedCategories, Methods: methods},
	})
	w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: id, StoreID: plan.StoreID})
	w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: id, RoleID: role, StoreID: plan.StoreID})
	return nil
}

func sortedCurationStrings(v []string) []string {
	v = slices.Clone(v)
	slices.Sort(v)
	return v
}

func curateItems(w *Workspace, defaultStore string, categories map[string]bool, out *CatalogCurationResult) (map[string]bool, map[string]string) {
	productIDs, variantIDs, brands, attributes := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	remember := func(v []catalog.AttributeValue) {
		for _, a := range v {
			attributes[a.AttributeID] = true
		}
	}
	for _, c := range w.Categories {
		for _, b := range c.Bindings {
			attributes[b.AttributeID] = true
		}
	}
	w.Products = retain(w.Products, func(p catalog.Product) bool {
		if !categories[p.CategoryID] {
			out.RemovedProducts = append(out.RemovedProducts, p.ID)
			return false
		}
		productIDs[p.ID], brands[p.BrandID] = true, true
		remember(p.Attributes)
		if p.ContentRevision != nil {
			brands[p.ContentRevision.BrandID] = true
			remember(p.ContentRevision.Attributes)
		}
		return true
	})
	for i := range w.Products {
		p := &w.Products[i]
		if p.OwnerStoreID != "" || p.RequestStoreID != "" || p.Model != "shared" {
			p.Model, p.OwnerStoreID, p.RequestStoreID = "shared", "", ""
			p.Version++
		}
		if !productIDs[p.LinkedProductID] {
			p.LinkedProductID = ""
		}
	}
	w.Variants = retain(w.Variants, func(v catalog.Variant) bool {
		if !productIDs[v.ProductID] {
			out.removedRecords = append(out.removedRecords, v.ID)
			return false
		}
		variantIDs[v.ID] = true
		remember(v.Values)
		return true
	})
	w.Attributes = retain(w.Attributes, func(a catalog.AttributeDefinition) bool {
		if !attributes[a.ID] {
			out.removedRecords = append(out.removedRecords, a.ID)
		}
		return attributes[a.ID]
	})
	w.Brands = retain(w.Brands, func(b catalog.Brand) bool {
		if !brands[b.ID] {
			out.removedRecords = append(out.removedRecords, b.ID)
		}
		return brands[b.ID]
	})
	groups := map[[2]string][]catalog.Offer{}
	var keys [][2]string
	for _, o := range w.Offers {
		if !productIDs[o.ProductID] || !variantIDs[o.VariantID] {
			out.removedRecords = append(out.removedRecords, o.ID)
			continue
		}
		key := [2]string{o.ProductID, o.VariantID}
		if len(groups[key]) == 0 {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], o)
	}
	offerMap := make(map[string]string, len(w.Offers))
	w.Offers = w.Offers[:0]
	for _, key := range keys {
		group := groups[key]
		slices.SortFunc(group, compareConsolidatedOffers)
		winner := group[0]
		winner.StoreID, winner.Reserved, winner.Version = defaultStore, 0, winner.Version+1
		for _, o := range group {
			offerMap[o.ID] = winner.ID
		}
		out.RemovedDuplicateOffers += len(group) - 1
		w.Offers = append(w.Offers, winner)
	}
	return productIDs, offerMap
}

func compareConsolidatedOffers(a, b catalog.Offer) int {
	aForSale, bForSale := a.Price > 0 && a.Stock > 0, b.Price > 0 && b.Stock > 0
	if aForSale != bForSale {
		if aForSale {
			return -1
		}
		return 1
	}
	if (a.Price > 0) != (b.Price > 0) {
		if a.Price > 0 {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(a.Price, b.Price); c != 0 {
		return c
	}
	if c := cmp.Compare(b.Stock, a.Stock); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}

func curateDependentData(w *Workspace, categories, products map[string]bool, offers map[string]string, stores map[string]bool, now time.Time) {
	c := w.Commerce
	w.Orders, w.Shipping, w.Purchases = nil, nil, nil
	c.Purchases, c.Quotes, c.OrderRequests, c.ShippingReservations = nil, nil, nil, nil
	c.Messages = retain(c.Messages, func(m commerce.Message) bool { return m.PurchaseNumber == 0 && (m.StoreID == "" || stores[m.StoreID]) })
	c.StoreShipping = retain(c.StoreShipping, func(p commerce.StoreShippingPolicy) bool { return stores[p.StoreID] })
	curateCommerceRules(w, categories, stores)
	c.Operations = retain(c.Operations, func(op commerce.Operation) bool {
		for _, prefix := range []string{"cart:", "checkout", "order", "purchase"} {
			if strings.HasPrefix(op.Scope, prefix) {
				return false
			}
		}
		return true
	})
	for i := range c.Carts {
		cart := &c.Carts[i]
		seen := map[string]bool{}
		lines := make([]commerce.CartLine, 0, len(cart.Lines))
		for _, line := range cart.Lines {
			id := offers[line.OfferID]
			if id == "" || seen[id] {
				continue
			}
			seen[id], line.OfferID, line.ReviewRequired = true, id, true
			lines = append(lines, line)
		}
		if len(cart.Lines) != 0 {
			cart.Version++
			cart.UpdatedAt = now
		}
		cart.Lines = lines
	}
	for i := range w.HomeSettings.Rails {
		if !categories[w.HomeSettings.Rails[i].CategoryID] {
			w.HomeSettings.Rails[i].CategoryID = ""
		}
	}
	w.Wishlist = retain(w.Wishlist, func(p customer.WishlistEntry) bool { return products[p.ProductID] })
	w.RecentlyViewed = retain(w.RecentlyViewed, func(p customer.RecentlyViewedEntry) bool { return products[p.ProductID] })
	w.CardPreviews = retain(w.CardPreviews, func(p catalog.CardPreview) bool { return products[p.ProductID] })
	w.ProductReviews = retain(w.ProductReviews, func(p ProductReview) bool { return products[p.ProductID] })
	w.WarrantyRequests = retain(w.WarrantyRequests, func(r WarrantyRequest) bool { return products[r.ProductID] && (r.StoreID == "" || stores[r.StoreID]) })
	w.VariantRequests = retain(w.VariantRequests, func(p VariantRequest) bool { return products[p.ProductID] && stores[p.StoreID] })
	w.OfferRevisions = retain(w.OfferRevisions, func(p OfferRevision) bool { return products[p.ProductID] && stores[p.StoreID] })
	for id, allowed := range w.CatalogRequestCategories {
		if !stores[id] {
			delete(w.CatalogRequestCategories, id)
		} else {
			w.CatalogRequestCategories[id] = retain(allowed, func(c string) bool { return categories[c] })
		}
	}
	for i := range w.Banners {
		b := &w.Banners[i]
		if b.Published != nil && b.Published.Config.CatalogCategoryID != "" && !categories[b.Published.Config.CatalogCategoryID] {
			b.Published = nil
		}
		if b.Draft.CatalogCategoryID != "" && !categories[b.Draft.CatalogCategoryID] {
			b.Draft.CatalogCategoryID, b.Draft.Enabled = "", false
		}
	}
}

func curateCommerceRules(w *Workspace, categories, stores map[string]bool) {
	keepCategory := func(id string) bool { return categories[id] }
	keepStore := func(id string) bool { return stores[id] }
	settings := &w.Commerce.Settings
	for i := range settings.Methods {
		m := &settings.Methods[i]
		wasRestricted := !m.AllCategories && len(m.AllowedCategories) != 0
		m.AllowedCategories = retain(m.AllowedCategories, keepCategory)
		m.ExcludedCategories = retain(m.ExcludedCategories, keepCategory)
		if wasRestricted && len(m.AllowedCategories) == 0 {
			m.Active = false
		}
	}
	methods := settings.Shipping[:0]
	for _, method := range settings.Shipping {
		storeLimited, categoryLimited := len(method.StoreIDs) > 0, len(method.AllowedCategories) > 0
		method.StoreIDs = retain(method.StoreIDs, keepStore)
		method.AllowedCategories = retain(method.AllowedCategories, keepCategory)
		method.DeniedCategories = retain(method.DeniedCategories, keepCategory)
		if (storeLimited && len(method.StoreIDs) == 0) || (categoryLimited && len(method.AllowedCategories) == 0) {
			continue
		}
		methods = append(methods, method)
	}
	settings.Shipping = methods
	coupons := w.Commerce.Coupons[:0]
	for _, coupon := range w.Commerce.Coupons {
		storeLimited, categoryLimited := len(coupon.StoreIDs) > 0, len(coupon.Categories) > 0
		coupon.StoreIDs = retain(coupon.StoreIDs, keepStore)
		coupon.Categories = retain(coupon.Categories, keepCategory)
		if (storeLimited && len(coupon.StoreIDs) == 0) || (categoryLimited && len(coupon.Categories) == 0) {
			continue
		}
		coupons = append(coupons, coupon)
	}
	w.Commerce.Coupons = coupons
	for _, sales := range []*commerce.SalesSettings{w.Sales, w.Commerce.Sales} {
		if sales != nil {
			sales.Overrides = retain(sales.Overrides, func(m commerce.CategoryMarkup) bool { return categories[m.CategoryID] })
		}
	}
}

func removeCatalogRecords(w *Workspace, out CatalogCurationResult, offers map[string]string) {
	removed := curationSet(append(append(slices.Clone(out.RemovedCategories), out.RemovedProducts...), out.RemovedStores...))
	for _, id := range out.removedRecords {
		removed[id] = true
	}
	for id, replacement := range offers {
		if id != replacement {
			removed[id] = true
		}
	}
	for key := range w.RecordNumbers {
		_, id, valid := strings.Cut(key, "|")
		if valid && removed[id] {
			delete(w.RecordNumbers, key)
		}
	}
	w.StoreMutations = retain(w.StoreMutations, func(m StoreMutation) bool { return !removed[m.StoreID] })
	w.Audit = retain(w.Audit, func(a Audit) bool { return !removed[a.Target] && !removed[a.StoreID] })
}

func curationMedia(w Workspace) map[string]bool {
	ids := map[string]bool{}
	for _, p := range w.Products {
		ids[p.ImageID] = true
		for _, id := range p.GalleryIDs {
			ids[id] = true
		}
	}
	for _, v := range w.Variants {
		ids[v.ImageID] = true
	}
	for _, c := range w.Categories {
		ids[c.IconID] = true
	}
	for _, b := range w.Brands {
		ids[b.IconID] = true
	}
	for _, s := range w.Stores {
		if s.Profile != nil {
			ids[s.Profile.ImageID] = true
		}
	}
	delete(ids, "")
	return ids
}

func curationSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func retain[T any](items []T, keep func(T) bool) []T {
	result := items[:0]
	for _, item := range items {
		if keep(item) {
			result = append(result, item)
		}
	}
	return result
}
