package postgresrepo

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/jackc/pgx/v5"
)

const alertColumns = "a.id,a.user_id,a.product_id,a.variant_id,a.email,a.consent,a.version,a.stock,a.discount,a.cheaper,a.baseline_price,a.observed_discount,a.next_check"

func scanAlert(row pgx.Row) (backoffice.ProductAlert, error) {
	var a backoffice.ProductAlert
	err := row.Scan(&a.ID, &a.UserID, &a.ProductID, &a.VariantID, &a.Email, &a.Consent, &a.Version,
		&a.Choices.Stock, &a.Choices.Discount, &a.Choices.Cheaper, &a.BaselinePrice, &a.ObservedDiscount, &a.NextCheck)
	return a, err
}

func (r *Repository) ReadProductAlert(ctx context.Context, user, id string) (backoffice.ProductAlert, backoffice.ProductAlertContact, error) {
	var contact backoffice.ProductAlertContact
	a, err := scanAlert(r.db.QueryRow(ctx, "SELECT "+alertColumns+" FROM catalog_product_alerts a WHERE id=$1 AND user_id=$2", id, user))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return a, contact, err
	}
	err = r.db.QueryRow(ctx, "SELECT email,verified FROM catalog_alert_contacts WHERE user_id=$1", user).Scan(&contact.Email, &contact.Verified)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return a, contact, err
}

