package backoffice

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

var ErrListingQuery = errors.New("invalid_listing_query")

type ListingQuery struct {
	CategoryID      string
	BrandIDs        []string
	SellerIDs       []string
	NamedAttributes map[string][]string
	Section         string
	Q               string
	Sort            string
	InStock         bool
	Special         bool
	MinPrice        *int64
	MaxPrice        *int64
	Page            int
	PageSize        int
	Attributes      map[string][]string
}
type CatalogNav struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	ParentID string `json:"parent_id,omitempty"`
	Slug     string `json:"slug"`
	IconURL  string `json:"icon_url,omitempty"`
}
type CatalogCategory struct {
	CatalogNav
	Description string `json:"description"`
	EnglishName string `json:"english_name,omitempty"`
}
type ListingFilter struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	Unit        string            `json:"unit,omitempty"`
	Options     []string          `json:"options"`
	Param       string            `json:"param"`
	ValueTokens map[string]string `json:"value_tokens,omitempty"`
}
type ListingCard struct {
	Inactive        bool                  `json:"inactive,omitempty"`
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	CategoryName    string                `json:"category_name"`
	URL             string                `json:"url"`
	ImageURL        string                `json:"image_url,omitempty"`
	Available       bool                  `json:"available"`
	Price           *int64                `json:"price"`
	RegularPrice    int64                 `json:"regular_price,omitempty"`
	DiscountPercent int                   `json:"discount_percent,omitempty"`
	OfferID         string                `json:"offer_id,omitempty"`
	VariantID       string                `json:"variant_id,omitempty"`
	Features        []catalog.CardFeature `json:"features"`
	Colors          []string              `json:"available_colors,omitempty"`
}
type ListingPriceRange struct {
	Min *int64 `json:"min"`
	Max *int64 `json:"max"`
}
type ListingResult struct {
	BrandOptions       []ListingFacetOption         `json:"brand_options"`
	SellerOptions      []ListingFacetOption         `json:"seller_options"`
	SelectedBrands     []ListingFacetOption         `json:"selected_brands"`
	SelectedSellers    []ListingFacetOption         `json:"selected_sellers"`
	SelectedAttributes map[string][]string          `json:"selected_attributes"`
	CompatibleFilters  map[string]map[string]string `json:"compatible_filters,omitempty"`
	CanonicalURL       string                       `json:"canonical_url,omitempty"`
	PriceRange         ListingPriceRange            `json:"price_range"`
	Category           *CatalogCategory             `json:"category"`
	Breadcrumbs        []CatalogNav                 `json:"breadcrumbs"`
	Children           []CatalogNav                 `json:"children"`
	Navigation         []CatalogNav                 `json:"navigation"`
	Products           []ListingCard                `json:"products"`
	Filters            []ListingFilter              `json:"filters"`
	SEO                catalog.SEO                  `json:"seo"`
	Title              string                       `json:"title"`
	Query              string                       `json:"query"`
	Total              int                          `json:"total"`
	Page               int                          `json:"page"`
	PageSize           int                          `json:"page_size"`
	TotalPages         int                          `json:"total_pages"`
	Sort               string                       `json:"sort"`
	SortOptions        []string                     `json:"sort_options"`
	CampaignStatus     string                       `json:"campaign_status,omitempty"`
}

