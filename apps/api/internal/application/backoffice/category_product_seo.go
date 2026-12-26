package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const categoryProductSEOAction = "catalog.category.product-seo.apply"

type CategoryProductSEOApply struct {
	Overwrite bool   `json:"overwrite"`
	Digest    string `json:"digest"`
}

type CategoryProductSEOExample struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type CategoryProductSEOPreview struct {
	Digest   string                      `json:"digest"`
	Matched  int                         `json:"matched"`
	Changed  int                         `json:"changed"`
	Pending  int                         `json:"pending"`
	Examples []CategoryProductSEOExample `json:"examples"`
}

type productSEOChange struct {
	Index   int         `json:"-"`
	ID      string      `json:"id"`
	Version int         `json:"version"`
	SEO     catalog.SEO `json:"seo"`
}

var productSEOToken = regexp.MustCompile(`\{[^{}]*\}`)

func validProductSEOTemplate(template catalog.ProductSEOTemplate) bool {
	for _, field := range []string{template.Title, template.Description} {
		if !utf8.ValidString(field) || utf8.RuneCountInString(field) > 400 || strings.ContainsRune(field, '\x00') {
			return false
		}
		remaining := productSEOToken.ReplaceAllStringFunc(field, func(token string) string {
			switch token {
			case "{product_name}", "{category_name}", "{brand}":
				return ""
			default:
				return token
			}
		})
		if strings.ContainsAny(remaining, "{}") {
			return false
		}
	}
	return true
}

func hasProductSEOTemplate(template *catalog.ProductSEOTemplate) bool {
	return template != nil && (strings.TrimSpace(template.Title) != "" || strings.TrimSpace(template.Description) != "")
}

func categoryProductSEOScope(categories map[string]catalog.Category, root catalog.Category) map[string]bool {
	scope := map[string]bool{root.ID: true}
	if root.ProductSEOTemplate == nil || !root.ProductSEOTemplate.IncludeSubcategories {
		return scope
	}
	children := map[string][]string{}
	for _, category := range categories {
		if !category.Archived {
			children[category.ParentID] = append(children[category.ParentID], category.ID)
		}
	}
	queue := []string{root.ID}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, child := range children[parent] {
			if !scope[child] {
				scope[child] = true
				queue = append(queue, child)
			}
		}
	}
	return scope
}

func effectiveProductSEOTemplate(categories map[string]catalog.Category, category catalog.Category) *catalog.ProductSEOTemplate {
	if hasProductSEOTemplate(category.ProductSEOTemplate) {
		return category.ProductSEOTemplate
	}
	seen := map[string]bool{category.ID: true}
	for id := category.ParentID; id != "" && !seen[id]; {
		seen[id] = true
		parent, exists := categories[id]
		if !exists || parent.Archived {
			break
		}
		if t := parent.ProductSEOTemplate; hasProductSEOTemplate(t) && t.IncludeSubcategories {
			return t
		}
		id = parent.ParentID
	}
	return nil
}

func renderProductSEO(template string, replacements *strings.Replacer, limit int) string {
	rendered := strings.Join(strings.Fields(replacements.Replace(template)), " ")
	runes := []rune(rendered)
	if len(runes) <= limit {
		return rendered
	}
	cut := string(runes[:limit])
	if at := strings.LastIndexByte(cut, ' '); at >= len(cut)*9/10 {
		return cut[:at]
	}
	return cut
}

func planCategoryProductSEO(w Workspace, target string, version int, overwrite bool) (CategoryProductSEOPreview, []productSEOChange, error) {
	categories := make(map[string]catalog.Category, len(w.Categories))
	for _, category := range w.Categories {
		categories[category.ID] = category
	}
	root, exists := categories[target]
	if !exists || root.Archived {
		return CategoryProductSEOPreview{}, nil, ErrNotFound
	}
	if root.Version != version {
		return CategoryProductSEOPreview{}, nil, ErrConflict
	}
	templates := map[string]*catalog.ProductSEOTemplate{}
	for id := range categoryProductSEOScope(categories, root) {
		templates[id] = effectiveProductSEOTemplate(categories, categories[id])
	}
	brands := make(map[string]string, len(w.Brands))
	for _, brand := range w.Brands {
		brands[brand.ID] = brand.Name
	}
	preview := CategoryProductSEOPreview{Examples: []CategoryProductSEOExample{}}
	changes := []productSEOChange{}
	for i, product := range w.Products {
		template, scoped := templates[product.CategoryID]
		if !scoped || (product.Status != "published" && product.Status != "draft") {
			continue
		}
		preview.Matched++
		if product.ContentRevision != nil && product.ContentRevision.State == "pending" {
			preview.Pending++
			continue
		}
		if template == nil {
			continue
		}
		categoryName := categories[product.CategoryID].Name
		replacements := strings.NewReplacer("{product_name}", product.Name, "{category_name}", categoryName, "{brand}", brands[product.BrandID])
		title := renderProductSEO(template.Title, replacements, 160)
		description := renderProductSEO(template.Description, replacements, 400)
		if len(preview.Examples) < 3 && (title != "" || description != "") {
			preview.Examples = append(preview.Examples, CategoryProductSEOExample{product.Name, categoryName, title, description})
		}
		var before catalog.SEO
		if product.Content != nil {
			before = product.Content.SEO
		}
		after := before
		if title != "" && (overwrite || strings.TrimSpace(before.MetaTitle) == "") {
			after.MetaTitle = title
		}
		if description != "" && (overwrite || strings.TrimSpace(before.MetaDescription) == "") {
			after.MetaDescription = description
		}
		if after != before {
			changes = append(changes, productSEOChange{i, product.ID, product.Version, after})
		}
	}
	preview.Changed = len(changes)
	sort.Slice(changes, func(i, j int) bool { return changes[i].ID < changes[j].ID })
	data, err := json.Marshal(changes)
	if err != nil {
		return CategoryProductSEOPreview{}, nil, err
	}
	hash := sha256.Sum256(data)
	preview.Digest = hex.EncodeToString(hash[:])
	return preview, changes, nil
}

