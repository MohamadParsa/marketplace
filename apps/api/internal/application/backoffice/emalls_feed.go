package backoffice

import (
	"context"
	"strings"
	"time"
)

const EmallsFeedMaxPageSize = 500

type EmallsFeedPage struct {
	TotalItems int
	PagesCount int
	Products   []DiscoveryFeedProduct
}

// DiscoverEmallsPage selects products with the required public catalog fields
// before pagination. Prices are resolved only for the requested page.
func (s *Service) DiscoverEmallsPage(ctx context.Context, page, pageSize int) (EmallsFeedPage, error) {
	if page < 1 || pageSize < 1 || pageSize > EmallsFeedMaxPageSize {
		return EmallsFeedPage{}, ErrInvalid
	}
	query := struct{ Page, Size int }{page, pageSize}
	return cachedPublic(ctx, s, "emalls-product-feed", "", query, time.Minute, func(ctx context.Context) (EmallsFeedPage, error) {
		w, err := s.publicSnapshot(ctx, "")
		if err != nil {
			return EmallsFeedPage{}, err
		}
		w = indexedCatalog(w)
		type entryWithImage struct {
			discoveryEntry
			image string
		}
		entries := []entryWithImage{}
		for _, entry := range discoverableProducts(w) {
			p := *entry.product
			if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(publicCategory(w, p.CategoryID).Name) == "" {
				continue
			}
			var image string
			if gallery := productGallery(w, p, nil); len(gallery) > 0 {
				image = gallery[0]
			} else {
				for _, variant := range productVariants(w, p) {
					if image = productPhotoURL(w, variant.ImageID); image != "" {
						break
					}
				}
			}
			if image != "" {
				entries = append(entries, entryWithImage{entry, image})
			}
		}

		total := len(entries)
		result := EmallsFeedPage{
			TotalItems: total, PagesCount: (total + pageSize - 1) / pageSize, Products: []DiscoveryFeedProduct{},
		}
		if page > result.PagesCount {
			return result, nil
		}

		start := (page - 1) * pageSize
		end := min(start+pageSize, total)
		result.Products = make([]DiscoveryFeedProduct, 0, end-start)
		for _, entry := range entries[start:end] {
			product := discoveryFeedProduct(w, entry.discoveryEntry)
			if product.Image == "" {
				product.Image = entry.image
			}
			result.Products = append(result.Products, product)
		}
		return result, nil
	})
}
