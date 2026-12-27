package backoffice

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

const torobFeedPageSize = 100
const TorobDateAddedSort = "date_added_desc"
const TorobProductIDSort = "product_id_desc"

type TorobFeedQuery struct {
	Page         int
	Sort         string
	Cursor       string
	UniqueIDs    []string
	ProductPaths []string
}

type TorobFeedResult struct {
	Version    string             `json:"api_version"`
	Page       *int               `json:"current_page"`
	Total      *int               `json:"total"`
	MaxPages   *int               `json:"max_pages"`
	NextCursor *string            `json:"next_cursor"`
	Products   []TorobFeedProduct `json:"products"`
}

type TorobFeedProduct struct {
	UniqueID       string            `json:"page_unique"`
	URL            string            `json:"page_url"`
	GroupID        string            `json:"product_group_id,omitempty"`
	Title          string            `json:"title"`
	Subtitle       string            `json:"subtitle,omitempty"`
	CurrentPrice   int64             `json:"current_price"`
	OldPrice       int64             `json:"old_price,omitempty"`
	Available      bool              `json:"availability"`
	Category       string            `json:"category_name,omitempty"`
	Images         []string          `json:"image_links"`
	Specifications map[string]string `json:"spec"`
	Warranty       string            `json:"guarantee,omitempty"`
	Description    string            `json:"short_desc,omitempty"`
	Seller         string            `json:"seller_name,omitempty"`
	DateAdded      time.Time         `json:"date_added"`
}

type torobCatalogEntry struct {
	product *catalog.Product
	variant *catalog.Variant
	id      string
	path    string
}

func (s *Service) ReadTorobFeed(ctx context.Context, query TorobFeedQuery) (TorobFeedResult, error) {
	return cachedPublicWithStamp(ctx, s, "torob-feed-v3", "", query, time.Minute, func(ctx context.Context, stamp *CatalogStamp) (TorobFeedResult, error) {
		w, err := s.listingSnapshot(ctx, stamp)
		if err != nil {
			return TorobFeedResult{}, err
		}
		w = indexedCatalog(w)
		entries := torobCatalogEntries(w)
		page := TorobFeedResult{Version: "torob_api_v3", Products: []TorobFeedProduct{}}
		switch {
		case query.Sort == TorobProductIDSort:
			sort.Slice(entries, func(i, j int) bool { return entries[i].id > entries[j].id })
			start := 0
			if query.Cursor != "" {
				start = sort.Search(len(entries), func(i int) bool { return entries[i].id < query.Cursor })
			}
			end := min(start+torobFeedPageSize, len(entries))
			if end < len(entries) {
				cursor := entries[end-1].id
				page.NextCursor = &cursor
			}
			entries = entries[start:end]
		case query.Sort == TorobDateAddedSort && query.Page > 0:
			sort.Slice(entries, func(i, j int) bool {
				a, b := entries[i], entries[j]
				if a.product.CreatedAt.Equal(b.product.CreatedAt) {
					return a.id > b.id
				}
				return a.product.CreatedAt.After(b.product.CreatedAt)
			})
			setTorobPage(&page, query.Page, len(entries))
			if query.Page > *page.MaxPages {
				return page, nil
			}
			start := (query.Page - 1) * torobFeedPageSize
			entries = entries[start:min(start+torobFeedPageSize, len(entries))]
		case len(query.UniqueIDs) > 0 || query.ProductPaths != nil:
			entries = selectTorobEntries(w, entries, query)
			setTorobPage(&page, 1, len(entries))
		default:
			return TorobFeedResult{}, ErrInvalid
		}
		for _, entry := range entries {
			page.Products = append(page.Products, torobFeedProduct(w, entry))
		}
		return page, nil
	})
}

func setTorobPage(result *TorobFeedResult, page, total int) {
	maxPages := max(1, (total+torobFeedPageSize-1)/torobFeedPageSize)
	result.Page, result.Total, result.MaxPages = &page, &total, &maxPages
}

