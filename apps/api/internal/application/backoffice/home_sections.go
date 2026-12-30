package backoffice

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type HomeSectionKind string

const (
	HomeBannerSingle  HomeSectionKind = "banner-single"
	HomeBannerPair    HomeSectionKind = "banner-pair"
	HomeBannerRow     HomeSectionKind = "banner-four-row"
	HomeBannerGrid    HomeSectionKind = "banner-four-grid"
	HomeSlideshow     HomeSectionKind = "slideshow"
	HomeProducts      HomeSectionKind = "products"
	HomeCircles       HomeSectionKind = "circles"
	HomeCategoryTiles HomeSectionKind = "category-tiles"
	HomeBrandLogos    HomeSectionKind = "brand-logos"
	HomeSpecialOffers HomeSectionKind = "special-offers"
)

// Only typed colors and a bounded radius are accepted, never arbitrary CSS.
type HomePalette struct {
	Tone          string `json:"tone,omitempty"`
	Background    string `json:"background,omitempty"`
	BackgroundEnd string `json:"background_end,omitempty"`
	Text          string `json:"text,omitempty"`
	Accent        string `json:"accent,omitempty"`
	Radius        *int   `json:"radius,omitempty"`
}

func validHomePalette(value *HomePalette) bool {
	if value == nil {
		return true
	}
	if value.Tone != "" && value.Tone != "cherry" {
		return false
	}
	if value.Radius != nil && (*value.Radius < 0 || *value.Radius > 48) {
		return false
	}
	for _, color := range []string{value.Background, value.BackgroundEnd, value.Text, value.Accent} {
		if color == "" {
			continue
		}
		if len(color) != 7 || color[0] != '#' || strings.ContainsFunc(color[1:], func(c rune) bool {
			return !strings.ContainsRune("0123456789abcdefABCDEF", c)
		}) {
			return false
		}
	}
	return true
}

func validHomeIcon(name string) bool {
	return slices.Contains([]string{"mobile", "earbuds", "power-bank", "smartwatch", "storage", "jewelry", "bag", "search"}, name)
}

type HomeBannerItem struct {
	DesktopID  string       `json:"desktop_id"`
	MobileID   string       `json:"mobile_id"`
	Link       string       `json:"link"`
	Alt        string       `json:"alt,omitempty"`
	Appearance *HomePalette `json:"appearance,omitempty"`
}

type PublicHomeBanner struct {
	DesktopURL string       `json:"desktop_url"`
	MobileURL  string       `json:"mobile_url"`
	Link       string       `json:"link"`
	Alt        string       `json:"alt,omitempty"`
	Appearance *HomePalette `json:"appearance,omitempty"`
}

func publicHomeBanners(items []HomeBannerItem) []PublicHomeBanner {
	banners := make([]PublicHomeBanner, 0, len(items))
	for _, item := range items {
		if item.DesktopID == "" || item.MobileID == "" || item.Link == "" {
			continue
		}
		banners = append(banners, PublicHomeBanner{
			DesktopURL: "/content/banner-media/" + url.PathEscape(item.DesktopID),
			MobileURL:  "/content/banner-media/" + url.PathEscape(item.MobileID),
			Link:       item.Link,
			Alt:        item.Alt,
			Appearance: item.Appearance,
		})
	}
	return banners
}

type HomeProductSource struct {
	Mode          string                  `json:"mode"`
	CategoryID    string                  `json:"category_id,omitempty"`
	ProductIDs    []string                `json:"product_ids,omitempty"`
	Limit         int                     `json:"limit"`
	MoreURL       string                  `json:"more_url"`
	ProductStyles map[string]*HomePalette `json:"product_styles,omitempty"`
}

type HomeCampaign struct {
	StartsAt *time.Time `json:"starts_at,omitempty"`
	EndsAt   *time.Time `json:"ends_at,omitempty"`
}

func (c *HomeCampaign) status(now time.Time) string {
	if c == nil {
		return ""
	}
	if c.StartsAt != nil && now.Before(*c.StartsAt) {
		return "scheduled"
	}
	if c.EndsAt != nil && !now.Before(*c.EndsAt) {
		return "ended"
	}
	return "active"
}

func catalogTime(w Workspace) time.Time {
	if w.goldAt.IsZero() {
		return time.Now()
	}
	return w.goldAt
}

func campaignEpoch(home HomeSectionsState, now time.Time) int {
	epoch := 0
	for _, row := range home.Items {
		if row.Published == nil || row.Published.Campaign == nil {
			continue
		}
		for _, boundary := range []*time.Time{row.Published.Campaign.StartsAt, row.Published.Campaign.EndsAt} {
			if boundary != nil && !now.Before(*boundary) {
				epoch++
			}
		}
	}
	return epoch
}

