UPDATE review_workspace SET payload = jsonb_set(payload, '{commerce}',
    COALESCE(NULLIF(payload->'commerce', 'null'), '{}') || jsonb_build_object(
        'carts', (SELECT COALESCE(jsonb_agg(payload ORDER BY id), '[]') FROM review_cart_records),
        'operations', COALESCE(NULLIF(payload#>'{commerce,operations}', 'null'), '[]') ||
            (SELECT COALESCE(jsonb_agg(payload ORDER BY scope, key), '[]') FROM review_cart_operations)
    ))
WHERE jsonb_typeof(payload->'commerce') = 'object'
   OR EXISTS (SELECT 1 FROM review_cart_records) OR EXISTS (SELECT 1 FROM review_cart_operations);

DROP INDEX catalog_public_products_cart_offers;
DROP TABLE review_cart_operations;
DROP TABLE review_cart_records;
