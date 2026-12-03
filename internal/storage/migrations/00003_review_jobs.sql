-- +goose Up
CREATE TABLE verification_jobs (
    id INTEGER PRIMARY KEY,
    version_id INTEGER NOT NULL UNIQUE REFERENCES task_versions(id),
    status TEXT NOT NULL CHECK (status IN ('QUEUED','RUNNING','DONE','CANCELLED','FAILED')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 2),
    available_at INTEGER NOT NULL,
    lease_until INTEGER,
    claim_token TEXT,
    model TEXT,
    result_json TEXT CHECK (result_json IS NULL OR json_valid(result_json)),
    CHECK (status <> 'RUNNING' OR (lease_until IS NOT NULL AND claim_token IS NOT NULL))
);
CREATE INDEX verification_jobs_ready ON verification_jobs(status, available_at);
