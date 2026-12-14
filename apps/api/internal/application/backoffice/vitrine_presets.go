package backoffice

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"image"
	"slices"

	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

//go:embed vitrine-presets/*/*.webp
var vitrinePresetMedia embed.FS

type vitrinePreset struct {
	name         string
	hero         string
	left         string
	right        string
	category     string
	leftCategory string
}

var vitrinePresets = map[string]vitrinePreset{
	"gold":    {"طلا", "درخشش به سلیقهٔ تو", "سکه‌های طلا", "شمش و طلای آب‌شده", "gold", "gold-coin"},
	"digital": {"دیجیتال", "همراه روزهای دیجیتال", "ساعت و بند هوشمند", "هندزفری و هدفون", "", "smart-watch"},
	"pet":     {"پت‌شاپ", "برای هم‌خانهٔ دوست‌داشتنی‌ات", "اسباب‌بازی و سرگرمی", "خوراک و تشویقی", "", ""},
}

// AddVitrineBannerPresets prepares independently editable drafts and their
// media in a single repository write. Retrying preserves existing edits.
func (s *Service) AddVitrineBannerPresets(ctx context.Context, actor identity.User, id, theme string) ([]HomeSectionRecord, error) {
	repo, w, site, err := s.managedVitrine(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	preset, ok := vitrinePresets[theme]
	if !ok {
		return nil, ErrInvalid
	}
	storage, ok := repo.(vitrineMediaRepository)
	if !ok {
		return nil, ErrNotFound
	}

	heroID, pairID := "preset-"+theme+"-hero", "preset-"+theme+"-pair"
	found := Workspace{HomeSections: &site.Home}
	if findHomeSection(&found, heroID) != nil && findHomeSection(&found, pairID) != nil {
		return []HomeSectionRecord{*findHomeSection(&found, heroID), *findHomeSection(&found, pairID)}, nil
	}

	nav := publicNavigation(scopeVitrineCatalog(w, site))
	link := func(slug string) string {
		if slug != "" {
			if i := slices.IndexFunc(nav, func(c CatalogNav) bool { return c.Slug == slug }); i >= 0 {
				return nav[i].URL
			}
		}
		return "/search"
	}
	type bannerSpec struct{ file, title, href string }
	batches := []struct {
		id, title string
		kind      HomeSectionKind
		specs     []bannerSpec
	}{
		{heroID, "بنر اصلی " + preset.name, HomeBannerSingle, []bannerSpec{{"hero", preset.hero, link(preset.category)}}},
		{pairID, "بنرهای مکمل " + preset.name, HomeBannerPair, []bannerSpec{{"pair-a", preset.right, link(preset.category)}, {"pair-b", preset.left, link(preset.leftCategory)}}},
	}
	var copied []HomeSectionRecord
	var assets []content.BannerAsset
	for _, batch := range batches {
		if row := findHomeSection(&found, batch.id); row != nil {
			copied = append(copied, *row)
			continue
		}
		if len(site.Home.Items) >= maxVitrineSections {
			return nil, ErrInvalid
		}
		draft := HomeSectionConfig{Kind: batch.kind, Title: batch.title, Description: "بنر نمونهٔ تم " + preset.name, HideHeading: true}
		row := HomeSectionRecord{ID: batch.id, Version: 1}
		for _, spec := range batch.specs {
			desktop, err := s.prepareVitrinePresetAsset(theme, spec.file, "desktop")
			if err != nil {
				return nil, err
			}
			mobile, err := s.prepareVitrinePresetAsset(theme, spec.file, "mobile")
			if err != nil {
				return nil, err
			}
			draft.Banners = append(draft.Banners, HomeBannerItem{DesktopID: desktop.ID, MobileID: mobile.ID, Alt: spec.title, Link: spec.href})
			row.AssetIDs = append(row.AssetIDs, desktop.ID, mobile.ID)
			assets = append(assets, desktop, mobile)
		}
		row.Draft = draft
		site.Home.Items = append(site.Home.Items, row)
		copied = append(copied, row)
	}
	if _, err := storage.SaveVitrineWithMedia(ctx, site, site.Version, assets...); err != nil {
		return nil, err
	}
	return copied, nil
}

func (s *Service) prepareVitrinePresetAsset(theme, file, device string) (content.BannerAsset, error) {
	raw, err := vitrinePresetMedia.ReadFile(fmt.Sprintf("vitrine-presets/%s/%s-%s.webp", theme, file, device))
	if err != nil {
		return content.BannerAsset{}, err
	}
	data, err := normalizeRaster(raw, MaxBannerBytes, MaxBannerDimension, MaxBannerPixels)
	if err != nil {
		return content.BannerAsset{}, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return content.BannerAsset{}, err
	}
	token, err := s.identifiers.Token()
	if err != nil {
		return content.BannerAsset{}, err
	}
	return content.BannerAsset{ID: "vitrine-" + token, Data: data, Width: cfg.Width, Height: cfg.Height}, nil
}
