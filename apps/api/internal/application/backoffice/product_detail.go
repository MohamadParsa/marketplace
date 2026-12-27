package backoffice

import (
	"context"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"html"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type ProductBrand struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	URL  string `json:"url"`
}
type PublicProductVariant struct {
	ID        string                   `json:"id"`
	Values    []catalog.AttributeValue `json:"values"`
	Available bool                     `json:"available"`
	ImageURL  string                   `json:"image_url,omitempty"`
}
type PublicProductOffer struct {
	Cancellation *catalog.CancellationSnapshot `json:"cancellation,omitempty"`
	Restricted   bool                          `json:"restricted,omitempty"`
	VariantLabel string                        `json:"variant_label"`
	ID           string                        `json:"id"`
	VariantID    string                        `json:"variant_id"`
	StoreID      string                        `json:"store_id"`
	StoreName    string                        `json:"store_name"`
	LeadDayBasis string                        `json:"lead_day_basis"`
	LeadDays     int                           `json:"lead_days"`
	Available    bool                          `json:"available"`
	Price        *int64                        `json:"price"`
	RegularPrice int64                         `json:"regular_price,omitempty"`
	Version      int                           `json:"version"`
}
type ProductDetail struct {
	Active            bool                          `json:"active"`
	PublicCode        string                        `json:"public_code"`
	ID                string                        `json:"id"`
	Name              string                        `json:"name"`
	EnglishName       string                        `json:"english_name"`
	URL               string                        `json:"url"`
	Version           int                           `json:"version"`
	Category          CatalogNav                    `json:"category"`
	Brand             *ProductBrand                 `json:"brand"`
	Breadcrumbs       []CatalogNav                  `json:"breadcrumbs"`
	Navigation        []CatalogNav                  `json:"navigation"`
	Content           catalog.ProductContent        `json:"content"`
	Gallery           []string                      `json:"gallery"`
	Axes              []catalog.AttributeDefinition `json:"axes"`
	Variants          []PublicProductVariant        `json:"variants"`
	Offers            []PublicProductOffer          `json:"offers"`
	SelectedVariantID string                        `json:"selected_variant_id"`
	SelectedOfferID   string                        `json:"selected_offer_id"`
	Features          []catalog.CardFeature         `json:"features"`
	Specifications    []catalog.CardFeature         `json:"specifications"`
	Interactions      struct {
		Reviews bool `json:"reviews"`
		QA      bool `json:"qa"`
		Notify  bool `json:"notify"`
	} `json:"interactions"`
	CheckoutEnabled bool `json:"checkout_enabled"`
}

func publicProduct(w Workspace, id string) (catalog.Product, error) {
	for _, p := range w.Products {
		if p.ID == id && p.Status == "published" && publicCategory(w, p.CategoryID) != nil && validBrand(w, p.BrandID) {
			return p, nil
		}
	}
	return catalog.Product{}, ErrNotFound
}
func productContent(p catalog.Product) catalog.ProductContent {
	c := catalog.ProductContent{Advantages: []string{}, Disadvantages: []string{}}
	if p.Content != nil {
		c = *p.Content
	}
	if c.Advantages == nil {
		c.Advantages = []string{}
	}
	if c.Disadvantages == nil {
		c.Disadvantages = []string{}
	}
	if c.FullDescription == "" {
		c.FullDescription = "<p>" + strings.ReplaceAll(html.EscapeString(p.Description), "\n", "<br>") + "</p>"
	}
	if strings.TrimSpace(c.SEO.MetaTitle) == "" {
		c.SEO.MetaTitle = p.Name + " | Cherriva"
	}
	if strings.TrimSpace(c.SEO.MetaDescription) == "" {
		text := c.ShortDescription
		if strings.TrimSpace(text) == "" {
			text = p.Description
		}
		text = strings.Join(strings.Fields(text), " ")
		r := []rune(text)
		if len(r) > 400 {
			r = r[:400]
		}
		c.SEO.MetaDescription = string(r)
		if c.SEO.MetaDescription == "" {
			c.SEO.MetaDescription = "بررسی مشخصات، قیمت و موجودی " + p.Name + " در چریوا."
		}
	}
	c.FullDescription = sanitizeProductHTML(c.FullDescription)
	return c
}
func productPhotoURL(w Workspace, id string) string {
	if imageAttached(w, id) {
		return "/catalog/icons/" + url.PathEscape(id)
	}
	return ""
}

