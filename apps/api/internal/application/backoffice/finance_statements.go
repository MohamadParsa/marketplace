package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceStatementRowInput struct {
	ExternalID      string    `json:"external_id,omitempty"`
	EffectiveAt     time.Time `json:"effective_at"`
	Amount          int64     `json:"amount"`
	Currency        string    `json:"currency"`
	Reference       string    `json:"reference"`
	Direction       string    `json:"direction"`
	ProviderBatchID string    `json:"provider_batch_id,omitempty"`
	GatewayID       string    `json:"gateway_id,omitempty"`
	SubGatewayID    string    `json:"sub_gateway_id,omitempty"`
}

type FinanceStatementInput struct {
	SourceType string                     `json:"source_type"`
	AccountID  string                     `json:"account_id,omitempty"`
	ProviderID string                     `json:"provider_id,omitempty"`
	FileName   string                     `json:"file_name,omitempty"`
	FileHash   string                     `json:"file_hash"`
	Currency   string                     `json:"currency"`
	Rows       []FinanceStatementRowInput `json:"rows"`
}

type FinanceStatementPreview struct {
	Batch finance.StatementBatch `json:"batch"`
	Rows  []finance.StatementRow `json:"rows"`
}

type FinanceStatementsView struct {
	Batches []finance.StatementBatch `json:"batches"`
	Rows    []finance.StatementRow   `json:"rows"`
}

func (s *Service) PreviewFinanceStatement(ctx context.Context, actor identity.User, input FinanceStatementInput) (FinanceStatementPreview, error) {
	if err := authorizeFinanceRecord(s, ctx, actor); err != nil {
		return FinanceStatementPreview{}, err
	}
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return FinanceStatementPreview{}, err
	}
	return buildStatementPreview(state, input, s.clock.Now()), nil
}

func (s *Service) ImportFinanceStatement(ctx context.Context, actor identity.User, input FinanceStatementInput) (FinanceStatementPreview, error) {
	if err := authorizeFinanceRecord(s, ctx, actor); err != nil {
		return FinanceStatementPreview{}, err
	}
	if input.FileHash == "" {
		return FinanceStatementPreview{}, ErrInvalid
	}
	batchID, err := s.identifiers.Token()
	if err != nil {
		return FinanceStatementPreview{}, err
	}
	var result FinanceStatementPreview
	err = s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for i := range state.FinanceStatementBatches {
			batch := &state.FinanceStatementBatches[i]
			if batch.SourceType == input.SourceType && batch.FileHash == input.FileHash {
				result.Batch = *batch
				result.Rows = slices.Clone(state.FinanceStatementRows)
				result.Rows = slices.DeleteFunc(result.Rows, func(row finance.StatementRow) bool { return row.BatchID != batch.ID })
				return nil
			}
		}
		preview := buildStatementPreview(*state, input, s.clock.Now())
		preview.Batch.ID, preview.Batch.Status, preview.Batch.CreatedBy = batchID, finance.StatementImported, actor.ID
		preview.Batch.CreatedAt = s.clock.Now()
		for i := range preview.Rows {
			row := &preview.Rows[i]
			if row.Status == finance.StatementDuplicate {
				continue
			}
			row.BatchID = preview.Batch.ID
			if row.ID == "" {
				row.ID = preview.Batch.ID + ":" + stringNumber(row.RowNumber)
			}
			state.FinanceStatementRows = append(state.FinanceStatementRows, *row)
		}
		preview.Batch.ImportedCount = countStatementRows(preview.Rows, "valid")
		preview.Batch.InvalidCount = countStatementRows(preview.Rows, finance.StatementInvalid)
		state.FinanceStatementBatches = append(state.FinanceStatementBatches, preview.Batch)
		result = preview
		result.Rows = slices.DeleteFunc(result.Rows, func(row finance.StatementRow) bool { return row.Status == finance.StatementDuplicate })
		return nil
	})
	return result, err
}

func (s *Service) ReadFinanceStatements(ctx context.Context, actor identity.User) (FinanceStatementsView, error) {
	if err := authorizeFinanceRead(s, ctx, actor); err != nil {
		return FinanceStatementsView{}, err
	}
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return FinanceStatementsView{}, err
	}
	return FinanceStatementsView{Batches: slices.Clone(state.FinanceStatementBatches), Rows: slices.Clone(state.FinanceStatementRows)}, nil
}

