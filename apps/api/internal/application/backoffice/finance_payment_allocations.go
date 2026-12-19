package backoffice

import "github.com/cherriva/marketplace/apps/api/internal/domain/finance"

func settlementPaymentAllocations(document finance.SettlementDocument, prior []finance.SettlementPayment, input FinanceSettlementPaymentInput) ([]finance.PaymentAllocation, error) {
	remaining := map[string]int64{}
	for _, line := range document.Lines {
		remaining[line.ID] = line.Amount
	}
	for _, payment := range prior {
		if payment.SettlementID != document.ID {
			continue
		}
		allocations := payment.Allocations
		if len(allocations) == 0 {
			allocations = allocateSettlementInLineOrder(document, remaining, payment.ExternalAmount, payment.OffsetAmount)
		}
		for _, line := range allocations {
			remaining[line.LineID] -= line.ExternalAmount + line.OffsetAmount
		}
	}
	if len(input.Allocations) == 0 {
		return allocateSettlementInLineOrder(document, remaining, input.ExternalAmount, input.OffsetAmount), nil
	}
	external, offset := input.ExternalAmount, input.OffsetAmount
	seen := map[string]bool{}
	for _, line := range input.Allocations {
		if seen[line.LineID] || line.ExternalAmount < 0 || line.OffsetAmount < 0 ||
			line.ExternalAmount > external || line.OffsetAmount > offset ||
			line.ExternalAmount > remaining[line.LineID] || line.OffsetAmount > remaining[line.LineID]-line.ExternalAmount ||
			line.ExternalAmount == 0 && line.OffsetAmount == 0 {
			return nil, ErrInvalid
		}
		external -= line.ExternalAmount
		offset -= line.OffsetAmount
		seen[line.LineID] = true
	}
	if external != 0 || offset != 0 {
		return nil, ErrInvalid
	}
	return input.Allocations, nil
}

func allocateSettlementInLineOrder(document finance.SettlementDocument, remaining map[string]int64, external, offset int64) []finance.PaymentAllocation {
	result := []finance.PaymentAllocation{}
	for _, line := range document.Lines {
		capacity := max(0, remaining[line.ID])
		bank := min(external, capacity)
		netting := min(offset, capacity-bank)
		if bank > 0 || netting > 0 {
			result = append(result, finance.PaymentAllocation{LineID: line.ID, ExternalAmount: bank, OffsetAmount: netting})
			external -= bank
			offset -= netting
		}
	}
	return result
}
