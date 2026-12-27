package backoffice

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

const productFeedPageSize = 200

type DiscoveryProduct struct {
	URL  string
	Name string
}

type discoveryEntry struct {
	url     string
	product *catalog.Product
}

func discoverableProducts(w Workspace) []discoveryEntry {
	items := make([]discoveryEntry, 0, len(w.Products))
	seen := make(map[string]bool, len(w.Products))
	for i := range w.Products {
		product := &w.Products[i]
		if product.Status != "published" || publicCategory(w, product.CategoryID) == nil || !validBrand(w, product.BrandID) ||
			(product.Content != nil && product.Content.NoIndex) {
			continue
		}
		path := ProductURL(*product)
		if !seen[path] {
			seen[path] = true
			items = append(items, discoveryEntry{url: path, product: product})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].url < items[j].url })
	return items
}

// DiscoverProducts reads the same scoped catalog as the public product page.
// Stock does not affect discovery, while explicit indexing exclusions do.
func (s *Service) DiscoverProducts(ctx context.Context) ([]DiscoveryProduct, error) {
	return cachedPublic(ctx, s, "catalog-discovery", "", nil, 5*time.Minute, func(ctx context.Context) ([]DiscoveryProduct, error) {
		w, err := s.publicSnapshot(ctx, "")
		if err != nil {
			return nil, err
		}
		entries := discoverableProducts(indexedCatalog(w))
		items := make([]DiscoveryProduct, 0, len(entries))
		for _, entry := range entries {
			items = append(items, DiscoveryProduct{URL: entry.url, Name: entry.product.Name})
		}
		return items, nil
	})
}

type DiscoveryFeedProduct struct {
	DiscoveryProduct
	PublicCode   string
	SalePrice    int64
	RegularPrice int64
	Image        string
	Category     string
	LeafCategory string
	Color        string
	Guarantee    string
}

type DiscoveryFeedPage struct {
	TotalPages int
	Products   []DiscoveryFeedProduct
}

// DiscoverProductPage resolves offers only for the requested page, from one scoped snapshot.
func (s *Service) DiscoverProductPage(ctx context.Context, page int) (DiscoveryFeedPage, error) {
	if page < 1 {
		return DiscoveryFeedPage{}, ErrInvalid
	}
	return cachedPublic(ctx, s, "catalog-discovery-feed", "", page, time.Minute, func(ctx context.Context) (DiscoveryFeedPage, error) {
		w, err := s.publicSnapshot(ctx, "")
		if err != nil {
			return DiscoveryFeedPage{}, err
		}
		w = indexedCatalog(w)
		entries := discoverableProducts(w)
		total := (len(entries) + productFeedPageSize - 1) / productFeedPageSize
		if page > max(1, total) {
			return DiscoveryFeedPage{}, ErrNotFound
		}
		start := (page - 1) * productFeedPageSize
		end := min(start+productFeedPageSize, len(entries))
		result := DiscoveryFeedPage{TotalPages: total, Products: make([]DiscoveryFeedProduct, 0, end-start)}
		for _, entry := range entries[start:end] {
			result.Products = append(result.Products, discoveryFeedProduct(w, entry))
		}
		return result, nil
	})
}

func discoveryFeedProduct(w Workspace, entry discoveryEntry) DiscoveryFeedProduct {
	p := *entry.product
	row := DiscoveryFeedProduct{DiscoveryProduct: DiscoveryProduct{URL: entry.url, Name: p.Name}, PublicCode: p.PublicCode}
	var selected *catalog.Variant
	variants := productVariants(w, p)
	if len(variants) > 0 {
		selected = &variants[0]
	}
	if offers := publicOffers(w, p); len(offers) > 0 {
		offer := offers[0]
		row.SalePrice, row.RegularPrice = offer.Price, offer.RegularPrice
		for i := range variants {
			if variants[i].ID == offer.VariantID {
				selected = &variants[i]
				break
			}
		}
	}
	if selected != nil {
		axes := productAxes(w, p)
		axis, value := discoveryWarrantyValue(axes, selected.Values)
		row.Guarantee = publicAttributeValue(axis, value)
		row.Color = discoveryColorValue(axes, selected.Values)
	}
	if gallery := productGallery(w, p, selected); len(gallery) > 0 {
		row.Image = gallery[0]
	}
	category := publicCategory(w, p.CategoryID)
	row.LeafCategory = strings.TrimSpace(category.Name)
	row.Category = discoveryCategory(productBreadcrumbs(w, category), category.Name)
	return row
}

func discoveryColorValue(axes []catalog.AttributeDefinition, values []catalog.AttributeValue) string {
	for _, axis := range axes {
		axis.FilterSlug = ""
		if key := attributeBaseKey(axis); key != "color" && key != "colour" {
			continue
		}
		for _, value := range values {
			if value.AttributeID == axis.ID {
				return strings.TrimSpace(value.Value)
			}
		}
	}
	return ""
}

func discoveryWarrantyValue(axes []catalog.AttributeDefinition, values []catalog.AttributeValue) (catalog.AttributeDefinition, string) {
	for _, value := range values {
		for _, axis := range axes {
			if axis.ID == value.AttributeID && isWarranty(axis) {
				return axis, value.Value
			}
		}
	}
	return catalog.AttributeDefinition{}, ""
}

func discoveryCategory(breadcrumbs []CatalogNav, leaf string) string {
	names := make([]string, 0, len(breadcrumbs))
	for _, category := range breadcrumbs {
		if category.Name != "" {
			names = append(names, category.Name)
		}
	}
	if len(names) == 0 && leaf != "" {
		names = append(names, leaf)
	}
	return strings.Join(names, ",")
}

func (d ProductDetail) DiscoveryCategory() string {
	return discoveryCategory(d.Breadcrumbs, d.Category.Name)
}

// DiscoveryWarranty reads the already projected customer-facing warranty of the
// selected variant, including the display group used in the public product page.
func (d ProductDetail) DiscoveryWarranty() string {
	for _, variant := range d.Variants {
		if variant.ID == d.SelectedVariantID {
			_, value := discoveryWarrantyValue(d.Axes, variant.Values)
			return value
		}
	}
	return ""
}
