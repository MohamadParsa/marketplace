package backoffice

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

const (
	minProductRecommendations     = 5
	maxProductRecommendations     = 10
	maxCartRecommendations        = 5
	MaxRecommendationCartProducts = 100
)

type CompactRecommendation struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CategoryName string `json:"category_name"`
	URL          string `json:"url"`
	ImageURL     string `json:"image_url,omitempty"`
	Price        int64  `json:"price"`
}

type recommendationMatch uint8

const (
	recommendationNone recommendationMatch = iota
	recommendationSibling
	recommendationSameCategory
	recommendationComplement
)

type recommendationCandidate struct {
	product          catalog.Product
	offer            PublicOffer
	match            recommendationMatch
	sharedAttributes int
	sameBrand        bool
	priceDistance    int64
}

// A category relationship only establishes relevance. Model-specific parts
// require an explicit compatibility value in the catalog.
type complementRequirement uint8

const (
	complementGeneral complementRequirement = iota + 1
	complementModel
	complementConnector
)

var recommendationComplements = map[string]map[string]complementRequirement{
	"mobile": {
		"power-bank": complementGeneral, "mobile-tablet-cooling": complementGeneral,
		"back-cover": complementModel, "cover-and-case": complementModel, "full-glass-screen-protector": complementModel, "phone-lens-protector": complementModel,
		"connector-cable": complementConnector,
	},
	"tablet": {
		"power-bank": complementGeneral, "mobile-tablet-cooling": complementGeneral,
		"tablet-cover-case": complementModel, "tablet-screen-protector": complementModel, "connector-cable": complementConnector,
	},
	"smart-watch": {
		"watchstand": complementGeneral, "applewatch-band": complementModel, "band": complementModel,
		"smartwatchcharger": complementModel, "smartwacthscreenprotector": complementModel,
	},
	"smartband": {
		"watchstand": complementGeneral, "band": complementModel, "smartwatchcharger": complementModel,
		"smartwacthscreenprotector": complementModel,
	},
	"headphone": {"handsfree-cover": complementModel},
	"handsfree": {"handsfree-cover": complementModel},
}

var recommendationFamilies = [][]string{
	{"headphone", "cordedhandsfree", "bluetooth-handsfree"},
	{"smart-watch", "smartband"},
	{"ssd", "internal-hard-drive", "externalportableharddrive"},
	{"flashmemory", "otg"},
	{"charger", "car-charger", "power-bank", "wirelesscharger"},
	{"back-cover", "cover-and-case"},
}

func recommendationCategorySlugs(w Workspace, category string) []string {
	var slugs []string
	seen := map[string]bool{}
	for category != "" && !seen[category] {
		seen[category] = true
		c, ok := w.publicIndex.categories[category]
		if !ok {
			break
		}
		slugs = append(slugs, c.Slug)
		category = c.ParentID
	}
	return slugs
}

func relatedRecommendationCategories(w Workspace, seed, candidate catalog.Category) bool {
	for _, family := range recommendationFamilies {
		if slices.Contains(family, seed.Slug) && slices.Contains(family, candidate.Slug) {
			return true
		}
	}
	// Some first-level parents combine distinct product types.
	if seed.ParentID == "" || seed.ParentID != candidate.ParentID {
		return false
	}
	parent := w.publicIndex.categories[seed.ParentID]
	switch parent.Slug {
	case "gold", "memory-and-storage", "mobile-accessories", "smartwatch-accessories", "handsfree":
		return false
	default:
		return true
	}
}

func recommendationAttributeValues(p catalog.Product, attributeID string) []string {
	out := []string{}
	for _, attribute := range p.Attributes {
		if attribute.AttributeID == attributeID && strings.TrimSpace(attribute.Value) != "" {
			out = append(out, attribute.Value)
		}
	}
	return out
}

var recommendationText = strings.NewReplacer("ي", "ی", "ك", "ک", "‌", " ", "‐", "-", "‑", "-")

