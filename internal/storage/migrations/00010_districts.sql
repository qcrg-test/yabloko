-- +goose Up
CREATE TABLE city_districts (
    code TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);
INSERT INTO city_districts(code,name) VALUES
    ('aviastroitelny','Авиастроительный'),
    ('vakhitovsky','Вахитовский'),
    ('kirovsky','Кировский'),
    ('moskovsky','Московский'),
    ('novo-savinosky','Ново-Савиновский'),
    ('privolzhsky','Приволжский'),
    ('sovetsky','Советский');
ALTER TABLE task_versions ADD COLUMN district_code TEXT REFERENCES city_districts(code);
