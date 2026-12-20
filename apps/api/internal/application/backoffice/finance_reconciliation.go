package backoffice

import (
	"context"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceAllocationInput struct {
	OrderShares    []finance.ReceiptOrderShare `json:"order_shares,omitempty"`
	ReceivableID   string                      `json:"receivable_id"`
	StatementRowID string                      `json:"statement_row_id"`
	Amount         int64                       `json:"amount"`
	Reason         string                      `json:"reason"`
	IdempotencyKey string                      `json:"idempotency_key"`
}

type FinanceMatchSuggestion struct {
	ReceivableID   string `json:"receivable_id"`
	StatementRowID string `json:"statement_row_id"`
	Score          int    `json:"score"`
	Reason         string `json:"reason"`
}

type FinanceReconciliationItem struct {
	Orders      []FinanceDirectoryOption           `json:"orders,omitempty"`
	Receivable  finance.GatewayReceivable          `json:"receivable"`
	Allocated   int64                              `json:"allocated"`
	Remaining   int64                              `json:"remaining"`
	Status      string                             `json:"status"`
	Allocations []finance.ReconciliationAllocation `json:"allocations"`
}

type FinanceStatementReconciliationItem struct {
	Row         finance.StatementRow               `json:"row"`
	Allocated   int64                              `json:"allocated"`
	Remaining   int64                              `json:"remaining"`
	Status      string                             `json:"status"`
	Allocations []finance.ReconciliationAllocation `json:"allocations"`
}

type FinanceReconciliationView struct {
	Receivables []FinanceReconciliationItem          `json:"receivables"`
	Statements  []FinanceStatementReconciliationItem `json:"statements"`
	Suggestions []FinanceMatchSuggestion             `json:"suggestions"`
}

func (s *Service) ReadFinanceReconciliation(ctx context.Context, actor identity.User) (FinanceReconciliationView, error) {
	if err := authorizeFinanceRead(s, ctx, actor); err != nil {
		return FinanceReconciliationView{}, err
	}
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return FinanceReconciliationView{}, err
	}
	return buildReconciliationView(state), nil
}

func (s *Service) SuggestFinanceMatches(ctx context.Context, actor identity.User) ([]FinanceMatchSuggestion, error) {
	if err := authorizeFinanceRead(s, ctx, actor); err != nil {
		return nil, err
	}
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return nil, err
	}
	return suggestFinanceMatches(state), nil
}

func (s *Service) AllocateFinanceMatch(ctx context.Context, actor identity.User, input FinanceAllocationInput) (finance.ReconciliationAllocation, error) {
	if err := authorizeFinanceRecord(s, ctx, actor); err != nil {
		return finance.ReconciliationAllocation{}, err
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.ReceivableID == "" || input.StatementRowID == "" || input.Amount <= 0 || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || input.Reason == "" || !textBound(input.Reason, 1000) {
		return finance.ReconciliationAllocation{}, ErrInvalid
	}
	var result finance.ReconciliationAllocation
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceReconciliationAllocations {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.ReceivableID != input.ReceivableID || existing.StatementRowID != input.StatementRowID || existing.Amount != input.Amount || len(input.OrderShares) > 0 && !slices.Equal(existing.OrderShares, input.OrderShares) {
				return ErrConflict
			}
			result = existing
			return nil
		}
		receivableIndex := slices.IndexFunc(state.FinanceReceivables, func(item finance.GatewayReceivable) bool { return item.ID == input.ReceivableID })
		rowIndex := slices.IndexFunc(state.FinanceStatementRows, func(row finance.StatementRow) bool { return row.ID == input.StatementRowID })
		if receivableIndex < 0 || rowIndex < 0 {
			return ErrNotFound
		}
		receivable := state.FinanceReceivables[receivableIndex]
		row := state.FinanceStatementRows[rowIndex]
		if row.SourceType == finance.StatementProviderTransaction || row.Status != "valid" || row.Direction != finance.DirectionIn || receivable.Status == finance.ReceivableException || row.Currency != receivable.Currency || input.Amount > row.Amount-allocatedForRow(*state, row.ID) || input.Amount > receivable.NetAmount-allocatedForReceivable(*state, receivable.ID) {
			return ErrConflict
		}
		shares, err := validateReceiptOrderShares(*state, receivable, input)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		id, e := s.identifiers.Token()
		if e != nil {
			return e
		}
		result = finance.ReconciliationAllocation{ID: id, OrderShares: shares, ReceivableID: receivable.ID, StatementRowID: row.ID, Amount: input.Amount, Currency: row.Currency, Reason: input.Reason, IdempotencyKey: input.IdempotencyKey, CreatedAt: now, CreatedBy: actor.ID}
		state.FinanceReconciliationAllocations = append(state.FinanceReconciliationAllocations, result)
		return nil
	})
	return result, err
}

