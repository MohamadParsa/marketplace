package postgresrepo

import (
	"context"
	"time"
)

// MessageDeliveryDue reads the transactionally maintained deadline without loading the workspace payload.
func (r *Repository) MessageDeliveryDue(ctx context.Context, now time.Time) (bool, error) {
	var due bool
	err := r.db.QueryRow(ctx, "SELECT coalesce(next_message_at <= $1, false) FROM review_workspace WHERE singleton", now).Scan(&due)
	return due, err
}
