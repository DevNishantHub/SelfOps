-- HabTrack schema: task categories and tasks.

-- Categories group tasks (e.g. "Health", "Study"). Names are unique ignoring case.
CREATE TABLE habtrack_categories (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    color      TEXT        CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX habtrack_categories_name_key ON habtrack_categories (lower(name));

-- Tasks. A task has at most one category; deleting a category keeps its tasks
-- and simply clears their category.
CREATE TABLE habtrack_tasks (
    id           BIGSERIAL PRIMARY KEY,
    title        TEXT        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    description  TEXT        NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    type         TEXT        NOT NULL CHECK (type IN ('daily', 'weekly', 'long_term')),
    status       TEXT        NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'started', 'stalled', 'partially_done', 'done')),
    category_id  BIGINT      REFERENCES habtrack_categories (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deadline     TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
);
CREATE INDEX habtrack_tasks_category_idx ON habtrack_tasks (category_id);
CREATE INDEX habtrack_tasks_deadline_idx ON habtrack_tasks (deadline);
CREATE INDEX habtrack_tasks_status_idx   ON habtrack_tasks (status);
