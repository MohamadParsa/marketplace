package backoffice

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

type FinanceSellerPolicyInput struct {
	StoreID               string    `json:"store_id"`
	Days                  int       `json:"days"`
	DayBasis              string    `json:"day_basis"`
	CycleMode             string    `json:"cycle_mode,omitempty"`
	Anchor                string    `json:"anchor"`
	RequireGatewayReceipt bool      `json:"require_gateway_receipt"`
	WorkingWeekdays       []int     `json:"working_weekdays,omitempty"`
	Holidays              []string  `json:"holidays,omitempty"`
	MoveHoliday           bool      `json:"move_holiday"`
	ValidFrom             time.Time `json:"valid_from"`
	PreviousVersion       int       `json:"previous_version"`
	EditID                string    `json:"edit_id,omitempty"`
}

func (s *Service) SetFinanceSellerPolicy(ctx context.Context, actor identity.User, input FinanceSellerPolicyInput) (finance.SellerPolicy, error) {
	if input.StoreID == "" || input.Days < 0 || input.Days > 366 || input.ValidFrom.IsZero() ||
		input.DayBasis != finance.DueCalendar && input.DayBasis != finance.DueWorking ||
		input.Anchor != "paid" && input.Anchor != "delivered" ||
		input.CycleMode != "" && input.CycleMode != "per_order" && input.CycleMode != "batch" ||
		input.CycleMode == "batch" && (input.Days == 0 || input.DayBasis != finance.DueCalendar) ||
		!validCalendarNumbers(input.WorkingWeekdays, 0, 6) || len(input.Holidays) > 366 {
		return finance.SellerPolicy{}, ErrInvalid
	}
	for _, day := range input.Holidays {
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return finance.SellerPolicy{}, ErrInvalid
		}
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.SellerPolicy{}, err
	}
	if len(input.WorkingWeekdays) == 0 {
		input.WorkingWeekdays = []int{0, 1, 2, 3, 4, 6}
	}
	now := s.clock.Now()
	policy := finance.SellerPolicy{ID: id, StoreID: input.StoreID, Version: input.PreviousVersion + 1,
		Days: input.Days, DayBasis: input.DayBasis, CycleMode: input.CycleMode, Anchor: input.Anchor, RequireGatewayReceipt: input.RequireGatewayReceipt,
		WorkingWeekdays: input.WorkingWeekdays, Holidays: input.Holidays, MoveHoliday: input.MoveHoliday,
		ValidFrom: input.ValidFrom, CreatedAt: now, CreatedBy: actor.ID}
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		if !slices.ContainsFunc(state.Stores, func(item store.Store) bool { return item.ID == input.StoreID }) {
			return ErrNotFound
		}
		index := slices.IndexFunc(state.FinanceSellerPolicies, func(item finance.SellerPolicy) bool {
			return item.StoreID == input.StoreID && item.ValidTo == nil
		})
		if index >= 0 {
			old := &state.FinanceSellerPolicies[index]
			if input.EditID != "" {
				if old.ID != input.EditID || old.Version != input.PreviousVersion || !old.ValidFrom.After(s.clock.Now()) || !policy.ValidFrom.Equal(old.ValidFrom) {
					return ErrConflict
				}
				policy.ID, policy.CreatedAt, policy.CreatedBy = old.ID, old.CreatedAt, old.CreatedBy
				*old = policy
				return s.recordDraftChange(state, actor, "finance.seller.policy.edit", policy.ID, "", policy.Version, nil, nil)
			}
			if old.Version != input.PreviousVersion || !input.ValidFrom.After(old.ValidFrom) || input.ValidFrom.Before(now) {
				return ErrConflict
			}
			old.ValidTo = &policy.ValidFrom
		} else if input.PreviousVersion != 0 || input.EditID != "" {
			return ErrConflict
		}
		state.FinanceSellerPolicies = append(state.FinanceSellerPolicies, policy)
		return nil
	})
	return policy, err
}

func (s *Service) ReadFinanceSellerPolicies(ctx context.Context, actor identity.User) ([]finance.SellerPolicy, error) {
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return nil, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return nil, ErrForbidden
	}
	return state.FinanceSellerPolicies, nil
}

func financeSellerPolicy(policies []finance.SellerPolicy, storeID string, placedAt time.Time) *finance.SellerPolicy {
	for index := len(policies) - 1; index >= 0; index-- {
		item := &policies[index]
		if item.StoreID == storeID && !placedAt.Before(item.ValidFrom) && (item.ValidTo == nil || placedAt.Before(*item.ValidTo)) {
			return item
		}
	}
	return nil
}

func sellerPolicyDue(policy finance.SellerPolicy, at time.Time) (*time.Time, error) {
	if at.IsZero() {
		return nil, fmt.Errorf("مبدأ تسویه هنوز ثبت نشده")
	}
	if policy.CycleMode == "batch" && policy.Days > 0 {
		tehran, err := time.LoadLocation("Asia/Tehran")
		if err != nil {
			return nil, err
		}
		beginning := policy.ValidFrom.In(tehran)
		y, m, d := beginning.Date()
		start := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		y, m, d = at.In(tehran).Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		elapsed := int(day.Sub(start) / (24 * time.Hour))
		wait := policy.Days - elapsed%policy.Days
		if elapsed < 0 {
			wait = -elapsed
		}
		policy.Days = wait
	}
	calendar := finance.GatewayContract{DueDays: &policy.Days, DueDayBasis: policy.DayBasis,
		TimeZone: "Asia/Tehran", WorkingWeekdays: policy.WorkingWeekdays, Holidays: policy.Holidays}
	if policy.MoveHoliday {
		calendar.HolidayPolicy = "next_working_day"
	}
	return scheduledFinanceDue(calendar, at)
}
