package backoffice

import (
	"bytes"
	"context"
	"errors"
	"image"
	"net"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

var ErrVitrineDNS = errors.New("vitrine_dns_unverified")
var ErrVitrineDomainTaken = errors.New("vitrine_domain_taken")

type VitrineSettingsInput struct {
	Version           int            `json:"version"`
	Kind              string         `json:"kind"`
	Name              string         `json:"name"`
	Theme             string         `json:"theme"`
	Palette           VitrinePalette `json:"palette"`
	Subdomain         string         `json:"subdomain"`
	CustomHost        string         `json:"custom_host"`
	CustomPrimary     bool           `json:"custom_primary"`
	StoreID           string         `json:"store_id"`
	CategoryIDs       []string       `json:"category_ids"`
	ShippingMethodIDs []string       `json:"shipping_method_ids"`
	PaymentMethodIDs  []string       `json:"payment_method_ids"`
	Published         bool           `json:"published"`
	SellerReady       bool           `json:"seller_ready"`
}

type VitrineOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type VitrineDirectory struct {
	Items      []Vitrine       `json:"items"`
	BaseDomain string          `json:"base_domain,omitempty"`
	Categories []VitrineOption `json:"categories,omitempty"`
	Stores     []VitrineOption `json:"stores,omitempty"`
	Shipping   []VitrineOption `json:"shipping,omitempty"`
	Payments   []VitrineOption `json:"payments,omitempty"`
}

type VitrineBrandInput struct {
	Version int            `json:"version"`
	Name    string         `json:"name"`
	Theme   string         `json:"theme"`
	Palette VitrinePalette `json:"palette"`
}

type VitrinePreview struct {
	Site VitrinePublic `json:"site"`
	Home HomePage      `json:"home"`
}

type vitrineMediaRepository interface {
	VitrineMedia(context.Context, string, string) (content.BannerAsset, error)
	SaveVitrineWithMedia(context.Context, Vitrine, int, ...content.BannerAsset) (Vitrine, error)
}

func (s *Service) ConfigureVitrines(base, main string) {
	s.vitrineBaseDomain = VitrineHost(base)
	s.vitrineReservedHosts = strings.Split(main, ",")
}

func isVitrineAdmin(w Workspace, actor identity.User) bool {
	current, err := catalogActor(w, actor)
	return err == nil && current.Surface == identity.SurfaceBackoffice && current.Role == identity.RoleSuperAdmin
}

func mayManageSellerVitrine(w Workspace, actor identity.User, site Vitrine) bool {
	if site.Kind != VitrineSeller || !site.SellerReady || w.Access == nil || !vitrineSellerMember(w, actor, site.StoreID) {
		return false
	}
	if _, err := catalogActor(w, actor); err != nil {
		return false
	}
	return identity.AllowsStore(w.StoreMemberships, w.Access.Roles, w.Access.Grants, actor.ID, site.StoreID, "products.content.write")
}

func (s *Service) vitrineAdminData(ctx context.Context) (VitrineRepository, Workspace, error) {
	repo, ok := s.repository.(VitrineRepository)
	if !ok {
		return nil, Workspace{}, ErrNotFound
	}
	w, err := s.repository.Snapshot(ctx)
	return repo, w, err
}

func (s *Service) VitrineDirectory(ctx context.Context, actor identity.User) (VitrineDirectory, error) {
	out := VitrineDirectory{Items: []Vitrine{}}
	repo, ok := s.repository.(VitrineRepository)
	if !ok {
		return out, ErrNotFound
	}
	w, err := s.staffWorkspace(ctx, StaffStoreSettings)
	if err != nil {
		return out, err
	}
	admin := isVitrineAdmin(w, actor)
	if !admin && actor.Surface != identity.SurfaceSeller {
		return out, ErrForbidden
	}
	rows, err := repo.Vitrines(ctx)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		if admin {
			out.Items = append(out.Items, row)
		} else if mayManageSellerVitrine(w, actor, row) {
			for i := range row.Domains {
				row.Domains[i].Challenge = ""
			}
			out.Items = append(out.Items, row)
		}
	}
	if !admin {
		return out, nil
	}
	out.BaseDomain = s.vitrineBaseDomain
	for _, c := range publicNavigation(indexedCatalog(w)) {
		out.Categories = append(out.Categories, VitrineOption{c.ID, c.Name})
	}
	for _, st := range w.Stores {
		if st.Active {
			out.Stores = append(out.Stores, VitrineOption{st.ID, st.Name})
		}
	}
	for _, m := range commerceState(&w).Settings.Shipping {
		if m.Active {
			out.Shipping = append(out.Shipping, VitrineOption{m.ID, m.Name})
		}
	}
	for _, m := range checkoutPaymentMethods(w) {
		if m.Active && m.Kind != "wallet" {
			out.Payments = append(out.Payments, VitrineOption{m.ID, m.Name})
		}
	}
	return out, nil
}

