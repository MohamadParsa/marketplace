package backoffice

import (
	"context"
	"slices"

	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const maxVitrineSections = 70

func exceedsVitrineSectionLimits(config HomeSectionConfig) bool {
	return len(config.Banners) > 24 || len(config.Circles) > 60
}

// CopyMainVitrineSection duplicates the published definition and its media in
// one write. The new draft can be edited without retaining a source dependency.
func (s *Service) CopyMainVitrineSection(ctx context.Context, actor identity.User, id, sourceID string) (HomeSectionRecord, error) {
	repo, w, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return HomeSectionRecord{}, err
	}
	source := findHomeSection(&w, sourceID)
	if source == nil || source.Published == nil {
		return HomeSectionRecord{}, ErrNotFound
	}
	storage, ok := repo.(vitrineMediaRepository)
	if !ok {
		return HomeSectionRecord{}, ErrNotFound
	}
	if len(site.Home.Items) >= maxVitrineSections {
		return HomeSectionRecord{}, ErrInvalid
	}
	draft, err := copyableVitrineSection(w, *source.Published)
	if err != nil {
		return HomeSectionRecord{}, err
	}
	sectionID, err := s.identifiers.Token()
	if err != nil {
		return HomeSectionRecord{}, err
	}
	assets := []content.BannerAsset{}
	mapped := map[string]string{}
	for _, oldID := range sectionMediaIDs(&draft) {
		if mapped[oldID] != "" {
			continue
		}
		index := slices.IndexFunc(w.BannerAssets, func(asset content.BannerAsset) bool { return asset.ID == oldID })
		if index < 0 || !validStoredBannerAsset(w.BannerAssets[index]) {
			return HomeSectionRecord{}, ErrNotFound
		}
		token, err := s.identifiers.Token()
		if err != nil {
			return HomeSectionRecord{}, err
		}
		asset := w.BannerAssets[index]
		asset.ID = "vitrine-" + token
		assets = append(assets, asset)
		mapped[oldID] = asset.ID
	}
	for i := range draft.Banners {
		draft.Banners[i].DesktopID = mapped[draft.Banners[i].DesktopID]
		draft.Banners[i].MobileID = mapped[draft.Banners[i].MobileID]
	}
	for i := range draft.Circles {
		draft.Circles[i].AssetID = mapped[draft.Circles[i].AssetID]
	}
	row := HomeSectionRecord{ID: sectionID, Version: 1, Draft: draft, AssetIDs: make([]string, 0, len(assets))}
	for _, asset := range assets {
		row.AssetIDs = append(row.AssetIDs, asset.ID)
	}
	site.Home.Items = append(site.Home.Items, row)
	if _, err := storage.SaveVitrineWithMedia(ctx, site, site.Version, assets...); err != nil {
		return HomeSectionRecord{}, err
	}
	return row, nil
}

func copyableVitrineSection(w Workspace, draft HomeSectionConfig) (HomeSectionConfig, error) {
	switch draft.LegacySource {
	case "categories":
		for _, category := range publicNavigation(w) {
			if category.ParentID == "" {
				draft.Circles = append(draft.Circles, HomeCircleItem{Title: category.Name, Link: category.URL, Icon: "bag"})
			}
		}
	case "special":
		draft.Kind = HomeSpecialOffers
	}
	draft.LegacySource = ""
	if exceedsVitrineSectionLimits(draft) {
		return HomeSectionConfig{}, ErrInvalid
	}
	draft.Banners = slices.Clone(draft.Banners)
	draft.Circles = slices.Clone(draft.Circles)
	return normalizeHomeSection(draft)
}