type HomeCircleItem struct {
	Title      string       `json:"title"`
	AssetID    string       `json:"asset_id"`
	Link       string       `json:"link"`
	Icon       string       `json:"icon,omitempty"`
	Appearance *HomePalette `json:"appearance,omitempty"`
}

type PublicHomeCircle struct {
	Title      string       `json:"title"`
	ImageURL   string       `json:"image_url,omitempty"`
	Link       string       `json:"link"`
	Icon       string       `json:"icon,omitempty"`
	Appearance *HomePalette `json:"appearance,omitempty"`
}

func publicHomeCircles(items []HomeCircleItem) []PublicHomeCircle {
	circles := make([]PublicHomeCircle, 0, len(items))
	for _, item := range items {
		if item.Title == "" || item.Link == "" {
			continue
		}
		image := ""
		if item.AssetID != "" {
			image = "/content/banner-media/" + url.PathEscape(item.AssetID)
		}
		circles = append(circles, PublicHomeCircle{
			Title: item.Title, ImageURL: image, Link: item.Link, Icon: item.Icon, Appearance: item.Appearance,
		})
	}
	return circles
}

type HomeSectionConfig struct {
	Kind            HomeSectionKind    `json:"kind"`
	Title           string             `json:"title"`
	Description     string             `json:"description"`
	Banners         []HomeBannerItem   `json:"banners,omitempty"`
	IntervalSeconds int                `json:"interval_seconds,omitempty"`
	Products        *HomeProductSource `json:"products,omitempty"`
	Circles         []HomeCircleItem   `json:"circles,omitempty"`
	LegacySource    string             `json:"legacy_source,omitempty"`
	Appearance      *HomePalette       `json:"appearance,omitempty"`
	ItemAppearance  *HomePalette       `json:"item_appearance,omitempty"`
	HideHeading     bool               `json:"hide_heading,omitempty"`
	Campaign        *HomeCampaign      `json:"campaign,omitempty"`
}

type HomeSectionRecord struct {
	ID           string             `json:"id"`
	Version      int                `json:"version"`
	Draft        HomeSectionConfig  `json:"draft"`
	Published    *HomeSectionConfig `json:"published,omitempty"`
	AssetIDs     []string           `json:"asset_ids,omitempty"`
	CampaignSlug string             `json:"campaign_slug,omitempty"`
}

type HomeSectionsState struct {
	Items         []HomeSectionRecord `json:"items"`
	Order         []string            `json:"order"`
	LayoutVersion int                 `json:"layout_version"`
}

type HomeSectionList struct {
	HomeSectionsState
	CanEdit    bool `json:"can_edit"`
	CanPublish bool `json:"can_publish"`
	CanUpload  bool `json:"can_upload"`
}

func (s *Service) ReadHomeSections(ctx context.Context, actor identity.User) (HomeSectionList, error) {
	w, err := s.repository.Snapshot(ctx)
	if err != nil {
		return HomeSectionList{}, err
	}
	if err = bannerActor(w, actor, false); err != nil {
		return HomeSectionList{}, err
	}
	current, _ := catalogActor(w, actor)
	out := HomeSectionList{CanEdit: allowsAction(current, "banner.save"), CanPublish: allowsAction(current, "banner.publish"), CanUpload: allowsAction(current, "banner.media.set")}
	if w.HomeSections != nil {
		out.HomeSectionsState = *w.HomeSections
	}
	if out.Items == nil {
		out.Items = []HomeSectionRecord{}
	}
	if out.Order == nil {
		out.Order = []string{}
	}
	return out, nil
}

func applyHomeLayout(w *Workspace, c Command) error {
	if c.HomeOrder == nil {
		return ErrInvalid
	}
	if w.HomeSections == nil {
		w.HomeSections = &HomeSectionsState{}
	}
	if w.HomeSections.LayoutVersion != c.Version {
		return ErrConflict
	}
	seen := map[string]bool{}
	for _, id := range *c.HomeOrder {
		if seen[id] || findHomeSection(w, id) == nil {
			return ErrInvalid
		}
		seen[id] = true
	}
	w.HomeSections.Order = slices.Clone(*c.HomeOrder)
	w.HomeSections.LayoutVersion++
	return nil
}

func homeBannerSlots(kind HomeSectionKind) int {
	switch kind {
	case HomeBannerSingle:
		return 1
	case HomeBannerPair:
		return 2
	case HomeBannerRow, HomeBannerGrid:
		return 4
	}
	return 0
}