func (s *Service) vitrineDomainConfig(current Vitrine, in VitrineSettingsInput) ([]VitrineDomain, string, error) {
	sub := strings.ToLower(strings.TrimSpace(in.Subdomain))
	reserved := []string{"www", "api", "backoffice", "seller", "admin", "cdn", "mail", "finance"}
	if s.vitrineBaseDomain == "" || !hostnameLabel.MatchString(sub) || slices.Contains(reserved, sub) {
		return nil, "", ErrInvalid
	}
	primary := sub + "." + s.vitrineBaseDomain
	if slices.ContainsFunc(s.vitrineReservedHosts, func(value string) bool { return primary == VitrineHost(value) }) {
		return nil, "", ErrInvalid
	}
	domains := []VitrineDomain{{Host: primary, Verified: true}}
	if raw := strings.TrimSpace(in.CustomHost); raw != "" {
		host := VitrineHost(raw)
		if host == "" || strings.Contains(raw, ":") || host == s.vitrineBaseDomain || strings.HasSuffix(host, "."+s.vitrineBaseDomain) ||
			slices.ContainsFunc(s.vitrineReservedHosts, func(value string) bool { return host == VitrineHost(value) }) {
			return nil, "", ErrInvalid
		}
		custom := VitrineDomain{Host: host, Custom: true}
		for _, d := range current.Domains {
			if d.Custom && d.Host == host {
				custom = d
			}
		}
		if custom.Challenge == "" {
			token, err := s.identifiers.Token()
			if err != nil {
				return nil, "", err
			}
			custom.Challenge = token
		}
		domains = append(domains, custom)
		if in.CustomPrimary {
			primary = host
		}
	} else if in.CustomPrimary {
		return nil, "", ErrInvalid
	}
	return domains, primary, nil
}

func (s *Service) SaveVitrineSettings(ctx context.Context, actor identity.User, id string, in VitrineSettingsInput) (Vitrine, error) {
	repo, w, err := s.vitrineAdminData(ctx)
	if err != nil {
		return Vitrine{}, err
	}
	if !isVitrineAdmin(w, actor) {
		return Vitrine{}, ErrForbidden
	}
	var site Vitrine
	if id != "" {
		site, err = repo.Vitrine(ctx, id)
		if err != nil {
			return site, err
		}
		if site.Version != in.Version {
			return site, ErrConflict
		}
		// The catalog owner is identity, not an editable label; keep historical orders on the original site.
		if site.Kind != in.Kind || site.StoreID != in.StoreID {
			return site, ErrInvalid
		}
	} else {
		if in.Version != 0 {
			return site, ErrInvalid
		}
		site.ID, err = s.identifiers.Token()
		if err != nil {
			return site, err
		}
	}
	if in.StoreID != "" && !slices.ContainsFunc(w.Stores, func(st store.Store) bool { return st.ID == in.StoreID && st.Active }) {
		return site, ErrNotFound
	}
	seen := map[string]bool{}
	for _, id := range in.CategoryIDs {
		if seen[id] || publicCategory(w, id) == nil {
			return site, ErrInvalid
		}
		seen[id] = true
	}
	for _, id := range in.ShippingMethodIDs {
		if !slices.ContainsFunc(commerceState(&w).Settings.Shipping, func(method commerce.ShippingMethod) bool { return method.ID == id && method.Active }) {
			return site, ErrInvalid
		}
	}
	methods := checkoutPaymentMethods(w)
	for _, id := range in.PaymentMethodIDs {
		if !slices.ContainsFunc(methods, func(method commerce.PaymentMethod) bool {
			return method.ID == id && method.Active && method.Kind != "wallet"
		}) {
			return site, ErrInvalid
		}
	}
	site.Kind, site.Name, site.Theme, site.Palette = in.Kind, in.Name, in.Theme, in.Palette
	site.StoreID, site.CategoryIDs = in.StoreID, in.CategoryIDs
	site.ShippingMethodIDs, site.PaymentMethodIDs = in.ShippingMethodIDs, in.PaymentMethodIDs
	site.Published, site.SellerReady = in.Published, in.SellerReady
	site.Domains, site.CanonicalHost, err = s.vitrineDomainConfig(site, in)
	if err != nil {
		return site, err
	}
	site, err = normalizeVitrineConfig(site)
	if err != nil {
		return site, err
	}
	return repo.SaveVitrine(ctx, site, in.Version)
}

