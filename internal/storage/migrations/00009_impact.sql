-- +goose Up
CREATE TABLE impact_posts (
    id INTEGER PRIMARY KEY,
    task_id INTEGER NOT NULL UNIQUE,
    version_id INTEGER NOT NULL,
    description TEXT NOT NULL,
    metrics_json TEXT NOT NULL CHECK (json_valid(metrics_json)),
    gratitude TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    FOREIGN KEY (task_id, version_id) REFERENCES task_versions(task_id, id)
);
CREATE TABLE impact_photos (
    id INTEGER PRIMARY KEY,
    post_id INTEGER NOT NULL REFERENCES impact_posts(id),
    storage_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL CHECK (content_type IN ('image/jpeg','image/png')),
    bytes INTEGER NOT NULL CHECK (bytes > 0)
);
CREATE INDEX impact_photos_by_post ON impact_photos(post_id);
CREATE TABLE impact_reactions (
    post_id INTEGER NOT NULL REFERENCES impact_posts(id),
    user_id INTEGER NOT NULL REFERENCES users(id),
    PRIMARY KEY (post_id,user_id)
);