func recommendationValue(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(recommendationText.Replace(normalizeDigits(value)))), " ")
}

func verifiedModelComplement(seed, accessory catalog.Product) bool {
	// Compare complete values from the supported-model field. Substring
	// matching can mistake one phone generation or size for another.
	names := []string{recommendationValue(seed.Name), recommendationValue(seed.EnglishName)}
	for _, value := range recommendationAttributeValues(accessory, "gsp-spec-118") {
		for _, model := range strings.FieldsFunc(value, func(r rune) bool {
			return r == '،' || r == ',' || r == ';' || r == '؛' || r == '|' || r == '\n'
		}) {
			normalized := recommendationValue(model)
			if normalized != "" && slices.Contains(names, normalized) {
				return true
			}
		}
	}
	return false
}

func recommendationConnector(value string) string {
	switch recommendationValue(value) {
	case "usb-c", "usb type-c", "usb type c", "type-c", "type c", "usbc":
		return "usb-c"
	case "lightning", "لایتنینگ":
		return "lightning"
	case "micro-usb", "micro usb", "microusb", "میکرو یو اس بی":
		return "micro-usb"
	}
	return ""
}

func verifiedConnectorComplement(seed, accessory catalog.Product) bool {
	for _, port := range recommendationAttributeValues(seed, "gsp-spec-61") {
		connector := recommendationConnector(port)
		if connector == "" {
			continue
		}
		for _, value := range recommendationAttributeValues(accessory, "gsp-spec-291") {
			for _, end := range strings.Split(recommendationValue(value), " به ") {
				if recommendationConnector(end) == connector {
					return true
				}
			}
		}
	}
	return false
}

type recommendationCatalog struct {
	w          Workspace
	cheapest   map[string]PublicOffer
	attributes map[string]map[string]string
}

func newRecommendationCatalog(w Workspace) recommendationCatalog {
	return recommendationCatalog{w: indexedCatalog(w), cheapest: map[string]PublicOffer{}, attributes: map[string]map[string]string{}}
}

func (r recommendationCatalog) product(id string) (catalog.Product, bool) {
	p, ok := r.w.publicIndex.productsByID[id]
	return p, ok && p.Status == "published" && r.w.publicIndex.visible[p.CategoryID] && validBrand(r.w, p.BrandID)
}

func (r recommendationCatalog) price(p catalog.Product) PublicOffer {
	if offer, ok := r.cheapest[p.ID]; ok {
		return offer
	}
	var best PublicOffer
	if offers := publicOffers(r.w, p); len(offers) > 0 {
		best = offers[0]
	}
	r.cheapest[p.ID] = best
	return best
}

func (r recommendationCatalog) attributeValues(p catalog.Product) map[string]string {
	if values, ok := r.attributes[p.ID]; ok {
		return values
	}
	values := make(map[string]string, len(p.Attributes))
	for _, attribute := range p.Attributes {
		values[attribute.AttributeID] = recommendationValue(attribute.Value)
	}
	r.attributes[p.ID] = values
	return values
}

