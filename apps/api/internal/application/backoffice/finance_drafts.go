package backoffice

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceAccountChange struct {
	Version       int     `json:"version"`
	Name          string  `json:"name"`
	BankName      string  `json:"bank_name"`
	BankRef       string  `json:"bank_ref"`
	IBAN          *string `json:"iban"`
	CardNumber    *string `json:"card_number"`
	AccountNumber *string `json:"account_number"`
	Description   string  `json:"description"`
	Active        bool    `json:"active"`
}

type FinanceBookDraftChange struct {
	FinanceBookEntryInput
	Version int `json:"version"`
}

type FinanceDraftCancel struct {
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

type FinanceSettlementDraftChange struct {
	Version int              `json:"version"`
	Amounts map[string]int64 `json:"amounts"`
}

func (s *Service) recordDraftChange(state *Workspace, actor identity.User, action, id, reason string, version int, before, after map[string]string) error {
	auditID, err := s.identifiers.Token()
	if err != nil {
		return err
	}
	state.Audit = append(state.Audit, Audit{ID: auditID, Actor: actor.ID, Action: action, Target: id, Reason: reason,
		Version: version, Outcome: "success", Before: before, After: after, At: s.clock.Now()})
	return nil
}

func (s *Service) EditFinanceAccount(ctx context.Context, actor identity.User, id string, input FinanceAccountChange) (finance.Account, error) {
	input.Name = strings.TrimSpace(input.Name)
	if id == "" || input.Version < 1 || input.Name == "" || !textBound(input.Name, 240) ||
		!textBound(input.BankName, 240) || !textBound(input.BankRef, 160) || !textBound(input.Description, 2000) {
		return finance.Account{}, ErrInvalid
	}
	var result finance.Account
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceAccounts, func(account finance.Account) bool { return account.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		account := &state.FinanceAccounts[index]
		if account.Version != input.Version {
			return ErrConflict
		}
		if input.Active && slices.ContainsFunc(state.FinanceAccounts, func(other finance.Account) bool {
			return other.ID != id && other.Active && other.Name == input.Name && other.Kind == account.Kind && other.Currency == account.Currency
		}) {
			return ErrConflict
		}
		previous := *account
		if input.IBAN != nil || input.CardNumber != nil || input.AccountNumber != nil {
			iban, card, number := account.IBAN, account.CardNumber, account.AccountNumber
			if input.IBAN != nil {
				iban = *input.IBAN
			}
			if input.CardNumber != nil {
				card = *input.CardNumber
			}
			if input.AccountNumber != nil {
				number = *input.AccountNumber
			}
			if err := setFinanceBankDetails(account, iban, card, number); err != nil {
				return err
			}
		}
		account.Name, account.BankName, account.BankRef, account.Description, account.Active =
			input.Name, strings.TrimSpace(input.BankName), strings.TrimSpace(input.BankRef), strings.TrimSpace(input.Description), input.Active
		if *account != previous {
			account.Version++
			if err := s.recordDraftChange(state, actor, "finance.account.edit", id, "", account.Version,
				map[string]string{"name": previous.Name, "active": strconv.FormatBool(previous.Active)},
				map[string]string{"name": account.Name, "active": strconv.FormatBool(account.Active)}); err != nil {
				return err
			}
		}
		result = *account
		return nil
	})
	return result, err
}

func (s *Service) EditFinanceBookDraft(ctx context.Context, actor identity.User, id string, input FinanceBookDraftChange) (finance.BookEntry, error) {
	input.EntryType = strings.TrimSpace(input.EntryType)
	if input.EntryType == "" || !textBound(input.EntryType, 80) || input.Amount <= 0 ||
		!textBound(input.BankReference, 160) || !textBound(input.Description, 2000) ||
		input.EffectiveAt.IsZero() || input.FromAccountID == input.ToAccountID {
		return finance.BookEntry{}, ErrInvalid
	}
	return s.changeFinanceBookDraft(ctx, actor, id, input.Version, func(state *Workspace, entry *finance.BookEntry) error {
		before := map[string]string{"entry_type": entry.EntryType, "amount": strconv.FormatInt(entry.Amount, 10)}
		entry.EntryType, entry.Amount, entry.EffectiveAt = input.EntryType, input.Amount, input.EffectiveAt
		entry.FromAccountID, entry.ToAccountID = input.FromAccountID, input.ToAccountID
		entry.BankReference, entry.Description = strings.TrimSpace(input.BankReference), strings.TrimSpace(input.Description)
		if err := validateBookAccounts(state, *entry); err != nil {
			return err
		}
		entry.Version++
		return s.recordDraftChange(state, actor, "finance.book.draft.edit", id, "", entry.Version, before,
			map[string]string{"entry_type": entry.EntryType, "amount": strconv.FormatInt(entry.Amount, 10)})
	})
}

