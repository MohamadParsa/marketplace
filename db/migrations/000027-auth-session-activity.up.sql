ALTER TABLE review_auth_sessions
    ADD COLUMN last_activity_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX review_auth_sessions_activity ON review_auth_sessions(last_activity_at);