func saveAlertEmail(ctx context.Context, tx pgx.Tx, m backoffice.ProductAlertEmail, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO catalog_alert_emails
		(id,user_id,email,alert_id,consent,challenge,subject,body,created_at,due_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9) ON CONFLICT (id) DO NOTHING`,
		m.ID, m.UserID, m.Email, m.AlertID, m.Consent, m.Challenge, m.Subject, m.Body, now)
	return err
}

func (r *Repository) SaveProductAlert(ctx context.Context, a backoffice.ProductAlert, contact backoffice.ProductAlertContact, m backoffice.ProductAlertEmail, now time.Time) (bool, error) {
	verified := false
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('cherriva-product-alert:'||$1,0))", a.UserID); err != nil {
			return err
		}
		var email string
		var active bool
		err := tx.QueryRow(ctx, "SELECT coalesce(lower(btrim(email)),''),active FROM review_users WHERE id=$1", a.UserID).Scan(&email, &active)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!active || email != a.Email)) {
			return backoffice.ErrForbidden
		}
		if err != nil {
			return err
		}
		var existing backoffice.ProductAlertContact
		err = tx.QueryRow(ctx, `SELECT email,verified,challenge,expires_at FROM catalog_alert_contacts WHERE user_id=$1`, a.UserID).
			Scan(&existing.Email, &existing.Verified, &existing.Challenge, &existing.ExpiresAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		verified = existing.Email == a.Email && existing.Verified
		if !a.Choices.Any() {
			_, err = tx.Exec(ctx, `UPDATE catalog_product_alerts SET stock=false, discount=false, cheaper=false,
				consent=$2, version=version+1 WHERE id=$1 AND user_id=$3`, a.ID, a.Consent, a.UserID)
			return err
		}
		var subscriptions int
		err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM catalog_product_alerts
			WHERE user_id=$1 AND id<>$2 AND (stock OR discount OR cheaper)`, a.UserID, a.ID).Scan(&subscriptions)
		if err != nil {
			return err
		}
		if subscriptions >= 50 {
			return backoffice.ErrProductEmailRateLimited
		}
		if !verified {
			var sent int
			var latest *time.Time
			err = tx.QueryRow(ctx, `SELECT COUNT(*),max(created_at) FROM catalog_alert_emails
				WHERE user_id=$1 AND challenge<>'' AND created_at>=$2`, a.UserID, now.Add(-24*time.Hour)).Scan(&sent, &latest)
			if err != nil {
				return err
			}
			alreadyPending := existing.Email == a.Email && existing.Challenge != "" && existing.ExpiresAt.After(now)
			tooSoon := latest != nil && latest.After(now.Add(-time.Minute))
			if sent >= 8 || tooSoon {
				if !alreadyPending {
					return backoffice.ErrProductEmailRateLimited
				}
			} else {
				if _, err = tx.Exec(ctx, `INSERT INTO catalog_alert_contacts (user_id,email,challenge,expires_at)
					VALUES ($1,$2,$3,$4) ON CONFLICT(user_id) DO UPDATE SET
					email=excluded.email, verified=false, challenge=excluded.challenge, expires_at=excluded.expires_at`,
					a.UserID, contact.Email, contact.Challenge, contact.ExpiresAt); err != nil {
					return err
				}
				if err = saveAlertEmail(ctx, tx, m, now); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO catalog_product_alerts
			(id,user_id,product_id,variant_id,email,consent,stock,discount,cheaper,baseline_price,observed_discount,next_check)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT(id) DO UPDATE SET email=excluded.email, consent=excluded.consent, version=catalog_product_alerts.version+1,
			stock=excluded.stock, discount=excluded.discount, cheaper=excluded.cheaper,
			baseline_price=excluded.baseline_price, observed_discount=excluded.observed_discount, next_check=excluded.next_check`,
			a.ID, a.UserID, a.ProductID, a.VariantID, a.Email, a.Consent, a.Choices.Stock, a.Choices.Discount, a.Choices.Cheaper,
			a.BaselinePrice, a.ObservedDiscount, a.NextCheck)
		return err
	})
	return verified, err
}

func (r *Repository) ConfirmProductAlertEmail(ctx context.Context, hash string, now time.Time) error {
	row, err := r.db.Exec(ctx, `UPDATE catalog_alert_contacts c SET verified=true,challenge=''
		FROM review_users u WHERE c.user_id=u.id AND u.active AND lower(btrim(u.email))=c.email AND
		c.challenge=$1 AND c.expires_at>$2 AND NOT c.verified`, hash, now)
	if err == nil && row.RowsAffected() != 1 {
		return backoffice.ErrNotFound
	}
	return err
}

func (r *Repository) DueProductAlerts(ctx context.Context, now time.Time, limit int) ([]backoffice.ProductAlert, error) {
	rows, err := r.db.Query(ctx, "SELECT "+alertColumns+` FROM catalog_product_alerts a
		JOIN catalog_alert_contacts c ON c.user_id=a.user_id AND c.email=a.email AND c.verified
		JOIN review_users u ON u.id=a.user_id AND u.active AND lower(btrim(u.email))=a.email
		WHERE (a.stock OR a.discount OR a.cheaper) AND a.next_check<=$1 ORDER BY a.next_check,a.id LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []backoffice.ProductAlert
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repository) ObserveProductAlert(ctx context.Context, a backoffice.ProductAlert, m backoffice.ProductAlertEmail, now time.Time) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		row, err := tx.Exec(ctx, `UPDATE catalog_product_alerts SET stock=$3, discount=$4, cheaper=$5,
			observed_discount=$6, next_check=$7, version=version+1 WHERE id=$1 AND version=$2 AND next_check<=$8`,
			a.ID, a.Version, a.Choices.Stock, a.Choices.Discount, a.Choices.Cheaper, a.ObservedDiscount, a.NextCheck, now)
		if err != nil || row.RowsAffected() == 0 || m.ID == "" {
			return err
		}
		return saveAlertEmail(ctx, tx, m, now)
	})
}

const eligibleProductAlertEmail = `EXISTS (
		SELECT 1 FROM review_users u JOIN catalog_alert_contacts c ON c.user_id=u.id
		LEFT JOIN catalog_product_alerts a ON a.id=m.alert_id AND a.user_id=u.id
		WHERE u.id=m.user_id AND u.active AND lower(btrim(u.email))=m.email AND c.email=m.email AND
		((m.challenge<>'' AND m.challenge=c.challenge AND c.expires_at>$1 AND NOT c.verified AND EXISTS (
			SELECT 1 FROM catalog_product_alerts pending WHERE pending.user_id=m.user_id AND pending.email=m.email
			AND (pending.stock OR pending.discount OR pending.cheaper)
		)) OR (m.challenge='' AND c.verified AND a.email=m.email AND a.consent=m.consent))
	)`