func (s *Service) VerifyVitrineDomain(ctx context.Context, actor identity.User, id string, version int) (Vitrine, error) {
	return s.verifyVitrineDomain(ctx, actor, id, version, net.DefaultResolver.LookupTXT)
}

func (s *Service) verifyVitrineDomain(ctx context.Context, actor identity.User, id string, version int, lookupTXT func(context.Context, string) ([]string, error)) (Vitrine, error) {
	repo, w, err := s.vitrineAdminData(ctx)
	if err != nil {
		return Vitrine{}, err
	}
	if !isVitrineAdmin(w, actor) {
		return Vitrine{}, ErrForbidden
	}
	site, err := repo.Vitrine(ctx, id)
	if err != nil {
		return site, err
	}
	if site.Version != version {
		return site, ErrConflict
	}
	for i, domain := range site.Domains {
		if !domain.Custom {
			continue
		}
		if domain.Verified {
			return site, nil
		}
		values, lookupErr := lookupTXT(ctx, "_cherriva-vitrine."+domain.Host+".")
		if lookupErr != nil || !slices.Contains(values, domain.Challenge) {
			return site, ErrVitrineDNS
		}
		site.Domains[i].Verified = true
		return repo.SaveVitrine(ctx, site, version)
	}
	return site, ErrNotFound
}

func (s *Service) managedVitrine(ctx context.Context, actor identity.User, id string) (VitrineRepository, Workspace, Vitrine, error) {
	repo, w, err := s.vitrineAdminData(ctx)
	if err != nil {
		return repo, w, Vitrine{}, err
	}
	site, err := repo.Vitrine(ctx, id)
	if err != nil {
		return repo, w, site, err
	}
	if !isVitrineAdmin(w, actor) && !mayManageSellerVitrine(w, actor, site) {
		return repo, w, site, ErrNotFound
	}
	return repo, w, site, nil
}

func (s *Service) SaveVitrineBrand(ctx context.Context, actor identity.User, id string, in VitrineBrandInput) (Vitrine, error) {
	repo, _, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return site, err
	}
	if site.Version != in.Version {
		return site, ErrConflict
	}
	site.Name, site.Theme, site.Palette = in.Name, in.Theme, in.Palette
	site, err = normalizeVitrineConfig(site)
	if err != nil {
		return site, err
	}
	return repo.SaveVitrine(ctx, site, in.Version)
}

type VitrineSectionDirectory struct {
	HomeSectionList
	CopySources []VitrineSectionSource `json:"copy_sources"`
}

type VitrineSectionSource struct {
	ID    string          `json:"id"`
	Title string          `json:"title"`
	Kind  HomeSectionKind `json:"kind"`
}

func (s *Service) VitrineSections(ctx context.Context, actor identity.User, id string) (VitrineSectionDirectory, error) {
	_, w, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return VitrineSectionDirectory{}, err
	}
	out := VitrineSectionDirectory{
		HomeSectionList: HomeSectionList{HomeSectionsState: site.Home, CanEdit: true, CanPublish: true, CanUpload: true},
		CopySources:     []VitrineSectionSource{},
	}
	if w.HomeSections != nil {
		for _, row := range w.HomeSections.Items {
			if row.Published != nil {
				out.CopySources = append(out.CopySources, VitrineSectionSource{row.ID, row.Published.Title, row.Published.Kind})
			}
		}
	}
	if out.Items == nil {
		out.Items = []HomeSectionRecord{}
	}
	if out.Order == nil {
		out.Order = []string{}
	}
	return out, err
}