func (s *Service) CancelFinanceBookDraft(ctx context.Context, actor identity.User, id string, input FinanceDraftCancel) (finance.BookEntry, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || !textBound(reason, 1000) {
		return finance.BookEntry{}, ErrInvalid
	}
	return s.changeFinanceBookDraft(ctx, actor, id, input.Version, func(state *Workspace, entry *finance.BookEntry) error {
		entry.Status, entry.Reason, entry.Version = finance.BookCancelled, reason, entry.Version+1
		return s.recordDraftChange(state, actor, "finance.book.draft.cancel", id, reason, entry.Version, nil, nil)
	})
}

func (s *Service) changeFinanceBookDraft(ctx context.Context, actor identity.User, id string, version int, apply func(*Workspace, *finance.BookEntry) error) (finance.BookEntry, error) {
	if id == "" || version < 1 {
		return finance.BookEntry{}, ErrInvalid
	}
	var result finance.BookEntry
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceBookEntries, func(entry finance.BookEntry) bool { return entry.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		entry := &state.FinanceBookEntries[index]
		if entry.Status != finance.BookDraft || entry.Version != version {
			return ErrConflict
		}
		if err := apply(state, entry); err != nil {
			return err
		}
		result = *entry
		return nil
	})
	return result, err
}

func (s *Service) EditFinanceSettlementDraft(ctx context.Context, actor identity.User, id string, input FinanceSettlementDraftChange) (finance.SettlementDocument, error) {
	if len(input.Amounts) < 1 || len(input.Amounts) > 100 {
		return finance.SettlementDocument{}, ErrInvalid
	}
	return s.changeFinanceSettlementDraft(ctx, actor, id, input.Version, func(state *Workspace, doc *finance.SettlementDocument) error {
		lines := make([]finance.SettlementLine, 0, len(doc.Lines))
		var total int64
		var seen int
		for _, line := range doc.Lines {
			amount, exists := input.Amounts[line.ID]
			if !exists {
				amount = line.Amount
			} else {
				seen++
			}
			if amount < 0 || amount > line.SourceAmount || amount > math.MaxInt64-total {
				return ErrInvalid
			}
			if amount == 0 {
				continue
			}
			if err := validateSettlementSource(state, doc.Kind, doc.PartyID, FinanceSettlementLineInput{
				SourceType: line.SourceType, SourceID: line.SourceID, SourceAmount: line.SourceAmount, Amount: amount,
			}, doc.Currency); err != nil {
				return err
			}
			if allocatedSettlementSource(state, line.SourceType, line.SourceID)-line.Amount > line.SourceAmount-amount {
				return ErrConflict
			}
			line.Amount = amount
			total += amount
			lines = append(lines, line)
		}
		if total == 0 || seen != len(input.Amounts) {
			return ErrInvalid
		}
		before := doc.TotalAmount
		doc.TotalAmount, doc.AllocatedAmount, doc.RemainingAmount, doc.Lines = total, total, total, lines
		if doc.ManagedEligibility {
			if err := recheckManagedSettlement(*state, *doc, nil, s.clock.Now()); err != nil {
				return err
			}
		}
		doc.Version++
		return s.recordDraftChange(state, actor, "finance.settlement.draft.edit", id, "", doc.Version,
			map[string]string{"amount": fmt.Sprint(before)}, map[string]string{"amount": fmt.Sprint(total)})
	})
}

func (s *Service) CancelFinanceSettlementDraft(ctx context.Context, actor identity.User, id string, input FinanceDraftCancel) (finance.SettlementDocument, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || !textBound(reason, 1000) {
		return finance.SettlementDocument{}, ErrInvalid
	}
	return s.changeFinanceSettlementDraft(ctx, actor, id, input.Version, func(state *Workspace, doc *finance.SettlementDocument) error {
		now := s.clock.Now()
		doc.Status, doc.CancelledAt, doc.Version = finance.SettlementCancelled, &now, doc.Version+1
		return s.recordDraftChange(state, actor, "finance.settlement.draft.cancel", id, reason, doc.Version, nil, nil)
	})
}

func (s *Service) changeFinanceSettlementDraft(ctx context.Context, actor identity.User, id string, version int, apply func(*Workspace, *finance.SettlementDocument) error) (finance.SettlementDocument, error) {
	if id == "" || version < 1 {
		return finance.SettlementDocument{}, ErrInvalid
	}
	var result finance.SettlementDocument
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, err := currentActor(*state, actor)
		if err != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceSettlementDocuments, func(doc finance.SettlementDocument) bool { return doc.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		doc := &state.FinanceSettlementDocuments[index]
		if doc.Status != finance.SettlementDraft || doc.Version != version {
			return ErrConflict
		}
		if err := apply(state, doc); err != nil {
			return err
		}
		result = *doc
		return nil
	})
	return result, err
}
