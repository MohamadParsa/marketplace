package postgresrepo

import (
	"context"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5"
)

func savePanelOverview(ctx context.Context, tx pgx.Tx, state backoffice.Workspace) error {
	overview := backoffice.PanelOverviewWorkspace(state)
	overview.Users, overview.Access = nil, nil
	_, err := tx.Exec(ctx, `
		INSERT INTO review_panel_overview(singleton,payload) VALUES(true,$1)
		ON CONFLICT (singleton) DO UPDATE SET payload=excluded.payload
		WHERE review_panel_overview.payload IS DISTINCT FROM excluded.payload
	`, overview)
	return err
}

func (r *Repository) ensurePanelOverview(ctx context.Context) error {
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM review_panel_overview WHERE singleton)").Scan(&exists); err != nil || exists {
		return err
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		state, err := load(ctx, tx, true)
		if err != nil {
			return err
		}
		return savePanelOverview(ctx, tx, state)
	})
}

func (r *Repository) PanelOverview(ctx context.Context) (backoffice.Workspace, error) {
	var state backoffice.Workspace
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT payload FROM review_panel_overview WHERE singleton").Scan(&state); err != nil {
			return err
		}
		return loadIdentity(ctx, tx, &state)
	})
	return state, err
}
