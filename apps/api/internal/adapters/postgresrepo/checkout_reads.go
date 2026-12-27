package postgresrepo

import (
	"context"
	"encoding/json"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/jackc/pgx/v5"
)

// CheckoutSnapshot keeps the cart, current offer data and checkout inputs in
// the same read transaction. Historic purchases are loaded only for stores
// with legacy delivery promises that may still consume shipping capacity.
func (r *Repository) CheckoutSnapshot(ctx context.Context, selection backoffice.CartSelection, addressID string) (backoffice.Workspace, bool, error) {
	var w backoffice.Workspace
	var available bool
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		w, available, err = loadCartSelection(ctx, tx, selection, false)
		if err != nil || !available || len(w.Users) == 0 {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT name,phone,national_id,first_name,last_name FROM review_users WHERE id=$1", selection.UserID).
			Scan(&w.Users[0].Name, &w.Users[0].Phone, &w.Users[0].NationalID, &w.Users[0].FirstName, &w.Users[0].LastName); err != nil {
			return err
		}
		stores := make([]string, 0)
		selected := make(map[string]bool)
		for _, offer := range w.Offers {
			if !selected[offer.StoreID] {
				stores = append(stores, offer.StoreID)
				selected[offer.StoreID] = true
			}
		}
		var state commerce.State
		if err := tx.QueryRow(ctx, r.checkoutSnapshotQuery(), selection.UserID, addressID, stores).Scan(&state); err != nil {
			return err
		}
		state.Carts = w.Commerce.Carts
		w.Commerce = &state
		return nil
	})
	return w, available, err
}

func (r *Repository) checkoutSnapshotQuery() string {
	relation, column := r.workspaceCommerceRelation()
	return `
WITH src AS MATERIALIZED (
	SELECT coalesce(nullif(` + column + `, 'null'), '{}') AS c
	FROM ` + relation + ` WHERE singleton
), quotes AS MATERIALIZED (
	SELECT q FROM src, jsonb_array_elements(coalesce(nullif(c->'quotes','null'), '[]')) q
), legacy AS MATERIALIZED (
	SELECT q FROM quotes WHERE $2 <> '' AND q->>'purchase_id' <> '' AND EXISTS (
		SELECT 1 FROM jsonb_array_elements(coalesce(nullif(q->'shipments','null'), '[]')) s
		WHERE s->>'store_id' = ANY($3) AND s->>'delivery' IS NULL AND s->>'preparation' IS NOT NULL
	)
)
SELECT jsonb_build_object(
	'settings', c->'settings',
	'sales', c->'sales',
	'gateway_settings', c->'gateway_settings',
	'store_payments', (SELECT jsonb_object_agg(id, c->'store_payments'->id) FROM unnest($3::text[]) id WHERE c->'store_payments' ? id),
	'addresses', (SELECT jsonb_agg(a) FROM jsonb_array_elements(coalesce(nullif(c->'addresses','null'),'[]')) a
		WHERE a->>'user_id'=$1 AND ($2='' OR a->>'id'=$2)),
	'entries', (SELECT jsonb_agg(e) FROM jsonb_array_elements(coalesce(nullif(c->'entries','null'),'[]')) e
		WHERE e->>'user_id'=$1),
	'refunds', (SELECT jsonb_agg(f) FROM jsonb_array_elements(coalesce(nullif(c->'refunds','null'),'[]')) f
		WHERE f->>'user_id'=$1 AND f->>'status'='pending'),
	'store_shipping', (SELECT jsonb_agg(s) FROM jsonb_array_elements(coalesce(nullif(c->'store_shipping','null'),'[]')) s
		WHERE s->>'store_id'=ANY($3)),
	'shipping_reservations', (SELECT jsonb_agg(r) FROM jsonb_array_elements(coalesce(nullif(c->'shipping_reservations','null'),'[]')) r
		WHERE $2<>'' AND r->>'store_id'=ANY($3)),
	'quotes', (SELECT jsonb_agg(q) FROM quotes
		WHERE (q->>'user_id'=$1 AND q->>'status'='reserved' AND q#>>'{credit,status}'='held')
		OR q->>'id' IN (SELECT q->>'id' FROM legacy)),
	'purchases', (SELECT jsonb_agg(p) FROM jsonb_array_elements(coalesce(nullif(c->'purchases','null'),'[]')) p
		WHERE p->>'status'='confirmed' AND p->>'id' IN (SELECT q->>'purchase_id' FROM legacy))
) FROM src`
}

func (r *Repository) workspaceCommerceRelation() (relation, column string) {
	if r.splitWorkspace {
		return "review_workspace_storage", "section_commerce"
	}
	return "review_workspace", "(payload->'commerce')"
}

func (r *Repository) CheckoutSettings(ctx context.Context) (commerce.Settings, error) {
	var raw []byte
	relation, column := r.workspaceCommerceRelation()
	err := r.db.QueryRow(ctx, "SELECT "+column+"->'settings' FROM "+relation+" WHERE singleton").Scan(&raw)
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
		relation, column := r.workspaceCommerceRelation()
		if err := tx.QueryRow(ctx, "SELECT "+column+"->'purchase_policy' FROM "+relation+" WHERE singleton").Scan(&raw); err != nil {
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
		if err := tx.QueryRow(ctx, "SELECT coalesce(payload->'stores','[]'::jsonb) FROM "+relation+" WHERE singleton").Scan(&state.Stores); err != nil {
			return err
		}
		return loadIdentity(ctx, tx, &state)
	})
	return state, err
}
