package backoffice

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

var plainFilterKey = regexp.MustCompile("^[a-z0-9]+(?:-[a-z0-9]+)*$")

func ValidListingFacetSlug(s string) bool { return validListingSlug(s) }
func ValidPublicSellerSlug(s string) bool { return validListingSlug(s) && !reservedSellerSlug(s) }

func reservedSellerSlug(s string) bool {
	switch s {
	case "account", "auth", "catalog", "checkout", "commands", "grids", "orders", "purchases", "stores", "workspace", "login", "register", "profile":
		return true
	}
	return false
}

// Catalog URL slugs are storage, not display labels. Unmigrated records get a
// deterministic public URL with no database write; editors freeze it on save.
func listingSlug(s string) string {
	s = NormalizeSearch(s)
	var b strings.Builder
	separator := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if separator && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			separator = false
		} else {
			separator = true
		}
		if utf8.RuneCountInString(b.String()) >= 80 {
			break
		}
	}
	return b.String()
}

func validListingSlug(s string) bool {
	n := utf8.RuneCountInString(s)
	return n > 0 && n <= 80 && s == listingSlug(s)
}

func listingSlugSuffix(id string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:10] }

type facetEntry struct {
	ID        string
	Name      string
	Preferred string
	Slug      string
	Aliases   []string
	Active    bool
}

type listingFacetIndex struct {
	byID        map[string]ListingFacetOption
	bySlug      map[string]string
	active      map[string]bool
	legacySlugs map[string]string
}

type ListingFacetOption struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func facetIndex(rows []facetEntry, kind string) listingFacetIndex {
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	out := listingFacetIndex{
		byID: map[string]ListingFacetOption{}, bySlug: map[string]string{}, active: map[string]bool{},
	}
	for _, x := range rows {
		out.active[x.ID] = x.Active
		for _, a := range x.Aliases {
			if validListingSlug(a) && !(kind == "seller" && reservedSellerSlug(a)) && out.bySlug[a] == "" {
				out.bySlug[a] = x.ID
			}
		}
	}
	claim := func(x facetEntry, s string) bool {
		if !validListingSlug(s) || kind == "seller" && reservedSellerSlug(s) || (out.bySlug[s] != "" && out.bySlug[s] != x.ID) {
			return false
		}
		out.bySlug[s] = x.ID
		out.byID[x.ID] = ListingFacetOption{s, x.Name}
		return true
	}
	for _, x := range rows {
		if x.Slug != "" {
			claim(x, x.Slug)
		}
	}
	for _, x := range rows {
		if _, ok := out.byID[x.ID]; ok {
			continue
		}
		base := listingSlug(x.Preferred)
		if base == "" || kind == "seller" && reservedSellerSlug(base) {
			base = kind
		}
		if claim(x, base) {
			continue
		}
		short := []rune(base)
		if len(short) > 60 {
			short = short[:60]
		}
		base = strings.TrimRight(string(short), "-") + "-" + listingSlugSuffix(x.ID)
		if claim(x, base) {
			continue
		}
		for n := 2; !claim(x, fmt.Sprintf("%s-%d", base, n)); n++ {
		}
	}
	return out
}

func legacyBrandFacetIndex(w Workspace) listingFacetIndex {
	rows := make([]facetEntry, 0, len(w.Brands))
	for _, x := range w.Brands {
		preferred := x.EnglishName
		if listingSlug(preferred) == "" {
			preferred = x.Name
		}
		rows = append(rows, facetEntry{x.ID, x.Name, preferred, x.Slug, x.SlugAliases, x.Active})
	}
	index := facetIndex(rows, "brand")
	index.legacySlugs = map[string]string{}
	for _, row := range rows {
		current := index.byID[row.ID]
		if plainFilterKey.MatchString(current.Slug) {
			continue
		}
		index.legacySlugs[row.ID] = current.Slug
		current.Slug = availableFacetSlug(index, row.ID, defaultBrandSlug(row.ID, row.Name, row.Preferred))
		index.bySlug[current.Slug] = row.ID
		index.byID[row.ID] = current
	}
	return index
}