func productGallery(w Workspace, p catalog.Product, selected *catalog.Variant) []string {
	images := make([]string, 0, len(p.GalleryIDs)+2)
	if selected != nil {
		images = append(images, selected.ImageID)
	}
	images = append(images, p.ImageID)
	images = append(images, p.GalleryIDs...)
	gallery := make([]string, 0, len(images))
	seen := map[string]bool{}
	for _, image := range images {
		u := productPhotoURL(w, image)
		if u != "" && !seen[u] {
			gallery = append(gallery, u)
			seen[u] = true
		}
	}
	return gallery
}

func productBreadcrumbs(w Workspace, category *catalog.Category) []CatalogNav {
	chain := []CatalogNav{}
	for c := category; c != nil && vitrineCategoryVisible(w, c.ID); c = publicCategory(w, c.ParentID) {
		chain = append(chain, catalogNav(w, *c))
		if c.ParentID == "" {
			break
		}
	}
	slices.Reverse(chain)
	return chain
}

func BuildProductDetail(w Workspace, id, variantID, offerID string, resolveGroup ...bool) (ProductDetail, error) {
	w = indexedCatalog(w)
	result := ProductDetail{CheckoutEnabled: true, Gallery: []string{}, Features: []catalog.CardFeature{}, Variants: []PublicProductVariant{}, Offers: []PublicProductOffer{}, Breadcrumbs: []CatalogNav{}, Specifications: []catalog.CardFeature{}, Navigation: publicNavigation(w)}
	p, err := publicProduct(w, id)
	if err != nil {
		return result, err
	}
	result.Active = p.IsActive()
	result.PublicCode = p.PublicCode
	result.ID, result.Name, result.EnglishName, result.URL, result.Version = p.ID, p.Name, p.EnglishName, ProductURL(p), p.Version
	result.Content = productContent(p)
	// Review submission follows its flag; the Q&A repository capability is applied below.
	policy := catalog.ProductInteractions(p.Content, true, catalog.InteractionCapabilities{Reviews: true})
	result.Interactions.Reviews = policy.Reviews.NewSubmissions
	result.Interactions.QA = policy.QA.NewSubmissions
	category := publicCategory(w, p.CategoryID)
	result.Category = catalogNav(w, *category)
	result.Breadcrumbs = productBreadcrumbs(w, category)
	if brand, ok := brandFacetIndex(w).byID[p.BrandID]; ok {
		result.Brand = &ProductBrand{ID: p.BrandID, Name: brand.Name, Slug: brand.Slug, URL: brandListingPath(brand.Slug)}
	}
	result.Axes = productAxes(w, p)
	vs := productVariants(w, p)
	// Shared definitions can contain hundreds of values. Public choices belong
	// to this product's variants, including declared but unavailable variants.
	for i := range result.Axes {
		a := &result.Axes[i]
		used := map[string]bool{}
		for _, v := range vs {
			for _, value := range v.Values {
				if value.AttributeID == a.ID {
					used[value.Value] = true
				}
			}
		}
		options := make([]string, 0, len(a.Options))
		for _, value := range a.Options {
			if used[value] {
				options = append(options, value)
			}
		}
		a.Options = options
		groups := []catalog.AttributeValueGroup{}
		for _, g := range a.Groups {
			if !g.Active {
				continue
			}
			members := []string{}
			for _, v := range g.Values {
				if used[v] {
					members = append(members, v)
				}
			}
			if len(members) > 0 {
				g.Values = members
				groups = append(groups, g)
			}
		}
		a.Groups = groups
	}
	availableOffers := publicOffers(w, p)
	if variantID == "" {
		if len(availableOffers) > 0 {
			cheapest := availableOffers[0]
			variantID = cheapest.VariantID
			if offerID == "" {
				offerID = cheapest.ID
			}
		} else if len(vs) > 0 {
			variantID = vs[0].ID
		}
	}
	inStock := make(map[string]bool, len(availableOffers))
	purchasableOffers := make(map[string]PublicOffer, len(availableOffers))
	for _, o := range availableOffers {
		inStock[o.VariantID] = true
		purchasableOffers[o.ID] = o
	}
	var selected *catalog.Variant
	for i, v := range vs {
		result.Variants = append(result.Variants, PublicProductVariant{v.ID, append([]catalog.AttributeValue{}, v.Values...), inStock[v.ID], productPhotoURL(w, v.ImageID)})
		if v.ID == variantID {
			selected = &vs[i]
		}
	}
	if selected == nil && variantID != "" {
		return result, ErrInvalid
	}
	result.SelectedVariantID = variantID
	for _, o := range w.Offers {
		if o.ProductID != p.ID || !equivalentVariant(result.Axes, vs, variantID, o.VariantID) {
			continue
		}
		o, _ = effectiveGoldOffer(w, p.CategoryID, o)
		if o.Price <= 0 {
			continue
		}
		if p.Model == "independent" && p.OwnerStoreID != o.StoreID {
			continue
		}
		for _, st := range w.Stores {
			if st.ID == o.StoreID && st.Active {
				restricted := !StoreAllowsCategory(w, st, p.CategoryID) || !StoreAllowsMethod(st, "cash")
				available, purchasable := purchasableOffers[o.ID]
				view := PublicProductOffer{Cancellation: offerCancellation(w, p.ID, o.VariantID), Restricted: restricted, VariantLabel: realVariantLabel(w, vs, o.VariantID), ID: o.ID, VariantID: o.VariantID, StoreID: st.ID, StoreName: st.Name, LeadDayBasis: string(preparationPolicy(st).DayBasis), LeadDays: st.LeadDays, Available: purchasable, Version: o.Version}
				if purchasable {
					view.Price = &available.Price
					if available.RegularPrice > available.Price {
						view.RegularPrice = available.RegularPrice
					}
				}
				result.Offers = append(result.Offers, view)
				break
			}
		}
	}
	sort.Slice(result.Offers, func(i, j int) bool {
		a, b := result.Offers[i], result.Offers[j]
		if a.Available != b.Available {
			return a.Available
		}
		if a.Available && *a.Price != *b.Price {
			return *a.Price < *b.Price
		}
		if a.LeadDays != b.LeadDays {
			return a.LeadDays < b.LeadDays
		}
		return a.ID < b.ID
	})
	if offerID != "" {
		found := false
		for _, o := range result.Offers {
			if o.ID == offerID {
				found = true
			}
		}
		if !found {
			return result, ErrInvalid
		}
		result.SelectedOfferID = offerID
	} else if len(result.Offers) > 0 {
		for _, o := range result.Offers {
			if o.VariantID == variantID {
				result.SelectedOfferID = o.ID
				break
			}
		}
		if len(resolveGroup) > 0 && resolveGroup[0] {
			result.SelectedOfferID = result.Offers[0].ID
		}
	}
	for _, o := range result.Offers {
		if o.ID == result.SelectedOfferID {
			result.SelectedVariantID = o.VariantID
			for i := range vs {
				if vs[i].ID == o.VariantID {
					selected = &vs[i]
					break
				}
			}
			break
		}
	}
	result.Gallery = productGallery(w, p, selected)
	if selected != nil {
		result.Features = listingFeatures(w, p, *selected)
		result.Specifications = productSpecifications(w, p, *selected)
	}
	return result, nil
}
func productSpecifications(w Workspace, p catalog.Product, v catalog.Variant) []catalog.CardFeature {
	values := variantValues(w, p, v)
	defs := definitions(w)
	bindings := categoryBindings(w, p.CategoryID)
	axes := make(map[string]bool)
	for _, b := range bindings {
		if a, ok := defs[b.AttributeID]; b.Axis && ok && values[b.AttributeID] != "" {
			axes[NormalizeSearch(specificationName(a))] = true
		}
	}
	result := []catalog.CardFeature{}
	for _, b := range bindings {
		a, ok := defs[b.AttributeID]
		spec, visible := publicSpecification(a, values[b.AttributeID])
		if ok && visible && (b.Axis || a.Name == spec.Name || !axes[NormalizeSearch(spec.Name)]) {
			result = append(result, spec)
		}
	}
	return result
}

