package backoffice

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

var brandSlugSpellings = map[string]string{
	"متفرقه": "miscellaneous", "فیلیپس": "philips", "مک دودو": "mcdodo", "تسکو": "tsco",
	"گرین لاین": "green-lion", "مباشی": "mebashi", "بوش": "bosch", "ایکس ا": "xo",
	"ایس فست": "acefast", "یسیدو": "yesido", "ایسوس": "asus", "نیتو": "nitu",
	"هیسکا": "hiska", "پرودو": "porodo", "پارس خزر": "pars-khazar", "پرووان": "proone",
	"ارلدام": "earldom", "بودی": "budi", "پاناسونیک": "panasonic", "اچ پی": "hp",
	"تی سی اچ": "tch", "گلوریمی": "glorimi", "پاورلوژی": "powerology", "یوسامس": "usams",
	"وودی سنس": "woody-sense", "بالرینا": "ballerina", "اسنوهاک": "snow-hawk", "آلکاتل": "alcatel",
	"لاجیتک": "logitech", "ایسر": "acer", "ایکس انرژی": "x-energy", "اپیسر": "apacer",
	"سیلیکون پاور": "silicon-power", "نوتریکوک": "nutricook", "هترون": "hatron", "رپو": "rapoo",
	"ال جی": "lg", "وی جی آر": "vgr", "ای دیتا": "adata", "هوآوی": "huawei",
	"براون": "braun", "وسترن دیجیتال": "western-digital", "کانن": "canon", "ام اس آی": "msi",
	"گلد پارادایس": "gold-paradise", "ساندکور": "soundcore", "سن هایزر": "sennheiser",
	"توشیبا": "toshiba", "گوسونیک": "gosonic", "فلر": "feller", "دلونگی": "delonghi",
	"سامسونگ الکترونیکس": "samsung-electronics", "آمازفیت": "amazfit", "گارمین": "garmin",
	"سامسونایت": "samsonite", "کینگستون": "kingston", "سن دیسک": "sandisk", "سامسونت": "samsonite",
	"اوریکو": "orico", "ترنسند": "transcend", "ریکو": "ricoh", "بنکیو": "benq",
	"پایونیر": "pioneer", "سیسکو": "cisco", "بلک‌بری": "blackberry", "ماکیتا": "makita",
	"میلواکی": "milwaukee", "دل": "dell", "مایکروسافت": "microsoft", "گوگل": "google",
	"بوز": "bose", "بیتس": "beats", "ریلمی": "realme", "وان پلاس": "oneplus", "اوپو": "oppo",
	"ویوو": "vivo", "پوکو": "poco", "ردمی": "redmi", "نایس کوین": "nice-coin", "نیک کوین": "nik-coin",
	"وتوس": "vetos", "کت": "cat", "مانستر": "monster", "انرجایزر": "energizer",
	"کولر مستر": "cooler-master", "کی ان نت": "k-net", "گرین": "green", "تی پی لینک": "tp-link",
	"دی لینک": "d-link", "تندا": "tenda", "شیائومی یوپین": "xiaomi-youpin", "موفی": "mophie",
}

var persianBrandLetters = map[rune]string{
	'آ': "a", 'ا': "a", 'أ': "a", 'إ': "e", 'ب': "b", 'پ': "p", 'ت': "t", 'ث': "s",
	'ج': "j", 'چ': "ch", 'ح': "h", 'خ': "kh", 'د': "d", 'ذ': "z", 'ر': "r", 'ز': "z",
	'ژ': "zh", 'س': "s", 'ش': "sh", 'ص': "s", 'ض': "z", 'ط': "t", 'ظ': "z", 'ع': "a",
	'غ': "gh", 'ف': "f", 'ق': "gh", 'ک': "k", 'گ': "g", 'ل': "l", 'م': "m", 'ن': "n",
	'و': "v", 'ؤ': "o", 'ه': "h", 'ۀ': "e", 'ة': "e", 'ی': "y", 'ئ': "y",
}

func preferredBrandSlug(id, name, english string) string {
	existing := defaultBrandSlug(id, name, english)
	if existing != "brand-"+listingSlugSuffix(id) {
		return existing
	}
	label := NormalizeSearch(name)
	if slug := brandSlugSpellings[label]; slug != "" {
		return slug
	}
	var latin strings.Builder
	for _, r := range label {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			latin.WriteRune(r)
		case persianBrandLetters[r] != "":
			latin.WriteString(persianBrandLetters[r])
		default:
			latin.WriteByte('-')
		}
	}
	slug := strings.TrimRight(listingSlug(latin.String()), "-")
	if !plainFilterKey.MatchString(slug) || !validListingSlug(slug) {
		return existing
	}
	return slug
}

