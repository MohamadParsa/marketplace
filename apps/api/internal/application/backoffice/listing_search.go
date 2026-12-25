package backoffice

import (
	"slices"
	"strings"
	"unicode"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

type searchMatch int

const (
	searchNone searchMatch = iota
	searchTypo
	searchPrefix
	searchAccessory
	searchRelatedModel
	searchWords
	searchExactModel
	searchExactTitle
	searchExactCode
)

func listingSearchTokens(query string) []string {
	return strings.FieldsFunc(NormalizeSearch(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

func skuSearchKey(tokens []string) string {
	return hashToken(strings.Join(tokens, " "))
}

func matchListingSearch(w Workspace, product catalog.Product, query, brand []string, skuKey string) searchMatch {
	if product.PublicCode != "" && slices.Equal(query, listingSearchTokens(product.PublicCode)) {
		return searchExactCode
	}
	if slices.Contains(w.CatalogSKUKeys[product.ID], skuKey) {
		return searchExactCode
	}
	for _, variant := range productVariants(w, product) {
		if variant.SKU != "" && slices.Equal(query, listingSearchTokens(variant.SKU)) {
			return searchExactCode
		}
	}
	names := [][]string{listingSearchTokens(product.Name), listingSearchTokens(product.EnglishName)}
	model := make([]string, 0, len(query))
	modelQuery := false
	for _, token := range query {
		if !slices.Contains(brand, token) {
			model = append(model, token)
			modelQuery = modelQuery || strings.ContainsAny(token, "0123456789")
		}
	}
	best := searchNone
	for _, name := range names {
		if slices.Equal(query, name) {
			return searchExactTitle
		}
		rank := searchWordMatch(query, name, brand)
		if modelQuery {
			rank = rankModelMatch(model, name, rank)
		}
		best = max(best, rank)
	}
	return best
}

func rankModelMatch(model, name []string, words searchMatch) searchMatch {
	for i := 0; i+len(model) <= len(name); i++ {
		if !slices.Equal(model, name[i:i+len(model)]) {
			continue
		}
		// Accessories often include the exact device name. Their own product
		// type and a generation suffix distinguish them from the device.
		if slices.ContainsFunc(name[:i], isModelAccessory) {
			return searchAccessory
		}
		end := i + len(model)
		if end < len(name) && isModelSuffix(name[end]) {
			return searchRelatedModel
		}
		return searchExactModel
	}
	if words == searchWords {
		return searchRelatedModel
	}
	if words == searchPrefix && len(model) > 1 {
		prefix, last := model[:len(model)-1], model[len(model)-1]
		for i := 0; i+len(model) <= len(name); i++ {
			extension, ok := strings.CutPrefix(name[i+len(prefix)], last)
			if ok && extension != "" && isModelSuffix(extension) && slices.Equal(prefix, name[i:i+len(prefix)]) {
				if slices.ContainsFunc(name[:i], isModelAccessory) {
					return searchAccessory
				}
				return searchRelatedModel
			}
		}
	}
	return words
}

func isModelSuffix(token string) bool {
	if token[0] >= '0' && token[0] <= '9' {
		return true
	}
	switch token {
	case "pro", "max", "plus", "mini", "ultra", "lite", "se", "fe", "نسل", "پرو", "مکس", "پلاس", "مینی", "اولترا", "لایت":
		return true
	}
	return false
}

func isModelAccessory(token string) bool {
	switch token {
	case "کاور", "قاب", "گلس", "محافظ", "بند", "case", "cover", "protector", "strap", "compatible":
		return true
	}
	return false
}

func searchWordMatch(query, name, brand []string) searchMatch {
	result := searchWords
	for i, token := range query {
		if slices.Contains(name, token) || slices.Contains(brand, token) {
			continue
		}
		if i == len(query)-1 && result == searchWords && slices.ContainsFunc(name, func(word string) bool {
			return strings.HasPrefix(word, token)
		}) {
			return searchPrefix
		}
		if result == searchWords && len([]rune(token)) >= 4 && !strings.ContainsAny(token, "0123456789") &&
			(slices.ContainsFunc(name, func(word string) bool { return differsByOneEdit(token, word) }) ||
				slices.ContainsFunc(brand, func(word string) bool { return differsByOneEdit(token, word) })) {
			result = searchTypo
			continue
		}
		return searchNone
	}
	return result
}

func differsByOneEdit(query, word string) bool {
	a, b := []rune(query), []rune(word)
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > 1 {
		return false
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	if len(a) > len(b) {
		return slices.Equal(a[i+1:], b[i:])
	}
	if i == len(a) {
		return false
	}
	return slices.Equal(a[i+1:], b[i+1:]) ||
		(i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && slices.Equal(a[i+2:], b[i+2:]))
}
