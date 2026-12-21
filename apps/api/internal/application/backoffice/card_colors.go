package backoffice

import (
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

// cardColors projects the color axis from purchasable variants in the card's seller scope.
// Home already has eligible offers. Listings only load colors for cards on the requested page.
func cardColors(w Workspace, p catalog.Product, variants []catalog.Variant, offers []PublicOffer, sellerIDs []string) []string {
	if len(variants) < 2 {
		return nil
	}
	defs := definitions(w)
	var axisID string
	for _, binding := range categoryBindings(w, p.CategoryID, "axis") {
		if !binding.Axis {
			continue
		}
		def := defs[binding.AttributeID]
		def.FilterSlug = "" // The axis identity does not depend on a public filter URL.
		if key := attributeBaseKey(def); key == "color" || key == "colour" {
			axisID = binding.AttributeID
			break
		}
	}
	if axisID == "" {
		return nil
	}
	if offers == nil {
		offers = publicOffers(w, p)
	}
	if len(offers) < 2 {
		return nil
	}
	available := make(map[string]bool, len(offers))
	for _, offer := range offers {
		if offer.listingAvailable && (len(sellerIDs) == 0 || slices.Contains(sellerIDs, offer.listingStoreID)) {
			available[offer.VariantID] = true
		}
	}
	seen := map[string]bool{}
	var colors []string
	for _, variant := range variants {
		if !available[variant.ID] {
			continue
		}
		for _, attribute := range variant.Values {
			if attribute.AttributeID != axisID {
				continue
			}
			label := strings.TrimSpace(attribute.Value)
			if key := NormalizeSearch(label); key != "" && !seen[key] {
				seen[key] = true
				colors = append(colors, label)
			}
			break
		}
	}
	if len(colors) < 2 {
		return nil
	}
	return colors
}
