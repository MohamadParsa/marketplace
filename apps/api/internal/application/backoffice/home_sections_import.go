package backoffice

import (
	"strings"
)

// ImportLegacyHomeSections initializes a configurable home using the previous
// template's live sources. A saved layout, including an empty one, takes precedence.
func ImportLegacyHomeSections(w *Workspace) bool {
	if w.HomeSections == nil {
		w.HomeSections = &HomeSectionsState{}
	}
	if w.HomeSections.LayoutVersion != 0 {
		return false
	}
	home := BuildHome(*w)
	h := w.HomeSettings
	if len(h.Rails) != len(homeKeys) {
		h = DefaultHomeSettings()
	}
	add := func(source string, config HomeSectionConfig) {
		id := "home-legacy-" + source
		config.LegacySource = source
		published := config
		w.HomeSections.Items = append(w.HomeSections.Items, HomeSectionRecord{
			ID: id, Version: 1, Draft: config, Published: &published, AssetIDs: sectionMediaIDs(&config),
		})
		w.HomeSections.Order = append(w.HomeSections.Order, id)
	}

	hero := HomeSectionConfig{Kind: HomeBannerSingle, Title: "بنر اصلی", Description: "بنر اصلی خوش‌آمدگویی چریوا", Banners: []HomeBannerItem{{}}}
	promos := HomeSectionConfig{Kind: HomeBannerPair, Title: "بنرهای مکمل", Description: "دو بنر پیشنهاد دسته‌ای بر اساس محصولات موجود", Banners: make([]HomeBannerItem, 2)}
	heroFound, promoIndex := false, 0
	for _, row := range w.Banners {
		if row.Published == nil || !row.Published.Config.Enabled {
			continue
		}
		config := row.Published.Config
		item := HomeBannerItem{DesktopID: config.DesktopID, MobileID: config.MobileID, Link: config.Link}
		if config.Placement == "promo" {
			if promoIndex < len(promos.Banners) {
				promos.Banners[promoIndex] = item
				if item.Link == "" {
					for _, rail := range home.Rails {
						if rail.CategoryID != "" && rail.CategoryID == config.CatalogCategoryID {
							promos.Banners[promoIndex].Link = rail.URL
							break
						}
					}
				}
				promoIndex++
			}
		} else if !heroFound && config.MobileID != "" && config.DesktopID != "" {
			heroFound = true
			hero.Banners[0] = item
			if strings.TrimSpace(row.Name) != "" {
				hero.Title = row.Name
			}
		}
	}
	add("hero", hero)
	add("categories", HomeSectionConfig{Kind: HomeCircles, Title: "دسته‌بندی‌ها", Description: "میان‌بر دسته‌های دارای کالای قابل خرید"})
	add("special", HomeSectionConfig{Kind: HomeProducts, Title: "تخفیف‌های ویژه", Description: "عرضه‌های دارای تخفیف فعال",
		Products: &HomeProductSource{Mode: "special", Limit: 10, MoreURL: home.SpecialOffersURL}})
	for i, rail := range home.Rails {
		add(rail.Key, HomeSectionConfig{Kind: HomeProducts, Title: rail.Title, Description: "ریل محصولات " + rail.Title,
			Products: &HomeProductSource{Mode: "category", CategoryID: rail.CategoryID, Limit: h.Rails[i].Limit, MoreURL: rail.URL}})
		if i == 0 && promoIndex > 0 {
			add("promos", promos)
		}
	}
	w.HomeSections.LayoutVersion = 1
	return true
}
