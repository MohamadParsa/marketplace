package backoffice

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type HomeSettings struct {
	Version int        `json:"version"`
	Rails   []HomeRail `json:"rails"`
}
type HomeRail struct {
	Key        string `json:"key"`
	CategoryID string `json:"category_id"`
	Limit      int    `json:"limit"`
}
type CatalogInput struct {
	ProductSEOTemplate   *catalog.ProductSEOTemplate `json:"product_seo_template,omitempty"`
	Active               *bool                       `json:"active,omitempty"`
	DisplayPriority      *int                        `json:"display_priority,omitempty"`
	ClearDisplayPriority bool                        `json:"clear_display_priority,omitempty"`
	Slug                 *string                     `json:"slug,omitempty"`
	ConfirmSlugChange    bool                        `json:"confirm_slug_change,omitempty"`
	Model                string                      `json:"model,omitempty"`
	OwnerStoreID         string                      `json:"owner_store_id,omitempty"`
	Content              *catalog.ProductContent     `json:"content,omitempty"`
	SEO                  *catalog.SEO                `json:"seo,omitempty"`
	Attributes           *[]catalog.AttributeValue   `json:"attributes,omitempty"`
	Name                 string                      `json:"name"`
	EnglishName          string                      `json:"english_name"`
	Description          string                      `json:"description"`
	CategoryID           string                      `json:"category_id"`
	BrandID              string                      `json:"brand_id"`
	ParentID             string                      `json:"parent_id"`
	Published            bool                        `json:"published"`
	PreservePublication  bool                        `json:"preserve_publication,omitempty"`
}

var homeKeys = []string{"mobile", "earbuds", "power-bank", "smartwatch"}
var homeTitles = []string{"موبایل", "هندزفری", "پاوربانک", "ساعت هوشمند"}

func DefaultHomeSettings() HomeSettings {
	h := HomeSettings{Rails: []HomeRail{}}
	for _, key := range homeKeys {
		h.Rails = append(h.Rails, HomeRail{Key: key, Limit: 10})
	}
	return h
}
func IsHomeCatalogAction(a string) bool {
	return a == "homepage.save" || strings.HasPrefix(a, "catalog.")
}
func validCatalogText(c CatalogInput) bool {
	return strings.TrimSpace(c.Name) != "" && utf8.RuneCountInString(c.Name) <= 160 && utf8.RuneCountInString(c.EnglishName) <= 160 && utf8.RuneCountInString(c.Description) <= 4000
}

