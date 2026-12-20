package postgresrepo

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type sessionStore struct{ db *pgxpool.Pool }

func (r *Repository) AuthSessions() auth.Sessions { return sessionStore{r.db} }

func (s sessionStore) Put(ctx context.Context, session identity.Session) error {
	digest := sha256.Sum256([]byte(session.Token))
	_, err := s.db.Exec(ctx, `WITH expired AS (
		DELETE FROM review_auth_sessions WHERE token_digest IN (
			SELECT token_digest FROM review_auth_sessions WHERE expires_at <= now() ORDER BY expires_at LIMIT 100
		)
	) INSERT INTO review_auth_sessions (token_digest,user_id,phone,surface,access_version,expires_at,last_activity_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (token_digest) DO UPDATE SET
		user_id=excluded.user_id, phone=excluded.phone, surface=excluded.surface,
		access_version=excluded.access_version, expires_at=excluded.expires_at, last_activity_at=excluded.last_activity_at`,
		digest[:], session.User.ID, session.User.Phone, session.User.Surface, session.User.AccessVersion, session.Expires, session.LastActivity)
	return err
}

func (s sessionStore) Get(ctx context.Context, token string) (identity.Session, error) {
	digest := sha256.Sum256([]byte(token))
	session := identity.Session{Token: token}
	err := s.db.QueryRow(ctx, `SELECT user_id,phone,surface,access_version,expires_at,last_activity_at
		FROM review_auth_sessions WHERE token_digest=$1`, digest[:]).Scan(
		&session.User.ID, &session.User.Phone, &session.User.Surface, &session.User.AccessVersion, &session.Expires, &session.LastActivity)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Session{}, identity.ErrSessionNotFound
	}
	return session, err
}

func (s sessionStore) Delete(ctx context.Context, token string) error {
	digest := sha256.Sum256([]byte(token))
	_, err := s.db.Exec(ctx, `DELETE FROM review_auth_sessions WHERE token_digest=$1`, digest[:])
	return err
}
