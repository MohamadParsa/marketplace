package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type GatewayContractInput struct {
	GatewayID           string     `json:"gateway_id"`
	SubGatewayID        string     `json:"sub_gateway_id,omitempty"`
	Name                string     `json:"name"`
	Currency            string     `json:"currency"`
	GatewayFeeBPS       int64      `json:"gateway_fee_bps"`
	GatewayFixedFee     int64      `json:"gateway_fixed_fee"`
	GatewayMinFee       int64      `json:"gateway_min_fee,omitempty"`
	GatewayMaxFee       int64      `json:"gateway_max_fee,omitempty"`
	MaximumTransaction  int64      `json:"maximum_transaction,omitempty"`
	SettlementMode      string     `json:"settlement_mode,omitempty"`
	FinancingFeeBPS     int64      `json:"financing_fee_bps"`
	FinancingFixedFee   int64      `json:"financing_fixed_fee"`
	OtherDeductionBPS   int64      `json:"other_deduction_bps"`
	OtherFixedDeduction int64      `json:"other_fixed_deduction"`
	DueDays             *int       `json:"due_days,omitempty"`
	DueDayBasis         string     `json:"due_day_basis,omitempty"`
	WorkingWeekdays     []int      `json:"working_weekdays,omitempty"`
	SettlementWeekdays  []int      `json:"settlement_weekdays,omitempty"`
	SettlementMonthDays []int      `json:"settlement_month_days,omitempty"`
	MonthCalendar       string     `json:"month_calendar,omitempty"`
	MissingMonthDay     string     `json:"missing_month_day,omitempty"`
	HolidayPolicy       string     `json:"holiday_policy,omitempty"`
	TimeZone            string     `json:"time_zone,omitempty"`
	CutoffHour          *int       `json:"cutoff_hour,omitempty"`
	Holidays            []string   `json:"holidays,omitempty"`
	FallbackEnabled     bool       `json:"fallback_enabled"`
	ValidFrom           time.Time  `json:"valid_from"`
	ValidTo             *time.Time `json:"valid_to,omitempty"`
	ReplacesID          string     `json:"replaces_id,omitempty"`
	EditID              string     `json:"edit_id,omitempty"`
	ExpectedVersion     int        `json:"expected_version,omitempty"`
	IdempotencyKey      string     `json:"idempotency_key"`
}

