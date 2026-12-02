package postgresrepo

import (
	"context"
	"errors"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) ReviseHomeCache(ctx context.Context, actor identity.User, key string, at time.Time) (int64, error) {
	var revision int64
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var active bool
		var role identity.Role
		var version int
		err := tx.QueryRow(ctx, "SELECT active,base_role,access_version FROM review_users WHERE id=$1 FOR SHARE", actor.ID).Scan(&active, &role, &version)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!active || role != identity.RoleSuperAdmin || version != actor.AccessVersion)) {
			return backoffice.ErrForbidden
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT revision FROM catalog_public_home_cache WHERE singleton FOR UPDATE").Scan(&revision); err != nil {
			return err
		}
		var existingActor string
		var existingRevision int64
		err = tx.QueryRow(ctx, "SELECT actor_id, revision FROM catalog_public_home_cache_events WHERE request_id=$1", key).Scan(&existingActor, &existingRevision)
		if err == nil {
			if actor.ID != existingActor {
				return backoffice.ErrConflict
			}
			revision = existingRevision
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		revision++
		if _, err := tx.Exec(ctx, "UPDATE catalog_public_home_cache SET revision=$1 WHERE singleton", revision); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO catalog_public_home_cache_events(request_id, actor_id, revision, refreshed_at) VALUES ($1,$2,$3,$4)", key, actor.ID, revision, at)
		return err
	})
	return revision, err
}
