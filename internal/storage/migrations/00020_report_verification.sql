-- +goose Up
ALTER TABLE task_versions ADD COLUMN report_verification_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(report_verification_json));
ALTER TABLE report_events ADD COLUMN report_step_id TEXT NOT NULL DEFAULT '';

CREATE TABLE report_verification_jobs (
    report_id INTEGER PRIMARY KEY REFERENCES report_events(id),
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    event_version_id INTEGER NOT NULL REFERENCES task_versions(id),
    status TEXT NOT NULL CHECK (status IN ('QUEUED','RUNNING','DONE','FAILED','CANCELLED')),
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at INTEGER NOT NULL,
    lease_until INTEGER,
    claim_token TEXT,
    decision_event_id INTEGER UNIQUE REFERENCES report_events(id),
    result_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(result_json))
);
CREATE INDEX report_verification_claim ON report_verification_jobs(status, available_at, lease_until);
CREATE TABLE report_verification_attempts (
    report_id INTEGER NOT NULL REFERENCES report_verification_jobs(report_id),
    attempt INTEGER NOT NULL,
    result_json TEXT NOT NULL CHECK (json_valid(result_json)),
    finished_at INTEGER NOT NULL,
    PRIMARY KEY (report_id, attempt)
);

-- +goose Down
DROP TABLE report_verification_attempts;
DROP TABLE report_verification_jobs;
ALTER TABLE report_events DROP COLUMN report_step_id;
ALTER TABLE task_versions DROP COLUMN report_verification_json;