func normalizeHomeSection(in HomeSectionConfig) (HomeSectionConfig, error) {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	if !textBound(in.Title, 160) || !textBound(in.Description, 2000) {
		return in, ErrInvalid
	}
	if !validHomePalette(in.Appearance) || !validHomePalette(in.ItemAppearance) {
		return in, ErrInvalid
	}
	if c := in.Campaign; c != nil {
		if in.Kind != HomeProducts || in.Products == nil || in.Products.Mode != "manual" ||
			strings.TrimSpace(in.Title) == "" || homeCollectionKey(strings.TrimSpace(in.Products.MoreURL)) == "" ||
			c.EndsAt == nil || (c.StartsAt != nil && !c.StartsAt.Before(*c.EndsAt)) {
			return in, ErrInvalid
		}
	}
	if in.LegacySource != "" {
		return in, nil
	}
	slots := homeBannerSlots(in.Kind)
	if in.Kind != HomeSlideshow && in.IntervalSeconds != 0 {
		return in, ErrInvalid
	}
	switch {
	case in.Kind == HomeSlideshow:
		if in.Products != nil || len(in.Circles) != 0 || in.IntervalSeconds < 3 || in.IntervalSeconds > 30 {
			return in, ErrInvalid
		}
		in.Banners = slices.Clone(in.Banners)
		for i := range in.Banners {
			slide := &in.Banners[i]
			slide.Link, slide.Alt = strings.TrimSpace(slide.Link), strings.TrimSpace(slide.Alt)
			if !validBannerLink(slide.Link) || !validHomePalette(slide.Appearance) || !textBound(slide.Alt, 160) || strings.ContainsAny(slide.Alt, "\r\n\x00") {
				return in, ErrInvalid
			}
		}
	case slots > 0:
		if len(in.Banners) != slots || in.Products != nil || len(in.Circles) != 0 {
			return in, ErrInvalid
		}
		in.Banners = slices.Clone(in.Banners)
		for i := range in.Banners {
			banner := &in.Banners[i]
			banner.Alt = strings.TrimSpace(banner.Alt)
			if !validBannerLink(banner.Link) || !validHomePalette(banner.Appearance) || !textBound(banner.Alt, 160) || strings.ContainsAny(banner.Alt, "\r\n\x00") {
				return in, ErrInvalid
			}
		}
	case in.Kind == HomeProducts || in.Kind == HomeSpecialOffers:
		if in.Products == nil || len(in.Banners) != 0 || len(in.Circles) != 0 {
			return in, ErrInvalid
		}
		source := *in.Products
		in.Products = &source
		p := in.Products
		p.MoreURL = strings.TrimSpace(p.MoreURL)
		if in.Kind == HomeSpecialOffers {
			if p.Mode != "special" || p.CategoryID != "" || len(p.ProductIDs) != 0 || len(p.ProductStyles) != 0 ||
				p.Limit < 1 || p.Limit > 100 || !validBannerLink(p.MoreURL) {
				return in, ErrInvalid
			}
			break
		}
		if p.Mode == "seller" {
			slug := homeSellerSlug(p.MoreURL)
			if slug == "" || p.Limit < 1 || p.Limit > 100 || p.CategoryID != "" || len(p.ProductIDs) != 0 || len(p.ProductStyles) != 0 {
				return in, ErrInvalid
			}
			p.MoreURL = "/seller/" + url.PathEscape(slug)
			break
		}
		if (p.Mode != "category" && p.Mode != "manual") || p.Limit < 1 || p.Limit > 100 || !validBannerLink(p.MoreURL) ||
			(p.Mode == "category" && len(p.ProductIDs) != 0) || (p.Mode == "manual" && p.CategoryID != "") {
			return in, ErrInvalid
		}
		seen := map[string]bool{}
		for _, id := range p.ProductIDs {
			if id == "" || seen[id] {
				return in, ErrInvalid
			}
			seen[id] = true
		}
		for id, palette := range p.ProductStyles {
			if !seen[id] || !validHomePalette(palette) {
				return in, ErrInvalid
			}
		}
	case in.Kind == HomeCircles || in.Kind == HomeCategoryTiles || in.Kind == HomeBrandLogos:
		if len(in.Banners) != 0 || in.Products != nil {
			return in, ErrInvalid
		}
		in.Circles = slices.Clone(in.Circles)
		for i := range in.Circles {
			item := &in.Circles[i]
			item.Title, item.Link = strings.TrimSpace(item.Title), strings.TrimSpace(item.Link)
			if !textBound(item.Title, 160) || !validBannerLink(item.Link) || !validHomePalette(item.Appearance) ||
				(item.Icon != "" && !validHomeIcon(item.Icon)) {
				return in, ErrInvalid
			}
		}
	default:
		return in, ErrInvalid
	}
	return in, nil
}

