package postgresrepo

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/jackc/pgx/v5"
)

type cartRecords struct {
	carts      []commerce.Cart
	operations []commerce.Operation
}

// While both applications are being replaced, legacy carts stay in the
// workspace. The migration lock prevents a legacy write from crossing cutover.
func cartStorageActive(ctx context.Context, tx pgx.Tx) (bool, error) {
	const ready = "SELECT to_regclass('review_cart_records') IS NOT NULL"
	var active bool
	if err := tx.QueryRow(ctx, ready).Scan(&active); err != nil || active {
		return active, err
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", migrationLock); err != nil {
		return false, err
	}
	err := tx.QueryRow(ctx, ready).Scan(&active)
	return active, err
}

func isCartOperation(op commerce.Operation) bool {
	return strings.HasPrefix(op.Scope, "cart:") || strings.HasPrefix(op.Scope, "cart-merge:")
}

func copyCartRecords(c *commerce.State) cartRecords {
	var records cartRecords
	if c == nil {
		return records
	}
	records.carts = slices.Clone(c.Carts)
	for i := range records.carts {
		records.carts[i].Lines = slices.Clone(records.carts[i].Lines)
	}
	for _, op := range c.Operations {
		if isCartOperation(op) {
			records.operations = append(records.operations, op)
		}
	}
	return records
}

func loadCartRecords(ctx context.Context, tx pgx.Tx, w *backoffice.Workspace) error {
	rows, err := tx.Query(ctx, "SELECT payload FROM review_cart_records ORDER BY id")
	if err != nil {
		return err
	}
	carts, err := pgx.CollectRows(rows, pgx.RowTo[commerce.Cart])
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, "SELECT payload FROM review_cart_operations ORDER BY scope,key")
	if err != nil {
		return err
	}
	ops, err := pgx.CollectRows(rows, pgx.RowTo[commerce.Operation])
	if w.Commerce == nil {
		if len(carts) == 0 && len(ops) == 0 {
			return err
		}
		w.Commerce = &commerce.State{Settings: commerce.DefaultSettings()}
	}
	w.Commerce.Carts = carts
	w.Commerce.Operations = append(w.Commerce.Operations, ops...)
	return err
}

// Only checkout and catalog operations that rely on a stable set of carts
// take this lock. Regular catalog writes can proceed alongside cart edits.
func lockCartRecords(ctx context.Context, tx pgx.Tx) error {
	if active, err := cartStorageActive(ctx, tx); err != nil || !active {
		return err
	}
	_, err := tx.Exec(ctx, "LOCK TABLE review_cart_records IN SHARE ROW EXCLUSIVE MODE")
	return err
}

func saveCartRecords(ctx context.Context, tx pgx.Tx, before cartRecords, state *commerce.State) error {
	after := copyCartRecords(state)
	if err := syncCartRecords(ctx, tx, before.carts, after.carts); err != nil {
		return err
	}
	type operationKey struct{ scope, key string }
	previous := make(map[operationKey]commerce.Operation, len(before.operations))
	for _, op := range before.operations {
		previous[operationKey{op.Scope, op.Key}] = op
	}
	for _, op := range after.operations {
		pair := operationKey{op.Scope, op.Key}
		old, exists := previous[pair]
		delete(previous, pair)
		if exists && old.Fingerprint == op.Fingerprint && string(old.Result) == string(op.Result) && old.At.Equal(op.At) {
			continue
		}
		if exists {
			if _, err := tx.Exec(ctx, "UPDATE review_cart_operations SET payload=$3 WHERE scope=$1 AND key=$2", op.Scope, op.Key, op); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, "INSERT INTO review_cart_operations(scope,key,payload) VALUES ($1,$2,$3)", op.Scope, op.Key, op); err != nil {
			return err
		}
	}
	for pair := range previous {
		if _, err := tx.Exec(ctx, "DELETE FROM review_cart_operations WHERE scope=$1 AND key=$2", pair.scope, pair.key); err != nil {
			return err
		}
	}
	return nil
}

func syncCartRecords(ctx context.Context, tx pgx.Tx, before, after []commerce.Cart) error {
	previous := make(map[string]commerce.Cart, len(before))
	for _, cart := range before {
		previous[cart.ID] = cart
	}
	for _, cart := range after {
		old, exists := previous[cart.ID]
		delete(previous, cart.ID)
		if exists && old.Version == cart.Version && old.MergedInto == cart.MergedInto && slices.Equal(old.Lines, cart.Lines) && old.UpdatedAt.Equal(cart.UpdatedAt) {
			continue
		}
		if !exists {
			if _, err := tx.Exec(ctx, "INSERT INTO review_cart_records(id,payload) VALUES($1,$2)", cart.ID, cart); err != nil {
				return err
			}
			continue
		}
		result, err := tx.Exec(ctx, "UPDATE review_cart_records SET payload=$2 WHERE id=$1 AND (payload->>'version')::int=$3 AND merged_into IS NOT DISTINCT FROM NULLIF($4,'')", cart.ID, cart, old.Version, old.MergedInto)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return backoffice.ErrConflict
		}
	}
	for id, cart := range previous {
		result, err := tx.Exec(ctx, "DELETE FROM review_cart_records WHERE id=$1 AND (payload->>'version')::int=$2 AND merged_into IS NOT DISTINCT FROM NULLIF($3,'')", id, cart.Version, cart.MergedInto)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return backoffice.ErrConflict
		}
	}
	return nil
}

func (r *Repository) InsertGuestCart(ctx context.Context, cart commerce.Cart) (bool, error) {
	var active bool
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var err error
		active, err = cartStorageActive(ctx, tx)
		if err != nil || !active {
			return err
		}
		if err := lockCartRowWrites(ctx, tx); err != nil {
			return err
		}
		if err := checkGuestCartCapacity(ctx, tx); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO review_cart_records(id,payload) VALUES ($1,$2)", cart.ID, cart)
		return err
	})
	return active && err == nil, err
}

