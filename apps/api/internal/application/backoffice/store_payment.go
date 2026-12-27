package backoffice

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

type StorePaymentChoice struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Gateway    bool     `json:"gateway"`
	Active     bool     `json:"active"`
	Granted    bool     `json:"granted"`
	Enabled    bool     `json:"enabled"`
	ProductIDs []string `json:"product_ids,omitempty"`
}

type StorePaymentView struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Version      int                  `json:"version"`
	SelectedOnly bool                 `json:"selected_only"`
	CanWrite     bool                 `json:"can_write"`
	Choices      []StorePaymentChoice `json:"choices"`
}

type StorePaymentInput struct {
	Version         int                 `json:"version"`
	SelectedOnly    *bool               `json:"selected_only,omitempty"`
	AllowedIDs      []string            `json:"allowed_ids,omitempty"`
	DisabledIDs     []string            `json:"disabled_ids,omitempty"`
	GatewayProducts map[string][]string `json:"gateway_products,omitempty"`
}

type StorePaymentDirectoryRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func storePaymentPolicy(w Workspace, id string) commerce.StorePaymentPolicy {
	if w.Commerce != nil {
		return w.Commerce.StorePayments[id]
	}
	return commerce.StorePaymentPolicy{}
}

func (s *Service) StorePaymentDirectory(ctx context.Context, a identity.User) ([]StorePaymentDirectoryRow, error) {
	if a.Surface != identity.SurfaceSeller {
		return nil, ErrForbidden
	}
	w, err := s.staffWorkspace(ctx, StaffStoreSettings)
	if err != nil {
		return nil, err
	}
	a, err = catalogActor(w, a)
	if err != nil {
		return nil, err
	}
	out := []StorePaymentDirectoryRow{}
	for _, st := range w.Stores {
		if canManageStorePayments(w, a, st.ID, false) {
			out = append(out, StorePaymentDirectoryRow{ID: st.ID, Name: st.Name})
		}
	}
	return out, nil
}

func canManageStorePayments(w Workspace, a identity.User, id string, write bool) bool {
	switch a.Surface {
	case identity.SurfaceBackoffice:
		return allowsAction(a, StoresRead) && (!write || allowsAction(a, StoresEligibilityWrite))
	case identity.SurfaceSeller:
		// The store role that manages sale prices may manage participation
		// in payment options already granted by the marketplace.
		return w.Access != nil && identity.AllowsStore(w.StoreMemberships, w.Access.Roles, w.Access.Grants, a.ID, id, "offers.price.write")
	default:
		return false
	}
}

func storePaymentChoices(w Workspace) []StorePaymentChoice {
	methods := append(slices.Clone(commerceState(&w).Settings.Methods), gatewayPaymentMethods(w)...)
	choices := []StorePaymentChoice{}
	index := map[string]int{}
	for _, m := range methods {
		if m.Kind == "wallet" {
			continue
		}
		key := storePaymentKey(m)
		if i, ok := index[key]; ok {
			choices[i].Active = choices[i].Active || m.Active
			continue
		}
		name := paymentMethodName(m)
		if provider, ok := gatewayProviderDefinition(m.GatewayProvider); ok && m.GatewayPlan != "" {
			name = provider.Name
		}
		index[key] = len(choices)
		choices = append(choices, StorePaymentChoice{ID: key, Name: name, Gateway: m.GatewayProvider != "", Active: m.Active})
	}
	return choices
}

func storePaymentView(w Workspace, a identity.User, st store.Store) StorePaymentView {
	policy := storePaymentPolicy(w, st.ID)
	view := StorePaymentView{ID: st.ID, Name: st.Name, Version: policy.Version,
		SelectedOnly: policy.SelectedOnly, CanWrite: canManageStorePayments(w, a, st.ID, true), Choices: []StorePaymentChoice{}}
	for _, choice := range storePaymentChoices(w) {
		choice.Granted = storePaymentGranted(policy, choice.ID)
		if a.Surface == identity.SurfaceSeller && !choice.Granted {
			continue
		}
		choice.Enabled = choice.Granted && !slices.Contains(policy.DisabledIDs, choice.ID)
		if choice.Gateway {
			choice.ProductIDs = policy.GatewayProducts[choice.ID]
		}
		view.Choices = append(view.Choices, choice)
	}
	return view
}

