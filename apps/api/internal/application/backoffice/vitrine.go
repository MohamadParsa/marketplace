package backoffice

import (
	"context"
	"net"
	"regexp"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

const (
	VitrineCategory = "category"
	VitrineSeller   = "seller"
)

type VitrinePalette struct {
	Primary    string `json:"primary,omitempty"`
	Secondary  string `json:"secondary,omitempty"`
	Background string `json:"background,omitempty"`
}

type VitrineDomain struct {
	Host      string `json:"host"`
	Custom    bool   `json:"custom,omitempty"`
	Verified  bool   `json:"verified"`
	Challenge string `json:"challenge,omitempty"`
}

type VitrinePublic struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Name          string         `json:"name"`
	Theme         string         `json:"theme"`
	LogoURL       string         `json:"logo_url,omitempty"`
	CanonicalHost string         `json:"canonical_host,omitempty"`
	Palette       VitrinePalette `json:"palette"`
}

type Vitrine struct {
	VitrinePublic
	RequestHost       string            `json:"-"`
	Version           int               `json:"version"`
	StoreID           string            `json:"store_id,omitempty"`
	CategoryIDs       []string          `json:"category_ids,omitempty"`
	ShippingMethodIDs []string          `json:"shipping_method_ids,omitempty"`
	PaymentMethodIDs  []string          `json:"payment_method_ids,omitempty"`
	Domains           []VitrineDomain   `json:"domains"`
	Published         bool              `json:"published"`
	SellerReady       bool              `json:"seller_ready"`
	Home              HomeSectionsState `json:"home"`
}

type VitrineRepository interface {
	VerifiedVitrineByHost(context.Context, string, bool) (Vitrine, error)
	Vitrines(context.Context) ([]Vitrine, error)
	Vitrine(context.Context, string) (Vitrine, error)
	SaveVitrine(context.Context, Vitrine, int) (Vitrine, error)
}

func allowsVitrineMethod(ids []string, id string) bool {
	return len(ids) == 0 || slices.Contains(ids, id)
}

func vitrineMayReadPurchase(ctx context.Context, id string) bool {
	site := VitrineFromContext(ctx)
	return site.ID == "" || site.ID == id
}

func vitrineOperation(scope, id string) string {
	if id == "" {
		return scope
	}
	return scope + ":vitrine:" + id
}

type vitrineContextKey struct{}

func WithVitrine(ctx context.Context, site Vitrine) context.Context {
	return context.WithValue(ctx, vitrineContextKey{}, site)
}

func VitrineFromContext(ctx context.Context) Vitrine {
	site, _ := ctx.Value(vitrineContextKey{}).(Vitrine)
	return site
}

func (s *Service) FindVitrineByHost(ctx context.Context, host string, publishedOnly bool) (Vitrine, error) {
	repo, ok := s.repository.(VitrineRepository)
	if !ok {
		return Vitrine{}, ErrNotFound
	}
	return repo.VerifiedVitrineByHost(ctx, host, publishedOnly)
}

var hostnameLabel = regexp.MustCompile("^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$")
var vitrineColor = regexp.MustCompile("^#[0-9a-fA-F]{6}$")
var vitrineAsset = regexp.MustCompile("^/(?:catalog/icons|vitrine-media)/[A-Za-z0-9_-]+$")

func VitrineHost(raw string) string {
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if len(host) > 253 || host == "" {
		return ""
	}
	for _, label := range strings.Split(host, ".") {
		if !hostnameLabel.MatchString(label) {
			return ""
		}
	}
	return host
}

// GatewayReturnHost uses the current verified route of the site captured by the attempt.
func (s *Service) GatewayReturnHost(ctx context.Context, id string) string {
	repo, ok := s.repository.(VitrineRepository)
	if !ok || id == "" {
		return ""
	}
	site, err := repo.Vitrine(ctx, id)
	if err != nil || !site.Published || !domainEnabled(site, site.CanonicalHost) {
		return ""
	}
	return site.CanonicalHost
}

func domainEnabled(site Vitrine, host string) bool {
	return slices.ContainsFunc(site.Domains, func(domain VitrineDomain) bool {
		return domain.Host == host && domain.Verified
	})
}

func normalizeVitrineConfig(site Vitrine) (Vitrine, error) {
	site.Name = strings.TrimSpace(site.Name)
	if site.Kind == VitrineCategory {
		site.Name = "چریوا"
		if len(site.CategoryIDs) == 0 || len(site.CategoryIDs) > 30 || site.StoreID != "" || site.SellerReady {
			return site, ErrInvalid
		}
	} else if site.Kind != VitrineSeller || site.StoreID == "" || len(site.CategoryIDs) != 0 || site.Name == "" {
		return site, ErrInvalid
	}
	if !textBound(site.Name, 100) || (site.LogoURL != "" && !vitrineAsset.MatchString(site.LogoURL)) {
		return site, ErrInvalid
	}
	if !slices.Contains([]string{"cherriva", "gold", "digital", "pet"}, site.Theme) {
		return site, ErrInvalid
	}
	for _, color := range []string{site.Palette.Primary, site.Palette.Secondary, site.Palette.Background} {
		if color != "" && !vitrineColor.MatchString(color) {
			return site, ErrInvalid
		}
	}
	if len(site.Domains) == 0 || len(site.Domains) > 2 {
		return site, ErrInvalid
	}
	seen := map[string]bool{}
	for i := range site.Domains {
		d := &site.Domains[i]
		d.Host = VitrineHost(d.Host)
		if d.Host == "" || !strings.Contains(d.Host, ".") || net.ParseIP(d.Host) != nil || seen[d.Host] {
			return site, ErrInvalid
		}
		seen[d.Host] = true
	}
	site.CanonicalHost = VitrineHost(site.CanonicalHost)
	if !seen[site.CanonicalHost] || (site.Published && !domainEnabled(site, site.CanonicalHost)) {
		return site, ErrInvalid
	}
	return site, nil
}

