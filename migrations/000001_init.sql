CREATE TABLE IF NOT EXISTS tasks (
    id BIGSERIAL PRIMARY KEY,
    source TEXT NOT NULL,
    external_group_id TEXT NOT NULL,
    title TEXT NOT NULL,
    course TEXT NOT NULL DEFAULT '',
    deadline TIMESTAMPTZ,
    task_type TEXT NOT NULL DEFAULT 'individual',
    submission TEXT NOT NULL DEFAULT '',
    confidence DOUBLE PRECISION NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tasks_group_status
    ON tasks (source, external_group_id, status);

CREATE INDEX IF NOT EXISTS idx_tasks_deadline
    ON tasks (deadline)
    WHERE status IN ('active', 'needs_confirmation');
