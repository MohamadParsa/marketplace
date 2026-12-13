CREATE TABLE catalog_gold_pricing (
    singleton boolean PRIMARY KEY CHECK (singleton),
    revision bigint NOT NULL DEFAULT 0,
    expiries timestamptz[] NOT NULL DEFAULT '{}',
    public_payload jsonb NOT NULL DEFAULT '{}',
    payload jsonb NOT NULL DEFAULT '{}'
);

INSERT INTO catalog_gold_pricing(singleton) VALUES (true);
