-- Split the existing imported coin leaf without changing product or offer identity.
CREATE FUNCTION pg_temp.reclassify_official_coins(products jsonb, versions jsonb)
RETURNS jsonb LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT coalesce(jsonb_agg(
        CASE WHEN versions ? (product->>'id')
            THEN product || jsonb_build_object(
                'category_id', 'official-gold-coins', 'version', versions->(product->>'id'))
            ELSE product END
        ORDER BY position), '[]'::jsonb)
    FROM jsonb_array_elements(products) WITH ORDINALITY AS rows(product, position);
$$;

CREATE FUNCTION pg_temp.extend_coin_category_lists(policy jsonb, keys text[])
RETURNS jsonb LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE
    key text;
BEGIN
    FOREACH key IN ARRAY keys LOOP
        IF (policy->key) ? 'gsp-cat-828' AND NOT ((policy->key) ? 'official-gold-coins') THEN
            policy := jsonb_set(policy, ARRAY[key], (policy->key) || '"official-gold-coins"'::jsonb);
        END IF;
    END LOOP;
    RETURN policy;
END;
$$;

CREATE FUNCTION pg_temp.extend_coin_category_policies(snapshot jsonb, path text[], keys text[])
RETURNS jsonb LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE WHEN jsonb_typeof(snapshot #> path) = 'array' THEN jsonb_set(snapshot, path, (
        SELECT coalesce(jsonb_agg(pg_temp.extend_coin_category_lists(policy, keys) ORDER BY position), '[]'::jsonb)
        FROM jsonb_array_elements(snapshot #> path) WITH ORDINALITY AS rows(policy, position)
    )) ELSE snapshot END;
$$;

CREATE FUNCTION pg_temp.extend_coin_store_policies(snapshot jsonb)
RETURNS jsonb LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE WHEN jsonb_typeof(snapshot->'stores') = 'array' THEN jsonb_set(snapshot, '{stores}', (
        SELECT coalesce(jsonb_agg(
            CASE WHEN jsonb_typeof(store->'eligibility') = 'object'
                THEN jsonb_set(store, '{eligibility}', pg_temp.extend_coin_category_lists(
                    store->'eligibility', ARRAY['allowed_categories','denied_categories']))
                ELSE store END
            ORDER BY position), '[]'::jsonb)
        FROM jsonb_array_elements(snapshot->'stores') WITH ORDINALITY AS rows(store, position)
    )) ELSE snapshot END;
$$;

