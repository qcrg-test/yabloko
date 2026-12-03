-- +goose Up
CREATE TABLE moderation_submission_trace (
    version_id INTEGER PRIMARY KEY REFERENCES task_versions(id),
    policy_version TEXT NOT NULL,
    checks_json TEXT NOT NULL CHECK (json_valid(checks_json))
);
