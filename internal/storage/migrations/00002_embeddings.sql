-- +goose Up
CREATE TABLE task_embeddings (
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    text_hash BLOB NOT NULL,
    model TEXT NOT NULL,
    digest TEXT NOT NULL,
    preprocessing TEXT NOT NULL,
    dimension INTEGER NOT NULL CHECK (dimension > 0),
    vector BLOB NOT NULL CHECK (length(vector) = 4 * dimension),
    PRIMARY KEY (version_id, model, digest, preprocessing)
);
