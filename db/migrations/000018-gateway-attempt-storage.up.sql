-- Apply only after both surfaces run code that supports the new tables.
SELECT singleton FROM review_workspace WHERE singleton FOR UPDATE;

CREATE TABLE review_gateway_attempts (
    sequence bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id text NOT NULL UNIQUE,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object')
);
CREATE TABLE review_gateway_operations (
    scope text NOT NULL,
    key text NOT NULL,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    PRIMARY KEY (scope, key)
);

CREATE TABLE review_gateway_start_failures (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    purchase_id text NOT NULL,
    at timestamptz NOT NULL DEFAULT clock_timestamp(),
    stage text NOT NULL,
    code text NOT NULL,
    request_id text NOT NULL
);
CREATE INDEX review_gateway_start_failures_order ON review_gateway_start_failures (purchase_id, id DESC);

INSERT INTO review_gateway_attempts (id, payload)
SELECT a->>'id', a
FROM review_workspace, jsonb_array_elements(coalesce(nullif(payload#>'{commerce,payment_attempts}', 'null'::jsonb), '[]'::jsonb)) WITH ORDINALITY AS e(a, position)
WHERE singleton AND a->'gateway' IS NOT NULL AND a->'gateway' != 'null'::jsonb
ORDER BY position;

INSERT INTO review_gateway_operations (scope, key, payload)
SELECT op->>'scope', op->>'key', op
FROM review_workspace, jsonb_array_elements(coalesce(nullif(payload#>'{commerce,operations}', 'null'::jsonb), '[]'::jsonb)) op
WHERE singleton AND op->>'scope' LIKE 'gateway-start:%';
