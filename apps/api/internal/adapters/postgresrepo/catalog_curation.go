package postgresrepo

import (
	"context"
	"fmt"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunCatalogCuration keeps the live workspace, identity rows, URL records and
// public projections consistent in a single transaction.
func RunCatalogCuration(ctx context.Context, db *pgxpool.Pool, plan backoffice.CatalogCurationPlan, apply bool) (backoffice.CatalogCurationResult, error) {
	var result backoffice.CatalogCurationResult
	split, err := workspaceSectionsAvailable(ctx, db)
	if err != nil {
		return result, err
	}
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	if apply {
		options = pgx.TxOptions{}
	}
	err = pgx.BeginTxFunc(ctx, db, options, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '10s'"); err != nil {
			return err
		}
		var origin string
		if err := tx.QueryRow(ctx, "SELECT data_origin FROM review_workspace WHERE singleton").Scan(&origin); err != nil {
			return err
		}
		if origin != "live" {
			return fmt.Errorf("catalog curation requires a live workspace")
		}
		if apply {
			if err := lockCartRecords(ctx, tx); err != nil {
				return err
			}
		}
		curate := func(state *backoffice.Workspace) error {
			var err error
			result, err = backoffice.CurateCatalog(state, plan, time.Now().UTC())
			return err
		}
		if !apply {
			state, _, err := loadWorkspace(ctx, tx, false, false, split)
			if err != nil {
				return fmt.Errorf("read catalog workspace: %w", err)
			}
			return curate(&state)
		}
		if err := mutateWorkspace(ctx, tx, split, true, curate); err != nil {
			return fmt.Errorf("save curated catalog and public projections: %w", err)
		}
		batch := &pgx.Batch{}
		batch.Queue("DELETE FROM catalog_category_urls WHERE category_id = ANY($1::text[])", result.RemovedCategories)
		batch.Queue("DELETE FROM catalog_product_codes WHERE product_id = ANY($1::text[])", result.RemovedProducts)
		batch.Queue("DELETE FROM product_qa_questions WHERE product_id = ANY($1::text[])", result.RemovedProducts)
		batch.Queue("DELETE FROM catalog_media WHERE id = ANY($1::text[])", result.RemovedMedia)
		batch.Queue("DELETE FROM review_stores WHERE id = ANY($1::text[])", result.RemovedStores)
		batch.Queue("DELETE FROM review_purchase_owners")
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return fmt.Errorf("remove obsolete catalog references: %w", err)
		}
		return nil
	})
	return result, err
}