func ParseListingQuery(v url.Values) (ListingQuery, error) {
	q := ListingQuery{Sort: "default", Page: 1, PageSize: 24, Attributes: map[string][]string{}, NamedAttributes: map[string][]string{}}
	for key, values := range v {
		switch key {
		case "utm_source", "utm_medium", "utm_campaign", "utm_content":
			continue
		}
		if strings.HasPrefix(key, "attr.") {
			id := strings.TrimPrefix(key, "attr.")
			if id == "" || len(id) > 128 || len(values) > 20 {
				return q, ErrListingQuery
			}
			seen := map[string]bool{}
			for _, value := range values {
				if value == "" || utf8.RuneCountInString(value) > 160 || seen[value] {
					return q, ErrListingQuery
				}
				seen[value] = true
			}
			q.Attributes[id] = values
			continue
		}
		if key == "brand" || key == "seller" || !isListingFixedParam(key) {
			if len(values) == 0 || len(values) > 20 || !validListingSlug(key) {
				return q, ErrListingQuery
			}
			seen := map[string]bool{}
			for _, value := range values {
				if value == "" || utf8.RuneCountInString(value) > 160 || strings.ContainsAny(value, "\x00\r\n") || seen[value] {
					return q, ErrListingQuery
				}
				if (key == "brand" || key == "seller") && !validListingSlug(value) {
					return q, ErrListingQuery
				}
				seen[value] = true
			}
			switch key {
			case "brand":
				q.BrandIDs = values
			case "seller":
				q.SellerIDs = values
			default:
				q.NamedAttributes[key] = values
			}
			continue
		}
		if len(values) != 1 {
			return q, ErrListingQuery
		}
		value := values[0]
		switch key {
		case "section":
			if !validHomeCollectionSlug(value) {
				return q, ErrListingQuery
			}
			q.Section = value
		case "category":
			q.CategoryID = value
			if len(value) > 128 {
				return q, ErrListingQuery
			}
		case "q":
			q.Q = strings.TrimSpace(value)
			if utf8.RuneCountInString(q.Q) > 80 || strings.ContainsAny(q.Q, "\x00\r\n") {
				return q, ErrListingQuery
			}
		case "sort":
			if value != "default" && value != "newest" && value != "price-asc" && value != "price-desc" && value != "best-selling" {
				return q, ErrListingQuery
			}
			q.Sort = value
		case "in_stock":
			if value != "1" && value != "0" {
				return q, ErrListingQuery
			}
			q.InStock = value == "1"
		case "special":
			if value != "1" && value != "0" {
				return q, ErrListingQuery
			}
			q.Special = value == "1"
		case "min_price", "max_price":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 0 || n > MaxOfferPrice {
				return q, ErrListingQuery
			}
			if key == "min_price" {
				q.MinPrice = &n
			} else {
				q.MaxPrice = &n
			}
		case "page", "page_size":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return q, ErrListingQuery
			}
			if key == "page" {
				if n > 10000 {
					return q, ErrListingQuery
				}
				q.Page = n
			} else {
				if n > 40 {
					return q, ErrListingQuery
				}
				q.PageSize = n
			}
		default:
			return q, ErrListingQuery
		}
	}
	if len(q.Attributes)+len(q.NamedAttributes) > 20 || ((len(q.Attributes) > 0 || len(q.NamedAttributes) > 0) && q.CategoryID == "") || (q.MinPrice != nil && q.MaxPrice != nil && *q.MinPrice > *q.MaxPrice) || (q.Section != "" && q.Special) {
		return q, ErrListingQuery
	}
	return q, nil
}
func catalogNav(w Workspace, c catalog.Category) CatalogNav {
	if w.vitrineCategories != nil && !w.vitrineCategories[c.ParentID] {
		c.ParentID = ""
	}
	u := CategoryURL(c)
	token, e := url.PathUnescape(strings.TrimPrefix(u, "/category/"))
	if e != nil {
		token = c.Slug
	}
	n := CatalogNav{ID: c.ID, Name: c.Name, URL: u, ParentID: c.ParentID, Slug: token}
	if imageAttached(w, c.IconID) {
		n.IconURL = "/catalog/icons/" + url.PathEscape(c.IconID)
	}
	return n
}
func vitrineCategoryVisible(w Workspace, id string) bool {
	return w.vitrineCategories == nil || w.vitrineCategories[id]
}

func publicNavigation(w Workspace) []CatalogNav {
	// Sort each sibling list independently and emit the existing flat parent-linked DTO.
	children := map[string][]catalog.Category{}
	for _, c := range w.Categories {
		if !vitrineCategoryVisible(w, c.ID) {
			continue
		}
		if publicCategory(w, c.ID) != nil {
			children[c.ParentID] = append(children[c.ParentID], c)
		}
	}
	for parent, rows := range children {
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.DisplayPriority != nil && b.DisplayPriority == nil {
				return true
			}
			if a.DisplayPriority == nil && b.DisplayPriority != nil {
				return false
			}
			if a.DisplayPriority != nil && b.DisplayPriority != nil && *a.DisplayPriority != *b.DisplayPriority {
				return *a.DisplayPriority < *b.DisplayPriority
			}
			if a.Name != b.Name {
				return a.Name < b.Name
			}
			return a.ID < b.ID
		})
		children[parent] = rows
	}
	result := []CatalogNav{}
	var appendBranch func(string)
	appendBranch = func(parent string) {
		for _, c := range children[parent] {
			result = append(result, catalogNav(w, c))
			appendBranch(c.ID)
		}
	}
	appendBranch("")
	return result
}

