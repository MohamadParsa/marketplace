package backoffice

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type StorePaymentProduct struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code,omitempty"`
}

func offeredStorePaymentProducts(w Workspace, store string) map[string]bool {
	products := map[string]bool{}
	for _, offer := range w.Offers {
		if offer.StoreID == store {
			products[offer.ProductID] = true
		}
	}
	return products
}

func (s *Service) ReadStorePaymentProducts(ctx context.Context, actor identity.User, store string) ([]StorePaymentProduct, error) {
	w, err := s.staffWorkspace(ctx, StaffStoreSettings)
	if err != nil {
		return nil, err
	}
	if _, _, err = storePaymentSubject(w, actor, store, false); err != nil {
		return nil, err
	}
	if repo, ok := s.repository.(interface {
		StorePaymentProducts(context.Context, string) ([]StorePaymentProduct, error)
	}); ok {
		return repo.StorePaymentProducts(ctx, store)
	}
	w, err = s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return nil, err
	}
	offers := offeredStorePaymentProducts(w, store)
	products := []StorePaymentProduct{}
	for _, p := range w.Products {
		if offers[p.ID] {
			products = append(products, StorePaymentProduct{ID: p.ID, Name: p.Name, Code: p.PublicCode})
		}
	}
	slices.SortFunc(products, func(a, b StorePaymentProduct) int { return strings.Compare(a.Name, b.Name) })
	return products, nil
}

func changeGatewayProducts(w Workspace, store string, choices []StorePaymentChoice, updates map[string][]string, policy *commerce.StorePaymentPolicy) error {
	if len(updates) == 0 {
		return nil
	}
	next := maps.Clone(policy.GatewayProducts)
	if next == nil {
		next = map[string][]string{}
	}
	available := offeredStorePaymentProducts(w, store)
	for key, ids := range updates {
		if ids == nil || !slices.ContainsFunc(choices, func(choice StorePaymentChoice) bool {
			return choice.ID == key && choice.Gateway && choice.Active && storePaymentGranted(*policy, key)
		}) {
			return ErrInvalid
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if id == "" || seen[id] || (!available[id] && !slices.Contains(next[key], id)) {
				return ErrInvalid
			}
			seen[id] = true
		}
		if len(ids) == 0 {
			delete(next, key)
			continue
		}
		next[key] = slices.Clone(ids)
		slices.Sort(next[key])
	}
	policy.GatewayProducts = next
	return nil
}
