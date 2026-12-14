-- Preserve the existing transaction lock while giving independent TOAST
-- storage to the large collections. The compatibility view lets existing
-- application instances and administrative scripts run during rollout.
ALTER TABLE review_workspace RENAME TO review_workspace_storage;

ALTER TABLE review_workspace_storage
    ADD COLUMN section_categories jsonb,
    ADD COLUMN section_brands jsonb,
    ADD COLUMN section_attributes jsonb,
    ADD COLUMN section_products jsonb,
    ADD COLUMN section_variants jsonb,
    ADD COLUMN section_offers jsonb,
    ADD COLUMN section_banner_assets jsonb,
    ADD COLUMN section_record_numbers jsonb,
    ADD COLUMN section_audit jsonb,
    ADD COLUMN section_commerce jsonb,
    ADD COLUMN section_orders jsonb,
    ADD COLUMN section_offer_revisions jsonb,
    ADD COLUMN section_recently_viewed jsonb,
    ADD COLUMN section_wishlist jsonb,
    ADD COLUMN section_procurement jsonb;

DROP TRIGGER review_workspace_message_due_at_trigger ON review_workspace_storage;

UPDATE review_workspace_storage SET
    section_categories = payload->'categories',
    section_brands = payload->'brands',
    section_attributes = payload->'attributes',
    section_products = payload->'products',
    section_variants = payload->'variants',
    section_offers = payload->'offers',
    section_banner_assets = payload->'banner_assets',
    section_record_numbers = payload->'record_numbers',
    section_audit = payload->'audit',
    section_commerce = payload->'commerce',
    section_orders = payload->'orders',
    section_offer_revisions = payload->'offer_revisions',
    section_recently_viewed = payload->'recently_viewed',
    section_wishlist = payload->'wishlist',
    section_procurement = payload->'procurement',
    payload = payload - ARRAY['categories', 'brands', 'attributes', 'products', 'variants', 'offers', 'banner_assets', 'record_numbers', 'audit', 'commerce', 'orders', 'offer_revisions', 'recently_viewed', 'wishlist', 'procurement']::text[];

CREATE VIEW review_workspace AS
SELECT singleton,
       payload
        || CASE WHEN section_categories IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('categories', section_categories) END
        || CASE WHEN section_brands IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('brands', section_brands) END
        || CASE WHEN section_attributes IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('attributes', section_attributes) END
        || CASE WHEN section_products IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('products', section_products) END
        || CASE WHEN section_variants IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('variants', section_variants) END
        || CASE WHEN section_offers IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('offers', section_offers) END
        || CASE WHEN section_banner_assets IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('banner_assets', section_banner_assets) END
        || CASE WHEN section_record_numbers IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('record_numbers', section_record_numbers) END
        || CASE WHEN section_audit IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('audit', section_audit) END
        || CASE WHEN section_commerce IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('commerce', section_commerce) END
        || CASE WHEN section_orders IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('orders', section_orders) END
        || CASE WHEN section_offer_revisions IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('offer_revisions', section_offer_revisions) END
        || CASE WHEN section_recently_viewed IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('recently_viewed', section_recently_viewed) END
        || CASE WHEN section_wishlist IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('wishlist', section_wishlist) END
        || CASE WHEN section_procurement IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('procurement', section_procurement) END
       AS payload,
       data_origin, next_message_at
FROM review_workspace_storage;

