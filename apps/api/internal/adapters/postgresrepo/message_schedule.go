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
