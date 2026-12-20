package postgresrepo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// MessageDeliveryDue reads the transactionally maintained deadline without loading the workspace payload.
func (r *Repository) MessageDeliveryDue(ctx context.Context, now time.Time) (bool, error) {
	var due bool
	err := r.db.QueryRow(ctx, "SELECT coalesce(next_message_at <= $1, false) FROM review_workspace WHERE singleton", now).Scan(&due)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42703" {
		// During a rolling release, keep using the message lease transaction until the deadline column exists.
		return true, nil
	}
	return due, err
}

// BaleEventConfigured reads the routing settings without fetching orders or product collections.
func (r *Repository) BaleEventConfigured(ctx context.Context, event string) (bool, error) {
	query := `SELECT payload #> '{commerce,integrations}' AS settings FROM review_workspace WHERE singleton`
	if r.splitWorkspace {
		query = `SELECT section_commerce->'integrations' AS settings FROM review_workspace_storage WHERE singleton`
	}
	var enabled bool
	err := r.db.QueryRow(ctx, `
		WITH integration AS (`+query+`)
		SELECT coalesce((
			SELECT coalesce(settings #>> '{bale,encrypted_token}', '') <> '' AND
			CASE WHEN jsonb_typeof(settings->'bale_groups') = 'array' THEN EXISTS (
				SELECT 1 FROM jsonb_array_elements(settings->'bale_groups') AS groups(g)
				WHERE g->>'enabled' = 'true' AND (g->'events') ? $1
			) ELSE settings #>> '{bale,enabled}' = 'true' AND coalesce(settings #>> '{bale,chat_id}', '') <> ''
				AND (settings #> '{bale,events}') ? $1 END
			FROM integration
		), false)`, event).Scan(&enabled)
	return enabled, err
}