func defaultBrandSlug(id, name, englishName string) string {
	for _, label := range []string{englishName, name} {
		slug := listingSlug(label)
		if plainFilterKey.MatchString(slug) {
			return slug
		}
	}
	known := map[string]string{
		"اپل": "apple", "سامسونگ": "samsung", "شیائومی": "xiaomi",
		"انکر": "anker", "کیو سی وای": "qcy", "جی بی ال": "jbl",
		"هایلو": "haylou", "باسئوس": "baseus", "بیسوس": "baseus",
		"سونی": "sony", "هواوی": "huawei", "آنر": "honor",
		"نوکیا": "nokia", "موتورولا": "motorola", "لنوو": "lenovo",
	}
	if slug := known[NormalizeSearch(name)]; slug != "" {
		return slug
	}
	return "brand-" + listingSlugSuffix(id)
}

func availableFacetSlug(index listingFacetIndex, id, preferred string) string {
	if owner := index.bySlug[preferred]; owner == "" || owner == id {
		return preferred
	}
	short := []rune(preferred)
	if len(short) > 60 {
		short = short[:60]
	}
	base := strings.TrimRight(string(short), "-") + "-" + listingSlugSuffix(id)
	candidate := base
	for n := 2; index.bySlug[candidate] != "" && index.bySlug[candidate] != id; n++ {
		candidate = fmt.Sprintf("%s-%d", base, n)
	}
	return candidate
}

func sellerFacetIndex(w Workspace) listingFacetIndex {
	rows := make([]facetEntry, 0, len(w.Stores))
	for _, x := range w.Stores {
		rows = append(rows, facetEntry{x.ID, x.Name, x.Name, x.Slug, x.SlugAliases, x.Active})
	}
	return facetIndex(rows, "seller")
}

func saveFacetSlug(index listingFacetIndex, kind, id, preferred string, input *string, aliases []string) (string, []string, error) {
	current := index.byID[id].Slug
	legacy := index.legacySlugs[id]
	if legacy != "" && !slices.Contains(aliases, legacy) {
		aliases = append(slices.Clone(aliases), legacy)
	}
	if input == nil || *input == "" || legacy != "" && *input == legacy {
		if current != "" {
			return current, aliases, nil
		}
		candidate := listingSlug(preferred)
		if !validListingSlug(candidate) || kind == "seller" && reservedSellerSlug(candidate) {
			candidate = kind
		}
		return availableFacetSlug(index, id, candidate), aliases, nil
	}
	slug := strings.TrimSpace(*input)
	if !validListingSlug(slug) || kind == "brand" && !plainFilterKey.MatchString(slug) || kind == "seller" && reservedSellerSlug(slug) {
		return "", nil, ErrInvalid
	}
	if owner := index.bySlug[slug]; owner != "" && owner != id {
		return "", nil, ErrConflict
	}
	if current != "" && current != slug && !slices.Contains(aliases, current) {
		if len(aliases) >= 30 {
			return "", nil, ErrConflict
		}
		aliases = append(slices.Clone(aliases), current)
	}
	return slug, aliases, nil
}

func attributeBaseKey(a catalog.AttributeDefinition) string {
	if a.FilterSlug != "" {
		return a.FilterSlug
	}
	name := NormalizeSearch(a.Name)
	switch name {
	case "رنگ", "رنگ بندی", "color", "colour":
		return "color"
	case "گارانتی", "ضمانت", "warranty":
		return "warranty"
	case "حافظه داخلی":
		return "internal-storage"
	case "حافظه رم", "رم":
		return "ram"
	}
	code := listingSlug(a.Code)
	if plainFilterKey.MatchString(code) && !strings.HasPrefix(code, "gsp-") && !strings.HasPrefix(code, "chr-") && len(code) <= 65 {
		return code
	}
	return listingSlug(a.Name)
}