func validateHomeSectionPublication(w Workspace, row HomeSectionRecord) error {
	in, err := normalizeHomeSection(row.Draft)
	if err != nil {
		return err
	}
	if in.LegacySource != "" {
		return nil
	}
	if in.Kind == HomeSlideshow && len(in.Banners) == 0 {
		return ErrInvalid
	}
	switch in.Kind {
	case HomeProducts:
		return validateHomeProducts(w, row.ID, *in.Products)
	case HomeSpecialOffers:
		if in.Products.MoreURL == "" {
			return ErrInvalid
		}
	case HomeCircles, HomeCategoryTiles, HomeBrandLogos:
		if len(in.Circles) == 0 {
			return ErrInvalid
		}
		for _, item := range in.Circles {
			if strings.TrimSpace(item.Title) == "" || item.Link == "" ||
				(in.Kind == HomeBrandLogos && item.AssetID == "") ||
				(item.AssetID == "" && !validHomeIcon(item.Icon)) ||
				(item.AssetID != "" && !sectionAssetExists(w, row, item.AssetID)) {
				return ErrInvalid
			}
		}
	default:
		for _, banner := range in.Banners {
			if !sectionAssetExists(w, row, banner.DesktopID) || !sectionAssetExists(w, row, banner.MobileID) || banner.Link == "" {
				return ErrInvalid
			}
		}
	}
	return nil
}

func validHomeCollectionSlug(slug string) bool {
	return len(slug) <= 64 && ValidCategorySlug(slug)
}

func homeCollectionKey(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host != "" || u.Scheme != "" || u.Path != "/search" || u.Fragment != "" {
		return ""
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 1 || len(query["section"]) != 1 || !validHomeCollectionSlug(query.Get("section")) {
		return ""
	}
	return query.Get("section")
}

func homeSellerSlug(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return ""
	}
	if u.Host != "" || u.Scheme != "" {
		host := strings.ToLower(u.Host)
		if u.Scheme != "https" || (host != "www.cherriva.ir" && host != "cherriva.ir") {
			return ""
		}
	}
	slug, ok := strings.CutPrefix(u.Path, "/seller/")
	if !ok || !ValidPublicSellerSlug(slug) {
		return ""
	}
	return slug
}

func homeSellerID(w Workspace, link string) string {
	index := sellerFacetIndex(w)
	id := index.bySlug[homeSellerSlug(link)]
	if !index.active[id] {
		return ""
	}
	return id
}

func validateHomeProducts(w Workspace, id string, source HomeProductSource) error {
	if source.Mode == "seller" {
		if homeSellerID(w, source.MoreURL) == "" {
			return ErrInvalid
		}
		return nil
	}
	if source.Mode == "category" {
		category := publicCategory(w, source.CategoryID)
		u, err := url.Parse(source.MoreURL)
		if category == nil || err != nil || u.Host != "" || u.Scheme != "" || u.RawQuery != "" || u.Fragment != "" {
			return ErrInvalid
		}
		path, err := url.PathUnescape(CategoryURL(*category))
		if err != nil || path != u.Path {
			return ErrInvalid
		}
		return nil
	}
	key := homeCollectionKey(source.MoreURL)
	if key == "" || len(source.ProductIDs) == 0 {
		return ErrInvalid
	}
	if existing := publishedHomeCollection(w, key); existing != nil && existing.ID != id {
		return ErrConflict
	}
	remaining := make(map[string]bool, len(source.ProductIDs))
	for _, id := range source.ProductIDs {
		remaining[id] = true
	}
	for _, p := range w.Products {
		if remaining[p.ID] && p.Status == "published" && publicCategory(w, p.CategoryID) != nil && validBrand(w, p.BrandID) {
			delete(remaining, p.ID)
		}
	}
	if len(remaining) != 0 {
		return ErrInvalid
	}
	return nil
}

func publishedHomeCollection(w Workspace, key string) *HomeSectionRecord {
	if w.HomeSections == nil {
		return nil
	}
	for i := range w.HomeSections.Items {
		row := &w.HomeSections.Items[i]
		if row.CampaignSlug == key {
			return row
		}
		if section := row.Published; section != nil && section.Products != nil &&
			section.Products.Mode == "manual" && homeCollectionKey(section.Products.MoreURL) == key {
			return row
		}
	}
	return nil
}