func categoryBindings(w Workspace, id string, role ...string) []catalog.AttributeBinding {
	order := ""
	if len(role) > 0 {
		order = role[0]
	}
	categories := w.Categories
	if w.publicIndex != nil {
		if c, ok := w.publicIndex.categories[id]; ok {
			categories = []catalog.Category{c}
		} else {
			return nil
		}
	}
	for _, c := range categories {
		if c.ID == id {
			bs := append([]catalog.AttributeBinding{}, c.Bindings...)
			sort.Slice(bs, func(i, j int) bool {
				if bs[i].PositionFor(order) == bs[j].PositionFor(order) {
					return bs[i].AttributeID < bs[j].AttributeID
				}
				return bs[i].PositionFor(order) < bs[j].PositionFor(order)
			})
			return bs
		}
	}
	return nil
}
func definitions(w Workspace) map[string]catalog.AttributeDefinition {
	if w.publicIndex != nil {
		return w.publicIndex.definitions
	}
	m := map[string]catalog.AttributeDefinition{}
	for _, a := range w.Attributes {
		m[a.ID] = a
	}
	return m
}
func variantValues(w Workspace, p catalog.Product, v catalog.Variant) map[string]string {
	allowed := map[string]bool{}
	for _, b := range categoryBindings(w, p.CategoryID) {
		allowed[b.AttributeID] = true
	}
	values := map[string]string{}
	for _, a := range p.Attributes {
		if allowed[a.AttributeID] {
			values[a.AttributeID] = a.Value
		}
	}
	for _, a := range v.Values {
		if allowed[a.AttributeID] {
			values[a.AttributeID] = a.Value
		}
	}
	return values
}
func matchesAttributes(defs map[string]catalog.AttributeDefinition, values map[string]string, attrs map[string][]string) bool {
	for id, choices := range attrs {
		raw := NormalizeSearch(values[id])
		spec, visible := publicSpecification(defs[id], values[id])
		if !visible {
			return false
		}
		display := NormalizeSearch(spec.Value)
		ok := slices.ContainsFunc(choices, func(v string) bool {
			normalized := NormalizeSearch(v)
			return normalized == raw || normalized == display
		})
		if !ok {
			return false
		}
	}
	return true
}
func productVariants(w Workspace, p catalog.Product) []catalog.Variant {
	vs := []catalog.Variant{}
	variants := w.Variants
	if w.publicIndex != nil {
		variants = w.publicIndex.variants[p.ID]
	}
	for _, v := range variants {
		if v.ProductID == p.ID {
			vs = append(vs, v)
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].ID < vs[j].ID })
	return vs
}
func productCreatedAt(w Workspace, p catalog.Product) time.Time {
	if !p.CreatedAt.IsZero() {
		return p.CreatedAt
	}
	var created time.Time
	for _, a := range w.Audit {
		if a.Action == "catalog.product.create" && a.Target == p.ID && (created.IsZero() || a.At.Before(created)) {
			created = a.At
		}
	}
	return created
}
func listingFeatures(w Workspace, p catalog.Product, v catalog.Variant) []catalog.CardFeature {
	result := []catalog.CardFeature{}
	values := variantValues(w, p, v)
	defs := definitions(w)
	for _, b := range categoryBindings(w, p.CategoryID, "card") {
		if len(result) >= w.DisplaySettings.CardAttributeLimit {
			break
		}
		a, ok := defs[b.AttributeID]
		if b.Card && ok {
			if spec, visible := publicSpecification(a, values[a.ID]); visible {
				result = append(result, spec)
			}
		}
	}
	return result
}

type listingVariantMatches struct {
	byID  map[string]catalog.Variant
	first catalog.Variant
}