func (r recommendationCatalog) candidates(seed catalog.Product, excluded map[string]bool, includeComplements bool) []recommendationCandidate {
	w := r.w
	seedCategory := w.publicIndex.categories[seed.CategoryID]
	seedPrice := r.price(seed).Price
	seedAttributes := r.attributeValues(seed)
	complements := map[string]complementRequirement{}
	if includeComplements {
		// Prefer a rule on the closest source category.
		for _, slug := range recommendationCategorySlugs(w, seed.CategoryID) {
			for to, requirement := range recommendationComplements[slug] {
				if complements[to] == 0 {
					complements[to] = requirement
				}
			}
		}
	}
	var candidates []recommendationCandidate
	for _, c := range w.Categories {
		match := recommendationNone
		requirement := complements[c.Slug]
		switch {
		case c.ID == seed.CategoryID:
			match = recommendationSameCategory
		case requirement != 0:
			match = recommendationComplement
		case relatedRecommendationCategories(w, seedCategory, c):
			match = recommendationSibling
		}
		if match == recommendationNone || !w.publicIndex.visible[c.ID] {
			continue
		}
		for _, id := range w.publicIndex.productsByCategory[c.ID] {
			if id == seed.ID || excluded[id] {
				continue
			}
			p, ok := r.product(id)
			if !ok || !p.IsActive() {
				continue
			}
			if match == recommendationComplement &&
				(requirement == complementModel && !verifiedModelComplement(seed, p) ||
					requirement == complementConnector && !verifiedConnectorComplement(seed, p)) {
				continue
			}
			offer := r.price(p)
			if offer.Price <= 0 {
				continue
			}
			row := recommendationCandidate{product: p, offer: offer, match: match,
				sameBrand: seed.BrandID != "" && seed.BrandID == p.BrandID}
			for attributeID, value := range r.attributeValues(p) {
				if value != "" && value == seedAttributes[attributeID] {
					row.sharedAttributes++
				}
			}
			if seedPrice > 0 {
				row.priceDistance = max(seedPrice, offer.Price) - min(seedPrice, offer.Price)
			}
			candidates = append(candidates, row)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		switch {
		case a.match != b.match:
			return a.match > b.match
		case a.sharedAttributes != b.sharedAttributes:
			return a.sharedAttributes > b.sharedAttributes
		case a.priceDistance != b.priceDistance:
			return a.priceDistance < b.priceDistance
		case a.sameBrand != b.sameBrand:
			return a.sameBrand
		default:
			return a.product.ID < b.product.ID
		}
	})
	return candidates
}

func (r recommendationCatalog) productCards(seedID string) ([]ListingCard, error) {
	out := []ListingCard{}
	seed, ok := r.product(seedID)
	if !ok {
		return out, ErrNotFound
	}
	rows := r.candidates(seed, nil, false)
	if len(rows) < minProductRecommendations {
		return out, nil
	}
	for _, row := range rows[:min(len(rows), maxProductRecommendations)] {
		card, display, ok := listingCardWithOffers(r.w, row.product, ListingQuery{InStock: true},
			[]PublicOffer{row.offer}, matchListingVariants(r.w, row.product, nil))
		if ok {
			card.Features = listingFeatures(r.w, row.product, display)
			out = append(out, card)
		}
	}
	return out, nil
}

