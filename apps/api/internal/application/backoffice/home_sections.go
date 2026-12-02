package backoffice

import (
	"context"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type HomeSectionKind string

const (
	HomeBannerSingle HomeSectionKind = "banner-single"
	HomeBannerPair   HomeSectionKind = "banner-pair"
	HomeBannerRow    HomeSectionKind = "banner-four-row"
	HomeBannerGrid   HomeSectionKind = "banner-four-grid"
	HomeProducts     HomeSectionKind = "products"
	HomeCircles      HomeSectionKind = "circles"
)

type HomeBannerItem struct {
	DesktopID string `json:"desktop_id"`
	MobileID  string `json:"mobile_id"`
	Link      string `json:"link"`
}

type HomeProductSource struct {
	Mode       string   `json:"mode"`
	CategoryID string   `json:"category_id,omitempty"`
	ProductIDs []string `json:"product_ids,omitempty"`
	Limit      int      `json:"limit"`
	MoreURL    string   `json:"more_url"`
}

type HomeCircleItem struct {
	Title   string `json:"title"`
	AssetID string `json:"asset_id"`
	Link    string `json:"link"`
}

type HomeSectionConfig struct {
	Kind        HomeSectionKind    `json:"kind"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Banners     []HomeBannerItem   `json:"banners,omitempty"`
	Products    *HomeProductSource `json:"products,omitempty"`
	Circles     []HomeCircleItem   `json:"circles,omitempty"`
}

type HomeSectionRecord struct {
	ID        string             `json:"id"`
	Version   int                `json:"version"`
	Draft     HomeSectionConfig  `json:"draft"`
	Published *HomeSectionConfig `json:"published,omitempty"`
	AssetIDs  []string           `json:"asset_ids,omitempty"`
}

type HomeSectionsState struct {
	Items []HomeSectionRecord `json:"items"`
}

type HomeSectionList struct {
	HomeSectionsState
	CanEdit    bool `json:"can_edit"`
	CanPublish bool `json:"can_publish"`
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
	out := HomeSectionList{CanEdit: allowsAction(current, "banner.save"), CanPublish: allowsAction(current, "banner.publish")}
	if w.HomeSections != nil {
		out.HomeSectionsState = *w.HomeSections
	}
	if out.Items == nil {
		out.Items = []HomeSectionRecord{}
	}
	return out, nil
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
	if in.Title == "" || in.Description == "" || !textBound(in.Title, 160) || !textBound(in.Description, 2000) {
		return in, ErrInvalid
	}
	slots := homeBannerSlots(in.Kind)
	switch {
	case slots > 0:
		if len(in.Banners) != slots || in.Products != nil || len(in.Circles) != 0 {
			return in, ErrInvalid
		}
		for _, banner := range in.Banners {
			if !validBannerLink(banner.Link) {
				return in, ErrInvalid
			}
		}
	case in.Kind == HomeProducts:
		if in.Products == nil || len(in.Banners) != 0 || len(in.Circles) != 0 {
			return in, ErrInvalid
		}
		p := in.Products
		if (p.Mode != "category" && p.Mode != "manual") || p.Limit < 1 || p.Limit > 100 || !validBannerLink(p.MoreURL) ||
			(p.Mode == "category" && len(p.ProductIDs) != 0) || (p.Mode == "manual" && p.CategoryID != "") {
			return in, ErrInvalid
		}
	case in.Kind == HomeCircles:
		if len(in.Banners) != 0 || in.Products != nil {
			return in, ErrInvalid
		}
		for _, item := range in.Circles {
			if !textBound(item.Title, 160) || !validBannerLink(item.Link) {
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
	switch in.Kind {
	case HomeProducts:
		p := in.Products
		if p.MoreURL == "" || (p.Mode == "category" && p.CategoryID == "") || (p.Mode == "manual" && len(p.ProductIDs) == 0) {
			return ErrInvalid
		}
	case HomeCircles:
		if len(in.Circles) == 0 {
			return ErrInvalid
		}
		for _, item := range in.Circles {
			if strings.TrimSpace(item.Title) == "" || !sectionAssetExists(w, row, item.AssetID) || item.Link == "" {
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
		row.Draft = config
		row.Version++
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
	case "publish":
		if err := validateHomeSectionPublication(*w, *row); err != nil {
			return err
		}
		published := row.Draft
		row.Published = &published
	case "unpublish":
		row.Published = nil
	default:
		return ErrInvalid
	}
	row.Version++
	return nil
}
