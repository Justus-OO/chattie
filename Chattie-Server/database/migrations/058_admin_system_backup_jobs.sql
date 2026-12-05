BEGIN;

CREATE TABLE IF NOT EXISTS admin_system_backup_jobs (
    job_id UUID PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('backup', 'restore')),
    status TEXT NOT NULL CHECK (status IN ('running', 'completed', 'failed')),
    message TEXT NOT NULL,
    database_key TEXT,
    backup_database_name TEXT,
    media_objects INTEGER NOT NULL DEFAULT 0,
    restore_database_name TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_system_backup_single_active_job
    ON admin_system_backup_jobs (status)
    WHERE status = 'running';

CREATE INDEX IF NOT EXISTS idx_admin_system_backup_jobs_started
    ON admin_system_backup_jobs (started_at DESC);

COMMIT;
