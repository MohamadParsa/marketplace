package httptransport

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

const storefrontName = "فروشگاه اینترنتی چریوا"
const storefrontSchemaID = "cherriva-structured-data"
const storefrontIndexMeta = `<meta name="robots" content="index, follow">`

func (s StorefrontSEO) isCanonicalHost(host string) bool {
	return s.origin != nil && s.origin.Scheme == "https" &&
		backoffice.VitrineHost(host) == backoffice.VitrineHost(s.origin.Host)
}

type schemaNode map[string]any

type structuredData struct {
	Context string       `json:"@context"`
	Graph   []schemaNode `json:"@graph"`
}

type StorefrontSEO struct {
	origin             *url.URL
	vitrine            backoffice.VitrinePublic
	torobFeedAliasHost string
}

// Never derive public metadata from Host or Forwarded headers.
func NewStorefrontSEO(origin string, local bool) StorefrontSEO {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return StorefrontSEO{}
	}
	if u.Scheme != "https" {
		ip := net.ParseIP(u.Hostname())
		if !local || u.Scheme != "http" || (u.Hostname() != "localhost" && !ip.IsLoopback()) {
			return StorefrontSEO{}
		}
	}
	return StorefrontSEO{origin: u}
}

func (s StorefrontSEO) scoped(ctx context.Context) StorefrontSEO {
	site := backoffice.VitrineFromContext(ctx)
	if site.ID == "" {
		return s
	}
	out := NewStorefrontSEO("https://"+site.CanonicalHost, false)
	out.vitrine = site.VitrinePublic
	return out
}

func (s StorefrontSEO) absolute(path string) string {
	if s.origin == nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return ""
	}
	u, err := url.Parse(projectCatalogURL(path))
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || strings.Contains(u.Path, "\\") {
		return ""
	}
	return s.origin.ResolveReference(u).String()
}

func graph(nodes ...schemaNode) *structuredData {
	return &structuredData{Context: "https://schema.org", Graph: nodes}
}

func structuredDataTag(data *structuredData) string {
	if data == nil {
		return ""
	}
	safe, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return "\n<script id=\"" + storefrontSchemaID + "\" type=\"application/ld+json\">" + string(safe) + "</script>"
}

func (s StorefrontSEO) home() *structuredData {
	home := s.absolute("/")
	if home == "" {
		return nil
	}
	organization := home + "#organization"
	if s.vitrine.ID != "" {
		org := schemaNode{"@type": "Organization", "@id": organization, "url": home, "name": s.vitrine.Name}
		if logo := s.absolute(s.vitrine.LogoURL); logo != "" {
			org["logo"] = logo
		}
		return graph(org, schemaNode{"@type": "WebSite", "@id": home + "#website", "url": home, "name": s.vitrine.Name, "inLanguage": "fa-IR", "publisher": schemaNode{"@id": organization}})
	}
	return graph(
		schemaNode{"@type": "Organization", "@id": organization, "url": home, "name": storefrontName,
			"alternateName": "Cherriva", "logo": s.absolute("/brand/open-c-main-symbol.svg")},
		schemaNode{"@type": "WebSite", "@id": home + "#website", "url": home, "name": "چریوا",
			"alternateName": "Cherriva", "inLanguage": "fa-IR", "publisher": schemaNode{"@id": organization}},
	)
}

type schemaLink struct {
	name string
	path string
}

func (s StorefrontSEO) breadcrumbs(categories []backoffice.CatalogNav, current schemaLink) schemaNode {
	items := []schemaNode{}
	seen := map[string]bool{}
	appendItem := func(name, path string) {
		address := s.absolute(path)
		if address == "" || strings.TrimSpace(name) == "" || seen[address] {
			return
		}
		items = append(items, schemaNode{"@type": "ListItem", "position": len(items) + 1, "name": name, "item": address})
		seen[address] = true
	}
	appendItem("خانه", "/")
	for _, c := range categories {
		appendItem(c.Name, c.URL)
	}
	appendItem(current.name, current.path)
	if len(items) < 2 {
		return nil
	}
	return schemaNode{"@type": "BreadcrumbList", "itemListElement": items}
}

func canonicalListingPath(d backoffice.ListingResult) string {
	path := d.CanonicalURL
	if path != "" && d.Page > 1 {
		path += "?page=" + strconv.Itoa(d.Page)
	}
	return path
}

func filteredListing(q backoffice.ListingQuery) bool {
	return q.Q != "" || q.Section != "" || q.Special || q.InStock || q.MinPrice != nil || q.MaxPrice != nil ||
		len(q.NamedAttributes) > 0 || len(q.Attributes) > 0 || len(q.BrandIDs) > 1 || len(q.SellerIDs) > 1 || q.Sort != "default"
}