func (s *Service) CreateGatewayContract(ctx context.Context, actor identity.User, input GatewayContractInput) (finance.GatewayContract, error) {
	input.GatewayID, input.SubGatewayID, input.Name, input.Currency = strings.TrimSpace(input.GatewayID), strings.TrimSpace(input.SubGatewayID), strings.TrimSpace(input.Name), strings.TrimSpace(input.Currency)
	if input.GatewayID == "" || input.Name == "" || input.Currency == "" || input.ValidFrom.IsZero() || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || !textBound(input.GatewayID, 120) || !textBound(input.SubGatewayID, 120) || !textBound(input.Name, 240) || !textBound(input.Currency, 12) {
		return finance.GatewayContract{}, ErrInvalid
	}
	if !validGatewayCharges(input) || !validGatewayRate(input.FinancingFeeBPS, input.FinancingFixedFee) || !validGatewayRate(input.OtherDeductionBPS, input.OtherFixedDeduction) || !validDueConfig(input) || input.ValidTo != nil && !input.ValidTo.After(input.ValidFrom) {
		return finance.GatewayContract{}, ErrInvalid
	}
	fingerprintBytes, err := json.Marshal(input)
	if err != nil {
		return finance.GatewayContract{}, ErrInvalid
	}
	fingerprintSum := sha256.Sum256(fingerprintBytes)
	fingerprint := hex.EncodeToString(fingerprintSum[:])
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.GatewayContract{}, err
	}
	contract := finance.GatewayContract{ID: id, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, GatewayID: input.GatewayID, SubGatewayID: input.SubGatewayID, Name: input.Name, Currency: input.Currency, GatewayFeeBPS: input.GatewayFeeBPS, GatewayFixedFee: input.GatewayFixedFee, GatewayMinFee: input.GatewayMinFee, GatewayMaxFee: input.GatewayMaxFee, MaximumTransaction: input.MaximumTransaction, SettlementMode: input.SettlementMode, FinancingFeeBPS: input.FinancingFeeBPS, FinancingFixedFee: input.FinancingFixedFee, OtherDeductionBPS: input.OtherDeductionBPS, OtherFixedDeduction: input.OtherFixedDeduction, DueDays: input.DueDays, DueDayBasis: input.DueDayBasis, WorkingWeekdays: slices.Clone(input.WorkingWeekdays), SettlementWeekdays: slices.Clone(input.SettlementWeekdays), SettlementMonthDays: slices.Clone(input.SettlementMonthDays), MonthCalendar: input.MonthCalendar, MissingMonthDay: input.MissingMonthDay, HolidayPolicy: input.HolidayPolicy, TimeZone: input.TimeZone, CutoffHour: input.CutoffHour, Holidays: slices.Clone(input.Holidays), FallbackEnabled: input.FallbackEnabled, ValidFrom: input.ValidFrom, ValidTo: input.ValidTo, Version: 1, Active: true, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		if input.EditID != "" && input.ReplacesID != "" {
			return ErrInvalid
		}
		replaceIndex, editIndex := -1, -1
		for i, existing := range state.FinanceGatewayContracts {
			if existing.IdempotencyKey == input.IdempotencyKey {
				if existing.Fingerprint != fingerprint {
					return ErrConflict
				}
				contract = existing
				return nil
			}
			if existing.ID == input.EditID && input.EditID != "" {
				if existing.Version != input.ExpectedVersion || !existing.ValidFrom.After(s.clock.Now()) ||
					!contract.ValidFrom.Equal(existing.ValidFrom) || existing.GatewayID != contract.GatewayID ||
					existing.SubGatewayID != contract.SubGatewayID || existing.Currency != contract.Currency ||
					slices.ContainsFunc(state.FinanceReceivables, func(row finance.GatewayReceivable) bool { return row.ContractID == existing.ID }) {
					return ErrConflict
				}
				editIndex = i
				continue
			}
			if input.ReplacesID != "" && existing.ID == input.ReplacesID {
				if existing.GatewayID != contract.GatewayID || existing.SubGatewayID != contract.SubGatewayID || existing.Currency != contract.Currency ||
					!contract.ValidFrom.After(existing.ValidFrom) || contract.ValidFrom.Before(contract.CreatedAt) ||
					existing.ValidTo != nil && !contract.ValidFrom.Before(*existing.ValidTo) {
					return ErrConflict
				}
				replaceIndex = i
				contract.Version = existing.Version + 1
				continue
			}
			if existing.GatewayID == contract.GatewayID && existing.SubGatewayID == contract.SubGatewayID && existing.Currency == contract.Currency && contractRangesOverlap(existing.ValidFrom, existing.ValidTo, contract.ValidFrom, contract.ValidTo) {
				return ErrConflict
			}
		}
		if input.EditID != "" {
			if editIndex < 0 {
				return ErrNotFound
			}
			previous := state.FinanceGatewayContracts[editIndex]
			contract.ID, contract.Version = previous.ID, previous.Version+1
			contract.CreatedAt, contract.CreatedBy = previous.CreatedAt, previous.CreatedBy
			state.FinanceGatewayContracts[editIndex] = contract
			return s.recordDraftChange(state, actor, "finance.gateway.contract.edit", contract.ID, "", contract.Version, nil, nil)
		}
		if input.ReplacesID != "" {
			if replaceIndex < 0 {
				return ErrNotFound
			}
			endsAt := contract.ValidFrom
			state.FinanceGatewayContracts[replaceIndex].ValidTo = &endsAt
		}
		contract.ID = id
		contract.CreatedBy = actor.ID
		state.FinanceGatewayContracts = append(state.FinanceGatewayContracts, contract)
		return nil
	})
	return contract, err
}

func (s *Service) ReadGatewayContracts(ctx context.Context, actor identity.User) ([]finance.GatewayContract, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return nil, ErrForbidden
	}
	return slices.Clone(state.FinanceGatewayContracts), nil
}

func (s *Service) ReadGatewayReceivables(ctx context.Context, actor identity.User) ([]finance.GatewayReceivable, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return nil, ErrForbidden
	}
	return slices.Clone(state.FinanceReceivables), nil
}