CREATE FUNCTION review_workspace_compat_write() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO review_workspace_storage(singleton, payload, data_origin, section_categories, section_brands, section_attributes, section_products, section_variants, section_offers, section_banner_assets, section_record_numbers, section_audit, section_commerce, section_orders, section_offer_revisions, section_recently_viewed, section_wishlist, section_procurement)
        VALUES (NEW.singleton, NEW.payload - ARRAY['categories', 'brands', 'attributes', 'products', 'variants', 'offers', 'banner_assets', 'record_numbers', 'audit', 'commerce', 'orders', 'offer_revisions', 'recently_viewed', 'wishlist', 'procurement']::text[], coalesce(NEW.data_origin, 'review'),
                NEW.payload->'categories',
                NEW.payload->'brands',
                NEW.payload->'attributes',
                NEW.payload->'products',
                NEW.payload->'variants',
                NEW.payload->'offers',
                NEW.payload->'banner_assets',
                NEW.payload->'record_numbers',
                NEW.payload->'audit',
                NEW.payload->'commerce',
                NEW.payload->'orders',
                NEW.payload->'offer_revisions',
                NEW.payload->'recently_viewed',
                NEW.payload->'wishlist',
                NEW.payload->'procurement')
        ON CONFLICT DO NOTHING;
        IF NOT FOUND THEN
            RETURN NULL;
        END IF;
        RETURN NEW;
    ELSIF TG_OP = 'DELETE' THEN
        DELETE FROM review_workspace_storage WHERE singleton = OLD.singleton;
        RETURN OLD;
    END IF;

    UPDATE review_workspace_storage SET
            singleton = NEW.singleton,
            data_origin = NEW.data_origin,
            next_message_at = NEW.next_message_at,
            payload = CASE WHEN payload IS NOT DISTINCT FROM (NEW.payload - ARRAY['categories', 'brands', 'attributes', 'products', 'variants', 'offers', 'banner_assets', 'record_numbers', 'audit', 'commerce', 'orders', 'offer_revisions', 'recently_viewed', 'wishlist', 'procurement']::text[])
                THEN payload ELSE NEW.payload - ARRAY['categories', 'brands', 'attributes', 'products', 'variants', 'offers', 'banner_assets', 'record_numbers', 'audit', 'commerce', 'orders', 'offer_revisions', 'recently_viewed', 'wishlist', 'procurement']::text[] END,
            section_categories = CASE WHEN section_categories IS NOT DISTINCT FROM NEW.payload->'categories'
                THEN section_categories ELSE NEW.payload->'categories' END,
            section_brands = CASE WHEN section_brands IS NOT DISTINCT FROM NEW.payload->'brands'
                THEN section_brands ELSE NEW.payload->'brands' END,
            section_attributes = CASE WHEN section_attributes IS NOT DISTINCT FROM NEW.payload->'attributes'
                THEN section_attributes ELSE NEW.payload->'attributes' END,
            section_products = CASE WHEN section_products IS NOT DISTINCT FROM NEW.payload->'products'
                THEN section_products ELSE NEW.payload->'products' END,
            section_variants = CASE WHEN section_variants IS NOT DISTINCT FROM NEW.payload->'variants'
                THEN section_variants ELSE NEW.payload->'variants' END,
            section_offers = CASE WHEN section_offers IS NOT DISTINCT FROM NEW.payload->'offers'
                THEN section_offers ELSE NEW.payload->'offers' END,
            section_banner_assets = CASE WHEN section_banner_assets IS NOT DISTINCT FROM NEW.payload->'banner_assets'
                THEN section_banner_assets ELSE NEW.payload->'banner_assets' END,
            section_record_numbers = CASE WHEN section_record_numbers IS NOT DISTINCT FROM NEW.payload->'record_numbers'
                THEN section_record_numbers ELSE NEW.payload->'record_numbers' END,
            section_audit = CASE WHEN section_audit IS NOT DISTINCT FROM NEW.payload->'audit'
                THEN section_audit ELSE NEW.payload->'audit' END,
            section_commerce = CASE WHEN section_commerce IS NOT DISTINCT FROM NEW.payload->'commerce'
                THEN section_commerce ELSE NEW.payload->'commerce' END,
            section_orders = CASE WHEN section_orders IS NOT DISTINCT FROM NEW.payload->'orders'
                THEN section_orders ELSE NEW.payload->'orders' END,
            section_offer_revisions = CASE WHEN section_offer_revisions IS NOT DISTINCT FROM NEW.payload->'offer_revisions'
                THEN section_offer_revisions ELSE NEW.payload->'offer_revisions' END,
            section_recently_viewed = CASE WHEN section_recently_viewed IS NOT DISTINCT FROM NEW.payload->'recently_viewed'
                THEN section_recently_viewed ELSE NEW.payload->'recently_viewed' END,
            section_wishlist = CASE WHEN section_wishlist IS NOT DISTINCT FROM NEW.payload->'wishlist'
                THEN section_wishlist ELSE NEW.payload->'wishlist' END,
            section_procurement = CASE WHEN section_procurement IS NOT DISTINCT FROM NEW.payload->'procurement'
                THEN section_procurement ELSE NEW.payload->'procurement' END
    WHERE singleton = OLD.singleton
      AND (singleton IS DISTINCT FROM NEW.singleton
            OR data_origin IS DISTINCT FROM NEW.data_origin
            OR next_message_at IS DISTINCT FROM NEW.next_message_at
            OR payload IS DISTINCT FROM (NEW.payload - ARRAY['categories', 'brands', 'attributes', 'products', 'variants', 'offers', 'banner_assets', 'record_numbers', 'audit', 'commerce', 'orders', 'offer_revisions', 'recently_viewed', 'wishlist', 'procurement']::text[])
            OR section_categories IS DISTINCT FROM NEW.payload->'categories'
            OR section_brands IS DISTINCT FROM NEW.payload->'brands'
            OR section_attributes IS DISTINCT FROM NEW.payload->'attributes'
            OR section_products IS DISTINCT FROM NEW.payload->'products'
            OR section_variants IS DISTINCT FROM NEW.payload->'variants'
            OR section_offers IS DISTINCT FROM NEW.payload->'offers'
            OR section_banner_assets IS DISTINCT FROM NEW.payload->'banner_assets'
            OR section_record_numbers IS DISTINCT FROM NEW.payload->'record_numbers'
            OR section_audit IS DISTINCT FROM NEW.payload->'audit'
            OR section_commerce IS DISTINCT FROM NEW.payload->'commerce'
            OR section_orders IS DISTINCT FROM NEW.payload->'orders'
            OR section_offer_revisions IS DISTINCT FROM NEW.payload->'offer_revisions'
            OR section_recently_viewed IS DISTINCT FROM NEW.payload->'recently_viewed'
            OR section_wishlist IS DISTINCT FROM NEW.payload->'wishlist'
            OR section_procurement IS DISTINCT FROM NEW.payload->'procurement');
    RETURN NEW;
