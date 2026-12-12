ALTER TABLE review_workspace ADD COLUMN next_message_at timestamptz;

CREATE FUNCTION review_workspace_message_due_at(workspace jsonb)
RETURNS timestamptz LANGUAGE sql STABLE STRICT AS $$
    SELECT min(
        CASE
        WHEN m->>'status' = 'sending'
            THEN coalesce((m->>'lease_until')::timestamptz, '-infinity'::timestamptz)
        -- Four attempts match backoffice.MessageMaxAttempts, including the first send.
        WHEN m->>'status' IN ('pending', 'retry') AND coalesce((m->>'attempts')::int, 0) < 4
            THEN coalesce((m->>'due_at')::timestamptz, '-infinity'::timestamptz)
        END
    )
    FROM jsonb_array_elements(coalesce(nullif(workspace#>'{commerce,messages}', 'null'::jsonb), '[]'::jsonb)) m
$$;

CREATE FUNCTION review_workspace_sync_message_due_at()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.next_message_at := review_workspace_message_due_at(NEW.payload);
    RETURN NEW;
END
$$;

CREATE TRIGGER review_workspace_message_due_at_trigger
BEFORE INSERT OR UPDATE OF payload ON review_workspace
FOR EACH ROW EXECUTE FUNCTION review_workspace_sync_message_due_at();

WITH due AS (
    SELECT singleton, review_workspace_message_due_at(payload) AS value
    FROM review_workspace
)
UPDATE review_workspace w SET next_message_at = due.value
FROM due
WHERE w.singleton = due.singleton AND w.next_message_at IS DISTINCT FROM due.value;