func (s *Service) ReprojectGatewayReceivable(ctx context.Context, actor identity.User, id string) (finance.GatewayReceivable, error) {
	if id == "" {
		return finance.GatewayReceivable{}, ErrInvalid
	}
	var result finance.GatewayReceivable
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceReceivables, func(item finance.GatewayReceivable) bool { return item.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		item := &state.FinanceReceivables[index]
		if item.Status == finance.ReceivableEstimated {
			result = *item
			return nil
		}
		opIndex := slices.IndexFunc(state.FinanceOperations, func(operation finance.Operation) bool { return operation.ID == item.OperationID })
		if opIndex < 0 {
			return ErrNotFound
		}
		projectGatewayReceivable(state, state.FinanceOperations[opIndex], s.clock.Now())
		result = state.FinanceReceivables[index]
		return nil
	})
	return result, err
}

func projectGatewayReceivable(state *Workspace, operation finance.Operation, now time.Time) {
	if operation.EventType != finance.OperationPaymentSucceeded {
		return
	}
	receivableID := "receivable:" + operation.ID
	index := slices.IndexFunc(state.FinanceReceivables, func(item finance.GatewayReceivable) bool { return item.ID == receivableID })
	if index >= 0 && state.FinanceReceivables[index].Status == finance.ReceivableEstimated {
		return
	}
	receivable := finance.GatewayReceivable{ID: receivableID, OperationID: operation.ID, PaymentAttemptID: operation.PaymentAttemptID, OrderID: operation.OrderID, PurchaseID: operation.PurchaseID, GatewayID: operation.GatewayID, SubGatewayID: operation.SubGatewayID, Currency: operation.Currency, GrossAmount: operation.Amount, EffectiveAt: operation.OccurredAt, CreatedAt: now, Status: finance.ReceivableException}
	if receivable.EffectiveAt.IsZero() {
		receivable.EffectiveAt = now
	}
	setReceivableException(&receivable, "missing_gateway", "شناسه درگاه در event پرداخت وجود ندارد")
	if operation.PaymentAttemptID == "" || operation.Amount <= 0 {
		setReceivableException(&receivable, "invalid_payment_source", "تلاش پرداخت یا مبلغ پرداخت معتبر نیست")
	} else if operation.GatewayID == "" {
		// Keep the more specific missing_gateway exception.
	} else if contract := applicableGatewayContract(state.FinanceGatewayContracts, operation.GatewayID, operation.SubGatewayID, operation.Currency, receivable.EffectiveAt); contract == nil {
		setReceivableException(&receivable, "missing_contract", "قرارداد معتبر درگاه/زیردرگاه پیدا نشد")
	} else if contract.MaximumTransaction > 0 && operation.Amount > contract.MaximumTransaction {
		receivable.ContractID, receivable.ContractVersion = contract.ID, contract.Version
		setReceivableException(&receivable, "over_transaction_limit", "مبلغ پرداخت از سقف تراکنش قرارداد درگاه بیشتر است")
	} else {
		receivable.ContractID, receivable.ContractVersion = contract.ID, contract.Version
		receivable.GatewayFee = max(contract.GatewayMinFee, calculateRate(operation.Amount, contract.GatewayFeeBPS, contract.GatewayFixedFee))
		if contract.GatewayMaxFee > 0 {
			receivable.GatewayFee = min(receivable.GatewayFee, contract.GatewayMaxFee)
		}
		receivable.FinancingFee = calculateRate(operation.Amount, contract.FinancingFeeBPS, contract.FinancingFixedFee)
		receivable.OtherDeduction = calculateRate(operation.Amount, contract.OtherDeductionBPS, contract.OtherFixedDeduction)
		receivable.TotalDeduction = receivable.GatewayFee + receivable.FinancingFee + receivable.OtherDeduction
		if receivable.TotalDeduction > operation.Amount {
			setReceivableException(&receivable, "invalid_contract_amount", "کسورات قرارداد از مبلغ ناخالص بیشتر است")
		} else if expected, err := expectedSettlementAt(*contract, receivable.EffectiveAt); err != nil {
			setReceivableException(&receivable, "invalid_settlement_cycle", err.Error())
		} else {
			receivable.NetAmount = operation.Amount - receivable.TotalDeduction
			receivable.ExpectedAt = expected
			receivable.Status, receivable.ExceptionCode, receivable.ExceptionReason = finance.ReceivableEstimated, "", ""
		}
	}
	if index >= 0 {
		receivable.ReprojectedAt = &now
		state.FinanceReceivables[index] = receivable
	} else {
		state.FinanceReceivables = append(state.FinanceReceivables, receivable)
	}
}

