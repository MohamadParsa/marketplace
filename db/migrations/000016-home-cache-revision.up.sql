CREATE TABLE catalog_public_home_cache (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    revision bigint NOT NULL DEFAULT 0 CHECK (revision >= 0)
);

INSERT INTO catalog_public_home_cache (singleton) VALUES (true);

CREATE TABLE catalog_public_home_cache_events (
    request_id text PRIMARY KEY,
    actor_id text NOT NULL,
    revision bigint NOT NULL UNIQUE,
    refreshed_at timestamptz NOT NULL
);
