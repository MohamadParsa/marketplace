DROP TRIGGER review_workspace_message_due_at_trigger ON review_workspace;
DROP FUNCTION review_workspace_sync_message_due_at();
DROP FUNCTION review_workspace_message_due_at(jsonb);
ALTER TABLE review_workspace DROP COLUMN next_message_at;
