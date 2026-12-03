-- +goose Up
CREATE TABLE leaderboard_profiles (
    resident_id INTEGER PRIMARY KEY REFERENCES users(id),
    pseudonym TEXT NOT NULL UNIQUE,
    enabled INTEGER NOT NULL CHECK (enabled IN (0,1))
);
