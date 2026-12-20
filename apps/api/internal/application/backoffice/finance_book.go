package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceAccountInput struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Currency      string `json:"currency"`
	PartyID       string `json:"party_id,omitempty"`
	BankName      string `json:"bank_name,omitempty"`
	BankRef       string `json:"bank_ref,omitempty"`
	IBAN          string `json:"iban,omitempty"`
	CardNumber    string `json:"card_number,omitempty"`
	AccountNumber string `json:"account_number,omitempty"`
	Description   string `json:"description,omitempty"`
}

type FinanceBookEntryInput struct {
	EntryType      string    `json:"entry_type"`
	Amount         int64     `json:"amount"`
	Currency       string    `json:"currency"`
	FromAccountID  string    `json:"from_account_id,omitempty"`
	ToAccountID    string    `json:"to_account_id,omitempty"`
	PartyID        string    `json:"party_id,omitempty"`
	EffectiveAt    time.Time `json:"effective_at"`
	BankReference  string    `json:"bank_reference,omitempty"`
	Description    string    `json:"description,omitempty"`
	AttachmentID   string    `json:"attachment_id,omitempty"`
	IdempotencyKey string    `json:"idempotency_key"`
}

type FinanceBookMutationInput struct {
	ID             string `json:"id"`
	Version        int    `json:"version"`
	Amount         int64  `json:"amount,omitempty"`
	FromAccountID  string `json:"from_account_id,omitempty"`
	ToAccountID    string `json:"to_account_id,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
	Reason         string `json:"reason"`
}

type FinanceAccountBalance struct {
	Account finance.Account `json:"account"`
	Balance int64           `json:"balance"`
}

type FinanceBookView struct {
	Accounts []finance.Account       `json:"accounts"`
	Entries  []finance.BookEntry     `json:"entries"`
	Postings []finance.Posting       `json:"postings"`
	Balances []FinanceAccountBalance `json:"balances"`
}

func (s *Service) CreateFinanceAccount(ctx context.Context, actor identity.User, input FinanceAccountInput) (finance.Account, error) {
	input.Name, input.Kind, input.Currency = strings.TrimSpace(input.Name), strings.TrimSpace(input.Kind), strings.TrimSpace(input.Currency)
	if input.Name == "" || !validFinanceAccountKind(input.Kind) || input.Currency == "" || !textBound(input.Name, 240) || !textBound(input.Currency, 12) {
		return finance.Account{}, ErrInvalid
	}
	if input.Kind == finance.AccountPartner && strings.TrimSpace(input.PartyID) == "" {
		return finance.Account{}, ErrInvalid
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.Account{}, err
	}
	account := finance.Account{ID: id, Name: input.Name, Kind: input.Kind, Currency: input.Currency, PartyID: strings.TrimSpace(input.PartyID), BankName: strings.TrimSpace(input.BankName), BankRef: strings.TrimSpace(input.BankRef), Description: strings.TrimSpace(input.Description), Active: true, Version: 1, CreatedBy: actor.ID}
	if err = setFinanceBankDetails(&account, input.IBAN, input.CardNumber, input.AccountNumber); err != nil {
		return finance.Account{}, err
	}
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceAccounts {
			if existing.Name == account.Name && existing.Kind == account.Kind && existing.Currency == account.Currency && existing.Active {
				return ErrConflict
			}
		}
		account.CreatedAt = s.clock.Now()
		state.FinanceAccounts = append(state.FinanceAccounts, account)
		return nil
	})
	return account, err
}

func setFinanceBankDetails(account *finance.Account, iban, card, number string) error {
	if !textBound(iban, 80) || !textBound(card, 80) || !textBound(number, 80) {
		return ErrInvalid
	}
	compact := func(value string, stripHyphens bool) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || (stripHyphens && r == '-') {
				return -1
			}
			return r
		}, normalizeDigits(value))
	}
	iban = strings.ToUpper(compact(iban, true))
	card = compact(card, true)
	number = compact(number, false)
	if iban == "" && card == "" && number == "" {
		account.IBAN, account.CardNumber, account.AccountNumber = "", "", ""
		return nil
	}
	if account.Kind != finance.AccountBank {
		return ErrInvalid
	}

	isDigits := func(value string) bool {
		return strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) == -1
	}
	if len(iban) == 24 && isDigits(iban) {
		iban = "IR" + iban
	}
	if iban != "" && (len(iban) != 26 || !strings.HasPrefix(iban, "IR") || !isDigits(iban[2:])) {
		return ErrInvalid
	}
	if card != "" && (len(card) != 16 || !isDigits(card)) {
		return ErrInvalid
	}
	if number != "" && (len(number) > 40 || !isDigits(number[:1]) || !isDigits(number[len(number)-1:]) ||
		strings.IndexFunc(number, func(r rune) bool { return (r < '0' || r > '9') && r != '-' && r != '.' }) != -1) {
		return ErrInvalid
	}
	account.IBAN, account.CardNumber, account.AccountNumber = iban, card, number
	return nil
}

func (s *Service) ReadFinanceBook(ctx context.Context, actor identity.User) (FinanceBookView, error) {
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return FinanceBookView{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return FinanceBookView{}, ErrForbidden
	}
	balances := make(map[string]int64)
	for _, posting := range state.FinancePostings {
		if posting.Side == finance.PostingTo {
			balances[posting.AccountID] += posting.Amount
		} else {
			balances[posting.AccountID] -= posting.Amount
		}
	}
	view := FinanceBookView{Accounts: append([]finance.Account{}, state.FinanceAccounts...), Entries: append([]finance.BookEntry{}, state.FinanceBookEntries...), Postings: append([]finance.Posting{}, state.FinancePostings...), Balances: []FinanceAccountBalance{}}
	for _, account := range state.FinanceAccounts {
		view.Balances = append(view.Balances, FinanceAccountBalance{Account: account, Balance: balances[account.ID]})
	}
	return view, nil
}

func (s *Service) CreateFinanceBookEntry(ctx context.Context, actor identity.User, input FinanceBookEntryInput) (finance.BookEntry, error) {
	input.EntryType, input.Currency = strings.TrimSpace(input.EntryType), strings.TrimSpace(input.Currency)
	if input.EntryType == "" || !textBound(input.EntryType, 80) || input.Amount <= 0 || input.Currency == "" || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || !textBound(input.BankReference, 160) || !textBound(input.Description, 2000) || !textBound(input.AttachmentID, 160) || (input.FromAccountID == "" && input.ToAccountID == "") || input.FromAccountID == input.ToAccountID {
		return finance.BookEntry{}, ErrInvalid
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return finance.BookEntry{}, ErrInvalid
	}
	hash := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(hash[:])
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.BookEntry{}, err
	}
	now := s.clock.Now()
	entry := finance.BookEntry{ID: id, EntryType: input.EntryType, Status: finance.BookDraft, Amount: input.Amount, Currency: input.Currency, FromAccountID: input.FromAccountID, ToAccountID: input.ToAccountID, PartyID: input.PartyID, EffectiveAt: input.EffectiveAt, BankReference: input.BankReference, Description: input.Description, AttachmentID: input.AttachmentID, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, CreatedAt: now, CreatedBy: actor.ID, Version: 1}
	if entry.EffectiveAt.IsZero() {
		entry.EffectiveAt = now
	}
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceBookEntries {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.Fingerprint != fingerprint {
				return ErrConflict
			}
			entry = existing
			return nil
		}
		if err := validateBookAccounts(state, entry); err != nil {
			return err
		}
		state.FinanceBookEntries = append(state.FinanceBookEntries, entry)
		return nil
	})
	return entry, err
}

func (s *Service) PostFinanceBookEntry(ctx context.Context, actor identity.User, input FinanceBookMutationInput) (finance.BookEntry, error) {
	return s.mutateFinanceBookEntry(ctx, actor, input, func(state *Workspace, entry *finance.BookEntry, now time.Time) error {
		if entry.Status == finance.BookPosted {
			return nil
		}
		if entry.Status != finance.BookDraft || entry.Version != input.Version {
			return ErrConflict
		}
		if err := validateBookAccounts(state, *entry); err != nil {
			return err
		}
		entry.Status, entry.PostedAt, entry.PostedBy, entry.Version = finance.BookPosted, &now, actor.ID, entry.Version+1
		appendFinancePostings(state, *entry, now)
		return nil
	})
}

func (s *Service) ReverseFinanceBookEntry(ctx context.Context, actor identity.User, input FinanceBookMutationInput) (finance.BookEntry, error) {
	return s.createCorrection(ctx, actor, input, true)
}

func (s *Service) AdjustFinanceBookEntry(ctx context.Context, actor identity.User, input FinanceBookMutationInput) (finance.BookEntry, error) {
	return s.createCorrection(ctx, actor, input, false)
}

func (s *Service) mutateFinanceBookEntry(ctx context.Context, actor identity.User, input FinanceBookMutationInput, apply func(*Workspace, *finance.BookEntry, time.Time) error) (finance.BookEntry, error) {
	if input.ID == "" || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 {
		return finance.BookEntry{}, ErrInvalid
	}
	var result finance.BookEntry
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceApprove) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceBookEntries, func(entry finance.BookEntry) bool { return entry.ID == input.ID })
		if index < 0 {
			return ErrNotFound
		}
		entry := &state.FinanceBookEntries[index]
		if err := apply(state, entry, s.clock.Now()); err != nil {
			return err
		}
		result = *entry
		return nil
	})
	return result, err
}

func (s *Service) createCorrection(ctx context.Context, actor identity.User, input FinanceBookMutationInput, reverse bool) (finance.BookEntry, error) {
	if input.ID == "" || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || strings.TrimSpace(input.Reason) == "" {
		return finance.BookEntry{}, ErrInvalid
	}
	fingerprintBytes, err := json.Marshal(struct {
		Input   FinanceBookMutationInput `json:"input"`
		Reverse bool                     `json:"reverse"`
	}{Input: input, Reverse: reverse})
	if err != nil {
		return finance.BookEntry{}, ErrInvalid
	}
	fingerprintSum := sha256.Sum256(fingerprintBytes)
	fingerprint := hex.EncodeToString(fingerprintSum[:])
	var result finance.BookEntry
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceApprove) {
			return ErrForbidden
		}
		originalIndex := slices.IndexFunc(state.FinanceBookEntries, func(entry finance.BookEntry) bool { return entry.ID == input.ID })
		if originalIndex < 0 {
			return ErrNotFound
		}
		original := state.FinanceBookEntries[originalIndex]
		if original.Status != finance.BookPosted || (input.Version > 0 && original.Version != input.Version) {
			return ErrConflict
		}
		for _, existing := range state.FinanceBookEntries {
			if existing.IdempotencyKey == input.IdempotencyKey {
				if existing.Fingerprint != fingerprint {
					return ErrConflict
				}
				result = existing
				return nil
			}
		}
		amount := input.Amount
		if reverse {
			amount = original.Amount
		}
		if amount <= 0 || amount > original.Amount {
			return ErrInvalid
		}
		now := s.clock.Now()
		id, e := s.identifiers.Token()
		if e != nil {
			return e
		}
		entry := finance.BookEntry{ID: id, EntryType: "adjustment", Status: finance.BookPosted, Amount: amount, Currency: original.Currency, FromAccountID: original.FromAccountID, ToAccountID: original.ToAccountID, PartyID: original.PartyID, EffectiveAt: now, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, CreatedAt: now, CreatedBy: actor.ID, PostedAt: &now, PostedBy: actor.ID, Reason: input.Reason, Version: 1}
		if reverse {
			entry.EntryType, entry.ReversesEntryID = "reversal", original.ID
			entry.FromAccountID, entry.ToAccountID = original.ToAccountID, original.FromAccountID
		} else {
			entry.AdjustsEntryID = original.ID
			if input.FromAccountID != "" || input.ToAccountID != "" {
				entry.FromAccountID, entry.ToAccountID = input.FromAccountID, input.ToAccountID
			}
		}
		if err := validateBookAccounts(state, entry); err != nil {
			return err
		}
		state.FinanceBookEntries = append(state.FinanceBookEntries, entry)
		appendFinancePostings(state, entry, now)
		result = entry
		return nil
	})
	return result, err
}

func validateBookAccounts(state *Workspace, entry finance.BookEntry) error {
	if entry.FromAccountID == "" && entry.ToAccountID == "" {
		return ErrInvalid
	}
	switch entry.EntryType {
	case finance.BookOperatingExpense, finance.BookFulfillmentExpense, finance.BookTaxExpense:
		if entry.FromAccountID == "" || entry.ToAccountID != "" {
			return ErrInvalid
		}
	case finance.BookOtherIncome:
		if entry.FromAccountID != "" || entry.ToAccountID == "" {
			return ErrInvalid
		}
	}
	var from, to *finance.Account
	for i := range state.FinanceAccounts {
		account := &state.FinanceAccounts[i]
		if account.ID == entry.FromAccountID {
			from = account
		}
		if account.ID == entry.ToAccountID {
			to = account
		}
	}
	correction := entry.ReversesEntryID != "" || entry.AdjustsEntryID != ""
	if entry.FromAccountID != "" && (from == nil || !from.Active && !correction) || entry.ToAccountID != "" && (to == nil || !to.Active && !correction) {
		return ErrNotFound
	}
	if from != nil && from.Currency != entry.Currency || to != nil && to.Currency != entry.Currency {
		return ErrInvalid
	}
	return nil
}

func appendFinancePostings(state *Workspace, entry finance.BookEntry, now time.Time) {
	if entry.FromAccountID != "" {
		state.FinancePostings = append(state.FinancePostings, finance.Posting{ID: entry.ID + ":from", EntryID: entry.ID, AccountID: entry.FromAccountID, Side: finance.PostingFrom, Amount: entry.Amount, Currency: entry.Currency, PostedAt: now})
	}
	if entry.ToAccountID != "" {
		state.FinancePostings = append(state.FinancePostings, finance.Posting{ID: entry.ID + ":to", EntryID: entry.ID, AccountID: entry.ToAccountID, Side: finance.PostingTo, Amount: entry.Amount, Currency: entry.Currency, PostedAt: now})
	}
}

func validFinanceAccountKind(kind string) bool {
	return kind == finance.AccountBank || kind == finance.AccountCash || kind == finance.AccountPartner
}
