package backoffice

import (
	"context"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const catalogAvailabilityPageSize = 25

type CatalogAvailabilityCount struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Total     int    `json:"total"`
	Available int    `json:"available"`
}

type CatalogUnavailableProduct struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Reason   string `json:"reason"`
}

type CatalogAvailabilityReport struct {
	Summary      CatalogAvailabilityCount    `json:"summary"`
	Categories   []CatalogAvailabilityCount  `json:"categories"`
	Stores       []CatalogAvailabilityCount  `json:"stores"`
	Missing      []CatalogUnavailableProduct `json:"missing"`
	MissingTotal int                         `json:"missing_total"`
	Page         int                         `json:"page"`
	PageSize     int                         `json:"page_size"`
}

func (s *Service) ReadCatalogAvailability(ctx context.Context, actor identity.User, categoryID, storeID string, page int) (CatalogAvailabilityReport, error) {
	// This market-wide report includes other stores' assortment coverage.
	if actor.Surface != identity.SurfaceBackoffice || actor.Role != identity.RoleSuperAdmin {
		return CatalogAvailabilityReport{}, ErrForbidden
	}
	if page < 1 || page > 10000 || len(categoryID) > 128 || len(storeID) > 128 {
		return CatalogAvailabilityReport{}, ErrInvalid
	}
	w, err := s.publicSnapshot(ctx, "")
	if err != nil {
		return CatalogAvailabilityReport{}, err
	}
	return buildCatalogAvailability(w, categoryID, storeID, page)
}

func buildCatalogAvailability(w Workspace, categoryID, storeID string, page int) (CatalogAvailabilityReport, error) {
	result := CatalogAvailabilityReport{Page: page, PageSize: catalogAvailabilityPageSize, Categories: []CatalogAvailabilityCount{}, Stores: []CatalogAvailabilityCount{}, Missing: []CatalogUnavailableProduct{}}
	w = indexedCatalog(w)
	categories := map[string]*CatalogAvailabilityCount{}
	navigation := publicNavigation(w)
	for _, row := range navigation {
		categories[row.ID] = &CatalogAvailabilityCount{ID: row.ID, Name: row.Name}
	}
	stores := map[string]*CatalogAvailabilityCount{}
	for _, row := range w.Stores {
		stores[row.ID] = &CatalogAvailabilityCount{ID: row.ID, Name: row.Name}
	}
	if categoryID != "" && categories[categoryID] == nil || storeID != "" && stores[storeID] == nil {
		return result, ErrInvalid
	}

	missing := []CatalogUnavailableProduct{}
	for _, product := range w.Products {
		if product.Status != "published" || !validBrand(w, product.BrandID) || categories[product.CategoryID] == nil {
			continue
		}
		chain := productBreadcrumbs(w, publicCategory(w, product.CategoryID))
		if categoryID != "" && !slices.ContainsFunc(chain, func(row CatalogNav) bool { return row.ID == categoryID }) {
			continue
		}
		// Both listing and checkout use this resolver. Count a product once per
		// store and category, regardless of how many variants can be purchased.
		available := publicOffers(w, product)
		buyableStores := map[string]bool{}
		for _, offer := range available {
			buyableStores[offer.listingStoreID] = true
		}
		listedStores := map[string]bool{}
		offered, priced := false, false
		for _, offer := range w.publicIndex.offers[product.ID] {
			if storeID == "" || storeID == offer.StoreID {
				if _, known := stores[offer.StoreID]; known && !listedStores[offer.StoreID] {
					listedStores[offer.StoreID] = true
					addCatalogAvailability(stores[offer.StoreID], buyableStores[offer.StoreID])
				}
				offered = true
				if !priced {
					effective, _ := effectiveGoldOffer(w, product.CategoryID, offer)
					priced = effective.Price > 0
				}
			}
		}
		if storeID != "" && !offered {
			continue
		}
		buyable := len(available) > 0
		if storeID != "" {
			buyable = buyableStores[storeID]
		}
		addCatalogAvailability(&result.Summary, buyable)
		for _, ancestor := range chain {
			if count := categories[ancestor.ID]; count != nil {
				addCatalogAvailability(count, buyable)
			}
		}
		if !buyable {
			reason := "not-buyable"
			if !offered {
				reason = "no-offer"
			} else if !priced {
				reason = "no-price"
			}
			missing = append(missing, CatalogUnavailableProduct{ID: product.ID, Code: product.PublicCode, Name: product.Name, Category: categories[product.CategoryID].Name, Reason: reason})
		}
	}
	for _, row := range navigation {
		if count := categories[row.ID]; count.Total > 0 || categoryID == row.ID {
			result.Categories = append(result.Categories, *count)
		}
	}
	for _, count := range stores {
		if count.Total > 0 || storeID == count.ID {
			result.Stores = append(result.Stores, *count)
		}
	}
	slices.SortFunc(result.Stores, func(a, b CatalogAvailabilityCount) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	slices.SortFunc(missing, func(a, b CatalogUnavailableProduct) int {
		if cmp := strings.Compare(a.Category, b.Category); cmp != 0 {
			return cmp
		}
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	result.MissingTotal = len(missing)
	from := min((page-1)*catalogAvailabilityPageSize, len(missing))
	to := min(from+catalogAvailabilityPageSize, len(missing))
	result.Missing = append(result.Missing, missing[from:to]...)
	return result, nil
}

func addCatalogAvailability(count *CatalogAvailabilityCount, available bool) {
	count.Total++
	if available {
		count.Available++
	}
}
