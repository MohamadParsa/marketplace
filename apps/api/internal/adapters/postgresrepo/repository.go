package postgresrepo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository persists an explicitly selected live or isolated review workspace.
// Its row serializes commands; identity and financial projections enforce relational constraints.
type Repository struct {
	db                                                                                              *pgxpool.Pool
	stampQueries, projectionQueries, projectionSQLMicros, decodeMicros, mediaQueries, fullSnapshots atomic.Uint64
}

func NewReview(ctx context.Context, db *pgxpool.Pool, seed backoffice.Workspace) (*Repository, error) {
	return initialize(ctx, db, seed, "review")
}
func NewLive(ctx context.Context, db *pgxpool.Pool) (*Repository, error) {
	return initialize(ctx, db, backoffice.EmptyWorkspace(), "live")
}
func initialize(ctx context.Context, db *pgxpool.Pool, seed backoffice.Workspace, mode string) (*Repository, error) {
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, "INSERT INTO review_workspace(singleton,payload,data_origin) VALUES(true,'{}',$1) ON CONFLICT DO NOTHING", mode)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			var origin string
			if err = tx.QueryRow(ctx, "SELECT data_origin FROM review_workspace WHERE singleton").Scan(&origin); err != nil {
				return err
			}
			if origin != mode {
				return fmt.Errorf("database data origin does not match requested mode")
			}
			return nil
		}
		return save(ctx, tx, seed, nil)
	})
	if err != nil {
		return nil, fmt.Errorf("initialize marketplace repository: %w", err)
	}
	repo := &Repository{db: db}
	if err = repo.ensureCatalogSales(ctx); err != nil {
		return nil, err
	}
	if err = repo.ensureCatalogURLs(ctx); err != nil {
		return nil, err
	}
	if err = repo.ensurePublicCatalog(ctx); err != nil {
		return nil, err
	}
	return repo, nil
}

func (r *Repository) Snapshot(ctx context.Context) (backoffice.Workspace, error) {
	r.fullSnapshots.Add(1)
	var state backoffice.Workspace
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		state, err = load(ctx, tx, false)
		return err
	})
	return state, err
}

func (r *Repository) Update(ctx context.Context, apply func(*backoffice.Workspace) error) error {
	return backoffice.ObserveWorkspaceUpdate(ctx, func(fn func(*backoffice.Workspace) error) error { return r.update(ctx, fn) }, apply)
}

// InsertGuestCart appends an empty cart under the workspace row lock without
// loading the catalog. An uninitialized workspace uses the regular writer.
func (r *Repository) InsertGuestCart(ctx context.Context, cart commerce.Cart) (bool, error) {
	entry, err := json.Marshal(cart)
	if err != nil {
		return false, err
	}
	result, err := r.db.Exec(ctx, `
		UPDATE review_workspace
		SET payload = jsonb_set(payload, '{commerce,carts}',
			COALESCE(NULLIF(payload #> '{commerce,carts}', 'null'::jsonb), '[]'::jsonb)
				|| jsonb_build_array($1::jsonb))
		WHERE singleton AND jsonb_typeof(payload->'commerce') = 'object'
			AND jsonb_array_length(COALESCE(NULLIF(payload #> '{commerce,carts}', 'null'::jsonb), '[]'::jsonb)) <= 10000
	`, entry)
	return result.RowsAffected() == 1, err
}

