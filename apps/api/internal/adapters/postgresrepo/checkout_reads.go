package postgresrepo

import (
	"context"
	"encoding/json"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) CheckoutSettings(ctx context.Context) (commerce.Settings, error) {
	var raw []byte
	err := r.db.QueryRow(ctx, `SELECT payload#>'{commerce,settings}' FROM review_workspace WHERE singleton`).Scan(&raw)
	if err != nil {
		return commerce.Settings{}, err
	}
	var settings *commerce.Settings
	if len(raw) != 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return commerce.Settings{}, err
		}
	}
	if settings == nil {
		return commerce.DefaultSettings(), nil
	}
	return *settings, nil
}

func (r *Repository) PurchaseAccessSnapshot(ctx context.Context, user string) (backoffice.Workspace, error) {
	var state backoffice.Workspace
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT payload#>'{commerce,purchase_policy}' FROM review_workspace WHERE singleton`).Scan(&raw); err != nil {
			return err
		}
		var policy *commerce.PurchasePolicy
		if len(raw) != 0 {
			if err := json.Unmarshal(raw, &policy); err != nil {
				return err
			}
		}
		state.Commerce = &commerce.State{PurchasePolicy: policy}
		if user == "" || policy == nil || policy.Mode != "roles" {
			return nil
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(payload->'stores','[]'::jsonb) FROM review_workspace WHERE singleton`).Scan(&state.Stores); err != nil {
			return err
		}
		return loadIdentity(ctx, tx, &state)
	})
	return state, err
}