func matchListingVariants(w Workspace, p catalog.Product, attrs map[string][]string) listingVariantMatches {
	m := listingVariantMatches{byID: map[string]catalog.Variant{}}
	defs := definitions(w)
	for _, v := range productVariants(w, p) {
		if len(attrs) > 0 && !matchesAttributes(defs, variantValues(w, p, v), attrs) {
			continue
		}
		m.byID[v.ID] = v
		if m.first.ID == "" {
			m.first = v
		}
	}
	return m
}
func listingCard(w Workspace, p catalog.Product, q ListingQuery) (ListingCard, bool) {
	card, display, ok := listingCardWithOffers(w, p, q, catalogOffers(w, p, len(q.SellerIDs) > 0), matchListingVariants(w, p, q.Attributes))
	if ok {
		card.Features = listingFeatures(w, p, display)
	}
	return card, ok
}
func listingCardWithOffers(w Workspace, p catalog.Product, q ListingQuery, offers []PublicOffer, matches listingVariantMatches) (ListingCard, catalog.Variant, bool) {
	c := publicCategory(w, p.CategoryID)
	if c == nil || p.Status != "published" || !validBrand(w, p.BrandID) {
		return ListingCard{}, catalog.Variant{}, false
	}
	card := ListingCard{Inactive: !p.IsActive(), ID: p.ID, Name: p.Name, CategoryName: c.Name, URL: ProductURL(p), Features: []catalog.CardFeature{}}
	if imageAttached(w, p.ImageID) {
		card.ImageURL = "/catalog/icons/" + url.PathEscape(p.ImageID)
	}
	matching, display := matches.byID, matches.first
	if len(q.Attributes) > 0 && len(matching) == 0 {
		return card, display, false
	}
	matchingSeller := len(q.SellerIDs) == 0
	for _, o := range offers {
		v, ok := matching[o.VariantID]
		if !ok || (len(q.SellerIDs) > 0 && !slices.Contains(q.SellerIDs, o.listingStoreID)) {
			continue
		}
		matchingSeller = true
		if !o.listingAvailable {
			if display.ID == "" || len(q.SellerIDs) > 0 {
				display = v
			}
			continue
		}
		if q.MinPrice != nil && o.Price < *q.MinPrice {
			continue
		}
		if q.MaxPrice != nil && o.Price > *q.MaxPrice {
			continue
		}
		card.Available = true
		price := o.Price
		card.Price = &price
		card.OfferID = o.ID
		card.VariantID = o.VariantID
		if len(q.SellerIDs) > 0 || len(q.Attributes) > 0 || q.MinPrice != nil || q.MaxPrice != nil {
			card.URL += "?" + (url.Values{"offer": {o.ID}, "variant": {o.VariantID}}).Encode()
		}
		display = v
		if o.RegularPrice > o.Price {
			card.RegularPrice = o.RegularPrice
			card.DiscountPercent = int((o.RegularPrice - o.Price) * 100 / o.RegularPrice)
		}
		break
	}
	// A price filter must not turn an otherwise available product into a fake unavailable one.
	if !matchingSeller || (!card.Available && (q.InStock || q.Special || q.MinPrice != nil || q.MaxPrice != nil)) {
		return card, display, false
	}
	if q.Special && card.RegularPrice == 0 {
		return card, display, false
	}
	return card, display, true
}
func BuildListing(w Workspace, q ListingQuery) (ListingResult, error) {
	return BuildListingWithSales(w, q, BuildCatalogSales(w).Counts(time.Now()))
}
func BuildListingWithSales(w Workspace, q ListingQuery, sales map[string]int64) (ListingResult, error) {
	if q.CategoryID != "" && !vitrineCategoryVisible(w, q.CategoryID) {
		return ListingResult{}, ErrNotFound
	}
	w = indexedCatalog(w)
	if q.Page < 1 || q.Page > 10000 || q.PageSize < 1 || q.PageSize > 40 {
		return ListingResult{}, ErrListingQuery
	}
	result := ListingResult{Breadcrumbs: []CatalogNav{}, Children: []CatalogNav{}, Navigation: publicNavigation(w), Products: []ListingCard{}, Filters: []ListingFilter{}, Page: q.Page, PageSize: q.PageSize, Sort: q.Sort, SortOptions: []string{"default", "newest", "price-asc", "price-desc", "best-selling"}, Title: "جست‌وجوی کالا", Query: q.Q}
	var selected map[string]int
	if q.Section != "" {
		collection := publishedHomeCollection(w, q.Section)
		if collection == nil {
			return result, ErrNotFound
		}
		if collection.Published == nil {
			result.Title = "این کمپین پایان یافته است"
			result.CampaignStatus = "ended"
			return result, nil
		}
		result.Title = collection.Published.Title
		result.SEO.MetaDescription = collection.Published.Description
		result.CampaignStatus = collection.Published.Campaign.status(catalogTime(w))
		if result.CampaignStatus == "ended" || result.CampaignStatus == "scheduled" {
			return result, nil
		}
		if result.CampaignStatus == "active" {
			q.InStock = true
		}
		selected = make(map[string]int, len(collection.Published.Products.ProductIDs))
		for index, id := range collection.Published.Products.ProductIDs {
			selected[id] = index + 1
		}
	}
	var scope map[string]bool
	if q.CategoryID != "" {
		c := publicCategory(w, q.CategoryID)
		if c == nil {
			return result, ErrNotFound
		}
		scope = map[string]bool{c.ID: true}
		result.Category = &CatalogCategory{CatalogNav: catalogNav(w, *c), Description: c.Description, EnglishName: c.EnglishName}
		if selected == nil {
			result.Title = c.Name
			result.SEO = c.SEO
		}
		seen := map[string]bool{}
		current := c
		for current != nil && vitrineCategoryVisible(w, current.ID) && !seen[current.ID] {
			seen[current.ID] = true
			result.Breadcrumbs = append([]CatalogNav{catalogNav(w, *current)}, result.Breadcrumbs...)
			current = publicCategory(w, current.ParentID)
		}
		// Public navigation visits each parent before its children.
		for _, n := range result.Navigation {
			if scope[n.ParentID] {
				scope[n.ID] = true
			}
			if n.ParentID == c.ID {
				result.Children = append(result.Children, n)
			}
		}
	}
	defs := definitions(w)
	keys := filterKeys(w, q.CategoryID)
	allowed := map[string]bool{}
	if result.Category != nil {
		for _, b := range categoryBindings(w, q.CategoryID, "filter") {
			if b.Filter {
				if a, ok := defs[b.AttributeID]; ok {
					allowed[a.ID] = true
					result.Filters = append(result.Filters, ListingFilter{ID: a.ID, Name: a.Name, Kind: a.Kind, Unit: a.Unit, Options: []string{}, Param: keys[a.ID], ValueTokens: optionTokens(a, keys[a.ID])})
				}
			}
		}
	}
	for id, values := range q.Attributes {
		a, ok := defs[id]
		if !ok || !allowed[id] {
			return result, ErrListingQuery
		}
		for _, v := range values {
			if a.Kind == "enum" {
				valid := false
				options := a.Options
				if isWarranty(a) {
					options = append(warrantyOptions(a), a.Options...)
				}
				valid = slices.Contains(options, v)
				if !valid {
					return result, ErrListingQuery
				}
			}
			if a.Kind == "number" {
				n, e := strconv.ParseFloat(v, 64)
				if e != nil || n != n || n > 1e15 || n < -1e15 {
					return result, ErrListingQuery
				}
			}
		}
	}
	candidates := []catalog.Product{}
	brands, sellers := brandFacetIndex(w), sellerFacetIndex(w)
	tokens := listingSearchTokens(q.Q)
	searchRanks := map[string]searchMatch{}
	skuKey := ""
	var brandTerms map[string][]string
	if len(tokens) != 0 {
		skuKey = skuSearchKey(tokens)
		brandTerms = make(map[string][]string, len(w.Brands))
		for _, brand := range w.Brands {
			brandTerms[brand.ID] = brandSearchTokens(brand, brands.byID[brand.ID].Slug)
		}
	}
	for _, p := range w.Products {
		if p.Status != "published" || publicCategory(w, p.CategoryID) == nil || !validBrand(w, p.BrandID) ||
			(scope != nil && !scope[p.CategoryID]) || (selected != nil && selected[p.ID] == 0) {
			continue
		}
		if q.Q != "" {
			if len(tokens) == 0 {
				continue
			}
			rank := matchListingSearch(w, p, tokens, brandTerms[p.BrandID], skuKey)
			if rank == searchNone {
				continue
			}
			searchRanks[p.ID] = rank
		}
		candidates = append(candidates, p)
	}
	optionsByFilter := make(map[string]map[string]bool, len(result.Filters))
	for _, filter := range result.Filters {
		optionsByFilter[filter.ID] = map[string]bool{}
	}
	if len(optionsByFilter) != 0 {
		for _, p := range candidates {
			for _, v := range productVariants(w, p) {
				for id, value := range variantValues(w, p, v) {
					if options := optionsByFilter[id]; options != nil {
						if spec, visible := publicSpecification(defs[id], value); visible {
							options[spec.Value] = true
						}
					}
				}
			}
		}
	}
	for i := range result.Filters {
		f := &result.Filters[i]
		for v := range optionsByFilter[f.ID] {
			f.Options = append(f.Options, v)
		}
		sort.Slice(f.Options, func(i, j int) bool {
			if f.Kind == "number" {
				a, e := strconv.ParseFloat(f.Options[i], 64)
				b, e2 := strconv.ParseFloat(f.Options[j], 64)
				if e == nil && e2 == nil && a != b {
					return a < b
				}
			}
			return f.Options[i] < f.Options[j]
		})
	}
	result.SelectedBrands = listingFacetSelection(brands, q.BrandIDs)
	result.SelectedSellers = listingFacetSelection(sellers, q.SellerIDs)
	result.SelectedAttributes = map[string][]string{}
	for id, values := range q.Attributes {
		a := defs[id]
		selected := slices.Clone(values)
		for i, value := range selected {
			if isWarranty(a) && !slices.Contains(warrantyOptions(a), value) {
				selected[i] = warrantyValue(a, value)
			}
		}
		result.SelectedAttributes[keys[id]] = selected
	}
	if len(q.Attributes) > 0 {
		result.CompatibleFilters = map[string]map[string]string{}
		for _, c := range result.Navigation {
			if c.ID == q.CategoryID {
				continue
			}
			matches := map[string]string{}
			for id, key := range filterKeys(w, c.ID) {
				if _, active := q.Attributes[id]; active {
					matches[keys[id]] = key
				}
			}
			if len(matches) > 0 {
				result.CompatibleFilters[c.Slug] = matches
			}
		}
	}
	result.CanonicalURL = listingPath(result.Category, result.SelectedBrands, result.SelectedSellers)
	type rankedCard struct {
		ListingCard
		productIndex int
		display      catalog.Variant
		createdAt    time.Time
	}
	cards := make([]rankedCard, 0, len(candidates))
	visibleBrands, visibleSellers := map[string]bool{}, map[string]bool{}
	for i, p := range candidates {
		offers := catalogOffers(w, p, true)
		matches := matchListingVariants(w, p, q.Attributes)
		if len(q.BrandIDs) == 0 || slices.Contains(q.BrandIDs, p.BrandID) {
			for _, offer := range offers {
				if visibleSellers[offer.listingStoreID] || ((q.InStock || q.Special || q.MinPrice != nil || q.MaxPrice != nil) && !offer.listingAvailable) ||
					(q.MinPrice != nil && offer.Price < *q.MinPrice) || (q.MaxPrice != nil && offer.Price > *q.MaxPrice) || (q.Special && offer.RegularPrice <= offer.Price) {
					continue
				}
				if _, ok := matches.byID[offer.VariantID]; ok {
					visibleSellers[offer.listingStoreID] = true
				}
			}
		}
		brandMatches := len(q.BrandIDs) == 0 || slices.Contains(q.BrandIDs, p.BrandID)
		if brandMatches {
			extendListingPriceRange(&result.PriceRange, q, offers, matches)
		}
		if !brandMatches && (p.BrandID == "" || visibleBrands[p.BrandID]) {
			continue
		}
		if card, display, ok := listingCardWithOffers(w, p, q, offers, matches); ok {
			if p.BrandID != "" {
				visibleBrands[p.BrandID] = true
			}
			if !brandMatches {
				continue
			}
			cards = append(cards, rankedCard{card, i, display, productCreatedAt(w, p)})
		}
	}
	result.BrandOptions = orderedFacetOptions(brands, visibleBrands, q.BrandIDs)
	result.SellerOptions = orderedFacetOptions(sellers, visibleSellers, q.SellerIDs)
	if result.Category == nil && selected == nil && q.Q == "" && !q.Special {
		if len(result.SelectedBrands) == 1 {
			result.Title = result.SelectedBrands[0].Name
		}
		if len(result.SelectedSellers) == 1 {
			if len(result.SelectedBrands) == 1 {
				result.Title += " · " + result.SelectedSellers[0].Name
			} else {
				result.Title = result.SelectedSellers[0].Name
			}
		}
	}
	sort.Slice(cards, func(i, j int) bool {
		a, b := cards[i], cards[j]
		if selected != nil && (q.Sort == "" || q.Sort == "default") {
			return selected[a.ID] < selected[b.ID]
		}
		if q.Sort == "" || q.Sort == "default" {
			if ar, br := searchRanks[a.ID], searchRanks[b.ID]; ar != br {
				return ar > br
			}
		}
		if a.Available != b.Available {
			return a.Available
		}
		if a.Available && b.Available && *a.Price != *b.Price {
			if q.Sort == "price-asc" {
				return *a.Price < *b.Price
			}
			if q.Sort == "price-desc" {
				return *a.Price > *b.Price
			}
		}
		if q.Sort == "best-selling" && sales[a.ID] != sales[b.ID] {
			return sales[a.ID] > sales[b.ID]
		}
		if !a.createdAt.Equal(b.createdAt) {
			return a.createdAt.After(b.createdAt)
		}
		return a.ID < b.ID
	})
	if q.CategoryID == "" && selected == nil {
		if q.Special {
			result.Title = "تخفیف‌های ویژه"
		} else if q.Q != "" {
			result.Title = "نتایج جست‌وجوی «" + q.Q + "»"
		}
	}
	if strings.TrimSpace(result.SEO.MetaTitle) == "" {
		result.SEO.MetaTitle = result.Title + " | Cherriva"
	}
	if strings.TrimSpace(result.SEO.MetaDescription) == "" && result.Category != nil {
		text := []rune(strings.Join(strings.Fields(result.Category.Description), " "))
		if len(text) > 400 {
			text = text[:400]
		}
		result.SEO.MetaDescription = string(text)
		if result.SEO.MetaDescription == "" {
			result.SEO.MetaDescription = "مشاهدهٔ " + result.Title + " در چریوا و بررسی قیمت، موجودی و فروشندگان."
		}
	}
	result.Total = len(cards)
	result.TotalPages = (len(cards) + q.PageSize - 1) / q.PageSize
	start := (q.Page - 1) * q.PageSize
	if start < len(cards) {
		end := start + q.PageSize
		if end > len(cards) {
			end = len(cards)
		}
		for _, ranked := range cards[start:end] {
			card := ranked.ListingCard
			product := candidates[ranked.productIndex]
			card.Features = listingFeatures(w, product, ranked.display)
			if card.Available {
				card.Colors = cardColors(w, product, productVariants(w, product), nil, q.SellerIDs)
			}
			result.Products = append(result.Products, card)
		}
	}
	return result, nil
}

