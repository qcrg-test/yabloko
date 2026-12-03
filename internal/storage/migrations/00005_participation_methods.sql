-- +goose Up
CREATE TABLE attachments (
    id INTEGER PRIMARY KEY,
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    owner_id INTEGER NOT NULL REFERENCES users(id),
    storage_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    bytes INTEGER NOT NULL CHECK (bytes > 0),
    content_hash BLOB NOT NULL
);
CREATE TABLE report_attachments (
    report_id INTEGER NOT NULL REFERENCES report_events(id),
    attachment_id INTEGER NOT NULL REFERENCES attachments(id),
    PRIMARY KEY (report_id, attachment_id)
);
CREATE TABLE one_time_codes (
    token_hash BLOB PRIMARY KEY,
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    step_id TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    consumed_by INTEGER REFERENCES participations(id),
    consumed_at INTEGER,
    CHECK ((consumed_by IS NULL) = (consumed_at IS NULL))
);
CREATE TABLE attendance_sessions (
    id INTEGER PRIMARY KEY,
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    step_id TEXT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN ('check_in','check_out')),
    opened_at INTEGER NOT NULL,
    closed_at INTEGER
);
CREATE UNIQUE INDEX one_active_attendance_phase
    ON attendance_sessions(version_id, step_id) WHERE closed_at IS NULL;
CREATE TABLE attendance_events (
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    session_id INTEGER NOT NULL REFERENCES attendance_sessions(id),
    step_id TEXT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN ('check_in','check_out')),
    occurred_at INTEGER NOT NULL,
    PRIMARY KEY (participation_id, step_id, phase)
);
CREATE TABLE app_secrets (
    name TEXT PRIMARY KEY,
    value BLOB NOT NULL
);
