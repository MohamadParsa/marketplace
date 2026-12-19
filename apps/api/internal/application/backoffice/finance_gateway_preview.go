package backoffice

import (
	"context"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (s *Service) PreviewGatewayContract(ctx context.Context, actor identity.User, input GatewayContractInput, at time.Time) (*time.Time, error) {
	if err := authorizeFinanceRead(s, ctx, actor); err != nil {
		return nil, err
	}
	if at.IsZero() || !validDueConfig(input) {
		return nil, ErrInvalid
	}
	contract := finance.GatewayContract{WorkingWeekdays: input.WorkingWeekdays, SettlementWeekdays: input.SettlementWeekdays,
		SettlementMonthDays: input.SettlementMonthDays, MonthCalendar: input.MonthCalendar, MissingMonthDay: input.MissingMonthDay,
		HolidayPolicy: input.HolidayPolicy, DueDays: input.DueDays, DueDayBasis: input.DueDayBasis, Holidays: input.Holidays,
		CutoffHour: input.CutoffHour, TimeZone: input.TimeZone}
	result, err := scheduledFinanceDue(contract, at)
	if err != nil {
		return nil, ErrInvalid
	}
	return result, nil
}
