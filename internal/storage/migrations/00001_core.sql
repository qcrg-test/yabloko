-- +goose Up
CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('resident','organizer','moderator')),
    organization TEXT NOT NULL DEFAULT ''
);
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    expires_at INTEGER NOT NULL
);
CREATE TABLE tasks (
    id INTEGER PRIMARY KEY,
    organizer_id INTEGER NOT NULL REFERENCES users(id),
    status TEXT NOT NULL CHECK (status IN ('DRAFT','SUBMITTED','VERIFYING','HUMAN_REVIEW',
        'PUBLISHED','CHANGES_REQUESTED','REJECTED','COMPLETED','CANCELLED')),
    current_version_id INTEGER NOT NULL,
    FOREIGN KEY (id, current_version_id) REFERENCES task_versions(task_id, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE task_versions (
    id INTEGER PRIMARY KEY,
    task_id INTEGER NOT NULL REFERENCES tasks(id),
    revision INTEGER NOT NULL CHECK (revision > 0),
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    category TEXT NOT NULL,
    points INTEGER NOT NULL CHECK (points > 0),
    starts_at INTEGER NOT NULL,
    ends_at INTEGER NOT NULL CHECK (ends_at > starts_at),
    location TEXT NOT NULL,
    verification_json TEXT NOT NULL CHECK (json_valid(verification_json)),
    UNIQUE (task_id, revision),
    UNIQUE (task_id, id)
);
CREATE TABLE moderation_decisions (
    id INTEGER PRIMARY KEY,
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    actor_id INTEGER REFERENCES users(id),
    outcome TEXT NOT NULL CHECK (outcome IN ('PUBLISHED','CHANGES_REQUESTED','REJECTED','HUMAN_REVIEW','CANCELLED')),
    source TEXT NOT NULL CHECK (source IN ('HUMAN','RULE','SEMANTIC','AGENT')),
    reason TEXT NOT NULL,
    evidence_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(evidence_json)),
    policy_version TEXT,
    settings_version INTEGER,
    audit_pending INTEGER NOT NULL DEFAULT 0 CHECK (audit_pending IN (0,1)),
    created_at INTEGER NOT NULL
);
CREATE TABLE participations (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    task_id INTEGER NOT NULL,
    version_id INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('IN_PROGRESS','PENDING_REVIEW','REWARDED','CHANGES_REQUESTED','REJECTED')),
    UNIQUE (resident_id, task_id),
    FOREIGN KEY (task_id, version_id) REFERENCES task_versions(task_id, id)
);
CREATE TABLE verification_results (
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    step_id TEXT NOT NULL,
    evidence_json TEXT NOT NULL CHECK (json_valid(evidence_json)),
    PRIMARY KEY (participation_id, step_id)
);
CREATE TABLE report_events (
    id INTEGER PRIMARY KEY,
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    actor_id INTEGER NOT NULL REFERENCES users(id),
    action TEXT NOT NULL CHECK (action IN ('SUBMITTED','APPROVED','CHANGES_REQUESTED','REJECTED')),
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE TABLE rewards (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    price INTEGER NOT NULL CHECK (price > 0)
);
CREATE TABLE reward_codes (
    id INTEGER PRIMARY KEY,
    reward_id INTEGER NOT NULL REFERENCES rewards(id),
    code TEXT NOT NULL UNIQUE,
    UNIQUE (id, reward_id)
);
CREATE TABLE redemptions (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    reward_id INTEGER NOT NULL REFERENCES rewards(id),
    code_id INTEGER NOT NULL UNIQUE,
    idempotency_key TEXT NOT NULL,
    price INTEGER NOT NULL CHECK (price > 0),
    created_at INTEGER NOT NULL,
    FOREIGN KEY (code_id, reward_id) REFERENCES reward_codes(id, reward_id),
    UNIQUE (resident_id, idempotency_key)
);
CREATE TABLE point_transactions (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    delta INTEGER NOT NULL,
    participation_id INTEGER UNIQUE REFERENCES participations(id),
    redemption_id INTEGER UNIQUE REFERENCES redemptions(id),
    created_at INTEGER NOT NULL,
    CHECK ((delta > 0 AND participation_id IS NOT NULL AND redemption_id IS NULL) OR
           (delta < 0 AND participation_id IS NULL AND redemption_id IS NOT NULL))
);
CREATE INDEX points_by_resident ON point_transactions(resident_id);
CREATE INDEX tasks_by_status ON tasks(status);
CREATE INDEX participations_by_task ON participations(task_id);
