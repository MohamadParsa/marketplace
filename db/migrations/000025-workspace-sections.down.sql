-- Roll the application back before restoring the old physical layout.
UPDATE review_workspace_storage s SET payload = v.payload
FROM review_workspace v WHERE s.singleton = v.singleton;

DROP VIEW review_workspace;
DROP FUNCTION review_workspace_compat_write();

DROP TRIGGER review_workspace_message_due_insert ON review_workspace_storage;
DROP TRIGGER review_workspace_message_due_change ON review_workspace_storage;

ALTER TABLE review_workspace_storage
    DROP COLUMN section_categories,
    DROP COLUMN section_brands,
    DROP COLUMN section_attributes,
    DROP COLUMN section_products,
    DROP COLUMN section_variants,
    DROP COLUMN section_offers,
    DROP COLUMN section_banner_assets,
    DROP COLUMN section_record_numbers,
    DROP COLUMN section_audit,
    DROP COLUMN section_commerce,
    DROP COLUMN section_orders,
    DROP COLUMN section_offer_revisions,
    DROP COLUMN section_recently_viewed,
    DROP COLUMN section_wishlist,
    DROP COLUMN section_procurement;
ALTER TABLE review_workspace_storage RENAME TO review_workspace;

CREATE OR REPLACE FUNCTION review_workspace_sync_message_due_at()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.next_message_at := review_workspace_message_due_at(NEW.payload);
    RETURN NEW;
END;
$$;

CREATE TRIGGER review_workspace_message_due_at_trigger
BEFORE INSERT OR UPDATE OF payload ON review_workspace
FOR EACH ROW EXECUTE FUNCTION review_workspace_sync_message_due_at();