func (s *Service) requireVitrineProduct(ctx context.Context, id string) error {
	if VitrineFromContext(ctx).ID == "" {
		return nil
	}
	w, err := s.publicSnapshot(ctx, id)
	if err != nil {
		return err
	}
	_, err = publicProduct(w, id)
	return err
}

func vitrineWorkspaceProduct(w Workspace, site Vitrine, product string) bool {
	if site.ID == "" {
		return true
	}
	p, err := publicProduct(w, product)
	return err == nil && vitrineAllowsProduct(w, site, p)
}

func vitrineAllowsProduct(w Workspace, site Vitrine, p catalog.Product) bool {
	switch site.Kind {
	case VitrineCategory:
		return inVitrineCategories(w, p.CategoryID, site.CategoryIDs)
	case VitrineSeller:
		offers := w.Offers
		if w.publicIndex != nil {
			offers = w.publicIndex.offers[p.ID]
		}
		for _, offer := range offers {
			if offer.ProductID == p.ID && offer.StoreID == site.StoreID {
				return true
			}
		}
		return false
	default:
		return site.ID == ""
	}
}

func vitrineAllowsOffer(w Workspace, site Vitrine, offer catalog.Offer) bool {
	if site.ID == "" {
		return true
	}
	if site.Kind == VitrineSeller {
		return site.StoreID == offer.StoreID
	}
	p, err := publicProduct(w, offer.ProductID)
	return err == nil && vitrineAllowsProduct(w, site, p)
}

func inVitrineCategories(w Workspace, category string, roots []string) bool {
	parents := map[string]string{}
	for _, c := range w.Categories {
		parents[c.ID] = c.ParentID
	}
	return withinVitrineRoots(parents, category, roots)
}

func withinVitrineRoots(parents map[string]string, category string, roots []string) bool {
	for depth := 0; category != "" && depth <= len(parents); depth++ {
		if slices.Contains(roots, category) {
			return true
		}
		category = parents[category]
	}
	return false
}

func scopeVitrineCatalog(w Workspace, site Vitrine) Workspace {
	if site.ID == "" {
		return w
	}
	w = indexedCatalog(w)
	parents := make(map[string]string, len(w.Categories))
	for _, category := range w.Categories {
		parents[category.ID] = category.ParentID
	}
	r := w
	r.publicIndex = nil
	r.Products, r.Offers, r.Variants, r.Categories, r.Brands, r.Stores = nil, nil, nil, nil, nil, nil
	r.Banners = nil
	r.HomeSettings = HomeSettings{}
	home := site.Home
	// An empty published composition must stay empty, even when a main-site rail exists.
	home.LayoutVersion = max(1, home.LayoutVersion)
	r.HomeSections = &home
	shownCategories := map[string]bool{}
	shownProducts := map[string]bool{}
	shownBrands := map[string]bool{}
	shownStores := map[string]bool{}
	shownVariants := map[string]bool{}
	if site.Kind == VitrineCategory {
		for _, category := range w.Categories {
			if withinVitrineRoots(parents, category.ID, site.CategoryIDs) {
				shownCategories[category.ID] = true
			}
		}
	}
	for _, product := range w.Products {
		allowed := shownCategories[product.CategoryID] && site.Kind == VitrineCategory
		if site.Kind == VitrineSeller {
			allowed = vitrineAllowsProduct(w, site, product)
		}
		if allowed {
			r.Products = append(r.Products, product)
			shownProducts[product.ID], shownBrands[product.BrandID] = true, true
			if site.Kind == VitrineSeller {
				for cat := product.CategoryID; cat != "" && !shownCategories[cat]; cat = parents[cat] {
					shownCategories[cat] = true
				}
			}
		}
	}
	for _, offer := range w.Offers {
		if shownProducts[offer.ProductID] && (site.Kind != VitrineSeller || offer.StoreID == site.StoreID) {
			r.Offers = append(r.Offers, offer)
			shownStores[offer.StoreID] = true
			shownVariants[offer.VariantID] = true
		}
	}
	for _, variant := range w.Variants {
		if shownProducts[variant.ProductID] && (site.Kind != VitrineSeller || shownVariants[variant.ID]) {
			r.Variants = append(r.Variants, variant)
		}
	}
	r.vitrineCategories = shownCategories
	needed := map[string]bool{}
	for id := range shownCategories {
		for category := id; category != "" && !needed[category]; category = parents[category] {
			needed[category] = true
		}
	}
	for _, category := range w.Categories {
		if needed[category.ID] {
			r.Categories = append(r.Categories, category)
		}
	}
	for _, brand := range w.Brands {
		if shownBrands[brand.ID] {
			r.Brands = append(r.Brands, brand)
		}
	}
	for _, st := range w.Stores {
		// The catalog retains only the relevant stores; policy fields remain intact.
		if shownStores[st.ID] {
			r.Stores = append(r.Stores, st)
		}
	}
	return r
}

func vitrineSellerMember(w Workspace, actor identity.User, storeID string) bool {
	if actor.Surface != identity.SurfaceSeller || !actor.Active || storeID == "" {
		return false
	}
	membership := slices.ContainsFunc(w.StoreMemberships, func(m identity.StoreMembership) bool {
		return m.UserID == actor.ID && m.StoreID == storeID
	})
	return membership && slices.ContainsFunc(w.Stores, func(st store.Store) bool { return st.ID == storeID && st.Active })
}