func (s *Service) PublicProduct(ctx context.Context, id, variant, offer string, resolveGroup ...bool) (ProductDetail, error) {
	if id == "" || len(id) > 128 || len(variant) > 128 || len(offer) > 128 {
		return ProductDetail{}, ErrInvalid
	}
	resolved, e := s.resolveCatalogToken(ctx, "product", id)
	if e != nil {
		return ProductDetail{}, e
	}
	id = resolved
	result, err := cachedPublic(ctx, s, "product", id, []string{variant, offer, strconv.FormatBool(len(resolveGroup) > 0 && resolveGroup[0]), "reviews", "qa", "warranty-display"}, 10*time.Minute, func(ctx context.Context) (ProductDetail, error) {
		w, e := s.publicSnapshot(ctx, id)
		if e != nil {
			return ProductDetail{}, e
		}
		detail, err := BuildProductDetail(w, id, variant, offer, resolveGroup...)
		if err != nil {
			return detail, err
		}
		return customerProductDetail(w, detail), nil
	})
	if err == nil {
		result.Interactions.QA = catalog.ProductInteractions(&result.Content, true, catalog.InteractionCapabilities{QA: s.qaRepository() != nil}).QA.NewSubmissions
	}
	return result, err
}

type ProductSelectionInput struct {
	VariantID string `json:"variant_id"`
	OfferID   string `json:"offer_id"`
	Quantity  int    `json:"quantity"`
}
type ProductSelection struct {
	ProductID    string `json:"product_id"`
	VariantID    string `json:"variant_id"`
	OfferID      string `json:"offer_id"`
	Quantity     int    `json:"quantity"`
	UnitPrice    int64  `json:"unit_price"`
	OfferVersion int    `json:"offer_version"`
}