// UpdateCart persists cart lines and their idempotency records under the same
// workspace lock as catalog and commerce writes. A callback reports whether
// reservation expiry also changed offers or other commerce state.
func (r *Repository) UpdateCart(ctx context.Context, apply func(*backoffice.Workspace) (bool, error)) error {
	var saveWorkspace bool
	update := func(fn func(*backoffice.Workspace) error) error {
		return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
			state, err := load(ctx, tx, true)
			if err != nil {
				return err
			}
			initialized := state.Commerce != nil
			auditCount := len(state.Audit)
			if err := fn(&state); err != nil {
				return err
			}
			if !initialized || saveWorkspace || len(state.Audit) != auditCount {
				return save(ctx, tx, state, workspaceMediaIDs(state))
			}
			carts, err := json.Marshal(state.Commerce.Carts)
			if err != nil {
				return err
			}
			operations, err := json.Marshal(state.Commerce.Operations)
			if err != nil {
				return err
			}
			origins, err := json.Marshal(state.ActivityOrigins)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				UPDATE review_workspace
				SET payload = jsonb_set(
					jsonb_set(jsonb_set(payload, '{commerce,carts}', $1::jsonb),
						'{commerce,operations}', $2::jsonb),
					'{activity_origins}', $3::jsonb
				)
				WHERE singleton
			`, carts, operations, origins)
			return err
		})
	}
	return backoffice.ObserveWorkspaceUpdate(ctx, update, func(w *backoffice.Workspace) error {
		var err error
		saveWorkspace, err = apply(w)
		return err
	})
}

func (r *Repository) update(ctx context.Context, apply func(*backoffice.Workspace) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		state, err := load(ctx, tx, true)
		if err != nil {
			return err
		}
		previousMediaIDs := workspaceMediaIDs(state)
		if err := apply(&state); err != nil {
			return err
		}
		return save(ctx, tx, state, previousMediaIDs)
	})
}

func load(ctx context.Context, tx pgx.Tx, write bool) (backoffice.Workspace, error) {
	var state backoffice.Workspace
	query := "SELECT payload FROM review_workspace WHERE singleton"
	if write {
		query += " FOR UPDATE"
	}
	var payload []byte
	if err := tx.QueryRow(ctx, query).Scan(&payload); err != nil {
		return state, err
	}
	if err := json.Unmarshal(payload, &state); err != nil {
		return state, err
	}
	if err := loadIdentity(ctx, tx, &state); err != nil {
		return state, err
	}
	backoffice.EnsureRecordNumbers(&state)
	return state, nil
}

func loadIdentity(ctx context.Context, tx pgx.Tx, state *backoffice.Workspace) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT id,name,phone,base_role,active,access_version,email,password_hash,national_id,first_name,last_name,gender,version,password_change_required FROM review_users ORDER BY id")
	batch.Queue("SELECT user_id,store_id FROM review_memberships ORDER BY user_id, store_id")
	batch.Queue("SELECT id,name,scope,permissions,version FROM review_roles ORDER BY id")
	batch.Queue("SELECT user_id,role_id,coalesce(store_id,'') FROM review_role_grants ORDER BY user_id, role_id, store_id")
	batch.Queue("SELECT purchase_id,user_id FROM review_purchase_owners ORDER BY purchase_id")
	results := tx.SendBatch(ctx, batch)
	defer results.Close()

	jobs := []func() error{
		func() error {
			return scanIdentityBatch(results, &state.Users, func(row pgx.CollectableRow, u *backoffice.User) error {
				return row.Scan(&u.ID, &u.Name, &u.Phone, &u.Role, &u.Active, &u.AccessVersion, &u.Email, &u.PasswordHash, &u.NationalID, &u.FirstName, &u.LastName, &u.Gender, &u.Version, &u.PasswordChangeRequired)
			})
		},
		func() error {
			return scanIdentityBatch(results, &state.StoreMemberships, func(row pgx.CollectableRow, m *identity.StoreMembership) error {
				return row.Scan(&m.UserID, &m.StoreID)
			})
		},
		func() error {
			return scanIdentityBatch(results, &state.Access.Roles, func(row pgx.CollectableRow, role *identity.RoleDefinition) error {
				return row.Scan(&role.ID, &role.Name, &role.Scope, &role.Permissions, &role.Version)
			})
		},
		func() error {
			return scanIdentityBatch(results, &state.Access.Grants, func(row pgx.CollectableRow, grant *identity.RoleGrant) error {
				return row.Scan(&grant.UserID, &grant.RoleID, &grant.StoreID)
			})
		},
		func() error {
			return scanIdentityBatch(results, &state.Purchases, func(row pgx.CollectableRow, owner *backoffice.PurchaseOwner) error {
				return row.Scan(&owner.PurchaseID, &owner.UserID)
			})
		},
	}
	state.Access = &backoffice.AccessDirectory{}
	for _, job := range jobs {
		if err := job(); err != nil {
			return err
		}
	}
	return results.Close()
}

func scanIdentityBatch[T any](batch pgx.BatchResults, result *[]T, read func(pgx.CollectableRow, *T) error) error {
	rows, err := batch.Query()
	if err != nil {
		return err
	}
	*result, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) {
		var value T
		err := read(row, &value)
		return value, err
	})
	return err
}

func workspaceMediaIDs(state backoffice.Workspace) map[string]struct{} {
	ids := make(map[string]struct{}, len(state.IconMedia))
	for _, media := range state.IconMedia {
		ids[media.ID] = struct{}{}
	}
	return ids
}

func save(ctx context.Context, tx pgx.Tx, state backoffice.Workspace, previousMediaIDs map[string]struct{}) error {
	backoffice.EnsureRecordNumbers(&state)
	if _, err := syncCatalogURLs(ctx, tx, &state); err != nil {
		return err
	}
	// The review fixture is small and owned by the workspace transaction.
	// Replacing its access relations also makes revocations and membership removal atomic.
	batch := &pgx.Batch{}
	for _, user := range state.Users {
		batch.Queue(`INSERT INTO review_users (id,phone,name,base_role,active,access_version,email,password_hash,national_id,first_name,last_name,gender,version,password_change_required) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
			ON CONFLICT(id) DO UPDATE SET phone=excluded.phone, name=excluded.name, base_role=excluded.base_role,
			active=excluded.active, access_version=excluded.access_version,email=excluded.email,password_hash=excluded.password_hash,national_id=excluded.national_id,first_name=excluded.first_name,last_name=excluded.last_name,gender=excluded.gender,version=excluded.version,password_change_required=excluded.password_change_required`,
			user.ID, user.Phone, user.Name, user.Role, user.Active, user.AccessVersion, user.Email, user.PasswordHash, user.NationalID, user.FirstName, user.LastName, user.Gender, user.Version, user.PasswordChangeRequired)
	}
	for _, store := range state.Stores {
		batch.Queue("INSERT INTO review_stores VALUES ($1) ON CONFLICT DO NOTHING", store.ID)
	}
	batch.Queue("DELETE FROM review_role_grants")
	batch.Queue("DELETE FROM review_memberships")
	batch.Queue("DELETE FROM review_roles")
	if state.Access != nil {
		for _, role := range state.Access.Roles {
			batch.Queue("INSERT INTO review_roles VALUES ($1,$2,$3,$4,$5)", role.ID, role.Name, role.Scope, role.Permissions, role.Version)
		}
	}
	for _, membership := range state.StoreMemberships {
		batch.Queue("INSERT INTO review_memberships VALUES ($1,$2)", membership.UserID, membership.StoreID)
	}
	if state.Access != nil {
		for _, grant := range state.Access.Grants {
			batch.Queue("INSERT INTO review_role_grants(user_id,role_id,store_id) VALUES ($1,$2,NULLIF($3,''))", grant.UserID, grant.RoleID, grant.StoreID)
		}
	}
	for _, owner := range state.Purchases {
		batch.Queue("INSERT INTO review_purchase_owners VALUES ($1,$2) ON CONFLICT (purchase_id) DO NOTHING", owner.PurchaseID, owner.UserID)
	}
	state.Users, state.Access = nil, nil
	// Keep catalog images out of the JSON workspace. Other reads load references only.
	state.IconMedia = append([]catalog.IconMedia{}, state.IconMedia...)
	for i := range state.IconMedia {
		m := &state.IconMedia[i]
		if len(m.Data) > 0 {
			batch.Queue("INSERT INTO catalog_media(id,data) VALUES ($1,$2) ON CONFLICT (id) DO NOTHING", m.ID, m.Data)
			m.Stored = true
			m.Data = nil
		}
		delete(previousMediaIDs, m.ID)
	}
	// Legacy imports can store media outside the workspace's managed media list.
	// Only remove media that this update removed from that list.
	if len(previousMediaIDs) != 0 {
		removed := make([]string, 0, len(previousMediaIDs))
		for id := range previousMediaIDs {
			removed = append(removed, id)
		}
		batch.Queue("DELETE FROM catalog_media WHERE id = ANY($1::text[])", removed)
	}
	financialState := state.Commerce
	if financialState != nil {
		copyState := *financialState
		copyState.Receipts = append([]commerce.Receipt{}, financialState.Receipts...)
		for i := range copyState.Receipts {
			copyState.Receipts[i].Data = nil
		}
		state.Commerce = &copyState
	}
	payload, err := json.Marshal(state)
	if err != nil {
		return err
	}
	batch.Queue("UPDATE review_workspace SET payload=$1::jsonb WHERE singleton", payload)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	if err := saveCommerce(ctx, tx, financialState); err != nil {
		return err
	}
	return savePublicCatalog(ctx, tx, state)
}

// Only application services decide whether this ID is public or visible to the actor.
func (r *Repository) ReadCatalogMedia(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	err := r.db.QueryRow(ctx, "SELECT data FROM catalog_media WHERE id=$1", id).Scan(&data)
	if err == pgx.ErrNoRows {
		return nil, backoffice.ErrNotFound
	}
	return data, err
}

// UpdateCatalogWithFiles streams bounded-size media into the same workspace transaction.
func (r *Repository) UpdateCatalogWithFiles(ctx context.Context, files []backoffice.CatalogSeedFile, apply func(*backoffice.Workspace) error) error {
	return backoffice.ObserveWorkspaceUpdate(ctx, func(fn func(*backoffice.Workspace) error) error { return r.updateCatalogWithFiles(ctx, files, fn) }, apply)
}
func (r *Repository) updateCatalogWithFiles(ctx context.Context, files []backoffice.CatalogSeedFile, apply func(*backoffice.Workspace) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		state, e := load(ctx, tx, true)
		if e != nil {
			return e
		}
		previousMediaIDs := workspaceMediaIDs(state)
		if e = apply(&state); e != nil {
			return e
		}
		for _, f := range files {
			info, e := os.Stat(f.Path)
			if e != nil || info.Size() != f.Bytes || info.Size() > backoffice.MaxProductImageBytes {
				return fmt.Errorf("invalid seed media file")
			}
			data, e := os.ReadFile(f.Path)
			if e != nil {
				return e
			}
			sum := sha256.Sum256(data)
			if hex.EncodeToString(sum[:]) != f.SHA256 {
				return fmt.Errorf("seed media changed during import")
			}
			if _, e = tx.Exec(ctx, "INSERT INTO catalog_media(id,data) VALUES($1,$2) ON CONFLICT(id) DO NOTHING", f.ID, data); e != nil {
				return e
			}
		}
		return save(ctx, tx, state, previousMediaIDs)
	})
}