func filterKeys(w Workspace, category string) map[string]string {
	if category == "" {
		return nil
	}
	defs := definitions(w)
	result := map[string]string{}
	used := map[string]bool{}
	bs := categoryBindings(w, category, "filter")
	// Disambiguation does not depend on the display order.
	sort.Slice(bs, func(i, j int) bool { return bs[i].AttributeID < bs[j].AttributeID })
	for _, b := range bs {
		a, ok := defs[b.AttributeID]
		if !ok || !b.Filter {
			continue
		}
		k := attributeBaseKey(a)
		if k == "" || isListingFixedParam(k) || used[k] {
			if k == "" {
				k = "feature"
			}
			short := []rune(k)
			if len(short) > 60 {
				short = short[:60]
			}
			k = strings.TrimRight(string(short), "-") + "-" + listingSlugSuffix(a.ID)
		}
		used[k] = true
		result[a.ID] = k
	}
	return result
}

// The common color names have their stable English URL spelling.
func enumValueToken(filterKey, value string) string {
	if filterKey == "color" {
		if slug := map[string]string{"نارنجی": "orange", "مشکی": "black", "سیاه": "black", "سفید": "white", "قرمز": "red", "آبی": "blue", "آبی تیره": "dark-blue", "سرمه ای": "navy", "صورتی": "pink", "سبز": "green", "زرد": "yellow", "نقره ای": "silver", "طلایی": "gold", "خاکستری": "gray", "بنفش": "purple", "قهوه ای": "brown", "بژ": "beige"}[NormalizeSearch(value)]; slug != "" {
			return slug
		}
	}
	if v := listingSlug(value); v != "" {
		return v
	}
	return "value-" + listingSlugSuffix(value)
}
func optionTokens(a catalog.AttributeDefinition, _ string) map[string]string {
	key := attributeBaseKey(a)
	if a.Kind != "enum" {
		return nil
	}
	if isWarranty(a) {
		tokens := map[string]string{ungroupedWarranty: "warranty-unassigned"}
		for _, group := range a.Groups {
			if group.Active {
				tokens[group.Name] = "warranty-group-" + listingSlugSuffix(group.ID)
			}
		}
		return tokens
	}
	return enumOptionTokens(a.Options, key)
}

func enumOptionTokens(values []string, key string) map[string]string {
	res := map[string]string{}
	used := map[string]bool{}
	options := slices.Clone(values)
	sort.Slice(options, func(i, j int) bool {
		x, y := enumValueToken(key, options[i]), enumValueToken(key, options[j])
		ex, ey := options[i] == x, options[j] == y
		if ex != ey {
			return ex
		}
		return options[i] < options[j]
	})
	for _, s := range options {
		k := enumValueToken(key, s)
		if used[k] {
			short := []rune(k)
			if len(short) > 60 {
				short = short[:60]
			}
			k = strings.TrimRight(string(short), "-") + "-" + listingSlugSuffix(s)
		}
		res[s] = k
		used[k] = true
	}
	return res
}

func isListingFixedParam(key string) bool {
	switch key {
	case "category", "brand", "seller", "q", "section", "special", "sort", "in_stock", "min_price", "max_price", "page", "page_size":
		return true
	}
	return false
}

type listingAttributeDirectory struct {
	ID     string
	Tokens map[string]string
	Enum   bool
}
type listingDirectory struct {
	Brands     map[string]string
	Sellers    map[string]string
	Attributes map[string]listingAttributeDirectory
}

func visibleFacetSlugs(idx listingFacetIndex) map[string]string {
	o := map[string]string{}
	for slug, id := range idx.bySlug {
		if idx.active[id] {
			o[slug] = id
		}
	}
	return o
}
func buildListingDirectory(w Workspace, category string) listingDirectory {
	res := listingDirectory{visibleFacetSlugs(brandFacetIndex(w)), visibleFacetSlugs(sellerFacetIndex(w)), map[string]listingAttributeDirectory{}}
	defs := definitions(w)
	for id, key := range filterKeys(w, category) {
		a := defs[id]
		options := optionTokens(a, key)
		byToken := map[string]string{}
		if isWarranty(a) && a.Kind == "enum" {
			for value, token := range enumOptionTokens(a.Options, attributeBaseKey(a)) {
				byToken[token] = value
			}
		}
		for value, token := range options {
			byToken[token] = value
		}
		res.Attributes[key] = listingAttributeDirectory{id, byToken, a.Kind == "enum"}
	}
	return res
}

