package backoffice

import (
	"context"
	"errors"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

const ProductComparisonLimit = 4

type ComparisonProduct struct {
	ListingCard
	Brand          *ProductBrand         `json:"brand,omitempty"`
	Specifications []catalog.CardFeature `json:"specifications"`
}

type ComparisonCandidate struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	ImageURL  string `json:"image_url,omitempty"`
	Price     *int64 `json:"price"`
}

type ProductComparison struct {
	Category    CatalogNav            `json:"category"`
	Products    []ComparisonProduct   `json:"products"`
	Suggestions []ComparisonCandidate `json:"suggestions"`
}

// CompareProducts only compares current public products belonging directly to
// the anchor's category. The parent and siblings of that category do not qualify.
func (s *Service) CompareProducts(ctx context.Context, ids []string, query string) (ProductComparison, error) {
	out := ProductComparison{Products: []ComparisonProduct{}, Suggestions: []ComparisonCandidate{}}
	query = NormalizeSearch(query)
	if len(ids) == 0 || len(ids) > ProductComparisonLimit || !textBound(query, 100) {
		return out, ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range ids {
		id, err := ResolvePublicReference("p", id)
		if err != nil || id == "" || len(id) > 128 || seen[id] {
			return out, ErrInvalid
		}
		seen[id] = true
		detail, err := s.PublicProduct(ctx, id, "", "")
		if err != nil {
			if len(out.Products) > 0 && errors.Is(err, ErrNotFound) {
				continue
			}
			return out, err
		}
		if len(out.Products) == 0 {
			out.Category = detail.Category
		} else if detail.Category.ID != out.Category.ID {
			return out, ErrConflict
		}
		card := ListingCard{ID: detail.ID, Name: detail.Name, URL: detail.URL, CategoryName: detail.Category.Name}
		if len(detail.Gallery) > 0 {
			card.ImageURL = detail.Gallery[0]
		}
		for _, offer := range detail.Offers {
			if offer.Available && offer.Price != nil && (card.Price == nil || *offer.Price < *card.Price) {
				card.Available, card.Price = true, offer.Price
				card.RegularPrice = offer.RegularPrice
			}
		}
		out.Products = append(out.Products, ComparisonProduct{ListingCard: card, Brand: detail.Brand, Specifications: detail.Specifications})
	}
	if len([]rune(query)) < 2 || len(out.Products) >= ProductComparisonLimit {
		return out, nil
	}
	w, err := s.publicSnapshot(ctx, "")
	if err != nil {
		return out, err
	}
	w = indexedCatalog(w)
	for _, p := range w.Products {
		if p.CategoryID != out.Category.ID || seen[p.ID] || !strings.Contains(NormalizeSearch(p.Name+" "+p.EnglishName+" "+p.PublicCode), query) {
			continue
		}
		if row, ok := listingCard(w, p, ListingQuery{}); ok {
			out.Suggestions = append(out.Suggestions, ComparisonCandidate{ProductID: row.ID, Name: row.Name, ImageURL: row.ImageURL, Price: row.Price})
			if len(out.Suggestions) == 12 {
				break
			}
		}
	}
	return out, nil
}