// Public visibility requires every ancestor to remain published; stored child flags are untouched.
func publicCategory(w Workspace, id string) *catalog.Category {
	if w.publicIndex != nil {
		c, ok := w.publicIndex.categories[id]
		if !ok || !w.publicIndex.visible[id] {
			return nil
		}
		return &c
	}

	byID := map[string]catalog.Category{}
	for _, c := range w.Categories {
		byID[c.ID] = c
	}
	c, ok := byID[id]
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	current := c
	for {
		if seen[current.ID] || !current.Published || current.Archived {
			return nil
		}
		seen[current.ID] = true
		if current.ParentID == "" {
			break
		}
		parent, exists := byID[current.ParentID]
		if !exists {
			return nil
		}
		current = parent
	}
	return &c
}
func validBrand(w Workspace, id string) bool {
	if w.publicIndex != nil {
		return id == "" || w.publicIndex.brands[id]
	}
	if id == "" {
		return true
	}
	for _, b := range w.Brands {
		if b.ID == id && b.Active {
			return true
		}
	}
	return false
}
func imageAttached(w Workspace, id string) bool {
	if w.publicIndex != nil {
		return id != "" && w.publicIndex.media[id]
	}
	if id == "" {
		return false
	}
	for _, m := range w.IconMedia {
		if m.ID == id && (len(m.Data) > 0 || m.Stored) {
			return true
		}
	}
	return false
}
func canPublishProduct(w Workspace, p catalog.Product) bool {
	// Publication validates content and an offer independently of the sales switch.
	p.Active = nil
	return strings.TrimSpace(p.Name) != "" && publicCategory(w, p.CategoryID) != nil && validBrand(w, p.BrandID) && imageAttached(w, p.ImageID) && len(publicOffers(w, p)) > 0
}
func applyHomeCatalog(w *Workspace, c Command, id string, now time.Time) error {
	if c.Action == "homepage.save" {
		if c.Home == nil || c.Version != w.HomeSettings.Version {
			return ErrConflict
		}
		if len(c.Home.Rails) != 4 {
			return ErrInvalid
		}
		next := HomeSettings{Version: w.HomeSettings.Version + 1, Rails: []HomeRail{}}
		used := map[string]bool{}
		for i, key := range homeKeys {
			r := c.Home.Rails[i]
			if r.Key != key || r.Limit < 1 || r.Limit > 10 {
				return ErrInvalid
			}
			if r.CategoryID != "" {
				if publicCategory(*w, r.CategoryID) == nil || used[r.CategoryID] {
					return ErrInvalid
				}
				used[r.CategoryID] = true
			}
			next.Rails = append(next.Rails, r)
		}
		w.HomeSettings = next
		return nil
	}
	if c.Catalog == nil || !validCatalogText(*c.Catalog) {
		return ErrInvalid
	}
	in := *c.Catalog
	in.Name = strings.TrimSpace(in.Name)
	in.EnglishName = strings.TrimSpace(in.EnglishName)
	switch c.Action {
	case "catalog.category.create", "catalog.category.update":
		if in.ProductSEOTemplate != nil && !validProductSEOTemplate(*in.ProductSEOTemplate) {
			return ErrInvalid
		}
		if in.DisplayPriority != nil && (in.ClearDisplayPriority || *in.DisplayPriority < 0 || *in.DisplayPriority > 1000000) {
			return ErrInvalid
		}
		if in.SEO != nil && !validCategorySEO(*in.SEO) {
			return ErrInvalid
		}
		if in.ParentID != "" {
			found := false
			for _, x := range w.Categories {
				if x.ID == in.ParentID && !x.Archived {
					found = true
				}
			}
			if !found {
				return ErrInvalid
			}
		}
		if in.Slug != nil && !ValidCategorySlug(*in.Slug) {
			return ErrInvalid
		}
		if c.Action == "catalog.category.create" {
			slug := DefaultCategorySlug(in.EnglishName)
			if in.Slug != nil {
				slug = *in.Slug
			}
			if !ValidCategorySlug(slug) {
				return ErrInvalid
			}
			if slug != "" {
				for _, other := range w.Categories {
					if other.Slug == slug {
						return ErrConflict
					}
				}
			}
			seo := catalog.SEO{}
			if in.SEO != nil {
				seo = *in.SEO
			}
			w.Categories = append(w.Categories, catalog.Category{DisplayPriority: in.DisplayPriority, Slug: slug, SEO: seo, ID: id, Name: in.Name, EnglishName: in.EnglishName, Description: in.Description, Published: in.Published, ParentID: in.ParentID, Bindings: []catalog.AttributeBinding{}, Version: 1, ProductSEOTemplate: in.ProductSEOTemplate})
			return nil
		}
		for i := range w.Categories {
			x := &w.Categories[i]
			if x.ID != c.Target {
				continue
			}
			if x.Version != c.Version {
				return ErrConflict
			}
			if x.Archived {
				return ErrConflict
			}
			if in.ParentID != x.ParentID {
				return ErrConflict
			}
			if in.Slug != nil && *in.Slug != x.Slug {
				if x.Published && !in.ConfirmSlugChange {
					return ErrInvalid
				}
				for _, other := range w.Categories {
					if other.ID != x.ID && other.Slug == *in.Slug {
						return ErrConflict
					}
				}
				x.Slug = *in.Slug
			}
			if in.ClearDisplayPriority {
				x.DisplayPriority = nil
			} else if in.DisplayPriority != nil {
				priority := *in.DisplayPriority
				x.DisplayPriority = &priority
			}
			x.Name = in.Name
			x.EnglishName = in.EnglishName
			x.Description = in.Description
			x.Published = in.Published
			if in.SEO != nil {
				x.SEO = *in.SEO
			}
			if in.ProductSEOTemplate != nil {
				x.ProductSEOTemplate = in.ProductSEOTemplate
			}
			x.Version++
			return nil
		}
	case "catalog.brand.create", "catalog.brand.update":
		if c.Action == "catalog.brand.update" {
			found := false
			for _, b := range w.Brands {
				if b.ID == c.Target {
					found = true
					break
				}
			}
			if !found {
				return ErrNotFound
			}
		}
		// Keep old blank optional names compatible; nonblank names are unique.
		key := func(v string) string {
			return strings.ToLower(strings.TrimSpace(strings.NewReplacer("ي", "ی", "ك", "ک").Replace(v)))
		}
		for _, b := range w.Brands {
			if c.Action == "catalog.brand.update" && b.ID == c.Target {
				continue
			}
			if (c.Action == "catalog.brand.create" && b.ID == id) || key(b.Name) == key(in.Name) || (in.EnglishName != "" && key(b.EnglishName) == key(in.EnglishName)) {
				return ErrConflict
			}
		}
		index := brandFacetIndex(*w)
		preferred := preferredBrandSlug(id, in.Name, in.EnglishName)
		if c.Action == "catalog.brand.create" {
			slug, aliases, err := saveFacetSlug(index, "brand", id, preferred, in.Slug, nil)
			if err != nil {
				return err
			}
			w.Brands = append(w.Brands, catalog.Brand{ID: id, Slug: slug, SlugAliases: aliases, Name: in.Name, EnglishName: in.EnglishName, Description: strings.TrimSpace(in.Description), Active: in.Published, Version: 1})
			return nil
		}
		for i := range w.Brands {
			x := &w.Brands[i]
			if x.ID == c.Target {
				if x.Version != c.Version {
					return ErrConflict
				}
				slug, aliases, err := saveFacetSlug(index, "brand", x.ID, preferred, in.Slug, x.SlugAliases)
				if err != nil {
					return err
				}
				x.Slug, x.SlugAliases = slug, aliases
				x.Name = in.Name
				x.EnglishName = in.EnglishName
				x.Description = strings.TrimSpace(in.Description)
				x.Active = in.Published
				x.Version++
				return nil
			}
		}
	case "catalog.product.create", "catalog.product.update":
		if in.Content != nil && !validProductContent(*in.Content) {
			return ErrInvalid
		}
		if in.Content != nil {
			c := *in.Content
			c.FullDescription = sanitizeProductHTML(c.FullDescription)
			in.Content = &c
		}
		found := false
		for _, x := range w.Categories {
			if x.ID == in.CategoryID && !x.Archived {
				found = true
			}
		}
		brandAllowed := validBrand(*w, in.BrandID)
		if !brandAllowed && c.Action == "catalog.product.update" {
			for _, old := range w.Products {
				if old.ID == c.Target && old.BrandID == in.BrandID {
					for _, b := range w.Brands {
						if b.ID == in.BrandID {
							brandAllowed = true
						}
					}
					break
				}
			}
		}
		if !found || !brandAllowed {
			return ErrInvalid
		}
		if c.Action == "catalog.product.create" {
			if in.Published {
				return ErrInvalid
			}
			if in.Attributes != nil && !validContentAttributes(*w, in.CategoryID, nil, *in.Attributes) {
				return ErrInvalid
			}
			model := in.Model
			if model == "" {
				model = "shared"
			}
			if model != "shared" && model != "independent" {
				return ErrInvalid
			}
			if model == "shared" && in.OwnerStoreID != "" {
				return ErrInvalid
			}
			if model == "independent" {
				valid := false
				for _, st := range w.Stores {
					if st.ID == in.OwnerStoreID && st.Active {
						valid = true
					}
				}
				if !valid {
					return ErrInvalid
				}
			}
			p := catalog.Product{Active: in.Active, OwnerStoreID: in.OwnerStoreID, CreatedAt: now, ID: id, Name: in.Name, EnglishName: in.EnglishName, Description: in.Description, CategoryID: in.CategoryID, BrandID: in.BrandID, Model: model, Status: "draft", Version: 1, VariantVersion: 1}
			if in.Attributes != nil {
				p.Attributes = append([]catalog.AttributeValue{}, (*in.Attributes)...)
			}
			if in.Content != nil {
				content := *in.Content
				p.Content = &content
			}
			w.Products = append(w.Products, p)
			if len(productAxes(*w, p)) == 0 {
				w.Variants = append(w.Variants, catalog.Variant{ID: "base-" + id, ProductID: id, SKU: variantCode(w, "base-"+id), Values: []catalog.AttributeValue{}, Version: 1})
			}
			return nil
		}
		for i := range w.Products {
			p := &w.Products[i]
			if p.ID != c.Target {
				continue
			}
			if p.Version != c.Version {
				return ErrConflict
			}
			if p.CategoryID != in.CategoryID || in.Model != "" && in.Model != p.Model || in.OwnerStoreID != "" && in.OwnerStoreID != p.OwnerStoreID {
				return ErrConflict
			}
			candidate := *p
			candidate.Name, candidate.BrandID = in.Name, in.BrandID
			if in.Active != nil {
				candidate.Active = in.Active
			}
			if !in.PreservePublication && in.Published && p.Status != "published" && !canPublishProduct(*w, candidate) {
				return ErrInvalid
			}
			if in.Attributes != nil {
				if !validContentAttributes(*w, p.CategoryID, p.Attributes, *in.Attributes) {
					return ErrInvalid
				}
				p.Attributes = append([]catalog.AttributeValue{}, (*in.Attributes)...)
			}
			if in.Content != nil {
				content := *in.Content
				p.Content = &content
			}
			p.Active = candidate.Active
			p.Name = in.Name
			p.EnglishName = in.EnglishName
			p.Description = in.Description
			p.BrandID = in.BrandID
			if !in.PreservePublication {
				if in.Published {
					p.Status = "published"
				} else {
					p.Status = "draft"
				}
			}
			p.Version++
			return nil
		}
	default:
		return ErrInvalid
	}
	return ErrNotFound
}

