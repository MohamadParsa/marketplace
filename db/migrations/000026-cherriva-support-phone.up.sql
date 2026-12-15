-- Initialize the public business contact for existing installations.
WITH configured AS (
    UPDATE review_workspace_storage
    SET section_commerce = jsonb_set(section_commerce, '{settings}',
        (section_commerce->'settings') || jsonb_build_object(
            'business', coalesce(nullif(section_commerce#>'{settings,business}', 'null'::jsonb), '{}'::jsonb)
                || jsonb_build_object('support_phone', '09040946182'),
            'version', coalesce((section_commerce#>>'{settings,version}')::integer, 0) + 1
        ))
    WHERE singleton
      AND jsonb_typeof(section_commerce->'settings') = 'object'
      AND coalesce(btrim(section_commerce#>>'{settings,business,support_phone}'), '') = ''
    RETURNING section_commerce#>'{settings,business,support_phone}' AS phone
), publication AS (
    SELECT jsonb_set(c.payload, '{public_business,support_phone}', configured.phone) AS payload,
           configured.phone
    FROM catalog_public_state c CROSS JOIN configured
    WHERE c.singleton AND jsonb_typeof(c.payload->'public_business') = 'object'
)
UPDATE catalog_public_state c
SET payload = publication.payload,
    full_payload = jsonb_set(c.full_payload, '{public_business,support_phone}', publication.phone),
    dependency_hash = encode(sha256(convert_to(publication.payload::text, 'UTF8')), 'hex'),
    dependency_revision = c.dependency_revision + 1,
    generation = c.generation + 1
FROM publication
WHERE c.singleton;
