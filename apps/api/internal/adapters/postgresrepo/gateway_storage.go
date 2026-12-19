package postgresrepo

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) GatewaySettingsSaved(ctx context.Context, provider string) (bool, error) {
	relation, column := r.workspaceCommerceRelation()
	query := "SELECT EXISTS(SELECT 1 FROM " + relation +
		" CROSS JOIN LATERAL jsonb_array_elements(coalesce(nullif(" + column +
		"->'gateway_settings','null'::jsonb),'[]'::jsonb)) g WHERE singleton AND g->>'provider'=$1)"
	var saved bool
	err := r.db.QueryRow(ctx, query, provider).Scan(&saved)
	return saved, err
}

func gatewayStorageActive(ctx context.Context, tx pgx.Tx) (bool, error) {
	const ready = "SELECT to_regclass('review_gateway_attempts') IS NOT NULL"
	var active bool
	if err := tx.QueryRow(ctx, ready).Scan(&active); err != nil || active {
		return active, err
	}
	// The migration must not cross a legacy writer that already picked its storage mode.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", migrationLock); err != nil {
		return false, err
	}
	err := tx.QueryRow(ctx, ready).Scan(&active)
	return active, err
}

func gatewayOperation(op commerce.Operation) bool {
	return strings.HasPrefix(op.Scope, "gateway-start:")
}

func loadGatewayRows(ctx context.Context, tx pgx.Tx, w *backoffice.Workspace) error {
	rows, err := tx.Query(ctx, "SELECT payload FROM review_gateway_attempts ORDER BY sequence")
	if err != nil {
		return err
	}
	attempts, err := pgx.CollectRows(rows, pgx.RowTo[commerce.PaymentAttempt])
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, "SELECT payload FROM review_gateway_operations ORDER BY scope,key")
	if err != nil {
		return err
	}
	ops, err := pgx.CollectRows(rows, pgx.RowTo[commerce.Operation])
	if err != nil {
		return err
	}
	if w.Commerce == nil {
		if len(attempts) == 0 && len(ops) == 0 {
			return nil
		}
		w.Commerce = &commerce.State{Settings: commerce.DefaultSettings()}
	}
	c := w.Commerce
	detachGatewayRows(c)
	c.PaymentAttempts = append(c.PaymentAttempts, attempts...)
	c.Operations = append(c.Operations, ops...)
	return nil
}

// Remove legacy copies without retaining aliases to the full state being saved.
func detachGatewayRows(c *commerce.State) {
	var attempts []commerce.PaymentAttempt
	for _, a := range c.PaymentAttempts {
		if a.Gateway == nil {
			attempts = append(attempts, a)
		}
	}
	var ops []commerce.Operation
	for _, op := range c.Operations {
		if !gatewayOperation(op) {
			ops = append(ops, op)
		}
	}
	c.PaymentAttempts, c.Operations = attempts, ops
}

func saveGatewayRows(ctx context.Context, tx pgx.Tx, c *commerce.State) error {
	if c == nil {
		c = &commerce.State{}
	}
	batch := &pgx.Batch{}
	for _, a := range c.PaymentAttempts {
		if a.Gateway == nil {
			continue
		}
		batch.Queue(`INSERT INTO review_gateway_attempts (id,payload) VALUES ($1,$2)
			ON CONFLICT (id) DO UPDATE SET payload=excluded.payload
			WHERE review_gateway_attempts.payload IS DISTINCT FROM excluded.payload`, a.ID, a)
	}
	for _, op := range c.Operations {
		if !gatewayOperation(op) {
			continue
		}
		batch.Queue(`INSERT INTO review_gateway_operations (scope,key,payload) VALUES ($1,$2,$3)
			ON CONFLICT (scope,key) DO UPDATE SET payload=excluded.payload
			WHERE review_gateway_operations.payload IS DISTINCT FROM excluded.payload`, op.Scope, op.Key, op)
	}
	// Records are payment history. Ordinary workspace writes must never delete them.
	if batch.Len() == 0 {
		return nil
	}
	return tx.SendBatch(ctx, batch).Close()
}

