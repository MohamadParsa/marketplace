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
	splitWorkspace                                                                                  bool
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
		return save(ctx, tx, seed, nil, cartRecords{})
	})
	if err != nil {
		return nil, fmt.Errorf("initialize marketplace repository: %w", err)
	}
	repo := &Repository{db: db}
	if repo.splitWorkspace, err = workspaceSectionsAvailable(ctx, db); err != nil {
		return nil, err
	}
	if err = repo.ensureCatalogSales(ctx); err != nil {
		return nil, err
	}
	if err = repo.ensureCatalogURLs(ctx); err != nil {
		return nil, err
	}
	if err = repo.ensurePublicCatalog(ctx); err != nil {
		return nil, err
	}
	if err = repo.ensurePanelOverview(ctx); err != nil {
		return nil, err
	}
	return repo, nil
}

func (r *Repository) Snapshot(ctx context.Context) (backoffice.Workspace, error) {
	r.fullSnapshots.Add(1)
	return r.snapshot(ctx, true)
}

// PanelWorkspace omits homepage image bodies that the panel never returns.
func (r *Repository) PanelWorkspace(ctx context.Context) (backoffice.Workspace, error) {
	return r.snapshot(ctx, false)
}

func (r *Repository) snapshot(ctx context.Context, withBannerMedia bool) (backoffice.Workspace, error) {
	var state backoffice.Workspace
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		state, _, err = loadWorkspace(ctx, tx, false, withBannerMedia, r.splitWorkspace)
		return err
	})
	return state, err
}

func (r *Repository) Update(ctx context.Context, apply func(*backoffice.Workspace) error) error {
	return r.update(ctx, true, apply)
}

// Commands that cannot change homepage media leave its image bytes in PostgreSQL.
func (r *Repository) UpdateWithoutBannerMedia(ctx context.Context, apply func(*backoffice.Workspace) error) error {
	return r.update(ctx, false, apply)
}

func (r *Repository) update(ctx context.Context, withBannerMedia bool, apply func(*backoffice.Workspace) error) error {
	return backoffice.ObserveWorkspaceUpdate(ctx, func(fn func(*backoffice.Workspace) error) error {
		return r.updateWorkspace(ctx, withBannerMedia, fn)
	}, apply)
}

func (r *Repository) updateWorkspace(ctx context.Context, withBannerMedia bool, apply func(*backoffice.Workspace) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := lockPublishedVitrine(ctx, tx); err != nil {
			return err
		}
		if backoffice.NeedsCartStateLock(ctx) {
			if err := lockCartRecords(ctx, tx); err != nil {
				return err
			}
		}
		return mutateWorkspace(ctx, tx, r.splitWorkspace, withBannerMedia, apply)
	})
}

func mutateWorkspace(ctx context.Context, tx pgx.Tx, split, withBannerMedia bool, apply func(*backoffice.Workspace) error) error {
	state, storage, err := loadWorkspace(ctx, tx, true, withBannerMedia, split)
	if err != nil {
		return err
	}
	previousMediaIDs := workspaceMediaIDs(state)
	carts := copyCartRecords(state.Commerce)
	before, err := captureWorkspaceProjections(state, !split)
	if err != nil {
		return err
	}
	var sections workspaceSectionHashes
	if split {
		stored := state
		stored.Commerce = workspaceCommerceForStorage(state.Commerce, storage)
		sections, err = captureWorkspaceSections(stored, withBannerMedia)
		if err != nil {
			return err
		}
	}
	if err := apply(&state); err != nil {
		return err
	}
	return saveWorkspace(ctx, tx, state, previousMediaIDs, carts, &before, withBannerMedia, sections)
}

func load(ctx context.Context, tx pgx.Tx, write bool) (backoffice.Workspace, error) {
	state, _, err := loadWorkspace(ctx, tx, write, true, false)
	return state, err
}

func workspaceSectionsAvailable(ctx context.Context, db *pgxpool.Pool) (bool, error) {
	var available bool
	err := db.QueryRow(ctx, "SELECT to_regclass('review_workspace_storage') IS NOT NULL").Scan(&available)
	return available, err
}

type commerceStorage struct{ carts, gateways bool }

func loadWorkspace(ctx context.Context, tx pgx.Tx, write, withBannerMedia, split bool) (backoffice.Workspace, commerceStorage, error) {
	var state backoffice.Workspace
	storage, err := readCommerceStorage(ctx, tx)
	if err != nil {
		return state, storage, err
	}
	if split {
		state, err = readSplitWorkspace(ctx, tx, write, withBannerMedia)
	} else {
		state, err = readLegacyWorkspace(ctx, tx, write, withBannerMedia)
	}
	if err != nil {
		return state, storage, err
	}
	if err := tx.QueryRow(ctx, "SELECT payload FROM catalog_gold_pricing WHERE singleton").Scan(&state.GoldPricing); err != nil {
		return state, storage, err
	}
	if err := loadIdentity(ctx, tx, &state); err != nil {
		return state, storage, err
	}
	if storage.carts {
		if err := loadCartRecords(ctx, tx, &state); err != nil {
			return state, storage, err
		}
	}
	if storage.gateways {
		if err := loadGatewayRows(ctx, tx, &state); err != nil {
			return state, storage, err
		}
	}
	backoffice.EnsureRecordNumbers(&state)
	return state, storage, nil
}