func (r *Repository) ClaimProductAlertEmail(ctx context.Context, now time.Time) (*backoffice.ProductAlertEmail, error) {
	var m backoffice.ProductAlertEmail
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE catalog_alert_emails SET status='unknown',body='',lease_until=NULL,
			history=history||jsonb_build_array(jsonb_build_object('at',$1::timestamptz,'outcome','unknown'))
			WHERE status='sending' AND lease_until<=$1`, now); err != nil {
			return err
		}
		// Expired challenges, revoked email addresses and replaced/cancelled consents must not be sent.
		if _, err := tx.Exec(ctx, `UPDATE catalog_alert_emails m SET status='cancelled',body=''
			WHERE status='pending' AND due_at<=$1 AND NOT `+eligibleProductAlertEmail, now); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `WITH next AS (
			SELECT m.id FROM catalog_alert_emails m WHERE m.status='pending' AND m.due_at<=$1 AND `+eligibleProductAlertEmail+`
			ORDER BY m.due_at,m.id LIMIT 1 FOR UPDATE OF m SKIP LOCKED
			) UPDATE catalog_alert_emails m SET status='sending',lease_until=$2,attempts=m.attempts+1
			FROM next WHERE m.id=next.id
			RETURNING m.id,m.user_id,m.email,m.alert_id,m.consent,m.challenge,m.subject,m.body,m.attempts`,
			now, now.Add(90*time.Second)).Scan(&m.ID, &m.UserID, &m.Email, &m.AlertID, &m.Consent, &m.Challenge, &m.Subject, &m.Body, &m.Attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil || m.ID == "" {
		return nil, err
	}
	return &m, nil
}

func (r *Repository) FinishProductAlertEmail(ctx context.Context, m backoffice.ProductAlertEmail, status string, now time.Time) error {
	due := now
	switch status {
	case "retry":
		status = "failed"
		if m.Attempt < 4 {
			status = "pending"
			due = now.Add(time.Minute * time.Duration(1<<(m.Attempt-1)))
		}
	case "accepted", "unknown", "failed":
	default:
		status = "unknown"
	}
	_, err := r.db.Exec(ctx, `UPDATE catalog_alert_emails SET status=$3,due_at=$4,lease_until=NULL,
		body=CASE WHEN $3='pending' THEN body ELSE '' END,
		history=history||jsonb_build_array(jsonb_build_object('at',$5::timestamptz,'outcome',$6::text))
		WHERE id=$1 AND attempts=$2 AND status='sending'`,
		m.ID, m.Attempt, status, due, now, mapAlertHistory(status))
	return err
}

func mapAlertHistory(status string) string {
	if status == "pending" {
		return "retry"
	}
	return status
}

func (r *Repository) ProductAlertMessageViews(ctx context.Context) ([]backoffice.MessageView, error) {
	// During rolling deploy an older database may not yet have the alert tables.
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT to_regclass('catalog_alert_emails') IS NOT NULL").Scan(&exists); err != nil || !exists {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `SELECT id, CASE WHEN challenge='' THEN 'product.alert' ELSE 'product.email-verification' END,
		status,attempts,due_at,history FROM catalog_alert_emails ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []backoffice.MessageView{}
	for rows.Next() {
		v := backoffice.MessageView{Channel: "email", History: []commerce.MessageAttempt{}}
		if err := rows.Scan(&v.ID, &v.Event, &v.Status, &v.Attempts, &v.DueAt, &v.History); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].DueAt.After(result[j].DueAt) })
	return result, rows.Err()
}
