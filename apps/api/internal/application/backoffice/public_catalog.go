package backoffice

import (
	"context"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
	"time"
)

// CatalogStamp is durable and changes in the same transaction as its inputs.
type CatalogStamp struct {
	GoldRevision    int64
	GoldExpiryEpoch int64
	CampaignEpoch   int64
	Namespace       string
	Generation      int64
	Dependencies    int64
	Product         int64
	Home            int64
	NextExpiry      *time.Time
}
type PublicCatalogRepository interface {
	CatalogStamp(context.Context, string) (CatalogStamp, error)
	PublicCatalog(context.Context, string) (Workspace, error)
}

// CatalogReadWorkspace contains catalog inputs only, never accounts or financial state.
// It is an internal PostgreSQL projection; only white-listed response DTOs enter Redis.
func CatalogReadWorkspace(w Workspace) Workspace {
	b := commerce.Business{}
	if w.Commerce != nil {
		b = publicBusiness(w.Commerce.Settings.Business)
	}
	r := Workspace{PublicBusiness: &b, Sales: publicSalesSettings(w), Brands: w.Brands, Attributes: w.Attributes, DisplaySettings: w.DisplaySettings, HomeSettings: w.HomeSettings}
	for _, category := range w.Categories {
		category.ProductSEOTemplate = nil
		r.Categories = append(r.Categories, category)
	}
	if w.Commerce != nil {
		for _, m := range w.Commerce.Settings.Methods {
			m.Instructions = ""
			if m.Kind != "wallet" {
				r.SalesPayments = append(r.SalesPayments, m)
			}
		}
	}
	for _, st := range w.Stores {
		r.Stores = append(r.Stores, store.Store{ID: st.ID, Name: st.Name, Slug: st.Slug, SlugAliases: st.SlugAliases, Active: st.Active, LeadDays: st.LeadDays, Preparation: st.Preparation, Eligibility: st.Eligibility})
	}
	for _, p := range w.Products {
		p.ContentRevision = nil
		r.Products = append(r.Products, p)
	}
	for _, v := range w.Variants {
		if tokens := listingSearchTokens(v.SKU); len(tokens) != 0 {
			if r.CatalogSKUKeys == nil {
				r.CatalogSKUKeys = map[string][]string{}
			}
			r.CatalogSKUKeys[v.ProductID] = append(r.CatalogSKUKeys[v.ProductID], skuSearchKey(tokens))
		}
		v.SKU = ""
		r.Variants = append(r.Variants, v)
	}
	r.Offers = w.Offers
	for _, m := range w.IconMedia {
		r.IconMedia = append(r.IconMedia, catalog.IconMedia{ID: m.ID, Stored: m.Stored || len(m.Data) > 0})
	}
	for _, b := range w.Banners {
		if b.Published != nil {
			r.Banners = append(r.Banners, content.Banner{ID: b.ID, Name: b.Name, Published: b.Published})
		}
	}
	if w.HomeSections != nil {
		r.HomeSections = &HomeSectionsState{}
		if w.HomeSections.LayoutVersion > 0 {
			r.HomeSections.LayoutVersion = 1
		}
		for _, section := range w.HomeSections.Items {
			if section.Published != nil || section.CampaignSlug != "" {
				r.HomeSections.Items = append(r.HomeSections.Items, HomeSectionRecord{ID: section.ID, Published: section.Published, CampaignSlug: section.CampaignSlug})
			}
		}
		for _, id := range w.HomeSections.Order {
			if row := findHomeSection(&r, id); row != nil {
				r.HomeSections.Order = append(r.HomeSections.Order, id)
			}
		}
		if len(r.HomeSections.Items) == 0 && r.HomeSections.LayoutVersion == 0 {
			r.HomeSections = nil
		}
	}
	return r
}
func (s *Service) publicSnapshot(ctx context.Context, id string) (Workspace, error) {
	var w Workspace
	var err error
	if r, ok := s.repository.(PublicCatalogRepository); ok {
		w, err = r.PublicCatalog(ctx, id)
	} else {
		w, err = s.repository.Snapshot(ctx)
	}
	w.goldAt = s.clock.Now()
	if err != nil {
		return w, err
	}
	return scopeVitrineCatalog(w, VitrineFromContext(ctx)), nil
}

type publicCatalogIndex struct {
	productsByID       map[string]catalog.Product
	productsByCategory map[string][]string
	categories         map[string]catalog.Category
	visible            map[string]bool
	brands             map[string]bool
	media              map[string]bool
	stores             map[string]store.Store
	variants           map[string][]catalog.Variant
	offers             map[string][]catalog.Offer
	definitions        map[string]catalog.AttributeDefinition
}

func indexedCatalog(w Workspace) Workspace {
	if w.publicIndex != nil {
		return w
	}
	idx := &publicCatalogIndex{productsByID: map[string]catalog.Product{}, productsByCategory: map[string][]string{}, categories: map[string]catalog.Category{}, visible: map[string]bool{}, brands: map[string]bool{}, media: map[string]bool{}, stores: map[string]store.Store{}, variants: map[string][]catalog.Variant{}, offers: map[string][]catalog.Offer{}, definitions: map[string]catalog.AttributeDefinition{}}
	for _, c := range w.Categories {
		idx.categories[c.ID] = c
	}
	// Compute using the existing cycle-safe visibility rule, before attaching the index.
	for _, c := range w.Categories {
		idx.visible[c.ID] = publicCategory(w, c.ID) != nil
	}
	for _, p := range w.Products {
		idx.productsByID[p.ID] = p
		idx.productsByCategory[p.CategoryID] = append(idx.productsByCategory[p.CategoryID], p.ID)
	}
	for _, b := range w.Brands {
		idx.brands[b.ID] = b.Active
	}
	for _, m := range w.IconMedia {
		idx.media[m.ID] = m.Stored || len(m.Data) > 0
	}
	for _, st := range w.Stores {
		idx.stores[st.ID] = st
	}
	for _, v := range w.Variants {
		idx.variants[v.ProductID] = append(idx.variants[v.ProductID], v)
	}
	for _, o := range w.Offers {
		idx.offers[o.ProductID] = append(idx.offers[o.ProductID], o)
	}
	for _, d := range w.Attributes {
		idx.definitions[d.ID] = d
	}
	w.publicIndex = idx
	return w
}

// PublicCatalogMediaIDs preserves the existing public-image authorization rules.
func PublicCatalogMediaIDs(w Workspace) []string {
	w = indexedCatalog(w)
	allowed := map[string]bool{}
	for _, c := range w.Categories {
		if !c.Archived && imageAttached(w, c.IconID) {
			allowed[c.IconID] = true
		}
	}
	for _, b := range w.Brands {
		if b.Active && imageAttached(w, b.IconID) {
			allowed[b.IconID] = true
		}
	}
	for _, p := range w.Products {
		if p.Status != "published" || publicCategory(w, p.CategoryID) == nil || !validBrand(w, p.BrandID) {
			continue
		}
		if imageAttached(w, p.ImageID) {
			allowed[p.ImageID] = true
		}
		for _, id := range p.GalleryIDs {
			if imageAttached(w, id) {
				allowed[id] = true
			}
		}
		for _, v := range w.publicIndex.variants[p.ID] {
			if imageAttached(w, v.ImageID) {
				allowed[v.ImageID] = true
			}
		}
	}
	ids := make([]string, 0, len(allowed))
	for id := range allowed {
		ids = append(ids, id)
	}
	return ids
}