// UpdateOrderGateway runs the request lifecycle for cash gateways without rewriting
// the workspace or rebuilding any catalog, access or financial projection. The
// workspace row lock serializes it with order cancellation, purchase-policy changes
// and final settlement. Provider network calls are made after this lock is released.
func (r *Repository) UpdateOrderGateway(ctx context.Context, purchaseID, userID string, apply func(*backoffice.Workspace) error) (bool, error) {
	var handled bool
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		active, err := gatewayStorageActive(ctx, tx)
		if err != nil || !active {
			return err
		}
		relation, column := r.workspaceCommerceRelation()
		var locked bool
		if err = tx.QueryRow(ctx, "SELECT singleton FROM "+relation+" WHERE singleton FOR UPDATE").Scan(&locked); err != nil {
			return err
		}
		var raw []byte
		err = tx.QueryRow(ctx, `WITH settings AS (
			SELECT `+column+` AS commerce FROM `+relation+` WHERE singleton
		)
		SELECT jsonb_build_object('commerce', jsonb_strip_nulls(jsonb_build_object(
			'purchase_policy', commerce->'purchase_policy',
			'gateway_settings', commerce->'gateway_settings',
			'store_payments', (SELECT jsonb_object_agg(id, commerce->'store_payments'->id) FROM (
				SELECT DISTINCT line->>'store_id' AS id FROM jsonb_array_elements(coalesce(nullif(q->'lines','null'), '[]')) line
			) ids WHERE commerce->'store_payments' ? id),
			'purchases', CASE WHEN p IS NOT NULL THEN jsonb_build_array(p) END,
			'quotes', CASE WHEN q IS NOT NULL THEN jsonb_build_array(q) END
		))) FROM settings
		LEFT JOIN LATERAL (
			SELECT v AS p FROM jsonb_array_elements(coalesce(nullif(commerce->'purchases', 'null'::jsonb), '[]'::jsonb)) v
			WHERE v->>'id'=$1
		) po ON true
		LEFT JOIN LATERAL (
			SELECT v AS q FROM jsonb_array_elements(coalesce(nullif(commerce->'quotes', 'null'::jsonb), '[]'::jsonb)) v
			WHERE v->>'id'=p->>'quote_id'
		) qu ON true`, purchaseID).Scan(&raw)
		if err != nil {
			return err
		}
		var w backoffice.Workspace
		if err = json.Unmarshal(raw, &w); err != nil {
			return err
		}
		if w.Commerce == nil || len(w.Commerce.Purchases) == 0 || len(w.Commerce.Quotes) == 0 {
			return nil
		}
		provider := w.Commerce.Quotes[0].PaymentMethod.GatewayProvider
		if provider != "zibal" && provider != "zarinpal" {
			return nil
		}
		handled = true
		if p := w.Commerce.PurchasePolicy; p != nil && p.Mode == "roles" {
			if err = tx.QueryRow(ctx, "SELECT coalesce(payload->'stores','[]'::jsonb) FROM "+relation+" WHERE singleton").Scan(&w.Stores); err != nil {
				return err
			}
			if err = loadIdentity(ctx, tx, &w); err != nil {
				return err
			}
		} else {
			var user backoffice.User
			err = tx.QueryRow(ctx, "SELECT id,active,access_version FROM review_users WHERE id=$1", userID).Scan(&user.ID, &user.Active, &user.AccessVersion)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if err == nil {
				w.Users = []backoffice.User{user}
			}
		}
		if err = loadGatewayRows(ctx, tx, &w); err != nil {
			return err
		}
		beforeAttempts := make(map[string]string, len(w.Commerce.PaymentAttempts))
		beforeOps := make(map[[2]string]string, len(w.Commerce.Operations))
		for _, attempt := range w.Commerce.PaymentAttempts {
			data, err := json.Marshal(attempt)
			if err != nil {
				return err
			}
			beforeAttempts[attempt.ID] = string(data)
		}
		for _, op := range w.Commerce.Operations {
			data, err := json.Marshal(op)
			if err != nil {
				return err
			}
			beforeOps[[2]string{op.Scope, op.Key}] = string(data)
		}
		if err = apply(&w); err != nil {
			return err
		}
		changed := &commerce.State{}
		for _, attempt := range w.Commerce.PaymentAttempts {
			data, err := json.Marshal(attempt)
			if err != nil {
				return err
			}
			if beforeAttempts[attempt.ID] != string(data) {
				changed.PaymentAttempts = append(changed.PaymentAttempts, attempt)
			}
		}
		for _, op := range w.Commerce.Operations {
			data, err := json.Marshal(op)
			if err != nil {
				return err
			}
			if beforeOps[[2]string{op.Scope, op.Key}] != string(data) {
				changed.Operations = append(changed.Operations, op)
			}
		}
		return saveGatewayRows(ctx, tx, changed)
	})
	return handled, err
}

func (r *Repository) RecordGatewayStartFailure(ctx context.Context, purchaseID, userID string, row backoffice.GatewayStartFailure) error {
	_, err := r.db.Exec(ctx, `INSERT INTO review_gateway_start_failures (purchase_id,at,stage,code,request_id)
		SELECT purchase_id,$3,$4,$5,$6 FROM review_purchase_owners WHERE purchase_id=$1 AND user_id=$2
		AND NOT EXISTS (SELECT 1 FROM review_gateway_start_failures WHERE purchase_id=$1 AND at >= $3::timestamptz - interval '30 seconds' AND stage=$4 AND code=$5)`, purchaseID, userID, row.At, row.Stage, row.Code, row.RequestID)
	return err
}

func (r *Repository) GatewayStartFailures(ctx context.Context, purchaseID string) ([]backoffice.GatewayStartFailure, error) {
	rows, err := r.db.Query(ctx, `SELECT at,stage,code,request_id FROM review_gateway_start_failures WHERE purchase_id=$1 ORDER BY id DESC LIMIT 20`, purchaseID)
	if err != nil {
		var sqlError interface{ SQLState() string }
		if errors.As(err, &sqlError) && sqlError.SQLState() == "42P01" {
			return []backoffice.GatewayStartFailure{}, nil
		}
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[backoffice.GatewayStartFailure])
}
