package backoffice

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

type FinanceCommissionProfilesView struct {
	Items    []finance.CommissionItem    `json:"items"`
	Profiles []finance.CommissionProfile `json:"profiles"`
}

type FinanceCommissionProfileInput struct {
	StoreID         string                          `json:"store_id"`
	PreviousVersion int                             `json:"previous_version"`
	ValidFrom       time.Time                       `json:"valid_from"`
	Rates           []finance.CommissionProfileRate `json:"rates"`
}

func (s *Service) ReadFinanceCommissionProfiles(ctx context.Context, actor identity.User) (FinanceCommissionProfilesView, error) {
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return FinanceCommissionProfilesView{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return FinanceCommissionProfilesView{}, ErrForbidden
	}
	return FinanceCommissionProfilesView{Items: state.FinanceCommissionItems, Profiles: state.FinanceCommissionProfiles}, nil
}

func (s *Service) SaveFinanceCommissionItem(ctx context.Context, actor identity.User, input finance.CommissionItem) (finance.CommissionItem, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || !textBound(input.Name, 120) || input.Basis != "sale" && input.Basis != "fee" {
		return input, ErrInvalid
	}
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		if input.ID != "" {
			index := slices.IndexFunc(state.FinanceCommissionItems, func(item finance.CommissionItem) bool { return item.ID == input.ID })
			if index < 0 {
				return ErrNotFound
			}
			state.FinanceCommissionItems[index] = input
			return nil
		}
		if slices.ContainsFunc(state.FinanceCommissionItems, func(item finance.CommissionItem) bool { return item.Name == input.Name }) {
			return ErrConflict
		}
		input.ID, err = s.identifiers.Token()
		if err != nil {
			return err
		}
		state.FinanceCommissionItems = append(state.FinanceCommissionItems, input)
		return nil
	})
	return input, err
}

func (s *Service) SaveFinanceCommissionProfile(ctx context.Context, actor identity.User, input FinanceCommissionProfileInput) (finance.CommissionProfile, error) {
	if input.StoreID == "" || input.ValidFrom.IsZero() || len(input.Rates) == 0 || len(input.Rates) > 40 {
		return finance.CommissionProfile{}, ErrInvalid
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.CommissionProfile{}, err
	}
	now := s.clock.Now()
	profile := finance.CommissionProfile{ID: id, StoreID: input.StoreID, Version: input.PreviousVersion + 1, ValidFrom: input.ValidFrom, CreatedAt: now, CreatedBy: actor.ID}
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		if !slices.ContainsFunc(state.Stores, func(item store.Store) bool { return item.ID == input.StoreID }) {
			return ErrNotFound
		}
		seen := map[string]bool{}
		for _, rate := range input.Rates {
			key := rate.ItemID + ":" + rate.CategoryID
			index := slices.IndexFunc(state.FinanceCommissionItems, func(item finance.CommissionItem) bool { return item.ID == rate.ItemID && item.Active })
			if index < 0 || seen[key] || rate.RateBPS < 0 || rate.RateBPS > 10000 {
				return ErrInvalid
			}
			if rate.CategoryID != "" && !slices.ContainsFunc(state.Categories, func(category catalog.Category) bool { return category.ID == rate.CategoryID }) {
				return ErrInvalid
			}
			seen[key] = true
			rate.Name, rate.Basis = state.FinanceCommissionItems[index].Name, state.FinanceCommissionItems[index].Basis
			profile.Rates = append(profile.Rates, rate)
		}
		index := slices.IndexFunc(state.FinanceCommissionProfiles, func(item finance.CommissionProfile) bool { return item.StoreID == input.StoreID && item.ValidTo == nil })
		if index >= 0 {
			old := &state.FinanceCommissionProfiles[index]
			if old.Version != input.PreviousVersion || !input.ValidFrom.After(old.ValidFrom) || input.ValidFrom.Before(now) {
				return ErrConflict
			}
			old.ValidTo = &profile.ValidFrom
		} else if input.PreviousVersion != 0 {
			return ErrConflict
		}
		state.FinanceCommissionProfiles = append(state.FinanceCommissionProfiles, profile)
		return nil
	})
	return profile, err
}

func commissionProfileAt(profiles []finance.CommissionProfile, store string, at time.Time) *finance.CommissionProfile {
	for index := len(profiles) - 1; index >= 0; index-- {
		item := &profiles[index]
		if item.StoreID == store && !at.Before(item.ValidFrom) && (item.ValidTo == nil || at.Before(*item.ValidTo)) {
			return item
		}
	}
	return nil
}

func commissionComponents(profile finance.CommissionProfile, category string, amount int64) ([]finance.CommissionComponent, int64) {
	selected := map[string]finance.CommissionProfileRate{}
	for _, rate := range profile.Rates {
		if rate.CategoryID == category || rate.CategoryID == "" && selected[rate.ItemID].CategoryID == "" {
			selected[rate.ItemID] = rate
		}
	}
	parts := make([]finance.CommissionComponent, 0, len(selected))
	var fees, total int64
	for _, basis := range []string{"sale", "fee"} {
		for _, rate := range profile.Rates {
			if rate.Basis != basis || selected[rate.ItemID] != rate {
				continue
			}
			base := amount
			if basis == "fee" {
				base = fees
			}
			value := calculateCommissionAmount(base, rate.RateBPS)
			if basis == "sale" {
				fees += value
			}
			total += value
			parts = append(parts, finance.CommissionComponent{ItemID: rate.ItemID, Name: rate.Name, Basis: basis, RateBPS: rate.RateBPS, BaseAmount: base, Amount: value})
		}
	}
	return parts, total
}

func recordPurchaseFinancialBasis(state *Workspace, purchase commerce.Purchase, at time.Time) {
	for _, order := range state.Orders {
		if order.PurchaseID != purchase.ID {
			continue
		}
		if commissionProfileAt(state.FinanceCommissionProfiles, order.StoreID, at) == nil && len(state.FinanceCommissionRates) == 0 {
			continue
		}
		for _, item := range order.Items {
			id := "order-finance:" + item.ID
			if slices.ContainsFunc(state.FinanceCommissionCalculations, func(calc finance.CommissionCalculation) bool {
				return calc.ItemID == item.ID && calc.PurchaseID == purchase.ID
			}) {
				continue
			}
			input := FinanceCommissionCalculationInput{EventID: id, Source: "cherriva", SourceVersion: 1, OrderID: order.ID,
				PurchaseID: purchase.ID, ItemID: item.ID, StoreID: order.StoreID, Currency: "IRR", OccurredAt: at}
			state.FinanceCommissionCalculations = append(state.FinanceCommissionCalculations, buildCommissionCalculation(*state, input, "", id, "", at))
		}
	}
}
