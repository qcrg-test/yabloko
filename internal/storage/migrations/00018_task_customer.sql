-- +goose Up
ALTER TABLE task_versions ADD COLUMN customer TEXT NOT NULL DEFAULT '';
ALTER TABLE task_versions ADD COLUMN expected_minutes INTEGER NOT NULL DEFAULT 0 CHECK (expected_minutes >= 0);

-- +goose Down
ALTER TABLE task_versions DROP COLUMN expected_minutes;
ALTER TABLE task_versions DROP COLUMN customer;
