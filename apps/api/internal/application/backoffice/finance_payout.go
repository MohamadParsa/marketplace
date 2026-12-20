package backoffice

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceManualPayout struct {
	EffectiveAt time.Time `json:"effective_at"`
	Amount      int64     `json:"amount"`
	Reference   string    `json:"reference"`
	Receipt     []byte    `json:"-"`
}

func (payout *FinanceManualPayout) normalize(now time.Time) error {
	payout.Reference = strings.TrimSpace(payout.Reference)
	if payout.Amount <= 0 || !textBound(payout.Reference, 160) || payout.Reference == "" && len(payout.Receipt) == 0 ||
		payout.EffectiveAt.IsZero() || payout.EffectiveAt.After(now) {
		return ErrInvalid
	}
	if len(payout.Receipt) != 0 {
		data, err := normalizeRaster(payout.Receipt, 2<<20, 4096, 8*1024*1024)
		if err != nil || len(data) > 4<<20 {
			return ErrInvalid
		}
		payout.Receipt = data
	}
	return nil
}

func financePayoutDay(at time.Time) string {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Tehran", 3*60*60+30*60)
	}
	return at.In(loc).Format(time.DateOnly)
}

func (s *Service) completeManualPayout(state *Workspace, document *finance.SettlementDocument, payout FinanceManualPayout, receiptHash, fingerprint string) error {
	if payout.Amount != document.TotalAmount {
		return ErrInvalid
	}
	for _, existing := range state.FinanceSettlementPayments {
		if payout.Reference != "" && existing.ExternalReference == payout.Reference || receiptHash != "" && existing.ReceiptHash == receiptHash {
			return ErrConflict
		}
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return err
	}
	allocations := make([]finance.PaymentAllocation, 0, len(document.Lines))
	for _, line := range document.Lines {
		allocations = append(allocations, finance.PaymentAllocation{LineID: line.ID, ExternalAmount: line.Amount})
	}
	now := document.CreatedAt
	document.Status, document.Version = finance.SettlementSettled, 3
	document.ApprovedAt, document.ApprovedBy = &now, document.CreatedBy
	document.PaidAmount, document.ExternalPaid, document.RemainingAmount = payout.Amount, payout.Amount, 0
	state.FinanceSettlementPayments = append(state.FinanceSettlementPayments, finance.SettlementPayment{
		ID: id, SettlementID: document.ID, Mode: finance.SettlementPaymentExternal, Amount: payout.Amount,
		ExternalAmount: payout.Amount, Currency: document.Currency, ExternalReference: payout.Reference,
		IdempotencyKey: "manual-payout:" + id, Fingerprint: fingerprint, Status: "recorded",
		EffectiveAt: payout.EffectiveAt, Allocations: allocations, CreatedAt: now, CreatedBy: document.CreatedBy, ReceiptHash: receiptHash,
	})
	if len(payout.Receipt) > 0 {
		state.FinancePayoutReceipts = append(state.FinancePayoutReceipts, finance.PayoutReceipt{PaymentID: id, Data: payout.Receipt})
	}
	return nil
}

func (s *Service) ReadFinancePayoutReceipt(ctx context.Context, actor identity.User, id string) ([]byte, error) {
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return nil, err
	}
	seller := actor.Surface == identity.SurfaceSeller
	if seller {
		if _, err := catalogActor(state, actor); err != nil {
			return nil, ErrForbidden
		}
	} else if current, err := currentActor(state, actor); err != nil || !allowsAction(current, FinanceRead) {
		return nil, ErrForbidden
	}
	index := slices.IndexFunc(state.FinanceSettlementPayments, func(payment finance.SettlementPayment) bool {
		return payment.ID == id && payment.ReceiptHash != ""
	})
	if index < 0 {
		return nil, ErrNotFound
	}
	document := findFinanceSettlement(state, state.FinanceSettlementPayments[index].SettlementID)
	if document == nil || document.Kind != finance.SettlementKindSellerPayout ||
		seller && !slices.Contains(identity.MemberStoreIDs(state.StoreMemberships, actor.ID), document.PartyID) {
		return nil, ErrNotFound
	}
	if repository, ok := s.repository.(interface {
		ReadFinancePayoutReceipt(context.Context, string) ([]byte, error)
	}); ok {
		return repository.ReadFinancePayoutReceipt(ctx, id)
	}
	for _, receipt := range state.FinancePayoutReceipts {
		if receipt.PaymentID == id {
			return receipt.Data, nil
		}
	}
	return nil, ErrNotFound
}