func (s *Service) CancelFinanceMatch(ctx context.Context, actor identity.User, id, reason string) (finance.ReconciliationAllocation, error) {
	reason = strings.TrimSpace(reason)
	if id == "" || reason == "" || !textBound(reason, 1000) {
		return finance.ReconciliationAllocation{}, ErrInvalid
	}
	var result finance.ReconciliationAllocation
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceApprove) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceReconciliationAllocations, func(record finance.ReconciliationAllocation) bool { return record.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		allocation := &state.FinanceReconciliationAllocations[index]
		if allocation.CancelledAt != nil {
			result = *allocation
			return nil
		}
		now := s.clock.Now()
		allocation.CancelledAt, allocation.CancelReason = &now, reason
		result = *allocation
		return s.recordDraftChange(state, actor, "finance.reconciliation.cancel", id, reason, 0, nil, nil)
	})
	return result, err
}

func buildReconciliationView(state Workspace) FinanceReconciliationView {
	view := FinanceReconciliationView{Receivables: []FinanceReconciliationItem{}, Statements: []FinanceStatementReconciliationItem{}, Suggestions: suggestFinanceMatches(state)}
	for _, receivable := range state.FinanceReceivables {
		allocations := allocationsForReceivable(state, receivable.ID)
		allocated := sumAllocations(allocations)
		remaining := receivable.NetAmount - allocated
		status := finance.ReconciliationUnmatched
		if receivable.Status == finance.ReceivableException {
			status = finance.ReconciliationException
		} else if allocated > 0 && remaining > 0 {
			status = finance.ReconciliationPartial
		} else if remaining <= 0 {
			status = finance.ReconciliationMatched
		}
		view.Receivables = append(view.Receivables, FinanceReconciliationItem{Orders: receiptOrderOptions(state, receivable), Receivable: receivable, Allocated: allocated, Remaining: maxZero(remaining), Status: status, Allocations: allocations})
	}
	for _, row := range state.FinanceStatementRows {
		if row.SourceType == finance.StatementProviderTransaction || row.Status == finance.StatementCancelled {
			continue
		}
		allocations := allocationsForStatementRow(state, row.ID)
		allocated := sumAllocations(allocations)
		remaining := row.Amount - allocated
		status := finance.ReconciliationUnmatched
		if row.Status != "valid" {
			status = finance.ReconciliationException
		} else if allocated > 0 && remaining > 0 {
			status = finance.ReconciliationPartial
		} else if remaining <= 0 {
			status = finance.ReconciliationMatched
		}
		view.Statements = append(view.Statements, FinanceStatementReconciliationItem{Row: row, Allocated: allocated, Remaining: maxZero(remaining), Status: status, Allocations: allocations})
	}
	return view
}

func suggestFinanceMatches(state Workspace) []FinanceMatchSuggestion {
	suggestions := []FinanceMatchSuggestion{}
	for _, receivable := range state.FinanceReceivables {
		if receivable.Status == finance.ReceivableException || allocatedForReceivable(state, receivable.ID) >= receivable.NetAmount {
			continue
		}
		for _, row := range state.FinanceStatementRows {
			if row.SourceType == finance.StatementProviderTransaction || row.Status != "valid" || row.Currency != receivable.Currency || allocatedForRow(state, row.ID) >= row.Amount {
				continue
			}
			score, reasons := 0, []string{}
			if row.GatewayID != "" && row.GatewayID == receivable.GatewayID {
				score++
				reasons = append(reasons, "gateway")
			}
			if row.SubGatewayID != "" && row.SubGatewayID == receivable.SubGatewayID {
				score++
				reasons = append(reasons, "subgateway")
			}
			if row.Reference == receivable.PaymentAttemptID || row.Reference == receivable.OperationID {
				score += 2
				reasons = append(reasons, "reference")
			}
			if row.Amount == receivable.NetAmount {
				score++
				reasons = append(reasons, "amount")
			}
			if score >= 2 {
				suggestions = append(suggestions, FinanceMatchSuggestion{ReceivableID: receivable.ID, StatementRowID: row.ID, Score: score, Reason: strings.Join(reasons, ",")})
			}
		}
	}
	return suggestions
}

func allocationsForReceivable(state Workspace, id string) []finance.ReconciliationAllocation {
	return slices.DeleteFunc(slices.Clone(state.FinanceReconciliationAllocations), func(item finance.ReconciliationAllocation) bool { return item.ReceivableID != id })
}

func allocationsForStatementRow(state Workspace, id string) []finance.ReconciliationAllocation {
	return slices.DeleteFunc(slices.Clone(state.FinanceReconciliationAllocations), func(item finance.ReconciliationAllocation) bool { return item.StatementRowID != id })
}

func sumAllocations(items []finance.ReconciliationAllocation) int64 {
	var total int64
	for _, item := range items {
		if item.CancelledAt == nil {
			total += item.Amount
		}
	}
	return total
}

func allocatedForReceivable(state Workspace, id string) int64 {
	return sumAllocations(allocationsForReceivable(state, id))
}
func allocatedForRow(state Workspace, id string) int64 {
	return sumAllocations(allocationsForStatementRow(state, id))
}
func maxZero(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}