CREATE FUNCTION pg_temp.extend_coin_markup(snapshot jsonb, path text[])
RETURNS jsonb LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE WHEN jsonb_typeof(snapshot #> path) = 'array' THEN jsonb_set(
        snapshot, path, (snapshot #> path) || (
            SELECT coalesce(jsonb_agg(rule || '{"category_id":"official-gold-coins"}'::jsonb ORDER BY position), '[]'::jsonb)
            FROM jsonb_array_elements(snapshot #> path) WITH ORDINALITY AS rules(rule, position)
            WHERE rule->>'category_id' = 'gsp-cat-828'
            AND NOT EXISTS (
                SELECT FROM jsonb_array_elements(snapshot #> path) AS other
                WHERE other->>'category_id' = 'official-gold-coins'
                AND other->>'method_id' = rule->>'method_id'
            )
        )
    ) ELSE snapshot END;
$$;

CREATE FUNCTION pg_temp.update_public_coin_catalog(snapshot jsonb, categories jsonb, versions jsonb)
RETURNS jsonb LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT pg_temp.extend_coin_markup(pg_temp.extend_coin_store_policies(
        pg_temp.extend_coin_category_policies(
            jsonb_set(
                CASE WHEN jsonb_typeof(snapshot->'products') = 'array' THEN jsonb_set(
                    snapshot, '{products}', pg_temp.reclassify_official_coins(snapshot->'products', versions)
                ) ELSE snapshot END,
                '{categories}', categories
            ), '{sales_payments}', ARRAY['allowed_categories','excluded_categories']
        )), '{sales,overrides}');
$$;

DO $$
DECLARE
    workspace jsonb;
    categories jsonb;
    source_category jsonb;
    official_category jsonb;
    versions jsonb;
    new_shared jsonb;
    new_full jsonb;
BEGIN
    SELECT payload INTO workspace FROM review_workspace WHERE singleton FOR UPDATE;
    SELECT item INTO source_category FROM jsonb_array_elements(workspace->'categories') AS item
        WHERE item->>'id' = 'gsp-cat-828' AND item->>'parent_id' = 'gsp-cat-884';
    IF source_category IS NULL THEN
        RETURN;
    END IF;

    categories := workspace->'categories';
    SELECT item INTO official_category FROM jsonb_array_elements(categories) AS item
        WHERE item->>'id' = 'official-gold-coins';
    IF EXISTS (
        SELECT FROM jsonb_array_elements(categories) AS item
        WHERE item->>'slug' = 'official-gold-coins' AND item->>'id' <> 'official-gold-coins'
    ) OR EXISTS (
        SELECT FROM catalog_category_urls
        WHERE token = 'official-gold-coins' AND category_id <> 'official-gold-coins'
    ) OR (official_category IS NOT NULL AND (
        official_category->>'parent_id' IS DISTINCT FROM 'gsp-cat-884'
        OR official_category->>'slug' IS DISTINCT FROM 'official-gold-coins'
    )) THEN
        RAISE EXCEPTION 'Official gold coin category id or slug conflicts with existing catalog data';
    END IF;

    SELECT coalesce(jsonb_object_agg(product->>'id', coalesce((product->>'version')::integer, 0) + 1), '{}'::jsonb)
        INTO versions
    FROM jsonb_array_elements(workspace->'products') AS product
    CROSS JOIN LATERAL (
        SELECT regexp_replace(translate(product->>'name', 'كي‌', 'کی '), '[[:space:]]+', ' ', 'g') AS name
    ) AS normalized
    WHERE product->>'category_id' = 'gsp-cat-828'
      AND normalized.name ~ '(بهار آزادی|بانکی|امامی)'
      AND normalized.name !~ '(پارسیان|الیزابت)'
      AND EXISTS (
        SELECT FROM jsonb_array_elements(
            CASE WHEN jsonb_typeof(product->'attributes') = 'array' THEN product->'attributes' ELSE '[]'::jsonb END
        ) AS attribute
        WHERE attribute->>'attribute_id' = 'gsp-spec-328'
          AND btrim(regexp_replace(translate(attribute->>'value', 'كي‌', 'کی '), '[[:space:]]+', ' ', 'g'))
              IN ('ربع سکه', 'نیم سکه', 'تمام سکه', 'سکه ربع', 'سکه نیم', 'سکه تمام')
      );

    INSERT INTO catalog_category_urls (token, category_id)
    VALUES ('official-gold-coins', 'official-gold-coins') ON CONFLICT (token) DO NOTHING;
    IF official_category IS NOT NULL AND versions = '{}'::jsonb THEN
        RETURN;
    END IF;
    IF official_category IS NULL THEN
        official_category := source_category || jsonb_build_object(
            'id', 'official-gold-coins',
            'slug', 'official-gold-coins',
            'name', 'سکه‌های رسمی',
            'english_name', 'Official Gold Coins',
            'description', 'سکه‌های بانکی ربع، نیم و تمام بهار آزادی.',
            'seo', jsonb_build_object('meta_title', 'سکه‌های رسمی | چریوا',
                'meta_keywords', '', 'meta_description', 'سکه‌های بانکی ربع، نیم و تمام بهار آزادی در چریوا.'),
            'version', 1);
        categories := categories || official_category;
    END IF;

    -- Extend exact category restrictions alongside the move, leaving historical quotes and orders intact.
    workspace := pg_temp.extend_coin_store_policies(workspace);
    workspace := pg_temp.extend_coin_category_policies(workspace,
        '{commerce,settings,methods}', ARRAY['allowed_categories','excluded_categories']);
    workspace := pg_temp.extend_coin_category_policies(workspace,
        '{commerce,settings,shipping}', ARRAY['allowed_categories','denied_categories']);
    workspace := pg_temp.extend_coin_category_policies(workspace, '{commerce,coupons}', ARRAY['categories']);
    workspace := pg_temp.extend_coin_markup(workspace, '{commerce,sales,overrides}');
    workspace := jsonb_set(workspace, '{categories}', categories);
    IF jsonb_typeof(workspace->'products') = 'array' THEN
        workspace := jsonb_set(workspace, '{products}', pg_temp.reclassify_official_coins(workspace->'products', versions));
    END IF;
    UPDATE review_workspace SET payload = workspace WHERE singleton;

    WITH reclassified AS (
        SELECT id, jsonb_set(payload, '{products}', pg_temp.reclassify_official_coins(payload->'products', versions)) AS updated
        FROM catalog_public_products WHERE versions ? id
    )
    UPDATE catalog_public_products AS product
    SET payload = reclassified.updated, fingerprint = encode(sha256(convert_to(reclassified.updated::text, 'UTF8')), 'hex'),
        revision = nextval('catalog_public_revision_seq')
    FROM reclassified WHERE product.id = reclassified.id AND product.payload IS DISTINCT FROM reclassified.updated;

    SELECT pg_temp.update_public_coin_catalog(payload, categories, versions),
           pg_temp.update_public_coin_catalog(full_payload, categories, versions)
      INTO new_shared, new_full FROM catalog_public_state WHERE singleton;
    UPDATE catalog_public_state SET payload = new_shared, full_payload = new_full,
        dependency_hash = encode(sha256(convert_to(new_shared::text, 'UTF8')), 'hex'),
        generation = generation + 1, dependency_revision = dependency_revision + 1
        WHERE singleton;
    UPDATE review_panel_overview SET payload = jsonb_set(
        pg_temp.extend_coin_store_policies(payload), '{categories}', categories) WHERE singleton;
    UPDATE catalog_public_home_cache SET revision = revision + 1 WHERE singleton;
END;
$$;

DROP FUNCTION pg_temp.update_public_coin_catalog(jsonb, jsonb, jsonb);
DROP FUNCTION pg_temp.extend_coin_markup(jsonb, text[]);
DROP FUNCTION pg_temp.extend_coin_store_policies(jsonb);
DROP FUNCTION pg_temp.extend_coin_category_policies(jsonb, text[], text[]);
DROP FUNCTION pg_temp.extend_coin_category_lists(jsonb, text[]);
DROP FUNCTION pg_temp.reclassify_official_coins(jsonb, jsonb);
