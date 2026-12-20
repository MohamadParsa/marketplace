package backoffice

import (
	"context"
	"sort"
	"time"
)

type DiscoveryProduct struct {
	URL  string
	Name string
}

// DiscoverProducts reads the same scoped catalog as the public product page.
// Stock does not affect discovery, while explicit indexing exclusions do.
func (s *Service) DiscoverProducts(ctx context.Context) ([]DiscoveryProduct, error) {
	return cachedPublic(ctx, s, "catalog-discovery", "", nil, 5*time.Minute, func(ctx context.Context) ([]DiscoveryProduct, error) {
		w, err := s.publicSnapshot(ctx, "")
		if err != nil {
			return nil, err
		}
		w = indexedCatalog(w)
		items := make([]DiscoveryProduct, 0, len(w.Products))
		seen := make(map[string]bool, len(w.Products))
		for _, product := range w.Products {
			if product.Status != "published" || publicCategory(w, product.CategoryID) == nil || !validBrand(w, product.BrandID) ||
				(product.Content != nil && product.Content.NoIndex) {
				continue
			}
			path := ProductURL(product)
			if !seen[path] {
				seen[path] = true
				items = append(items, DiscoveryProduct{URL: path, Name: product.Name})
			}
		}
		sort.Slice(items, func(i, j int) bool { return items[i].URL < items[j].URL })
		return items, nil
	})
}

// DiscoveryWarranty reads the already projected customer-facing warranty of the
// selected variant, including the display group used in the public product page.
func (d ProductDetail) DiscoveryWarranty() string {
	for _, variant := range d.Variants {
		if variant.ID != d.SelectedVariantID {
			continue
		}
		for _, value := range variant.Values {
			for _, axis := range d.Axes {
				if axis.ID == value.AttributeID && isWarranty(axis) {
					return value.Value
				}
			}
		}
		break
	}
	return ""
}
