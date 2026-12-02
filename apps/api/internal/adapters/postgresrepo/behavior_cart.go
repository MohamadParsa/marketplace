package postgresrepo

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) FindBehaviorCart(ctx context.Context, hash string) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		active, err := cartStorageActive(ctx, tx)
		if err != nil {
			return err
		}
		query := "SELECT id FROM review_cart_records WHERE guest_hash=$1 AND merged_into IS NULL LIMIT 1"
		if !active {
			query = `SELECT cart->>'id' FROM review_workspace, jsonb_array_elements(COALESCE(NULLIF(payload#>'{commerce,carts}','null'::jsonb),'[]'::jsonb)) cart WHERE singleton AND cart->>'guest_hash'=$1 AND COALESCE(cart->>'merged_into','')='' LIMIT 1`
		}
		if err := tx.QueryRow(ctx, query, hash).Scan(&id); err != pgx.ErrNoRows {
			return err
		}
		return nil
	})
	return id, err
}