func storePaymentSubject(w Workspace, a identity.User, id string, write bool) (identity.User, *store.Store, error) {
	actor, err := catalogActor(w, a)
	if err != nil {
		return identity.User{}, nil, err
	}
	if !canManageStorePayments(w, actor, id, write) {
		return identity.User{}, nil, ErrForbidden
	}
	st, err := storeByID(&w, id)
	return actor, st, err
}

func (s *Service) ReadStorePayments(ctx context.Context, a identity.User, id string) (StorePaymentView, error) {
	w, err := s.staffWorkspace(ctx, StaffStoreSettings)
	if err != nil {
		return StorePaymentView{}, err
	}
	a, st, err := storePaymentSubject(w, a, id, false)
	if err != nil {
		return StorePaymentView{}, err
	}
	return storePaymentView(w, a, *st), nil
}

func (s *Service) SaveStorePayments(ctx context.Context, a identity.User, id string, in StorePaymentInput, key string) (json.RawMessage, error) {
	if in.Version < 0 || len(in.AllowedIDs) > 200 || len(in.DisabledIDs) > 200 ||
		(a.Surface == identity.SurfaceSeller && (in.SelectedOnly != nil || in.AllowedIDs != nil || in.DisabledIDs == nil)) ||
		(a.Surface == identity.SurfaceBackoffice && (in.SelectedOnly == nil || in.DisabledIDs != nil)) {
		return nil, ErrInvalid
	}
	return s.mutateCommerceState(ctx, "store-payments:"+string(a.Surface)+":"+a.ID+":"+id, key, in, func(w Workspace) error {
		_, _, err := storePaymentSubject(w, a, id, true)
		return err
	}, func(w *Workspace, auditID string, now time.Time) (any, error) {
		actor, st, err := storePaymentSubject(*w, a, id, true)
		if err != nil {
			return nil, err
		}
		old := storePaymentPolicy(*w, id)
		if old.Version != in.Version {
			return nil, ErrConflict
		}
		policy := old
		view := storePaymentView(*w, actor, *st)
		known := make(map[string]bool, len(view.Choices))
		for _, opt := range view.Choices {
			known[opt.ID] = true
		}
		if actor.Surface == identity.SurfaceBackoffice {
			if !validStorePaymentIDs(in.AllowedIDs, known) || (!*in.SelectedOnly && len(in.AllowedIDs) > 0) {
				return nil, ErrInvalid
			}
			policy.SelectedOnly = *in.SelectedOnly
			policy.AllowedIDs = append([]string{}, in.AllowedIDs...)
			slices.Sort(policy.AllowedIDs)
		} else {
			if !validStorePaymentIDs(in.DisabledIDs, known) {
				return nil, ErrInvalid
			}
			disabled := append([]string{}, in.DisabledIDs...)
			for _, id := range old.DisabledIDs {
				if !known[id] {
					disabled = append(disabled, id)
				}
			}
			slices.Sort(disabled)
			policy.DisabledIDs = disabled
		}
		if err := changeGatewayProducts(*w, st.ID, view.Choices, in.GatewayProducts, &policy); err != nil {
			return nil, err
		}
		if policy.SelectedOnly != old.SelectedOnly || !slices.Equal(policy.AllowedIDs, old.AllowedIDs) || !slices.Equal(policy.DisabledIDs, old.DisabledIDs) ||
			!maps.EqualFunc(policy.GatewayProducts, old.GatewayProducts, slices.Equal[[]string]) {
			policy.Version++
			if w.Commerce.StorePayments == nil {
				w.Commerce.StorePayments = map[string]commerce.StorePaymentPolicy{}
			}
			w.Commerce.StorePayments[id] = policy
			w.Audit = append(w.Audit, Audit{ID: auditID, Actor: actor.ID, Action: "stores.payments.save", Target: id, At: now})
		}
		return storePaymentView(*w, actor, *st), nil
	}, nil, false)
}

func validStorePaymentIDs(ids []string, known map[string]bool) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if !known[id] || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
