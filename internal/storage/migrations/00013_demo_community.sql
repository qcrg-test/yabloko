-- +goose Up
CREATE TABLE demo_community_accounts (
    user_id INTEGER PRIMARY KEY REFERENCES users(id),
    district_code TEXT REFERENCES city_districts(code)
);
CREATE TABLE demo_seed_runs (
    key TEXT PRIMARY KEY
);
