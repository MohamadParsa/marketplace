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
	FinancingFeeBPS     int64      `json:"financing_fee_bps"`
	FinancingFixedFee   int64      `json:"financing_fixed_fee"`
	OtherDeductionBPS   int64      `json:"other_deduction_bps"`
	OtherFixedDeduction int64      `json:"other_fixed_deduction"`
	DueDays             *int       `json:"due_days,omitempty"`
	DueDayBasis         string     `json:"due_day_basis,omitempty"`
	SettlementWeekdays  []int      `json:"settlement_weekdays,omitempty"`
	TimeZone            string     `json:"time_zone,omitempty"`
	CutoffHour          *int       `json:"cutoff_hour,omitempty"`
	Holidays            []string   `json:"holidays,omitempty"`
	FallbackEnabled     bool       `json:"fallback_enabled"`
	ValidFrom           time.Time  `json:"valid_from"`
	ValidTo             *time.Time `json:"valid_to,omitempty"`
	IdempotencyKey      string     `json:"idempotency_key"`
}

func (s *Service) CreateGatewayContract(ctx context.Context, actor identity.User, input GatewayContractInput) (finance.GatewayContract, error) {
	input.GatewayID, input.SubGatewayID, input.Name, input.Currency = strings.TrimSpace(input.GatewayID), strings.TrimSpace(input.SubGatewayID), strings.TrimSpace(input.Name), strings.TrimSpace(input.Currency)
	if input.GatewayID == "" || input.Name == "" || input.Currency == "" || input.ValidFrom.IsZero() || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || !textBound(input.GatewayID, 120) || !textBound(input.SubGatewayID, 120) || !textBound(input.Name, 240) || !textBound(input.Currency, 12) {
		return finance.GatewayContract{}, ErrInvalid
	}
	if !validGatewayRate(input.GatewayFeeBPS, input.GatewayFixedFee) || !validGatewayRate(input.FinancingFeeBPS, input.FinancingFixedFee) || !validGatewayRate(input.OtherDeductionBPS, input.OtherFixedDeduction) || !validDueConfig(input) {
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
	contract := finance.GatewayContract{ID: id, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, GatewayID: input.GatewayID, SubGatewayID: input.SubGatewayID, Name: input.Name, Currency: input.Currency, GatewayFeeBPS: input.GatewayFeeBPS, GatewayFixedFee: input.GatewayFixedFee, FinancingFeeBPS: input.FinancingFeeBPS, FinancingFixedFee: input.FinancingFixedFee, OtherDeductionBPS: input.OtherDeductionBPS, OtherFixedDeduction: input.OtherFixedDeduction, DueDays: input.DueDays, DueDayBasis: input.DueDayBasis, SettlementWeekdays: slices.Clone(input.SettlementWeekdays), TimeZone: input.TimeZone, CutoffHour: input.CutoffHour, Holidays: slices.Clone(input.Holidays), FallbackEnabled: input.FallbackEnabled, ValidFrom: input.ValidFrom, ValidTo: input.ValidTo, Version: 1, Active: true, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceGatewayContracts {
			if existing.IdempotencyKey == input.IdempotencyKey {
				if existing.Fingerprint != fingerprint {
					return ErrConflict
				}
				contract = existing
				return nil
			}
			if existing.GatewayID == contract.GatewayID && existing.SubGatewayID == contract.SubGatewayID && existing.Currency == contract.Currency && contractRangesOverlap(existing.ValidFrom, existing.ValidTo, contract.ValidFrom, contract.ValidTo) {
				return ErrConflict
			}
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
	err := s.repository.Update(ctx, func(state *Workspace) error {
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
	} else {
		receivable.ContractID, receivable.ContractVersion = contract.ID, contract.Version
		receivable.GatewayFee = calculateRate(operation.Amount, contract.GatewayFeeBPS, contract.GatewayFixedFee)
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

func validGatewayRate(bps, fixed int64) bool { return bps >= 0 && bps <= 10000 && fixed >= 0 }

func validDueConfig(input GatewayContractInput) bool {
	if input.DueDays != nil && *input.DueDays < 0 || input.DueDayBasis != "" && input.DueDayBasis != finance.DueCalendar && input.DueDayBasis != finance.DueWorking {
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
	for _, weekday := range input.SettlementWeekdays {
		if weekday < 0 || weekday > 6 {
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
	if contract.DueDays == nil && len(contract.SettlementWeekdays) == 0 {
		return nil, nil
	}
	location := time.UTC
	if contract.TimeZone != "" {
		loaded, err := time.LoadLocation(contract.TimeZone)
		if err != nil {
			return nil, err
		}
		location = loaded
	}
	base := occurred.In(location)
	if contract.CutoffHour != nil && base.Hour() >= *contract.CutoffHour {
		base = base.AddDate(0, 0, 1)
	}
	days := 0
	if contract.DueDays != nil {
		days = *contract.DueDays
	}
	if contract.DueDayBasis == finance.DueWorking {
		for days > 0 {
			base = base.AddDate(0, 0, 1)
			if isWorkingDay(base, contract.Holidays) {
				days--
			}
		}
	} else if days > 0 {
		base = base.AddDate(0, 0, days)
	}
	if len(contract.SettlementWeekdays) > 0 {
		for {
			base = base.AddDate(0, 0, 1)
			if slices.Contains(contract.SettlementWeekdays, int(base.Weekday())) && isWorkingDay(base, contract.Holidays) {
				break
			}
		}
	}
	return &base, nil
}

func isWorkingDay(value time.Time, holidays []string) bool {
	if value.Weekday() == time.Saturday || value.Weekday() == time.Sunday {
		return false
	}
	date := value.Format("2006-01-02")
	return !slices.Contains(holidays, date)
}