type BrandSlugEdit struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ExpectedSlug string `json:"expected_slug"`
	Slug         string `json:"slug"`
}

type BrandSlugPlanResult struct {
	Matched   int      `json:"matched"`
	Changed   int      `json:"changed"`
	Missing   []string `json:"missing_ids"`
	Unplanned []string `json:"unplanned_ids"`
}

func sortedBrands(brands []catalog.Brand) []catalog.Brand {
	rows := slices.Clone(brands)
	slices.SortFunc(rows, func(a, b catalog.Brand) int { return strings.Compare(a.ID, b.ID) })
	return rows
}

func brandFacetIndex(w Workspace) listingFacetIndex {
	index := legacyBrandFacetIndex(w)
	for _, brand := range sortedBrands(w.Brands) {
		entry := index.byID[brand.ID]
		if brand.Slug == entry.Slug && plainFilterKey.MatchString(brand.Slug) {
			continue
		}
		entry.Slug = availableFacetSlug(index, brand.ID, preferredBrandSlug(brand.ID, brand.Name, brand.EnglishName))
		index.bySlug[entry.Slug] = brand.ID
		index.byID[brand.ID] = entry
	}
	return index
}

// PlanBrandSlugEdits freezes one canonical URL per brand, taking previously
// issued URLs into account before assigning any new ones.
func PlanBrandSlugEdits(brands []catalog.Brand) []BrandSlugEdit {
	index := brandFacetIndex(Workspace{Brands: brands})
	plan := make([]BrandSlugEdit, 0, len(brands))
	for _, brand := range sortedBrands(brands) {
		plan = append(plan, BrandSlugEdit{brand.ID, brand.Name, brand.Slug, index.byID[brand.ID].Slug})
	}
	return plan
}

// ApplyBrandSlugEdits changes only matched, unchanged source records. Validation
// is all-or-nothing, including for URLs already owned by brands outside the plan.
func ApplyBrandSlugEdits(brands []catalog.Brand, plan []BrandSlugEdit) ([]catalog.Brand, BrandSlugPlanResult, error) {
	out := slices.Clone(brands)
	report := BrandSlugPlanResult{Missing: []string{}, Unplanned: []string{}}
	positions := make(map[string]int, len(out))
	for i, brand := range out {
		positions[brand.ID] = i
	}
	index := legacyBrandFacetIndex(Workspace{Brands: brands})
	current := brandFacetIndex(Workspace{Brands: brands})
	seen := make(map[string]bool, len(plan))
	for _, item := range plan {
		if item.ID == "" || seen[item.ID] || !validListingSlug(item.Slug) || !plainFilterKey.MatchString(item.Slug) {
			return nil, report, fmt.Errorf("invalid or duplicate brand mapping: %q", item.ID)
		}
		seen[item.ID] = true
		i, exists := positions[item.ID]
		if !exists {
			report.Missing = append(report.Missing, item.ID)
			continue
		}
		brand := &out[i]
		report.Matched++
		if brand.Name != item.Name || (brand.Slug != item.ExpectedSlug && brand.Slug != item.Slug) {
			return nil, report, fmt.Errorf("brand identity or stored slug changed: %q", item.ID)
		}
		if owner := index.bySlug[item.Slug]; owner != "" && owner != item.ID {
			return nil, report, fmt.Errorf("slug %q is already owned by brand %q", item.Slug, owner)
		}
		if owner := current.bySlug[item.Slug]; owner != "" && owner != item.ID {
			return nil, report, fmt.Errorf("slug %q resolves to brand %q in the target catalog", item.Slug, owner)
		}
		if brand.Slug == item.Slug {
			continue
		}
		slug, aliases, err := saveFacetSlug(index, "brand", brand.ID, brand.Name, &item.Slug, brand.SlugAliases)
		if err != nil {
			return nil, report, fmt.Errorf("brand %q: %w", item.ID, err)
		}
		brand.Slug, brand.SlugAliases = slug, aliases
		brand.Version++
		index.bySlug[item.Slug] = item.ID
		report.Changed++
	}
	for _, brand := range out {
		if !seen[brand.ID] {
			report.Unplanned = append(report.Unplanned, brand.ID)
		}
	}
	slices.Sort(report.Missing)
	slices.Sort(report.Unplanned)
	return out, report, nil
}
