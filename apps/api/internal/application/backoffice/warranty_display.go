package backoffice

import (
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

const ungroupedWarranty = "گارانتی کالا"

func IsWarrantyDefinition(a catalog.AttributeDefinition) bool { return isWarranty(a) }

func isWarranty(a catalog.AttributeDefinition) bool {
	switch NormalizeSearch(a.Name) {
	case "گارانتی", "ضمانت", "گارانتی کالا", "نوع گارانتی", "warranty", "guarantee":
		return true
	}
	switch a.ID {
	case "gsp-axis-warranty", "gsp-axis-guarantee":
		return true
	}
	return attributeBaseKey(a) == "warranty"
}

func warrantyValue(a catalog.AttributeDefinition, value string) string {
	for _, group := range a.Groups {
		if group.Active && slices.Contains(group.Values, value) {
			return group.Name
		}
	}
	return ungroupedWarranty
}

func publicAttributeValue(a catalog.AttributeDefinition, value string) string {
	if value != "" && isWarranty(a) {
		return warrantyValue(a, value)
	}
	return value
}

func warrantyOptions(a catalog.AttributeDefinition) []string {
	var options []string
	for _, group := range a.Groups {
		if group.Active {
			options = append(options, group.Name)
		}
	}
	return append(options, ungroupedWarranty)
}

func customerProductDetail(w Workspace, detail ProductDetail) ProductDetail {
	defs := definitions(w)
	for i := range detail.Axes {
		axis := &detail.Axes[i]
		full := defs[axis.ID]
		if !isWarranty(full) {
			continue
		}
		options := make([]string, 0, len(axis.Options))
		for _, option := range axis.Options {
			label := warrantyValue(full, option)
			if !slices.Contains(options, label) {
				options = append(options, label)
			}
		}
		axis.Options, axis.Groups = options, nil
	}
	labels := map[string]string{}
	for i := range detail.Variants {
		variant := &detail.Variants[i]
		variant.Values = slices.Clone(variant.Values)
		var parts []string
		for j := range variant.Values {
			value := &variant.Values[j]
			a, defined := defs[value.AttributeID]
			value.Value = publicAttributeValue(a, value.Value)
			if defined {
				parts = append(parts, a.Name+": "+value.Value)
			}
		}
		labels[variant.ID] = strings.Join(parts, " · ")
	}
	for i := range detail.Offers {
		detail.Offers[i].VariantLabel = labels[detail.Offers[i].VariantID]
	}
	return detail
}

func variantLabels(w Workspace, values []catalog.AttributeValue) (actual, display string, warranty bool) {
	defs := definitions(w)
	raw, visible := make([]string, 0, len(values)), make([]string, 0, len(values))
	for _, v := range values {
		a := defs[v.AttributeID]
		raw = append(raw, v.Value)
		visible = append(visible, publicAttributeValue(a, v.Value))
		warranty = warranty || isWarranty(a)
	}
	return strings.Join(raw, " / "), strings.Join(visible, " / "), warranty
}

// Older orders stored only the actual label. Resolve its original terms
// without writing history or sourcing a different variant's warranty.
func historicalCustomerLabel(defs map[string]catalog.AttributeDefinition, label string) string {
	parts := strings.Split(label, " / ")
	for i, part := range parts {
		if part == "" {
			continue
		}
		var display string
		for _, a := range defs {
			if !isWarranty(a) || !slices.Contains(a.Options, part) {
				continue
			}
			title := warrantyValue(a, part)
			if display != "" && display != title {
				display = ungroupedWarranty
				break
			}
			display = title
		}
		if display == "" {
			n := NormalizeSearch(part)
			if strings.Contains(n, "گارانتی") || strings.Contains(n, "ضمانت") ||
				strings.Contains(n, "سلامت فیزیکی") || strings.Contains(n, "اصالت کالا") {
				display = ungroupedWarranty
			}
		}
		if display != "" {
			parts[i] = display
		}
	}
	return strings.Join(parts, " / ")
}