// Listing cache misses for different filters/pages can share the same immutable
// catalog projection. The response cache verifies the database stamp again
// after building a result and retries when a concurrent update changed it.
func (s *Service) listingSnapshot(ctx context.Context, stamp *CatalogStamp) (Workspace, error) {
	if VitrineFromContext(ctx).ID != "" {
		return s.publicSnapshot(ctx, "")
	}
	if stamp == nil {
		return s.publicSnapshot(ctx, "")
	}
	c := s.publicCache
	c.listingMu.Lock()
	defer c.listingMu.Unlock()
	if err := ctx.Err(); err != nil {
		return Workspace{}, err
	}
	if c.listingWorkspace.publicIndex != nil && sameStamp(c.listingStamp, *stamp, "listing", "") {
		return c.listingWorkspace, nil
	}
	w, err := s.publicSnapshot(ctx, "")
	if err != nil {
		return Workspace{}, err
	}
	w = indexedCatalog(w)
	c.listingStamp, c.listingWorkspace = *stamp, w
	return w, nil
}

func (s *Service) PublicListing(ctx context.Context, q ListingQuery) (ListingResult, error) {
	if q.CategoryID != "" {
		id, e := s.resolveCatalogToken(ctx, "category", q.CategoryID)
		if e != nil {
			return ListingResult{}, e
		}
		q.CategoryID = id
	}

	if len(q.BrandIDs) > 0 || len(q.SellerIDs) > 0 || len(q.NamedAttributes) > 0 {
		directory, e := cachedPublic(ctx, s, "listing-facet-directory", "__shared__", q.CategoryID, time.Minute, func(ctx context.Context) (listingDirectory, error) {
			w, err := s.publicSnapshot(ctx, "__shared__")
			if err != nil {
				return listingDirectory{}, err
			}
			if q.CategoryID != "" && (publicCategory(w, q.CategoryID) == nil || !vitrineCategoryVisible(w, q.CategoryID)) {
				return listingDirectory{}, ErrNotFound
			}
			return buildListingDirectory(w, q.CategoryID), nil
		})
		if e != nil {
			return ListingResult{}, e
		}
		if e = directory.normalize(&q); e != nil {
			return ListingResult{}, e
		}
	}
	attrs := map[string][]string{}
	for k, v := range q.Attributes {
		attrs[k] = append([]string{}, v...)
		sort.Strings(attrs[k])
	}
	q.Attributes = attrs
	if q.Sort == "" {
		q.Sort = "default"
	}
	var salesRevision int64
	now := s.clock.Now()
	if q.Sort == "best-selling" {
		if r, ok := s.repository.(CatalogSalesRepository); ok {
			var e error
			salesRevision, e = r.CatalogSalesRevision(ctx)
			if e != nil {
				return ListingResult{}, e
			}
		}
	}
	var cacheArgs any = q
	if q.Sort == "best-selling" {
		cacheArgs = struct {
			Query         ListingQuery
			SalesRevision int64
			Minute        int64
		}{q, salesRevision, now.Unix() / 60}
	}
	return cachedPublicWithStamp(ctx, s, "listing", "", cacheArgs, time.Minute, func(ctx context.Context, stamp *CatalogStamp) (ListingResult, error) {
		w, e := s.listingSnapshot(ctx, stamp)
		if e != nil {
			return ListingResult{}, e
		}
		if q.Sort == "best-selling" {
			var projection CatalogSales
			if r, ok := s.repository.(CatalogSalesRepository); ok {
				projection, e = r.CatalogSales(ctx)
			} else {
				var private Workspace
				private, e = s.repository.Snapshot(ctx)
				if e == nil {
					projection = BuildCatalogSales(private)
				}
			}
			if e != nil {
				return ListingResult{}, e
			}
			return BuildListingWithSales(w, q, projection.Counts(now))
		}
		return BuildListingWithSales(w, q, nil)
	})
}

