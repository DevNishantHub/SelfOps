-- Repeating tasks: link the occurrences of one repeating task into a series and
-- keep past occurrences as hidden history instead of listing them forever.
--
-- series_id    shared by every occurrence of one repeating task
-- superseded_at set on an occurrence once the next one has taken over
ALTER TABLE habtrack_tasks ADD COLUMN series_id BIGINT;
ALTER TABLE habtrack_tasks ADD COLUMN superseded_at TIMESTAMPTZ;
ALTER TABLE habtrack_tasks ADD CONSTRAINT habtrack_tasks_superseded_not_repeating
    CHECK (superseded_at IS NULL OR repeat_timezone = '');
CREATE INDEX habtrack_tasks_series_idx ON habtrack_tasks (series_id) WHERE series_id IS NOT NULL;

-- One-off clean-up of copies made by the previous repeat implementation, which
-- left one visible row per past day. A row with no repeat setting that has the
-- same title, type and description as a repeating task, and an earlier
-- deadline, is treated as history. Nothing is deleted: the rows are only hidden
-- from lists, and GET /habtrack/tasks?include_history=true still returns them.
UPDATE habtrack_tasks r
SET superseded_at = r.updated_at, series_id = h.series
FROM (SELECT title, type, description, min(id) AS series, max(deadline) AS last_due
      FROM habtrack_tasks WHERE repeat_timezone <> ''
      GROUP BY title, type, description) h
WHERE r.repeat_timezone = '' AND r.title = h.title AND r.type = h.type
  AND r.description = h.description AND r.deadline < h.last_due;

UPDATE habtrack_tasks t
SET series_id = h.series
FROM (SELECT title, type, description, min(id) AS series
      FROM habtrack_tasks WHERE repeat_timezone <> ''
      GROUP BY title, type, description) h
WHERE t.repeat_timezone <> '' AND t.title = h.title AND t.type = h.type
  AND t.description = h.description;

-- completed_at must agree with status: set exactly while a task is done.
UPDATE habtrack_tasks SET completed_at = COALESCE(completed_at, updated_at) WHERE status = 'done' AND completed_at IS NULL;
UPDATE habtrack_tasks SET completed_at = NULL WHERE status <> 'done' AND completed_at IS NOT NULL;
ALTER TABLE habtrack_tasks ADD CONSTRAINT habtrack_tasks_completed_matches_status
    CHECK ((status = 'done') = (completed_at IS NOT NULL));