func lockCartRowWrites(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "LOCK TABLE review_cart_records IN ROW EXCLUSIVE MODE")
	return err
}

func checkGuestCartCapacity(ctx context.Context, tx pgx.Tx) error {
	// Serialize only the initial count and insert, so the existing guest cap
	// also holds when requests arrive together.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(947172019)"); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM review_cart_records").Scan(&count); err != nil {
		return err
	}
	if count > 10000 {
		return backoffice.ErrConflict
	}
	return nil
}

func (r *Repository) CartSnapshot(ctx context.Context, selection backoffice.CartSelection) (backoffice.Workspace, bool, error) {
	var w backoffice.Workspace
	var available bool
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		w, available, err = loadCartSelection(ctx, tx, selection, false)
		return err
	})
	return w, available, err
}

func (r *Repository) UpdateCartSelection(ctx context.Context, selection backoffice.CartSelection, apply func(*backoffice.Workspace) error) (bool, error) {
	var available bool
	err := backoffice.ObserveWorkspaceUpdate(ctx, func(fn func(*backoffice.Workspace) error) error {
		return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
			if err := lockPublishedVitrine(ctx, tx); err != nil {
				return err
			}
			if active, err := cartStorageActive(ctx, tx); err != nil || !active {
				return err
			}
			if err := lockCartRowWrites(ctx, tx); err != nil {
				return err
			}
			if selection.CreateGuest {
				if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", selection.GuestHash); err != nil {
					return err
				}
			}
			w, found, err := loadCartSelection(ctx, tx, selection, true)
			available = found
			if err != nil || !found {
				return err
			}
			before := copyCartRecords(w.Commerce)
			if err := fn(&w); err != nil {
				return err
			}
			if selection.CreateGuest && len(before.carts) == 0 && len(w.Commerce.Carts) > 0 {
				if err := checkGuestCartCapacity(ctx, tx); err != nil {
					return err
				}
			}
			return saveCartRecords(ctx, tx, before, w.Commerce)
		})
	}, apply)
	return available, err
}

func loadCartSelection(ctx context.Context, tx pgx.Tx, query backoffice.CartSelection, write bool) (backoffice.Workspace, bool, error) {
	var w backoffice.Workspace
	if !write {
		if active, err := cartStorageActive(ctx, tx); err != nil || !active {
			return w, false, err
		}
	}
	selection := "SELECT payload FROM review_cart_records WHERE guest_hash=$1"
	owner := query.GuestHash
	if query.UserID != "" {
		selection = "SELECT payload FROM review_cart_records WHERE user_id=$1"
		owner = query.UserID
	}
	if !query.CreateGuest {
		selection += " AND merged_into IS NULL"
	}
	selection += " AND COALESCE(payload->>'vitrine_id','')=$2 ORDER BY id"
	if write {
		selection += " FOR UPDATE"
	}
	w.Commerce = &commerce.State{}
	rows, err := tx.Query(ctx, selection, owner, query.VitrineID)
	if err != nil {
		return w, false, err
	}
	w.Commerce.Carts, err = pgx.CollectRows(rows, pgx.RowTo[commerce.Cart])
	if err != nil {
		return w, false, err
	}
	if query.UserID != "" {
		// The customer guard checks the current active flag and access version.
		var user backoffice.User
		err = tx.QueryRow(ctx, "SELECT id,active,access_version FROM review_users WHERE id=$1", query.UserID).Scan(&user.ID, &user.Active, &user.AccessVersion)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return w, false, err
		}
		if err == nil {
			w.Users = []backoffice.User{user}
		}
	}
	if query.Key != "" {
		var op commerce.Operation
		err = tx.QueryRow(ctx, "SELECT payload FROM review_cart_operations WHERE scope=$1 AND key=$2", query.Scope, query.Key).Scan(&op)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return w, false, err
		}
		if err == nil {
			w.Commerce.Operations = append(w.Commerce.Operations, op)
		}
	}
	offerIDs := slices.Clone(query.OfferIDs)
	for _, cart := range w.Commerce.Carts {
		for _, line := range cart.Lines {
			offerIDs = append(offerIDs, line.OfferID)
		}
	}
	slices.Sort(offerIDs)
	offerIDs = slices.Compact(offerIDs)
	var catalog backoffice.Workspace
	var nextExpiry *time.Time
	var parts []backoffice.Workspace
	err = tx.QueryRow(ctx, `
		SELECT payload, next_expiry, (SELECT COALESCE(jsonb_agg(p.payload), '[]')
			FROM catalog_public_products p
			WHERE p.id IN (SELECT matched.id FROM unnest($1::text[]) AS offer(id)
				CROSS JOIN LATERAL (
					SELECT id FROM catalog_public_products
					WHERE (payload->'offers') @> jsonb_build_array(jsonb_build_object('id', offer.id))
				) AS matched))
		 , (SELECT public_payload FROM catalog_gold_pricing WHERE singleton)
		FROM catalog_public_state WHERE singleton`, offerIDs).Scan(&catalog, &nextExpiry, &parts, &w.GoldPricing)
	if err != nil || nextExpiry != nil && !query.Now.Before(*nextExpiry) {
		return w, false, err
	}
	catalog.Commerce, catalog.Users, catalog.GoldPricing = w.Commerce, w.Users, w.GoldPricing
	for _, part := range parts {
		catalog.Products = append(catalog.Products, part.Products...)
		catalog.Variants = append(catalog.Variants, part.Variants...)
		catalog.Offers = append(catalog.Offers, part.Offers...)
	}
	return catalog, true, nil
}