func (d listingDirectory) normalize(q *ListingQuery) error {
	resolve := func(values []string, ids map[string]string) ([]string, error) {
		var out []string
		for _, slug := range values {
			id := ids[slug]
			if id == "" {
				return nil, ErrNotFound
			}
			out = append(out, id)
		}
		sort.Strings(out)
		return slices.Compact(out), nil
	}
	var err error
	if q.BrandIDs, err = resolve(q.BrandIDs, d.Brands); err != nil {
		return err
	}
	if q.SellerIDs, err = resolve(q.SellerIDs, d.Sellers); err != nil {
		return err
	}
	if q.Attributes == nil {
		q.Attributes = map[string][]string{}
	}
	for key, choices := range q.NamedAttributes {
		x, exists := d.Attributes[key]
		if !exists || q.Attributes[x.ID] != nil {
			return ErrListingQuery
		}
		if !x.Enum {
			q.Attributes[x.ID] = choices
			continue
		}
		values := make([]string, 0, len(choices))
		for _, token := range choices {
			v, ok := x.Tokens[token]
			if !ok {
				return ErrListingQuery
			}
			values = append(values, v)
		}
		q.Attributes[x.ID] = values
	}
	q.NamedAttributes = nil
	return nil
}

// ListingSlugPlanRow is a read-only rollout preview. It never writes the workspace.
type ListingSlugPlanRow struct {
	Kind                string `json:"kind"`
	Name                string `json:"name"`
	Slug                string `json:"slug"`
	Stored              bool   `json:"stored"`
	CollisionOrReserved bool   `json:"collision_or_reserved"`
}

func PreviewListingSlugs(w Workspace) []ListingSlugPlanRow {
	out := []ListingSlugPlanRow{}
	brands, sellers := brandFacetIndex(w), sellerFacetIndex(w)
	for _, b := range w.Brands {
		preferred := defaultBrandSlug(b.ID, b.Name, b.EnglishName)
		resolved := brands.byID[b.ID].Slug
		stored := b.Slug == resolved
		out = append(out, ListingSlugPlanRow{"brand", b.Name, resolved, stored, !stored && resolved != preferred})
	}
	for _, s := range w.Stores {
		preferred := listingSlug(s.Name)
		if preferred == "" {
			preferred = "seller"
		}
		resolved := sellers.byID[s.ID].Slug
		out = append(out, ListingSlugPlanRow{"seller", s.Name, resolved, s.Slug != "", (s.Slug == "" && resolved != preferred) || (s.Slug != "" && resolved != s.Slug)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

func listingFacetSelection(index listingFacetIndex, ids []string) []ListingFacetOption {
	out := []ListingFacetOption{}
	for _, id := range ids {
		if opt, ok := index.byID[id]; ok {
			out = append(out, opt)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}
func orderedFacetOptions(index listingFacetIndex, ids map[string]bool, selected []string) []ListingFacetOption {
	for _, id := range selected {
		ids[id] = true
	}
	keys := make([]string, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	out := listingFacetSelection(index, keys)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func brandListingPath(slug string) string {
	return "/brand/" + url.PathEscape(slug)
}

func listingPath(category *CatalogCategory, br, se []ListingFacetOption) string {
	path := ""
	if category != nil {
		path = category.URL
	}
	if len(br) == 1 {
		path += brandListingPath(br[0].Slug)
	}
	if len(se) == 1 {
		path += "/seller/" + url.PathEscape(se[0].Slug)
	}
	return path
}
