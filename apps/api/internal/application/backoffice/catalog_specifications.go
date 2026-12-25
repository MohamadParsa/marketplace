package backoffice

import (
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func specificationName(def catalog.AttributeDefinition) string {
	name := def.Name
	if !strings.HasPrefix(def.ID, "gsp-spec-") {
		return name
	}
	for _, dash := range []string{" — ", " – "} {
		base, suffix, ok := strings.Cut(name, dash)
		if ok && suffix != "" && strings.Trim(NormalizeSearch(suffix), "0123456789") == "" {
			return strings.TrimSpace(base)
		}
	}
	return name
}

func isUnknownSpecification(def catalog.AttributeDefinition, value string) bool {
	value = NormalizeSearch(value)
	switch value {
	case "", "-", "—", "–", "نامشخص", "نا مشخص", "نامعلوم", "نا معلوم", "unknown", "n/a":
		return true
	}
	name := NormalizeSearch(specificationName(def))
	if value != name {
		return false
	}
	if def.Kind == "text" {
		return true
	}
	switch name {
	case "ابعاد", "سایر حسگرها", "شدت روشنایی", "زمان تقریبی آماده به کار", "زمان تقریبی پخش موسیقی", "زمان تقریبی مکالمه", "زمان تقریبی استفاده با یک بار شارژ":
		return true
	}
	return false
}

func publicSpecification(def catalog.AttributeDefinition, raw string) (catalog.CardFeature, bool) {
	if isUnknownSpecification(def, raw) {
		return catalog.CardFeature{}, false
	}
	value := publicAttributeValue(def, strings.TrimSpace(raw))
	unit := strings.TrimSpace(def.Unit)
	if unit != "" && strings.HasSuffix(NormalizeSearch(value), NormalizeSearch(unit)) {
		unit = ""
	}
	return catalog.CardFeature{AttributeID: def.ID, Name: specificationName(def), Value: value, Unit: unit}, true
}

func hasNewUnknownSpecifications(w Workspace, previous, incoming []catalog.AttributeValue) bool {
	old := make(map[string]string, len(previous))
	for _, row := range previous {
		old[row.AttributeID] = row.Value
	}
	defs := definitions(w)
	for _, row := range incoming {
		if old[row.AttributeID] != row.Value && isUnknownSpecification(defs[row.AttributeID], row.Value) {
			return true
		}
	}
	return false
}
