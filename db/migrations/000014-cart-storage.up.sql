CREATE TABLE review_cart_records (
    id text PRIMARY KEY,
    payload jsonb NOT NULL,
    user_id text GENERATED ALWAYS AS (NULLIF(payload->>'user_id', '')) STORED,
    guest_hash text GENERATED ALWAYS AS (NULLIF(payload->>'guest_hash', '')) STORED,
    merged_into text GENERATED ALWAYS AS (NULLIF(payload->>'merged_into', '')) STORED
);
CREATE INDEX review_cart_records_user ON review_cart_records(user_id) WHERE merged_into IS NULL;
CREATE INDEX review_cart_records_guest ON review_cart_records(guest_hash);

CREATE TABLE review_cart_operations (
    scope text NOT NULL,
    key text NOT NULL,
    payload jsonb NOT NULL,
    PRIMARY KEY (scope, key)
);

INSERT INTO review_cart_records(id, payload)
SELECT item->>'id', item FROM review_workspace,
LATERAL jsonb_array_elements(COALESCE(NULLIF(payload#>'{commerce,carts}', 'null'), '[]')) item;

INSERT INTO review_cart_operations(scope, key, payload)
SELECT item->>'scope', item->>'key', item FROM review_workspace,
LATERAL jsonb_array_elements(COALESCE(NULLIF(payload#>'{commerce,operations}', 'null'), '[]')) item
WHERE item->>'scope' LIKE 'cart:%' OR item->>'scope' LIKE 'cart-merge:%';

UPDATE review_workspace SET payload = jsonb_set(payload, '{commerce}',
    ((payload->'commerce') - 'carts') || jsonb_build_object('operations', (
        SELECT COALESCE(jsonb_agg(item ORDER BY ordinality), '[]')
        FROM jsonb_array_elements(COALESCE(NULLIF(payload#>'{commerce,operations}', 'null'), '[]')) WITH ORDINALITY AS op(item, ordinality)
        WHERE item->>'scope' NOT LIKE 'cart:%' AND item->>'scope' NOT LIKE 'cart-merge:%'
    )))
WHERE jsonb_typeof(payload->'commerce') = 'object';

CREATE INDEX catalog_public_products_cart_offers ON catalog_public_products USING gin ((payload->'offers') jsonb_path_ops);
