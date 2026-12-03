-- +goose Up
CREATE TABLE moderation_anchors (
    version_id INTEGER PRIMARY KEY REFERENCES task_versions(id),
    actor_id INTEGER NOT NULL REFERENCES users(id),
    policy_version TEXT NOT NULL,
    trusted INTEGER NOT NULL CHECK (trusted IN (0,1)),
    updated_at INTEGER NOT NULL
);
CREATE TABLE moderation_config (
    id INTEGER PRIMARY KEY CHECK (id=1),
    version INTEGER NOT NULL CHECK (version>0),
    settings_json TEXT NOT NULL CHECK (json_valid(settings_json))
);
CREATE TABLE moderation_audit (
    id INTEGER PRIMARY KEY,
    actor_id INTEGER NOT NULL REFERENCES users(id),
    action TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    details_json TEXT NOT NULL CHECK (json_valid(details_json)),
    created_at INTEGER NOT NULL
);
