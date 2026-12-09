-- Preserve attempts and idempotency before reverting to a legacy server.
SELECT singleton FROM review_workspace WHERE singleton FOR UPDATE;
UPDATE review_workspace SET payload = jsonb_set(payload, '{commerce}',
    (payload->'commerce') || jsonb_build_object(
        'payment_attempts', coalesce((
            SELECT jsonb_agg(a ORDER BY ord)
            FROM jsonb_array_elements(coalesce(nullif(payload#>'{commerce,payment_attempts}', 'null'::jsonb), '[]'::jsonb)) WITH ORDINALITY AS e(a, ord)
            WHERE a->'gateway' IS NULL OR a->'gateway' = 'null'::jsonb
        ), '[]'::jsonb) || coalesce((SELECT jsonb_agg(g.payload ORDER BY sequence) FROM review_gateway_attempts g), '[]'::jsonb),
        'operations', coalesce((
            SELECT jsonb_agg(op ORDER BY ord)
            FROM jsonb_array_elements(coalesce(nullif(payload#>'{commerce,operations}', 'null'::jsonb), '[]'::jsonb)) WITH ORDINALITY AS e(op, ord)
            WHERE op->>'scope' NOT LIKE 'gateway-start:%'
        ), '[]'::jsonb) || coalesce((SELECT jsonb_agg(g.payload ORDER BY scope,key) FROM review_gateway_operations g), '[]'::jsonb)
    )) WHERE singleton AND jsonb_typeof(payload->'commerce')='object';
DROP TABLE review_gateway_start_failures, review_gateway_operations, review_gateway_attempts;
