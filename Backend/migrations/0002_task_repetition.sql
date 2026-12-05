ALTER TABLE habtrack_tasks ADD COLUMN repeat_timezone text NOT NULL DEFAULT '';
ALTER TABLE habtrack_tasks ADD CHECK (repeat_timezone = '' OR (type IN ('daily','weekly') AND deadline IS NOT NULL));
CREATE INDEX habtrack_repeating_idx ON habtrack_tasks(id) WHERE repeat_timezone <> '';
