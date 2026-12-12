package postgresrepo

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/jackc/pgx/v5"
)

// RunBrandSlugRollout changes the brand directory and its public projection together.
// A replay with identical slugs avoids rewriting either JSONB workspace.
func RunBrandSlugRollout(ctx context.Context, conn *pgx.Conn, plan []backoffice.BrandSlugEdit, apply bool) (any, error) {
	opts := pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}
	if apply {
		opts = pgx.TxOptions{}
	}
	var result any
	err := pgx.BeginTxFunc(ctx, conn, opts, func(tx pgx.Tx) error {
		query := "SELECT COALESCE(payload->'brands', '[]'::jsonb) FROM review_workspace WHERE singleton"
		if apply {
			query += " FOR UPDATE"
		}
		var brands []catalog.Brand
		if err := tx.QueryRow(ctx, query).Scan(&brands); err != nil {
			return err
		}
		if plan == nil {
			result = backoffice.PlanBrandSlugEdits(brands)
			return nil
		}
		updated, report, err := backoffice.ApplyBrandSlugEdits(brands, plan)
		if err != nil {
			return err
		}
		result = report
		if report.Matched == 0 {
			return errors.New("the manifest matched zero brands in the target database")
		}
		var shared backoffice.Workspace
		var projectionsMatch bool
		if err := tx.QueryRow(ctx, `SELECT p.payload,
			p.payload->'brands' IS NOT DISTINCT FROM w.payload->'brands'
			AND p.full_payload->'brands' IS NOT DISTINCT FROM w.payload->'brands'
			FROM catalog_public_state p CROSS JOIN review_workspace w WHERE p.singleton AND w.singleton`).
			Scan(&shared, &projectionsMatch); err != nil {
			return err
		}
		if !projectionsMatch {
			return errors.New("public brand projection disagrees with the source workspace")
		}
		if !apply || report.Changed == 0 {
			return nil
		}
		shared.Brands = updated
		newShared, err := json.Marshal(shared)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE review_workspace SET payload=jsonb_set(payload,'{brands}',$1::jsonb) WHERE singleton", updated); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE catalog_public_state
			SET payload=jsonb_set(payload,'{brands}',$1::jsonb),
				full_payload=jsonb_set(full_payload,'{brands}',$1::jsonb),
				dependency_hash=$2, generation=generation+1, dependency_revision=dependency_revision+1
			WHERE singleton`, updated, catalogHash(newShared))
		return err
	})
	return result, err
}