type CategoryProductSEOSeed struct {
	Slug                 string                     `json:"slug"`
	GooshiShopCategoryID int                        `json:"gooshishop_category_id,omitempty"`
	Template             catalog.ProductSEOTemplate `json:"template"`
}

func ReadCategoryProductSEOSeeds(input io.Reader) ([]CategoryProductSEOSeed, error) {
	var seeds []CategoryProductSEOSeed
	decoder := json.NewDecoder(io.LimitReader(input, 128*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&seeds); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF || len(seeds) == 0 {
		return nil, ErrInvalid
	}
	return seeds, nil
}

// SeedCategoryProductSEO fills categories without a stored template. It does not update products.
func SeedCategoryProductSEO(w *Workspace, seeds []CategoryProductSEOSeed, at time.Time) (int, error) {
	bySlug := make(map[string]*catalog.Category, len(w.Categories))
	for i := range w.Categories {
		category := &w.Categories[i]
		if !category.Archived && category.Slug != "" {
			bySlug[category.Slug] = category
		}
	}
	seen := map[string]bool{}
	for _, row := range seeds {
		if !ValidCategorySlug(row.Slug) || seen[row.Slug] || !hasProductSEOTemplate(&row.Template) || !validProductSEOTemplate(row.Template) {
			return 0, fmt.Errorf("invalid SEO template for category %q", row.Slug)
		}
		seen[row.Slug] = true
		category := bySlug[row.Slug]
		if category == nil || (row.GooshiShopCategoryID != 0 && category.ID != "gsp-cat-"+strconv.Itoa(row.GooshiShopCategoryID)) {
			return 0, fmt.Errorf("no matching category for %q", row.Slug)
		}
	}
	count := 0
	for _, row := range seeds {
		category := bySlug[row.Slug]
		if category.ProductSEOTemplate != nil {
			continue
		}
		template := row.Template
		category.ProductSEOTemplate = &template
		category.Version++
		key := "category-product-seo-seed:" + category.ID + ":" + strconv.Itoa(category.Version)
		w.Audit = append(w.Audit, Audit{ID: key, Fingerprint: key, Actor: "catalog-maintenance",
			Action: "catalog.category.product-seo.seed", Target: category.ID, Version: category.Version, At: at, Outcome: "success"})
		count++
	}
	return count, nil
}

func (s *Service) PreviewCategoryProductSEO(ctx context.Context, actor identity.User, id string, version int, overwrite bool) (CategoryProductSEOPreview, error) {
	if actor.Surface != identity.SurfaceBackoffice || !allowsAction(actor, "catalog.product.update") {
		return CategoryProductSEOPreview{}, ErrForbidden
	}
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return CategoryProductSEOPreview{}, err
	}
	current, err := catalogActor(state, actor)
	if err != nil || !allowsAction(current, "catalog.product.update") {
		return CategoryProductSEOPreview{}, ErrForbidden
	}
	preview, _, err := planCategoryProductSEO(state, id, version, overwrite)
	return preview, err
}

func applyCategoryProductSEO(w *Workspace, c Command, event *Audit) error {
	if c.ProductSEO == nil || len(c.ProductSEO.Digest) != 64 {
		return ErrInvalid
	}
	preview, changes, err := planCategoryProductSEO(*w, c.Target, c.Version, c.ProductSEO.Overwrite)
	if err != nil {
		return err
	}
	if preview.Digest != c.ProductSEO.Digest {
		return ErrConflict
	}
	if len(changes) == 0 {
		return errCommandUnchanged
	}
	for _, change := range changes {
		product := &w.Products[change.Index]
		content := catalog.ProductContent{}
		if product.Content != nil {
			content = *product.Content
		}
		content.SEO = change.SEO
		product.Content = &content
		product.Version++
	}
	event.Version = c.Version
	event.After = map[string]string{"matched": strconv.Itoa(preview.Matched), "updated": strconv.Itoa(len(changes)), "overwrite": strconv.FormatBool(c.ProductSEO.Overwrite)}
	return nil
}