type PublicOffer struct {
	listingStoreID   string
	listingAvailable bool
	RegularPrice     int64  `json:"regular_price,omitempty"`
	ID               string `json:"id"`
	VariantID        string `json:"variant_id"`
	Price            int64  `json:"price"`
	LeadDayBasis     string `json:"lead_day_basis"`
	LeadDays         int    `json:"lead_days"`
}

func publicOffers(w Workspace, p catalog.Product) []PublicOffer {
	return catalogOffers(w, p, false)
}
func catalogOffers(w Workspace, p catalog.Product, includeOutOfStock bool) []PublicOffer {
	result := []PublicOffer{}
	if !p.IsActive() {
		return result
	}
	offers, variants, stores := w.Offers, w.Variants, w.Stores
	if w.publicIndex != nil {
		offers = w.publicIndex.offers[p.ID]
		variants = w.publicIndex.variants[p.ID]
		stores = nil
		for _, o := range offers {
			if st, ok := w.publicIndex.stores[o.StoreID]; ok {
				stores = append(stores, st)
			}
		}
	}
	for _, o := range offers {
		if o.ProductID != p.ID {
			continue
		}
		o, _ = effectiveGoldOffer(w, p.CategoryID, o)
		if o.Price <= 0 || (!includeOutOfStock && o.Stock-o.Reserved <= 0) || (p.Model == "independent" && p.OwnerStoreID != o.StoreID) {
			continue
		}
		valid := false
		for _, v := range variants {
			if v.ID == o.VariantID && v.ProductID == p.ID {
				valid = true
			}
		}
		if !valid {
			continue
		}
		for _, s := range stores {
			if s.ID == o.StoreID && s.Active && StoreAllowsCategory(w, s, p.CategoryID) && StoreAllowsMethod(s, "cash") {
				result = append(result, PublicOffer{listingStoreID: o.StoreID, listingAvailable: o.Stock-o.Reserved > 0, RegularPrice: o.RegularPrice, ID: o.ID, VariantID: o.VariantID, Price: o.Price, LeadDayBasis: string(preparationPolicy(s).DayBasis), LeadDays: s.LeadDays})
				break
			}
		}
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Price != b.Price {
			return a.Price < b.Price
		}
		if a.LeadDays != b.LeadDays {
			return a.LeadDays < b.LeadDays
		}
		return a.ID < b.ID
	})
	return result
}

