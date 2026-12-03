-- +goose Up
CREATE TABLE participation_exits (
    participation_id INTEGER PRIMARY KEY REFERENCES participations(id),
    actor_id INTEGER NOT NULL REFERENCES users(id),
    kind TEXT NOT NULL CHECK (kind IN ('EXCLUDED','WITHDRAWN')),
    created_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE participation_exits;