func torobCatalogEntries(w Workspace) []torobCatalogEntry {
	entries := []torobCatalogEntry{}
	for _, d := range discoverableProducts(w) {
		p := d.product
		if !p.IsActive() || strings.TrimSpace(p.Name) == "" {
			continue
		}
		mainPhoto := len(productGallery(w, *p, nil)) != 0
		variants := productVariants(w, *p)
		if len(variants) == 0 && mainPhoto {
			entries = append(entries, torobCatalogEntry{product: p, id: PublicReference("p", p.ID), path: d.url})
		}
		for i := range variants {
			v := &variants[i]
			if !mainPhoto && !imageAttached(w, v.ImageID) {
				continue
			}
			ref := PublicReference("v", v.ID)
			entries = append(entries, torobCatalogEntry{product: p, variant: v, id: ref, path: d.url + "?" + url.Values{"variant": {ref}}.Encode()})
		}
	}
	return entries
}

func selectTorobEntries(w Workspace, entries []torobCatalogEntry, query TorobFeedQuery) []torobCatalogEntry {
	byID, byPath, byProduct := map[string]torobCatalogEntry{}, map[string]torobCatalogEntry{}, map[string]torobCatalogEntry{}
	for _, entry := range entries {
		byID[entry.id] = entry
		byPath[entry.path] = entry
		base := ProductURL(*entry.product)
		if _, ok := byProduct[base]; !ok {
			byProduct[base] = entry
		}
	}
	selections := []torobCatalogEntry{}
	seen := map[string]bool{}
	add := func(entry torobCatalogEntry) {
		if entry.id != "" && !seen[entry.id] {
			selections = append(selections, entry)
			seen[entry.id] = true
		}
	}
	for _, id := range query.UniqueIDs {
		add(byID[id])
	}
	for _, path := range query.ProductPaths {
		entry := byPath[path]
		if entry.id == "" {
			entry = byProduct[path]
			if entry.product != nil {
				for _, offer := range publicOffers(w, *entry.product) {
					if selected, ok := byID[PublicReference("v", offer.VariantID)]; ok {
						entry = selected
						break
					}
				}
			}
		}
		add(entry)
	}
	return selections
}

func torobFeedProduct(w Workspace, entry torobCatalogEntry) TorobFeedProduct {
	p := *entry.product
	category := publicCategory(w, p.CategoryID)
	added := p.CreatedAt.UTC()
	if added.IsZero() {
		added = time.Unix(0, 0).UTC()
	}
	row := TorobFeedProduct{UniqueID: entry.id, URL: entry.path, Title: torobText(p.Name, 500), Subtitle: torobText(p.EnglishName, 500),
		Category: torobText(category.Name, 200), Images: productGallery(w, p, entry.variant), Specifications: map[string]string{}, DateAdded: added}
	desc := p.Description
	if p.Content != nil && p.Content.ShortDescription != "" {
		desc = p.Content.ShortDescription
	}
	row.Description = torobText(desc, 500)
	var variant catalog.Variant
	if entry.variant != nil {
		variant = *entry.variant
		row.GroupID = PublicReference("p", p.ID)
		axis, value := discoveryWarrantyValue(productAxes(w, p), variant.Values)
		row.Warranty = publicAttributeValue(axis, value)
	}
	for _, spec := range productSpecifications(w, p, variant) {
		row.Specifications[spec.Name] = strings.TrimSpace(spec.Value + " " + spec.Unit)
	}
	for _, offer := range publicOffers(w, p) {
		if entry.variant != nil && offer.VariantID != entry.variant.ID {
			continue
		}
		if price := offer.Price / 10; price > 0 {
			row.CurrentPrice, row.Available = price, true
			if old := offer.RegularPrice / 10; old > price {
				row.OldPrice = old
			}
			row.Seller = w.publicIndex.stores[offer.listingStoreID].Name
		}
		break
	}
	return row
}

func torobText(value string, limit int) string {
	text := []rune(strings.Join(strings.Fields(value), " "))
	return string(text[:min(len(text), limit)])
}