type HomeCard struct {
	Appearance      *HomePalette          `json:"appearance,omitempty"`
	RegularPrice    int64                 `json:"regular_price,omitempty"`
	DiscountPercent int                   `json:"discount_percent,omitempty"`
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	CategoryName    string                `json:"category_name"`
	URL             string                `json:"url"`
	ImageURL        string                `json:"image_url"`
	Price           int64                 `json:"price"`
	OfferID         string                `json:"offer_id"`
	VariantID       string                `json:"variant_id"`
	Features        []catalog.CardFeature `json:"features"`
	Colors          []string              `json:"available_colors,omitempty"`
}
type HomeSection struct {
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	CategoryID  string     `json:"category_id"`
	URL         string     `json:"url"`
	Products    []HomeCard `json:"products"`
}

func buildManagedProductRail(w Workspace, id string, config HomeSectionConfig) HomeSection {
	w = indexedCatalog(w)
	source := config.Products
	rail := HomeSection{Key: id, Title: config.Title, Description: config.Description, CategoryID: source.CategoryID, URL: source.MoreURL, Products: []HomeCard{}}
	sellerID := ""
	sellerProducts := map[string]bool{}
	if source.Mode == "seller" {
		sellerID = homeSellerID(w, source.MoreURL)
		if sellerID == "" {
			return rail
		}
		for _, offer := range w.Offers {
			if offer.StoreID == sellerID && offer.Stock > offer.Reserved {
				sellerProducts[offer.ProductID] = true
			}
		}
	}
	products := append([]catalog.Product{}, w.Products...)
	if source.Mode == "manual" {
		byID := make(map[string]catalog.Product, len(products))
		for _, product := range products {
			byID[product.ID] = product
		}
		products = make([]catalog.Product, 0, len(source.ProductIDs))
		for _, id := range source.ProductIDs {
			if p, exists := byID[id]; exists {
				products = append(products, p)
			}
		}
	} else {
		sort.Slice(products, func(i, j int) bool { return products[i].ID < products[j].ID })
	}
	for _, p := range products {
		if len(rail.Products) >= source.Limit {
			break
		}
		if source.Mode == "category" && p.CategoryID != source.CategoryID || sellerID != "" && !sellerProducts[p.ID] {
			continue
		}
		cat := publicCategory(w, p.CategoryID)
		if cat == nil || p.Status != "published" || !validBrand(w, p.BrandID) || !imageAttached(w, p.ImageID) {
			continue
		}
		offers := publicOffers(w, p)
		if sellerID != "" {
			offers = slices.DeleteFunc(offers, func(o PublicOffer) bool { return o.listingStoreID != sellerID })
		}
		if len(offers) != 0 {
			card := makeHomeCard(w, p, *cat, offers)
			card.Appearance = source.ProductStyles[p.ID]
			rail.Products = append(rail.Products, card)
		}
	}
	return rail
}

type HomeCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	ImageURL string `json:"image_url"`
	Count    int    `json:"count"`
}
type HomePage struct {
	Categories       []HomeCategory         `json:"categories"`
	SpecialOffers    []HomeCard             `json:"special_offers"`
	SpecialOffersURL string                 `json:"special_offers_url"`
	Rails            []HomeSection          `json:"rails"`
	Managed          *[]ManagedHomeSection  `json:"managed_sections,omitempty"`
	Banners          []content.PublicBanner `json:"banners"`
}

type ManagedHomeSection struct {
	ID              string             `json:"id"`
	Kind            HomeSectionKind    `json:"kind"`
	Title           string             `json:"title"`
	Description     string             `json:"description"`
	Banners         []PublicHomeBanner `json:"banners,omitempty"`
	IntervalSeconds int                `json:"interval_seconds,omitempty"`
	Circles         []PublicHomeCircle `json:"circles,omitempty"`
	Rail            *HomeSection       `json:"rail,omitempty"`
	LegacySource    string             `json:"legacy_source,omitempty"`
	Appearance      *HomePalette       `json:"appearance,omitempty"`
	ItemAppearance  *HomePalette       `json:"item_appearance,omitempty"`
	HideHeading     bool               `json:"hide_heading,omitempty"`
}

// Suppress a configured category promotion when its category and descendants
// have no purchasable offer. Navigation tiles and the public archive still
// allow customers to browse the category. Other promotion targets retain
// their configured behaviour.
func homePromotionalBanners(w Workspace, items []HomeBannerItem, buyableCategories map[string]bool) []PublicHomeBanner {
	return slices.DeleteFunc(publicHomeBanners(items), func(b PublicHomeBanner) bool {
		link, err := url.Parse(b.Link)
		if err != nil || link.Host != "" || link.Scheme != "" {
			return false
		}
		if link.Path == "/search" {
			if key := link.Query().Get("section"); validHomeCollectionSlug(key) {
				if collection := publishedHomeCollection(w, key); collection != nil && collection.CampaignSlug != "" {
					return collection.Published == nil || collection.Published.Campaign.status(catalogTime(w)) != "active" ||
						len(buildManagedProductRail(w, collection.ID, *collection.Published).Products) == 0
				}
			}
		}
		token, categoryLink := strings.CutPrefix(link.Path, "/category/")
		if !categoryLink || token == "" || strings.Contains(strings.TrimSuffix(token, "/"), "/") {
			return false
		}
		for _, category := range w.Categories {
			if strings.TrimSuffix(link.EscapedPath(), "/") == CategoryURL(category) {
				return !buyableCategories[category.ID]
			}
		}
		return false
	})
}

