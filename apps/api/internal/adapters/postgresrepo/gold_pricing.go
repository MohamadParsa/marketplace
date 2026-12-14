package postgresrepo

import (
	"context"
	"encoding/json"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5"
)

// Share the workspace row lock with offer and checkout writes, but put rate,
// profile and policy changes in their own small row. No catalog JSON is rewritten.
func (r *Repository) UpdateGold(ctx context.Context, apply func(*backoffice.Workspace) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		w, _, err := loadWorkspace(ctx, tx, true, false, r.splitWorkspace)
		if err != nil {
			return err
		}
		if err = apply(&w); err != nil {
			return err
		}
		raw, err := json.Marshal(w.GoldPricing)
		if err != nil {
			return err
		}
		read, err := json.Marshal(w.GoldPricing.ReadModel())
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE catalog_gold_pricing SET payload=$1, public_payload=$2, revision=$3, expiries=$4 WHERE singleton",
			raw, read, w.GoldPricing.Revision, w.GoldPricing.ActiveExpiries())
		return err
	})
}
