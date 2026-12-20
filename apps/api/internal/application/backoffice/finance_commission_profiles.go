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
	EditID          string                          `json:"edit_id,omitempty"`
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
	if input.Name == "" || !textBound(input.Name, 120) || input.Basis != "sale" && input.Basis != "fee" && input.Basis != "markup" ||
		input.MarkupTaxBPS < 0 || input.MarkupTaxBPS > 10000 || input.Basis != "markup" && input.MarkupTaxBPS != 0 {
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

func (s *Service) DeleteUnusedFinanceCommissionItem(ctx context.Context, actor identity.User, id string) error {
	return s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceCommissionItems, func(item finance.CommissionItem) bool { return item.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		for _, profile := range state.FinanceCommissionProfiles {
			if slices.ContainsFunc(profile.Rates, func(rate finance.CommissionProfileRate) bool { return rate.ItemID == id }) {
				return ErrConflict
			}
		}
		for _, calculation := range state.FinanceCommissionCalculations {
			if slices.ContainsFunc(calculation.Components, func(part finance.CommissionComponent) bool { return part.ItemID == id }) {
				return ErrConflict
			}
		}
		item := state.FinanceCommissionItems[index]
		state.FinanceCommissionItems = slices.Delete(state.FinanceCommissionItems, index, index+1)
		return s.recordDraftChange(state, actor, "finance.commission.item.delete", id, "", 0, map[string]string{"name": item.Name}, nil)
	})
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
			if rate.CategoryID == "" && rate.IncludeDescendants {
				return ErrInvalid
			}
			if rate.CategoryID != "" && !slices.ContainsFunc(state.Categories, func(category catalog.Category) bool { return category.ID == rate.CategoryID }) {
				return ErrInvalid
			}
			seen[key] = true
			definition := state.FinanceCommissionItems[index]
			rate.Name, rate.Basis, rate.MarkupTaxBPS = definition.Name, definition.Basis, definition.MarkupTaxBPS
			profile.Rates = append(profile.Rates, rate)
		}
		index := slices.IndexFunc(state.FinanceCommissionProfiles, func(item finance.CommissionProfile) bool { return item.StoreID == input.StoreID && item.ValidTo == nil })
		if index >= 0 {
			old := &state.FinanceCommissionProfiles[index]
			if input.EditID != "" {
				if old.ID != input.EditID || old.Version != input.PreviousVersion || !old.ValidFrom.After(s.clock.Now()) || !profile.ValidFrom.Equal(old.ValidFrom) {
					return ErrConflict
				}
				profile.ID, profile.CreatedAt, profile.CreatedBy = old.ID, old.CreatedAt, old.CreatedBy
				*old = profile
				return s.recordDraftChange(state, actor, "finance.commission.profile.edit", profile.ID, "", profile.Version, nil, nil)
			}
			if old.Version != input.PreviousVersion || !input.ValidFrom.After(old.ValidFrom) || input.ValidFrom.Before(now) {
				return ErrConflict
			}
			old.ValidTo = &profile.ValidFrom
		} else if input.PreviousVersion != 0 || input.EditID != "" {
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

func commissionComponents(profile finance.CommissionProfile, category string, amount, grossMarkup int64, categories []catalog.Category) ([]finance.CommissionComponent, int64) {
	priority := map[string]int{category: 1}
	if category != "" {
		parents := make(map[string]string, len(categories))
		for _, current := range categories {
			parents[current.ID] = current.ParentID
		}
		for child, depth := category, 2; parents[child] != ""; depth++ {
			parent := parents[child]
			if priority[parent] != 0 {
				break
			}
			priority[parent] = depth
			child = parent
		}
	}
	selected := map[string]finance.CommissionProfileRate{}
	ranks := map[string]int{}
	for _, rate := range profile.Rates {
		rank := priority[rate.CategoryID]
		if rate.CategoryID == "" {
			rank = len(priority) + 1
		} else if rank == 0 || rank > 1 && !rate.IncludeDescendants {
			continue
		}
		if previous := ranks[rate.ItemID]; previous == 0 || rank < previous {
			selected[rate.ItemID], ranks[rate.ItemID] = rate, rank
		}
	}
	parts := make([]finance.CommissionComponent, 0, len(selected))
	var fees, total int64
	for _, basis := range []string{"sale", "markup", "fee"} {
		for _, rate := range profile.Rates {
			if rate.Basis != basis || selected[rate.ItemID] != rate {
				continue
			}
			base := amount
			switch basis {
			case "fee":
				base = fees
			case "markup":
				divisor := 10000 + rate.MarkupTaxBPS
				base = (grossMarkup/divisor)*10000 + (grossMarkup%divisor)*10000/divisor
			}
			value := calculateCommissionAmount(base, rate.RateBPS)
			if basis != "fee" {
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