func setReceivableException(item *finance.GatewayReceivable, code, reason string) {
	item.Status, item.ExceptionCode, item.ExceptionReason = finance.ReceivableException, code, reason
	item.NetAmount, item.TotalDeduction = 0, 0
}

func applicableGatewayContract(contracts []finance.GatewayContract, gatewayID, subGatewayID, currency string, at time.Time) *finance.GatewayContract {
	var fallback *finance.GatewayContract
	for i := range contracts {
		contract := &contracts[i]
		if !contract.Active || contract.Currency != currency || contract.GatewayID != gatewayID || at.Before(contract.ValidFrom) || contract.ValidTo != nil && !at.Before(*contract.ValidTo) {
			continue
		}
		if contract.SubGatewayID == subGatewayID {
			return contract
		}
		if subGatewayID != "" && contract.SubGatewayID == "" && contract.FallbackEnabled {
			fallback = contract
		}
	}
	return fallback
}

func calculateRate(amount, bps, fixed int64) int64 {
	return (amount/10000)*bps + ((amount%10000)*bps)/10000 + fixed
}

func validGatewayCharges(input GatewayContractInput) bool {
	return validGatewayRate(input.GatewayFeeBPS, input.GatewayFixedFee) &&
		input.GatewayMinFee >= 0 && input.GatewayMaxFee >= 0 &&
		(input.GatewayMaxFee == 0 || input.GatewayMaxFee >= input.GatewayMinFee) &&
		input.MaximumTransaction >= 0 &&
		(input.SettlementMode == "" || input.SettlementMode == "manual")
}

func validGatewayRate(bps, fixed int64) bool { return bps >= 0 && bps <= 10000 && fixed >= 0 }

func validDueConfig(input GatewayContractInput) bool {
	if input.DueDays != nil && (*input.DueDays < 0 || *input.DueDays > 366) || input.DueDayBasis != "" && input.DueDayBasis != finance.DueCalendar && input.DueDayBasis != finance.DueWorking {
		return false
	}
	if input.CutoffHour != nil && (*input.CutoffHour < 0 || *input.CutoffHour > 23) {
		return false
	}
	if input.TimeZone != "" {
		if _, err := time.LoadLocation(input.TimeZone); err != nil {
			return false
		}
	}
	if len(input.SettlementWeekdays) > 0 && len(input.SettlementMonthDays) > 0 ||
		!validCalendarNumbers(input.WorkingWeekdays, 0, 6) ||
		!validCalendarNumbers(input.SettlementWeekdays, 0, 6) ||
		!validCalendarNumbers(input.SettlementMonthDays, 1, 31) ||
		input.MonthCalendar != "" && input.MonthCalendar != "gregorian" && input.MonthCalendar != "persian" ||
		input.MissingMonthDay != "" && input.MissingMonthDay != "skip" && input.MissingMonthDay != "last_day" ||
		input.HolidayPolicy != "" && input.HolidayPolicy != "next_working_day" && input.HolidayPolicy != "skip" ||
		len(input.Holidays) > 366 {
		return false
	}
	if len(input.SettlementWeekdays) > 0 && input.HolidayPolicy != "next_working_day" {
		working := input.WorkingWeekdays
		if len(working) == 0 {
			working = []int{1, 2, 3, 4, 5}
		}
		if !slices.ContainsFunc(input.SettlementWeekdays, func(day int) bool { return slices.Contains(working, day) }) {
			return false
		}
	}
	for _, holiday := range input.Holidays {
		if _, err := time.Parse("2006-01-02", holiday); err != nil {
			return false
		}
	}
	return true
}

func contractRangesOverlap(fromA time.Time, toA *time.Time, fromB time.Time, toB *time.Time) bool {
	if toA != nil && !fromB.Before(*toA) || toB != nil && !fromA.Before(*toB) {
		return false
	}
	return true
}

func expectedSettlementAt(contract finance.GatewayContract, occurred time.Time) (*time.Time, error) {
	return scheduledFinanceDue(contract, occurred)
}
