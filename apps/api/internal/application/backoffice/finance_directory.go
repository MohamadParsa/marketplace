package backoffice

import (
	"context"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceDirectoryOption struct {
	ParentID string                   `json:"parent_id,omitempty"`
	ID       string                   `json:"id"`
	Name     string                   `json:"name"`
	Provider string                   `json:"provider,omitempty"`
	Plans    []FinanceDirectoryOption `json:"plans,omitempty"`
}

type FinanceDirectory struct {
	Stores     []FinanceDirectoryOption `json:"stores"`
	Gateways   []FinanceDirectoryOption `json:"gateways"`
	Categories []FinanceDirectoryOption `json:"categories"`
}

func (s *Service) ReadFinanceDirectory(ctx context.Context, actor identity.User) (FinanceDirectory, error) {
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return FinanceDirectory{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return FinanceDirectory{}, ErrForbidden
	}
	out := FinanceDirectory{Stores: []FinanceDirectoryOption{}, Gateways: []FinanceDirectoryOption{}, Categories: []FinanceDirectoryOption{}}
	for _, store := range state.Stores {
		out.Stores = append(out.Stores, FinanceDirectoryOption{ID: store.ID, Name: store.Name})
	}
	for _, gateway := range commerceState(&state).GatewaySettings {
		option := FinanceDirectoryOption{ID: gateway.ID, Name: gateway.Name, Provider: gateway.Provider}
		if option.ID == "" {
			option.ID = gateway.Provider
		}
		if gateway.Provider == digipayProvider {
			for _, plan := range digipayPlans {
				option.Plans = append(option.Plans, FinanceDirectoryOption{ID: plan.ID, Name: plan.Name})
			}
		}
		out.Gateways = append(out.Gateways, option)
	}
	for _, category := range state.Categories {
		out.Categories = append(out.Categories, FinanceDirectoryOption{ID: category.ID, Name: category.Name, ParentID: category.ParentID})
	}
	return out, nil
}