// ValidateSelection creates no cart, order, reservation or financial quote.
func (s *Service) ValidateSelection(ctx context.Context, id string, in ProductSelectionInput) (ProductSelection, error) {
	var result ProductSelection
	if in.Quantity < 1 || in.Quantity > 99 || in.VariantID == "" || in.OfferID == "" || utf8.RuneCountInString(in.VariantID) > 128 || utf8.RuneCountInString(in.OfferID) > 128 {
		return result, ErrInvalid
	}
	resolved, e := s.resolveCatalogToken(ctx, "product", id)
	if e != nil {
		return result, e
	}
	id = resolved
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return result, e
	}
	w = scopeVitrineCatalog(w, VitrineFromContext(ctx))
	p, e := publicProduct(w, id)
	if e != nil {
		return result, e
	}
	d, e := BuildProductDetail(w, id, in.VariantID, in.OfferID)
	if e != nil {
		return result, e
	}
	for _, v := range d.Offers {
		if v.ID == in.OfferID && v.Available {
			for _, o := range w.Offers {
				if o.ID == v.ID && o.VariantID == in.VariantID && o.Stock-o.Reserved >= in.Quantity {
					return ProductSelection{p.ID, in.VariantID, o.ID, in.Quantity, *v.Price, o.Version}, nil
				}
			}
		}
	}
	return result, ErrConflict
}

func equivalentVariant(axes []catalog.AttributeDefinition, variants []catalog.Variant, left, right string) bool {
	if left == right {
		return true
	}
	var a, b *catalog.Variant
	for i := range variants {
		if variants[i].ID == left {
			a = &variants[i]
		}
		if variants[i].ID == right {
			b = &variants[i]
		}
	}
	if a == nil || b == nil {
		return false
	}
	value := func(v *catalog.Variant, id string) string {
		for _, x := range v.Values {
			if x.AttributeID == id {
				return x.Value
			}
		}
		return ""
	}
	aliased := false
	for _, axis := range axes {
		x, y := value(a, axis.ID), value(b, axis.ID)
		if x == y {
			continue
		}
		same := isWarranty(axis) && x != "" && y != "" && warrantyValue(axis, x) == warrantyValue(axis, y)
		for _, g := range axis.Groups {
			if !g.Active {
				continue
			}
			hasX, hasY := false, false
			for _, v := range g.Values {
				hasX = hasX || v == x
				hasY = hasY || v == y
			}
			same = same || (hasX && hasY)
		}
		if !same {
			return false
		}
		aliased = true
	}
	return aliased
}
func realVariantLabel(w Workspace, variants []catalog.Variant, id string) string {
	parts := []string{}
	for _, v := range variants {
		if v.ID != id {
			continue
		}
		for _, x := range v.Values {
			for _, a := range w.Attributes {
				if a.ID == x.AttributeID {
					parts = append(parts, a.Name+": "+x.Value)
					break
				}
			}
		}
		break
	}
	return strings.Join(parts, " · ")
}