func (s StorefrontSEO) brand(name, slug, path string) schemaNode {
	node := schemaNode{"@type": "Brand", "name": name}
	if slug != "" && path == "" {
		path = "/brand/" + url.PathEscape(slug)
	}
	if address := s.absolute(path); address != "" && path != "" {
		node["@id"] = address + "#brand"
		node["url"] = address
		node["identifier"] = slug
	}
	return node
}

func (s StorefrontSEO) listing(q backoffice.ListingQuery, d backoffice.ListingResult) *structuredData {
	address := s.absolute(canonicalListingPath(d))
	if address == "" || filteredListing(q) {
		return nil
	}
	current := schemaLink{d.Title, d.CanonicalURL}
	switch {
	case d.Category != nil && len(d.SelectedBrands) == 1:
		current.name = d.SelectedBrands[0].Name
	case d.Category != nil && len(d.SelectedSellers) == 1:
		current.name = d.SelectedSellers[0].Name
	case d.Category != nil:
		current = schemaLink{}
	case len(d.SelectedBrands)+len(d.SelectedSellers) == 0:
		return nil
	}
	crumb := s.breadcrumbs(d.Breadcrumbs, current)
	if crumb == nil {
		return nil
	}
	crumb["@id"] = address + "#breadcrumb"
	page := schemaNode{"@type": "CollectionPage", "@id": address + "#collection", "url": address,
		"name": d.Title, "breadcrumb": schemaNode{"@id": crumb["@id"]}}
	if len(d.SelectedBrands) == 1 {
		brand := d.SelectedBrands[0]
		page["about"] = s.brand(brand.Name, brand.Slug, "")
	}
	items := make([]schemaNode, 0, len(d.Products))
	for i, product := range d.Products {
		// Product cards carry selected offer parameters; the list identifies the canonical PDP.
		path, _, _ := strings.Cut(product.URL, "?")
		link := s.absolute(path)
		if link != "" {
			items = append(items, schemaNode{"@type": "ListItem", "position": i + 1, "name": product.Name, "url": link})
		}
	}
	if len(items) > 0 {
		page["mainEntity"] = schemaNode{"@type": "ItemList", "itemListElement": items}
	}
	return graph(crumb, page)
}

func (s StorefrontSEO) product(ctx context.Context, service *backoffice.Service, d backoffice.ProductDetail) *structuredData {
	address := s.absolute(d.URL)
	if address == "" || d.Content.NoIndex {
		return nil
	}
	node := schemaNode{"@type": "Product", "@id": address + "#product", "url": address, "name": d.Name}
	if description := strings.TrimSpace(d.Content.ShortDescription); description != "" {
		node["description"] = description
	} else if description = strings.TrimSpace(d.Content.SEO.MetaDescription); description != "" {
		node["description"] = description
	}
	if d.PublicCode != "" {
		node["sku"] = d.PublicCode
	}
	if d.Brand != nil && d.Brand.Name != "" {
		node["brand"] = s.brand(d.Brand.Name, d.Brand.Slug, d.Brand.URL)
	}
	var images []string
	for _, path := range d.Gallery {
		if image := s.absolute(path); image != "" {
			images = append(images, image)
		}
	}
	if len(images) != 0 {
		node["image"] = images
	}
	for _, offer := range d.Offers {
		if !d.Active || !d.CheckoutEnabled || offer.ID != d.SelectedOfferID || !offer.Available ||
			offer.Restricted || offer.Price == nil || *offer.Price <= 0 {
			continue
		}
		// Mark up only an offer a regular customer can place, never role exceptions.
		if access, err := service.ReadPurchaseAccess(ctx, ""); err == nil && access.Allowed {
			q := url.Values{
				"variant": {backoffice.PublicReference("v", offer.VariantID)},
				"offer":   {backoffice.PublicReference("o", offer.ID)},
			}
			node["offers"] = schemaNode{"@type": "Offer", "url": s.absolute(d.URL + "?" + q.Encode()),
				"price": *offer.Price, "priceCurrency": "IRR", "availability": "https://schema.org/InStock",
				"seller": schemaNode{"@type": "Organization", "name": offer.StoreName}}
		}
		break
	}
	crumb := s.breadcrumbs(d.Breadcrumbs, schemaLink{d.Name, d.URL})
	if crumb != nil {
		return graph(crumb, node)
	}
	return graph(node)
}
