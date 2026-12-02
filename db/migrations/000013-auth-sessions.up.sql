CREATE TABLE review_auth_sessions (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    user_id text NOT NULL REFERENCES review_users(id) ON DELETE CASCADE,
    phone text NOT NULL,
    surface text NOT NULL CHECK (surface IN ('storefront', 'backoffice', 'seller')),
    access_version integer NOT NULL CHECK (access_version >= 0),
    expires_at timestamptz NOT NULL
);
CREATE INDEX review_auth_sessions_expiration ON review_auth_sessions(expires_at);