func sectionAssetExists(w Workspace, row HomeSectionRecord, id string) bool {
	if id == "" || !slices.Contains(row.AssetIDs, id) {
		return false
	}
	for _, asset := range w.BannerAssets {
		if asset.ID == id {
			return validStoredBannerAsset(asset)
		}
	}
	return false
}

func sectionMediaIDs(config *HomeSectionConfig) []string {
	if config == nil {
		return nil
	}
	ids := []string{}
	for _, banner := range config.Banners {
		ids = append(ids, banner.DesktopID, banner.MobileID)
	}
	for _, item := range config.Circles {
		ids = append(ids, item.AssetID)
	}
	return slices.DeleteFunc(ids, func(id string) bool { return id == "" })
}

func setHomeSectionAsset(w *Workspace, target, slot, id string, version int) error {
	row := findHomeSection(w, target)
	if row == nil {
		return ErrNotFound
	}
	if row.Version != version {
		return ErrConflict
	}
	if row.Draft.LegacySource != "" {
		return ErrInvalid
	}
	device, raw, ok := strings.Cut(slot, "-")
	index, err := strconv.Atoi(raw)
	if !ok || err != nil || index < 0 {
		return ErrInvalid
	}
	switch device {
	case "desktop", "mobile":
		if index >= len(row.Draft.Banners) {
			return ErrInvalid
		}
		row.Draft.Banners = slices.Clone(row.Draft.Banners)
		if device == "desktop" {
			row.Draft.Banners[index].DesktopID = id
		} else {
			row.Draft.Banners[index].MobileID = id
		}
	case "circle":
		if index >= len(row.Draft.Circles) {
			return ErrInvalid
		}
		row.Draft.Circles = slices.Clone(row.Draft.Circles)
		row.Draft.Circles[index].AssetID = id
	default:
		return ErrInvalid
	}
	row.Version++
	return nil
}

func findHomeSection(w *Workspace, id string) *HomeSectionRecord {
	if w.HomeSections != nil {
		for i := range w.HomeSections.Items {
			if w.HomeSections.Items[i].ID == id {
				return &w.HomeSections.Items[i]
			}
		}
	}
	return nil
}

func applyHomeSection(w *Workspace, c Command, id string) error {
	if c.Action == "home-section.save" {
		if c.HomeSection == nil {
			return ErrInvalid
		}
		config, err := normalizeHomeSection(*c.HomeSection)
		if err != nil {
			return err
		}
		if c.Target == "" && c.Version == 0 {
			if len(sectionMediaIDs(&config)) != 0 || config.LegacySource != "" {
				return ErrInvalid
			}
			if w.HomeSections == nil {
				w.HomeSections = &HomeSectionsState{}
			}
			w.HomeSections.Items = append(w.HomeSections.Items, HomeSectionRecord{ID: id, Version: 1, Draft: config})
			return nil
		}
		row := findHomeSection(w, c.Target)
		if row == nil {
			return ErrNotFound
		}
		if row.Version != c.Version {
			return ErrConflict
		}
		if row.CampaignSlug != "" && (config.Campaign == nil || homeCollectionKey(config.Products.MoreURL) != row.CampaignSlug) {
			return ErrConflict
		}
		if config.LegacySource != "" {
			if row.Draft.LegacySource != config.LegacySource {
				return ErrInvalid
			}
			title, description := config.Title, config.Description
			config = row.Draft
			config.Title, config.Description = title, description
		}
		for _, assetID := range sectionMediaIDs(&config) {
			if !slices.Contains(row.AssetIDs, assetID) {
				return ErrInvalid
			}
		}
		row.Draft = config
		row.Version++
		collectBannerAssets(w)
		return nil
	}
	row := findHomeSection(w, c.Target)
	if row == nil {
		return ErrNotFound
	}
	if row.Version != c.Version {
		return ErrConflict
	}
	switch c.Value {
	case "delete-draft":
		if row.Published != nil || row.Draft.LegacySource != "" || row.CampaignSlug != "" || slices.Contains(w.HomeSections.Order, row.ID) {
			return ErrConflict
		}
		w.HomeSections.Items = slices.DeleteFunc(w.HomeSections.Items, func(item HomeSectionRecord) bool { return item.ID == c.Target })
		collectBannerAssets(w)
		return nil
	case "publish":
		if err := validateHomeSectionPublication(*w, *row); err != nil {
			return err
		}
		published := row.Draft
		if published.Campaign != nil {
			row.CampaignSlug = homeCollectionKey(published.Products.MoreURL)
		}
		row.Published = &published
	case "unpublish":
		row.Published = nil
	default:
		return ErrInvalid
	}
	row.Version++
	collectBannerAssets(w)
	return nil
}