func readCommerceStorage(ctx context.Context, tx pgx.Tx) (commerceStorage, error) {
	// Acquire the shared migration lock before a possible workspace row lock.
	var storage commerceStorage
	var err error
	storage.carts, err = cartStorageActive(ctx, tx)
	if err == nil {
		storage.gateways, err = gatewayStorageActive(ctx, tx)
	}
	return storage, err
}

func readLegacyWorkspace(ctx context.Context, tx pgx.Tx, write, withBannerMedia bool) (backoffice.Workspace, error) {
	var state backoffice.Workspace
	query := "SELECT payload FROM review_workspace WHERE singleton"
	if !withBannerMedia {
		query = "SELECT payload - 'banner_assets' FROM review_workspace WHERE singleton"
	}
	if write {
		query += " FOR UPDATE"
	}
	var payload []byte
	if err := tx.QueryRow(ctx, query).Scan(&payload); err != nil {
		return state, err
	}
	err := json.Unmarshal(payload, &state)
	return state, err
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

func save(ctx context.Context, tx pgx.Tx, state backoffice.Workspace, previousMediaIDs map[string]struct{}, previousCarts cartRecords) error {
	return saveWorkspace(ctx, tx, state, previousMediaIDs, previousCarts, nil, true, nil)
}

func saveWorkspace(ctx context.Context, tx pgx.Tx, state backoffice.Workspace, previousMediaIDs map[string]struct{}, previousCarts cartRecords, before *workspaceProjections, withBannerMedia bool, sections workspaceSectionHashes) error {
	storage, err := readCommerceStorage(ctx, tx)
	if err != nil {
		return err
	}
	if storage.carts {
		if err := saveCartRecords(ctx, tx, previousCarts, state.Commerce); err != nil {
			return err
		}
	}
	backoffice.EnsureRecordNumbers(&state)
	if _, err := syncCatalogURLs(ctx, tx, &state); err != nil {
		return err
	}
	changes, err := changedWorkspaceProjections(before, state, sections == nil)
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	if changes.identity {
		queueAccessProjection(batch, state)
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
	if len(previousMediaIDs) != 0 {
		removed := make([]string, 0, len(previousMediaIDs))
		for id := range previousMediaIDs {
			removed = append(removed, id)
		}
		batch.Queue("DELETE FROM catalog_media WHERE id = ANY($1::text[])", removed)
	}
	financialState := state.Commerce
	if storage.gateways && changes.gateways {
		if err := saveGatewayRows(ctx, tx, financialState); err != nil {
			return err
		}
	}
	for _, receipt := range state.FinancePayoutReceipts {
		batch.Queue("INSERT INTO finance_payout_receipts(payment_id,data) VALUES ($1,$2)", receipt.PaymentID, receipt.Data)
	}
	state.FinancePayoutReceipts = nil
	state.Commerce = workspaceCommerceForStorage(financialState, storage)
	if !withBannerMedia && len(state.BannerAssets) > 0 {
		return fmt.Errorf("a workspace mutation requires banner media")
	}
	if sections != nil {
		changes.products, err = queueSplitWorkspace(batch, state, sections, withBannerMedia)
	} else {
		err = queueLegacyWorkspace(batch, state, withBannerMedia)
	}
	if err != nil {
		return err
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	if changes.finance {
		if err := saveCommerce(ctx, tx, financialState); err != nil {
			return err
		}
	}
	if err := savePanelOverview(ctx, tx, state); err != nil {
		return err
	}
	return savePublicCatalog(ctx, tx, state, changes.products, withBannerMedia)
}

func workspaceCommerceForStorage(c *commerce.State, storage commerceStorage) *commerce.State {
	if c == nil {
		return nil
	}
	out := *c
	if storage.carts {
		out.Carts = nil
		out.Operations = nil
		for _, op := range c.Operations {
			if !isCartOperation(op) {
				out.Operations = append(out.Operations, op)
			}
		}
	}
	if storage.gateways {
		detachGatewayRows(&out)
	}
	out.Receipts = append([]commerce.Receipt{}, c.Receipts...)
	for i := range out.Receipts {
		out.Receipts[i].Data = nil
	}
	return &out
}

func queueLegacyWorkspace(batch *pgx.Batch, state backoffice.Workspace, withBannerMedia bool) error {
	payload, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if withBannerMedia {
		batch.Queue("UPDATE review_workspace SET payload=$1::jsonb WHERE singleton AND payload IS DISTINCT FROM $1::jsonb", payload)
	} else {
		batch.Queue(`UPDATE review_workspace SET payload=
			CASE WHEN payload ? 'banner_assets' THEN jsonb_set($1::jsonb,'{banner_assets}',payload->'banner_assets')
			ELSE $1::jsonb END
			WHERE singleton AND (payload - 'banner_assets') IS DISTINCT FROM $1::jsonb`, payload)
	}
	return nil
}

func queueAccessProjection(batch *pgx.Batch, state backoffice.Workspace) {
	// Replacing changed access relations keeps revocations and removals atomic.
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
		return mutateWorkspace(ctx, tx, r.splitWorkspace, true, func(state *backoffice.Workspace) error {
			if err := apply(state); err != nil {
				return err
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
			return nil
		})
	})
}