END;
$$;

CREATE TRIGGER review_workspace_compat_write_trigger
INSTEAD OF INSERT OR UPDATE OR DELETE ON review_workspace
FOR EACH ROW EXECUTE FUNCTION review_workspace_compat_write();

CREATE OR REPLACE FUNCTION review_workspace_sync_message_due_at()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.next_message_at := review_workspace_message_due_at(jsonb_build_object('commerce', NEW.section_commerce));
    RETURN NEW;
END;
$$;

CREATE TRIGGER review_workspace_message_due_insert
BEFORE INSERT ON review_workspace_storage
FOR EACH ROW EXECUTE FUNCTION review_workspace_sync_message_due_at();

CREATE TRIGGER review_workspace_message_due_change
BEFORE UPDATE OF section_commerce ON review_workspace_storage
FOR EACH ROW WHEN (OLD.section_commerce IS DISTINCT FROM NEW.section_commerce)
EXECUTE FUNCTION review_workspace_sync_message_due_at();

-- A rename preserves the original relation ACL. Copy only the privileges
-- supported by the view, so existing restricted runtime roles still work.
DO $$
DECLARE
    entry record;
    grantee_name text;
BEGIN
    FOR entry IN
        SELECT a.grantee, a.privilege_type, a.is_grantable
        FROM pg_class c CROSS JOIN LATERAL aclexplode(c.relacl) a
        WHERE c.oid = 'review_workspace_storage'::regclass
          AND a.grantee <> c.relowner
          AND a.privilege_type IN ('SELECT', 'INSERT', 'UPDATE', 'DELETE')
    LOOP
        grantee_name := CASE WHEN entry.grantee = 0 THEN 'PUBLIC' ELSE quote_ident(pg_get_userbyid(entry.grantee)) END;
        EXECUTE format('GRANT %s ON review_workspace TO %s%s', entry.privilege_type, grantee_name,
            CASE WHEN entry.is_grantable THEN ' WITH GRANT OPTION' ELSE '' END);
    END LOOP;
END;
$$;