func (s *Service) ChangeVitrineSection(ctx context.Context, actor identity.User, id string, cmd Command) error {
	repo, w, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return err
	}
	w = scopeVitrineCatalog(w, site)
	w.HomeSections = &site.Home // Preserve the stored layout version (zero before the first composition).
	publishAndPlace := cmd.Action == "home-section.publish" && cmd.Value == "publish-and-place"
	if publishAndPlace {
		cmd.Value = "publish"
	}
	switch cmd.Action {
	case "home-section.layout":
		if err := applyHomeLayout(&w, cmd); err != nil {
			return err
		}
	case "home-section.publish", "home-section.save":
		if cmd.HomeSection != nil && (cmd.HomeSection.LegacySource != "" || exceedsVitrineSectionLimits(*cmd.HomeSection)) {
			return ErrInvalid
		}
		if cmd.Target == "" && len(site.Home.Items) >= maxVitrineSections {
			return ErrInvalid
		}
		sectionID, err := s.identifiers.Token()
		if err != nil {
			return err
		}
		if cmd.Action == "home-section.publish" && cmd.Value == "publish" {
			row := findHomeSection(&w, cmd.Target)
			if row == nil {
				return ErrNotFound
			}
			if source := row.Draft.Products; source != nil && source.Mode == "category" && !vitrineCategoryVisible(w, source.CategoryID) {
				return ErrInvalid
			}
			storage, ok := repo.(vitrineMediaRepository)
			if !ok {
				return ErrNotFound
			}
			for _, assetID := range sectionMediaIDs(&row.Draft) {
				asset, readErr := storage.VitrineMedia(ctx, id, assetID)
				if readErr != nil {
					return readErr
				}
				w.BannerAssets = append(w.BannerAssets, asset)
			}
		}
		if err := applyHomeSection(&w, cmd, sectionID); err != nil {
			return err
		}
	default:
		return ErrInvalid
	}
	site.Home = *w.HomeSections
	if publishAndPlace && !slices.Contains(site.Home.Order, cmd.Target) {
		site.Home.Order = append(site.Home.Order, cmd.Target)
		site.Home.LayoutVersion++
	}
	_, err = repo.SaveVitrine(ctx, site, site.Version)
	return err
}

func (s *Service) PreviewVitrine(ctx context.Context, actor identity.User, id string) (VitrinePreview, error) {
	_, w, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return VitrinePreview{}, err
	}
	site.Home.Items = slices.Clone(site.Home.Items)
	for index := range site.Home.Items {
		row := &site.Home.Items[index]
		if draft, err := normalizeHomeSection(row.Draft); err == nil {
			row.Published = &draft
		}
	}
	projected := scopeVitrineCatalog(w, site)
	return VitrinePreview{Site: site.VitrinePublic, Home: BuildHome(projected)}, nil
}

func (s *Service) SaveVitrineImage(ctx context.Context, actor identity.User, id, section, slot string, version int, raw []byte) (BannerMediaResult, error) {
	repo, _, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return BannerMediaResult{}, err
	}
	storage, ok := repo.(vitrineMediaRepository)
	if !ok {
		return BannerMediaResult{}, ErrNotFound
	}
	data, err := normalizeRaster(raw, MaxBannerBytes, MaxBannerDimension, MaxBannerPixels)
	if err != nil {
		return BannerMediaResult{}, err
	}
	dimensions, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return BannerMediaResult{}, ErrInvalid
	}
	token, err := s.identifiers.Token()
	if err != nil {
		return BannerMediaResult{}, err
	}
	asset := content.BannerAsset{ID: "vitrine-" + token, Data: data, Width: dimensions.Width, Height: dimensions.Height}
	if section == "" {
		if site.Version != version || slot != "logo" {
			return BannerMediaResult{}, ErrConflict
		}
		site.LogoURL = "/vitrine-media/" + asset.ID
	} else {
		workspace := Workspace{HomeSections: &site.Home}
		if err := setHomeSectionAsset(&workspace, section, slot, asset.ID, version); err != nil {
			return BannerMediaResult{}, err
		}
		collectBannerAssets(&workspace)
	}
	updated, err := storage.SaveVitrineWithMedia(ctx, site, site.Version, asset)
	if err != nil {
		return BannerMediaResult{}, err
	}
	if section != "" {
		return BannerMediaResult{AssetID: asset.ID, Version: version + 1}, nil
	}
	return BannerMediaResult{AssetID: asset.ID, Version: updated.Version}, nil
}

func (s *Service) ReadVitrineImage(ctx context.Context, actor *identity.User, siteID, id string) (content.BannerAsset, error) {
	storage, ok := s.repository.(vitrineMediaRepository)
	if !ok || !strings.HasPrefix(id, "vitrine-") {
		return content.BannerAsset{}, ErrNotFound
	}
	if actor != nil {
		if _, _, _, err := s.managedVitrine(ctx, *actor, siteID); err != nil {
			return content.BannerAsset{}, err
		}
	} else {
		site := VitrineFromContext(ctx)
		if site.ID == "" {
			return content.BannerAsset{}, ErrNotFound
		}
		siteID = site.ID
		allowed := site.LogoURL == "/vitrine-media/"+id
		for _, row := range site.Home.Items {
			if slices.Contains(site.Home.Order, row.ID) && slices.Contains(sectionMediaIDs(row.Published), id) {
				allowed = true
			}
		}
		if !allowed {
			return content.BannerAsset{}, ErrNotFound
		}
	}
	return storage.VitrineMedia(ctx, siteID, id)
}
