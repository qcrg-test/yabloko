-- +goose Up
CREATE TABLE resident_notifications (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    task_id INTEGER NOT NULL REFERENCES tasks(id),
    kind TEXT NOT NULL,
    event_key TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    read_at INTEGER,
    UNIQUE (resident_id,kind,event_key)
);
CREATE INDEX resident_notifications_inbox ON resident_notifications(resident_id,id DESC);