func buildManagedHome(w Workspace, specials []HomeCard, buyableCategories map[string]bool) *[]ManagedHomeSection {
	if w.HomeSections == nil || w.HomeSections.LayoutVersion == 0 {
		return nil
	}
	out := make([]ManagedHomeSection, 0, len(w.HomeSections.Order))
	for _, id := range w.HomeSections.Order {
		row := findHomeSection(&w, id)
		if row == nil || row.Published == nil {
			continue
		}
		config := *row.Published
		if config.Campaign != nil && config.Campaign.status(catalogTime(w)) != "active" {
			continue
		}
		item := ManagedHomeSection{ID: id, Kind: config.Kind, Title: config.Title, Description: config.Description, LegacySource: config.LegacySource,
			Appearance: config.Appearance, ItemAppearance: config.ItemAppearance, HideHeading: config.HideHeading}
		if config.LegacySource != "" {
			out = append(out, item)
			continue
		}
		switch config.Kind {
		case HomeProducts:
			if config.Products == nil {
				continue
			}
			rail := buildManagedProductRail(w, id, config)
			item.Rail = &rail
		case HomeSpecialOffers:
			if config.Products == nil {
				continue
			}
			item.Rail = &HomeSection{Key: id, Title: config.Title, Description: config.Description,
				URL: config.Products.MoreURL, Products: specials[:min(config.Products.Limit, len(specials))]}
		case HomeCircles, HomeCategoryTiles, HomeBrandLogos:
			item.Circles = publicHomeCircles(config.Circles)
		case HomeSlideshow:
			item.Banners = homePromotionalBanners(w, config.Banners, buyableCategories)
			item.IntervalSeconds = config.IntervalSeconds
		default:
			item.Banners = homePromotionalBanners(w, config.Banners, buyableCategories)
		}
		if len(item.Banners) == 0 && len(item.Circles) == 0 && (item.Rail == nil || len(item.Rail.Products) == 0) {
			continue
		}
		out = append(out, item)
	}
	return &out
}