func (r recommendationCatalog) cartCards(seedIDs []string, extraExcluded []string) []CompactRecommendation {
	excluded := make(map[string]bool, len(extraExcluded)+len(seedIDs))
	for _, id := range seedIDs {
		excluded[id] = true
	}
	for _, id := range extraExcluded {
		excluded[id] = true
	}
	seeds := make([]catalog.Product, 0, len(seedIDs))
	deviceModels := map[string][]catalog.Product{}
	for _, id := range seedIDs {
		if p, ok := r.product(id); ok {
			seeds = append(seeds, p)
			for _, slug := range recommendationCategorySlugs(r.w, p.CategoryID) {
				for accessory, rule := range recommendationComplements[slug] {
					if rule == complementModel {
						deviceModels[accessory] = append(deviceModels[accessory], p)
					}
				}
			}
		}
	}
	groups := make([][]recommendationCandidate, 0, len(seeds))
	for _, seed := range seeds {
		rows := r.candidates(seed, excluded, true)
		rows = slices.DeleteFunc(rows, func(row recommendationCandidate) bool {
			models := deviceModels[r.w.publicIndex.categories[row.product.CategoryID].Slug]
			return len(models) > 0 && !slices.ContainsFunc(models, func(device catalog.Product) bool { return verifiedModelComplement(device, row.product) })
		})
		groups = append(groups, rows[:min(len(rows), maxCartRecommendations)])
	}
	out := []CompactRecommendation{}
	appendCandidate := func(row recommendationCandidate) {
		p := row.product
		if excluded[p.ID] || len(out) >= maxCartRecommendations {
			return
		}
		excluded[p.ID] = true
		card, _, ok := listingCardWithOffers(r.w, p, ListingQuery{InStock: true},
			[]PublicOffer{row.offer}, matchListingVariants(r.w, p, nil))
		if ok && card.Price != nil {
			out = append(out, CompactRecommendation{ID: card.ID, Name: card.Name, CategoryName: card.CategoryName,
				URL: card.URL, ImageURL: card.ImageURL, Price: *card.Price})
		}
	}
	// Give different cart products a first choice, starting with their best
	// complements. Fill the other slots by match quality in round-robin order.
	first := make([]bool, len(groups))
	for tier := recommendationComplement; tier > recommendationNone && len(out) < maxCartRecommendations; tier-- {
		for i, rows := range groups {
			if first[i] {
				continue
			}
			for _, row := range rows {
				if row.match == tier && !excluded[row.product.ID] {
					appendCandidate(row)
					first[i] = true
					break
				}
			}
		}
	}
	for tier := recommendationComplement; tier > recommendationNone && len(out) < maxCartRecommendations; tier-- {
		for offset := 0; offset < maxCartRecommendations && len(out) < maxCartRecommendations; offset++ {
			for _, rows := range groups {
				if offset < len(rows) && rows[offset].match == tier {
					appendCandidate(rows[offset])
				}
			}
		}
	}
	return out
}

func (s *Service) ProductRecommendations(ctx context.Context, token string) ([]ListingCard, error) {
	id, err := s.resolveCatalogToken(ctx, "product", token)
	if err != nil {
		return nil, err
	}
	// Use a global stamp: a change to any recommended item's availability
	// must invalidate the result even when the source PDP remains unchanged.
	return cachedPublicWithStamp(ctx, s, "recommendations", "", id, time.Minute, func(ctx context.Context, stamp *CatalogStamp) ([]ListingCard, error) {
		w, err := s.listingSnapshot(ctx, stamp)
		if err != nil {
			return nil, err
		}
		return newRecommendationCatalog(w).productCards(id)
	})
}

func (s *Service) CartRecommendations(ctx context.Context, seeds, exclude []string) ([]CompactRecommendation, error) {
	if len(seeds) > MaxRecommendationCartProducts || len(exclude) > MaxRecommendationCartProducts {
		return nil, ErrInvalid
	}
	if len(seeds) == 0 {
		return []CompactRecommendation{}, nil
	}
	seeds = slices.Clone(seeds)
	slices.Sort(seeds)
	seeds = slices.Compact(seeds)
	repo, canStamp := s.repository.(PublicCatalogRepository)
	if !canStamp || s.publicCache == nil {
		w, err := s.publicSnapshot(ctx, "")
		if err != nil {
			return nil, err
		}
		return newRecommendationCatalog(w).cartCards(seeds, exclude), nil
	}
	// Reuse the versioned public catalog projection, never cache a cart result.
	for attempt := 0; attempt < 3; attempt++ {
		stamp, err := repo.CatalogStamp(ctx, "")
		if err != nil {
			return nil, err
		}
		if stamp.NextExpiry != nil && !s.clock.Now().Before(*stamp.NextExpiry) {
			if err = s.ReleaseExpiredCommerce(ctx); err != nil {
				return nil, err
			}
			continue
		}
		w, err := s.listingSnapshot(ctx, &stamp)
		if err != nil {
			return nil, err
		}
		out := newRecommendationCatalog(w).cartCards(seeds, exclude)
		current, err := repo.CatalogStamp(ctx, "")
		if err != nil {
			return nil, err
		}
		if sameStamp(stamp, current, "recommendations", "") {
			return out, nil
		}
	}
	return nil, errCatalogChanging
}