type Suggestion struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Kind        string `json:"kind"`
	Unavailable bool   `json:"unavailable,omitempty"`
}

func brandSearchTokens(brand catalog.Brand, slug string) []string {
	labels := []string{brand.Name, brand.EnglishName, slug}
	labels = append(labels, brand.SlugAliases...)
	return listingSearchTokens(strings.Join(labels, " "))
}

func (s *Service) Suggestions(ctx context.Context, query string) ([]Suggestion, error) {
	if utf8.RuneCountInString(query) > 80 {
		return nil, ErrListingQuery
	}
	query = NormalizeSearch(query)
	return cachedPublicWithStamp(ctx, s, "suggestions", "", query, 30*time.Second, func(ctx context.Context, stamp *CatalogStamp) ([]Suggestion, error) {
		return s.buildSuggestions(ctx, query, stamp)
	})
}
func (s *Service) buildSuggestions(ctx context.Context, query string, stamp *CatalogStamp) ([]Suggestion, error) {
	result := []Suggestion{}
	if strings.TrimSpace(query) == "" {
		return result, nil
	}
	if utf8.RuneCountInString(query) > 80 {
		return nil, ErrListingQuery
	}
	w, e := s.listingSnapshot(ctx, stamp)
	if e != nil {
		return nil, e
	}
	q, e := ParseListingQuery(url.Values{"q": {query}, "page_size": {"6"}})
	if e != nil {
		return nil, e
	}
	w = indexedCatalog(w)
	data, e := BuildListing(w, q)
	if e != nil {
		return nil, e
	}
	tokens := listingSearchTokens(query)
	if len(tokens) == 0 {
		return result, nil
	}
	index := brandFacetIndex(w)
	matches := make(map[string]bool)
	for _, product := range w.Products {
		if product.Status == "published" && publicCategory(w, product.CategoryID) != nil {
			matches[product.BrandID] = true
		}
	}
	type brandSuggestion struct {
		Suggestion
		exact bool
	}
	var brands []brandSuggestion
	for _, brand := range w.Brands {
		if !brand.Active || !matches[brand.ID] {
			continue
		}
		slug := index.byID[brand.ID].Slug
		terms := brandSearchTokens(brand, slug)
		if slices.ContainsFunc(tokens, func(token string) bool {
			return !slices.ContainsFunc(terms, func(term string) bool { return strings.HasPrefix(term, token) })
		}) {
			continue
		}
		exact := query == NormalizeSearch(brand.Name) || query == NormalizeSearch(brand.EnglishName) || query == slug
		brands = append(brands, brandSuggestion{Suggestion{ID: brand.ID, Name: brand.Name, URL: brandListingPath(slug), Kind: "brand"}, exact})
	}
	sort.Slice(brands, func(i, j int) bool {
		if brands[i].exact != brands[j].exact {
			return brands[i].exact
		}
		return brands[i].URL < brands[j].URL
	})
	for _, brand := range brands[:min(3, len(brands))] {
		result = append(result, brand.Suggestion)
	}
	for _, p := range data.Products {
		result = append(result, Suggestion{ID: p.ID, Name: p.Name, URL: p.URL, Kind: "product", Unavailable: !p.Available})
	}
	n := 0
	for _, c := range data.Navigation {
		match := true
		for _, t := range tokens {
			match = match && strings.Contains(NormalizeSearch(c.Name), t)
		}
		if match && n < 4 {
			result = append(result, Suggestion{ID: c.ID, Name: c.Name, URL: c.URL, Kind: "category"})
			n++
		}
	}
	return result, nil
}

