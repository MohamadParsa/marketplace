package postgresrepo

import (
	"context"
	"fmt"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) StaffWorkspace(ctx context.Context, view backoffice.StaffWorkspaceView) (backoffice.Workspace, error) {
	var keys []string
	switch view {
	case backoffice.StaffCatalogDirectory:
		keys = []string{"stores", "categories", "attributes", "brands", "products", "warranty_requests", "record_numbers", "display_settings"}
	case backoffice.StaffStoreSettings:
		keys = []string{"stores", "categories", "sales", "commerce"}
	case backoffice.StaffStoreOrderAlerts:
		keys = []string{"stores", "commerce"}
	default:
		return backoffice.Workspace{}, fmt.Errorf("unknown staff workspace view")
	}
	var state backoffice.Workspace
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		// Traverse the workspace once and return only the selected sections.
		// Never move product descriptions, gallery data or commerce history
		// over the connection for either directory.
		source := "review_workspace AS w CROSS JOIN LATERAL jsonb_each(w.payload) AS f"
		if r.splitWorkspace {
			source = `review_workspace_storage AS w CROSS JOIN LATERAL (VALUES
				('stores', w.payload->'stores'), ('sales', w.payload->'sales'),
				('warranty_requests', w.payload->'warranty_requests'), ('display_settings', w.payload->'display_settings'),
				('categories', w.section_categories), ('attributes', w.section_attributes),
				('brands', w.section_brands), ('products', w.section_products),
				('record_numbers', w.section_record_numbers), ('commerce', w.section_commerce)
			) AS f(key,value)`
		}
		err := tx.QueryRow(ctx, `
			SELECT coalesce(jsonb_object_agg(f.key, CASE f.key
				WHEN 'products' THEN (SELECT coalesce(jsonb_agg(jsonb_build_object(
					'id', p->'id', 'name', p->'name', 'brand_id', p->'brand_id',
					'category_id', p->'category_id', 'attributes', p->'attributes',
					'status', p->'status', 'request_store_id', p->'request_store_id'
				) ORDER BY n), '[]'::jsonb)
				FROM jsonb_array_elements(CASE WHEN jsonb_typeof(f.value)='array' THEN f.value ELSE '[]'::jsonb END) WITH ORDINALITY AS a(p,n))
				WHEN 'commerce' THEN CASE WHEN $2 THEN jsonb_build_object(
					'integrations', jsonb_build_object(
						'sms', f.value #> '{integrations,sms}',
						'order_sms_templates', f.value #> '{integrations,order_sms_templates}',
						'store_order_alerts', f.value #> '{integrations,store_order_alerts}'))
				ELSE jsonb_build_object(
					'settings', f.value->'settings', 'sales', f.value->'sales',
					'gateway_settings', f.value->'gateway_settings', 'store_shipping', f.value->'store_shipping',
					'store_payments', f.value->'store_payments') END
				ELSE f.value END), '{}'::jsonb)
			FROM `+source+`
			WHERE w.singleton AND f.key=ANY($1::text[]) AND f.value IS NOT NULL
		`, keys, view == backoffice.StaffStoreOrderAlerts).Scan(&state)
		if err != nil {
			return err
		}
		return loadIdentity(ctx, tx, &state)
	})
	return state, err
}
