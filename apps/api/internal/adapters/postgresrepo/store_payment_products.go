package postgresrepo

import (
	"context"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) StorePaymentProducts(ctx context.Context, store string) ([]backoffice.StorePaymentProduct, error) {
	relation, products, offers := "review_workspace", "payload->'products'", "payload->'offers'"
	if r.splitWorkspace {
		relation, products, offers = "review_workspace_storage", "section_products", "section_offers"
	}
	rows, err := r.db.Query(ctx, `SELECT p->>'id' AS id, coalesce(p->>'name','') AS name, coalesce(p->>'public_code','') AS code
		FROM `+relation+` w
		CROSS JOIN LATERAL (SELECT DISTINCT o->>'product_id' AS id
			FROM jsonb_array_elements(coalesce(nullif(w.`+offers+`,'null'::jsonb), '[]'::jsonb)) o
			WHERE o->>'store_id'=$1) offers
		JOIN LATERAL jsonb_array_elements(coalesce(nullif(w.`+products+`, 'null'::jsonb), '[]'::jsonb)) p ON p->>'id'=offers.id
		WHERE w.singleton ORDER BY name,id`, store)
	if err != nil {
		return nil, err
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByName[backoffice.StorePaymentProduct])
	if result == nil && err == nil {
		result = []backoffice.StorePaymentProduct{}
	}
	return result, err
}