func BuildHome(w Workspace) HomePage {
	w = indexedCatalog(w)
	result := HomePage{Rails: []HomeSection{}, Categories: []HomeCategory{}, SpecialOffers: []HomeCard{}, SpecialOffersURL: "/offers"}
	specialLimit := 10
	if w.HomeSections != nil {
		for _, id := range w.HomeSections.Order {
			if row := findHomeSection(&w, id); row != nil && row.Published != nil &&
				row.Published.Kind == HomeSpecialOffers && row.Published.Products != nil {
				specialLimit = max(specialLimit, min(100, row.Published.Products.Limit))
			}
		}
	}
	specials := make([]HomeCard, 0, specialLimit)
	h := w.HomeSettings
	if len(h.Rails) != 4 {
		h = DefaultHomeSettings()
	}
	products := append([]catalog.Product{}, w.Products...)
	sort.Slice(products, func(i, j int) bool { return products[i].ID < products[j].ID })
	counts := map[string]int{}
	images := map[string]string{}
	buyableCategories := map[string]bool{}
	for _, p := range products {
		cat := publicCategory(w, p.CategoryID)
		if cat == nil || p.Status != "published" || !validBrand(w, p.BrandID) {
			continue
		}
		offers := publicOffers(w, p)
		if len(offers) == 0 {
			continue
		}
		// Visibility above validated the complete chain, including cycles/missing parents.
		root := cat
		buyableCategories[root.ID] = true
		for root.ParentID != "" {
			root = publicCategory(w, root.ParentID)
			buyableCategories[root.ID] = true
		}
		if !imageAttached(w, p.ImageID) {
			continue
		}
		counts[root.ID]++
		images[root.ID] = "/catalog/icons/" + p.ImageID
		if offers[0].RegularPrice > offers[0].Price && len(specials) < specialLimit {
			specials = append(specials, makeHomeCard(w, p, *cat, offers))
		}
	}
	for _, cat := range w.Categories {
		if !vitrineCategoryVisible(w, cat.ID) {
			continue
		}
		if cat.ParentID != "" || counts[cat.ID] == 0 {
			continue
		}
		img := images[cat.ID]
		if imageAttached(w, cat.IconID) {
			img = "/catalog/icons/" + cat.IconID
		}
		result.Categories = append(result.Categories, HomeCategory{cat.ID, cat.Name, CategoryURL(cat), img, counts[cat.ID]})
	}
	rootRank := map[string]int{}
	for _, r := range h.Rails {
		root := publicCategory(w, r.CategoryID)
		if root == nil {
			continue
		}
		for root.ParentID != "" {
			root = publicCategory(w, root.ParentID)
		}
		if _, exists := rootRank[root.ID]; !exists {
			rootRank[root.ID] = len(rootRank) + 1
		}
	}
	sort.Slice(result.Categories, func(i, j int) bool {
		a, b := result.Categories[i], result.Categories[j]
		ar, br := rootRank[a.ID], rootRank[b.ID]
		if ar == 0 {
			ar = 100
		}
		if br == 0 {
			br = 100
		}
		if ar != br {
			return ar < br
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	for i, key := range homeKeys {
		r := h.Rails[i]
		section := HomeSection{Key: key, Title: homeTitles[i], CategoryID: r.CategoryID, Products: []HomeCard{}}
		cat := publicCategory(w, r.CategoryID)
		if cat != nil {
			section.Title = cat.Name
			section.URL = CategoryURL(*cat)
			for _, p := range products {
				if len(section.Products) >= r.Limit {
					break
				}
				if p.Status != "published" || p.CategoryID != cat.ID || !validBrand(w, p.BrandID) || !imageAttached(w, p.ImageID) {
					continue
				}
				offers := publicOffers(w, p)
				if len(offers) == 0 {
					continue
				}
				section.Products = append(section.Products, makeHomeCard(w, p, *cat, offers))
			}
		}
		result.Rails = append(result.Rails, section)
	}
	result.SpecialOffers = specials[:min(10, len(specials))]
	result.Managed = buildManagedHome(w, specials, buyableCategories)
	return result
}
func (s *Service) PublicHome(ctx context.Context) (HomePage, error) {
	return cachedPublic(ctx, s, "home", "", "warranty-display", 5*time.Minute, func(ctx context.Context) (HomePage, error) {
		w, err := s.publicSnapshot(ctx, "")
		if err != nil {
			return HomePage{}, err
		}
		home := BuildHome(w)
		home.Banners = s.publicBannersFromWorkspace(ctx, w)
		return home, nil
	})
}

func (s *Service) InvalidateHomeCache(ctx context.Context, actor identity.User, key string) (int64, error) {
	if actor.Surface != identity.SurfaceBackoffice || actor.Role != identity.RoleSuperAdmin || !actor.Active {
		return 0, ErrForbidden
	}
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 128 {
		return 0, ErrInvalid
	}
	repo, ok := s.repository.(interface {
		ReviseHomeCache(context.Context, identity.User, string, time.Time) (int64, error)
	})
	if !ok {
		return 0, errors.New("home cache revision store unavailable")
	}
	return repo.ReviseHomeCache(ctx, actor, key, s.clock.Now())
}

func makeHomeCard(w Workspace, p catalog.Product, c catalog.Category, offers []PublicOffer) HomeCard {
	o := offers[0]
	variants := productVariants(w, p)
	card := HomeCard{ID: p.ID, Name: p.Name, CategoryName: c.Name, URL: ProductURL(p), ImageURL: "/catalog/icons/" + p.ImageID, Price: o.Price, OfferID: o.ID, VariantID: o.VariantID}
	card.Colors = cardColors(w, p, variants, offers, nil)
	for _, v := range variants {
		if v.ID == o.VariantID {
			card.Features = listingFeatures(w, p, v)
			break
		}
	}
	if o.RegularPrice > o.Price {
		card.RegularPrice = o.RegularPrice
		card.DiscountPercent = int((o.RegularPrice - o.Price) * 100 / o.RegularPrice)
	}
	return card
}