func buildStatementPreview(state Workspace, input FinanceStatementInput, now time.Time) FinanceStatementPreview {
	input.SourceType, input.AccountID, input.ProviderID, input.Currency = strings.TrimSpace(input.SourceType), strings.TrimSpace(input.AccountID), strings.TrimSpace(input.ProviderID), strings.TrimSpace(input.Currency)
	batch := finance.StatementBatch{SourceType: input.SourceType, AccountID: input.AccountID, ProviderID: input.ProviderID, FileName: input.FileName, FileHash: input.FileHash, Currency: input.Currency, Status: finance.StatementPreview, RowCount: len(input.Rows), CreatedAt: now}
	rows := make([]finance.StatementRow, 0, len(input.Rows))
	seen := map[string]bool{}
	for index, source := range input.Rows {
		row := finance.StatementRow{RowNumber: index + 1, ExternalID: source.ExternalID, EffectiveAt: source.EffectiveAt, Amount: source.Amount, Currency: source.Currency, Reference: strings.TrimSpace(source.Reference), Direction: source.Direction, ProviderBatchID: source.ProviderBatchID, GatewayID: source.GatewayID, SubGatewayID: source.SubGatewayID, Status: "valid"}
		row.Fingerprint = statementRowFingerprint(input, source)
		if input.SourceType != finance.StatementBank && input.SourceType != finance.StatementProvider {
			row.Status, row.ErrorCode = finance.StatementInvalid, "invalid_source_type"
		} else if input.SourceType == finance.StatementBank && input.AccountID == "" {
			row.Status, row.ErrorCode = finance.StatementInvalid, "missing_account"
		} else if input.SourceType == finance.StatementBank && !slices.ContainsFunc(state.FinanceAccounts, func(account finance.Account) bool { return account.ID == input.AccountID && account.Active }) {
			row.Status, row.ErrorCode = finance.StatementInvalid, "account_not_found"
		} else if input.SourceType == finance.StatementProvider && input.ProviderID == "" {
			row.Status, row.ErrorCode = finance.StatementInvalid, "missing_provider"
		} else if input.Currency == "" || source.Currency != input.Currency {
			row.Status, row.ErrorCode = finance.StatementInvalid, "currency_mismatch"
		} else if source.Amount <= 0 {
			row.Status, row.ErrorCode = finance.StatementInvalid, "invalid_amount"
		} else if source.Direction != finance.DirectionIn && source.Direction != finance.DirectionOut {
			row.Status, row.ErrorCode = finance.StatementInvalid, "invalid_direction"
		} else if source.EffectiveAt.IsZero() {
			row.Status, row.ErrorCode = finance.StatementInvalid, "missing_date"
		} else if row.Reference == "" {
			row.Status, row.ErrorCode = finance.StatementInvalid, "missing_reference"
		} else if seen[row.Fingerprint] || slices.ContainsFunc(state.FinanceStatementRows, func(existing finance.StatementRow) bool { return existing.Fingerprint == row.Fingerprint }) {
			row.Status, row.ErrorCode = finance.StatementDuplicate, "duplicate_row"
		}
		seen[row.Fingerprint] = true
		rows = append(rows, row)
	}
	batch.InvalidCount = countStatementRows(rows, finance.StatementInvalid)
	batch.ImportedCount = countStatementRows(rows, "valid")
	return FinanceStatementPreview{Batch: batch, Rows: rows}
}

func statementRowFingerprint(input FinanceStatementInput, row FinanceStatementRowInput) string {
	value, _ := json.Marshal(struct {
		SourceType, AccountID, ProviderID, Currency string
		Row                                         FinanceStatementRowInput
	}{input.SourceType, input.AccountID, input.ProviderID, input.Currency, row})
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func countStatementRows(rows []finance.StatementRow, status string) int {
	count := 0
	for _, row := range rows {
		if row.Status == status {
			count++
		}
	}
	return count
}

func authorizeFinanceRecord(s *Service, ctx context.Context, actor identity.User) error {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRecord) {
		return ErrForbidden
	}
	return nil
}

func authorizeFinanceRead(s *Service, ctx context.Context, actor identity.User) error {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return ErrForbidden
	}
	return nil
}

func stringNumber(value int) string {
	return strconv.Itoa(value)
}