func (s *Service) PublicNavigation(ctx context.Context) ([]CatalogNav, error) {
	return cachedPublic(ctx, s, "navigation", "__shared__", nil, 5*time.Minute, func(ctx context.Context) ([]CatalogNav, error) {
		w, e := s.publicSnapshot(ctx, "__shared__")
		if e != nil {
			return nil, e
		}
		return publicNavigation(indexedCatalog(w)), nil
	})
}

// Price domain is computed from all buyable matching offers, before the price filter and pagination.
// For special offers, the deterministic representative of each price must itself be discounted,
// matching listingCard's behavior for a range narrowed to that exact price.
func extendListingPriceRange(r *ListingPriceRange, q ListingQuery, offers []PublicOffer, matches listingVariantMatches) {
	seenPrice := map[int64]bool{}
	for _, o := range offers {
		_, match := matches.byID[o.VariantID]
		if !o.listingAvailable || (len(q.SellerIDs) > 0 && !slices.Contains(q.SellerIDs, o.listingStoreID)) || !match || seenPrice[o.Price] {
			continue
		}
		seenPrice[o.Price] = true
		if q.Special && o.RegularPrice <= o.Price {
			continue
		}
		value := o.Price
		if r.Min == nil || value < *r.Min {
			r.Min = &value
		}
		if r.Max == nil || value > *r.Max {
			r.Max = &value
		}
	}
}
