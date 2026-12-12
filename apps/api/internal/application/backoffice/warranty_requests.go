package backoffice

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type WarrantyRequest struct {
	ID          string     `json:"id"`
	ProductID   string     `json:"product_id"`
	AttributeID string     `json:"attribute_id"`
	StoreID     string     `json:"store_id,omitempty"`
	Name        string     `json:"name"`
	State       string     `json:"state"`
	Version     int        `json:"version"`
	SubmittedBy string     `json:"submitted_by"`
	SubmittedAt time.Time  `json:"submitted_at"`
	ReviewedBy  string     `json:"reviewed_by,omitempty"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
	Reason      string     `json:"reason,omitempty"`
}

func isWarrantyRequestCommand(action string) bool {
	return action == "warranty.request.create" || action == "warranty.request.approve" || action == "warranty.request.reject"
}

func authorizeWarrantyRequest(w Workspace, a identity.User, c Command) error {
	if c.Action != "warranty.request.create" {
		if a.Surface == identity.SurfaceBackoffice && allowsAction(a, "attribute.groups.set") {
			return nil
		}
		return ErrForbidden
	}
	p, err := findProduct(&w, c.Target)
	if err != nil || !visibleProduct(w, a, *p) {
		return ErrForbidden
	}
	switch a.Surface {
	case identity.SurfaceSeller:
		if canRequestCatalog(w, a, c.StoreID, p.CategoryID) {
			return nil
		}
	case identity.SurfaceBackoffice:
		if c.StoreID == "" && allowsAction(a, "variant.create") {
			return nil
		}
	}
	return ErrForbidden
}

func warrantyDefinition(w *Workspace, id string) *catalog.AttributeDefinition {
	for i := range w.Attributes {
		a := &w.Attributes[i]
		if a.ID == id && a.Kind == "enum" && isWarranty(*a) {
			return a
		}
	}
	return nil
}

func applyWarrantyRequest(w *Workspace, c Command, id, actor string, now time.Time) error {
	if c.Action == "warranty.request.create" {
		p, err := findProduct(w, c.Target)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(productAxes(*w, *p), func(a catalog.AttributeDefinition) bool {
			return a.ID == c.WarrantyAttributeID && a.Kind == "enum" && isWarranty(a)
		}) {
			return ErrInvalid
		}
		name := strings.TrimSpace(c.Name)
		if name == "" || utf8.RuneCountInString(name) > 80 || strings.ContainsAny(name, "\n\r") {
			return ErrInvalid
		}
		a := warrantyDefinition(w, c.WarrantyAttributeID)
		key := NormalizeSearch(name)
		if slices.ContainsFunc(a.Options, func(v string) bool { return NormalizeSearch(v) == key }) {
			return ErrConflict
		}
		for _, req := range w.WarrantyRequests {
			if req.AttributeID == a.ID && req.StoreID == c.StoreID && req.State == "pending" && NormalizeSearch(req.Name) == key {
				return ErrConflict
			}
		}
		w.WarrantyRequests = append(w.WarrantyRequests, WarrantyRequest{ID: id, ProductID: p.ID, AttributeID: a.ID, StoreID: c.StoreID, Name: name, State: "pending", Version: 1, SubmittedBy: actor, SubmittedAt: now})
		return nil
	}
	for i := range w.WarrantyRequests {
		r := &w.WarrantyRequests[i]
		if r.ID != c.Target {
			continue
		}
		if r.State != "pending" || r.Version != c.Version {
			return ErrConflict
		}
		if c.Action == "warranty.request.reject" {
			r.Reason = strings.TrimSpace(c.Reason)
			if r.Reason == "" {
				return ErrInvalid
			}
			r.State = "rejected"
		} else {
			a := warrantyDefinition(w, r.AttributeID)
			if a == nil {
				return ErrConflict
			}
			name := r.Name
			existing := slices.IndexFunc(a.Options, func(v string) bool { return NormalizeSearch(v) == NormalizeSearch(name) })
			if existing >= 0 {
				name = a.Options[existing]
			}
			group := slices.IndexFunc(a.Groups, func(g catalog.AttributeValueGroup) bool { return g.Active && g.ID == c.Value })
			if group < 0 && (c.Value != "" || strings.TrimSpace(c.Reason) == "") {
				return ErrInvalid
			}
			current := slices.IndexFunc(a.Groups, func(g catalog.AttributeValueGroup) bool {
				return g.Active && slices.Contains(g.Values, name)
			})
			if current >= 0 && current != group {
				return ErrConflict
			}
			if existing < 0 {
				a.Options = append(a.Options, name)
			}
			if current < 0 {
				if group >= 0 {
					a.Groups[group].Values = append(a.Groups[group].Values, name)
				} else {
					title := strings.TrimSpace(c.Reason)
					a.Groups = append(a.Groups, catalog.AttributeValueGroup{ID: "w-" + listingSlugSuffix(title), Name: title, Values: []string{name}, Active: true})
				}
				if !validateAttributeGroups(*a) {
					return ErrInvalid
				}
				a.Version++
			}
			r.Name, r.State = name, "approved"
		}
		r.Version++
		r.ReviewedAt, r.ReviewedBy = &now, actor
		return nil
	}
	return ErrNotFound
}
