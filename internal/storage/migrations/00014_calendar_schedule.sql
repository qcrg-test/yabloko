-- +goose Up
ALTER TABLE task_versions ADD COLUMN schedule TEXT NOT NULL DEFAULT 'timed'
    CHECK (schedule IN ('timed', 'all_day', 'untimed'));
ALTER TABLE task_versions ADD COLUMN report_due_at INTEGER
    CHECK (report_due_at IS NULL OR report_due_at >= ends_at);

-- +goose Down
ALTER TABLE task_versions DROP COLUMN report_due_at;
ALTER TABLE task_versions DROP COLUMN schedule;
