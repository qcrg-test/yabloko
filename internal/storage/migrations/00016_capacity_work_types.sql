-- +goose Up
ALTER TABLE task_versions ADD COLUMN capacity INTEGER NOT NULL DEFAULT 0 CHECK (capacity >= 0);
CREATE INDEX participation_seats ON participations(task_id,status);
CREATE TABLE work_categories (
    name TEXT PRIMARY KEY
);
INSERT INTO work_categories(name) SELECT DISTINCT category FROM task_versions;
INSERT OR IGNORE INTO work_categories(name) VALUES
    ('Экология'),('Культура'),('Соседские инициативы'),('Городские инициативы'),
    ('Волонтёрство'),('Городская среда'),('Спорт'),('Опросы'),
    ('Сбор персональных данных'),('Несогласованные сборы средств');
CREATE TABLE work_types (
    id INTEGER PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    category TEXT NOT NULL REFERENCES work_categories(name),
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
    display_order INTEGER NOT NULL,
    UNIQUE (id,category)
);
INSERT OR IGNORE INTO work_types(id,code,name,category,display_order) VALUES
    (101,'eco_cleanup','Уборка территории','Экология',1),
    (102,'eco_planting','Посадка деревьев и растений','Экология',2),
    (103,'eco_recycling','Сбор вторсырья','Экология',3),
    (104,'eco_greenery','Уход за зелёными насаждениями','Экология',4),
    (201,'culture_event','Организация мероприятий','Культура',1),
    (202,'culture_info','Информационная помощь','Культура',2),
    (203,'culture_tour','Проведение экскурсий','Культура',3),
    (204,'culture_exhibition','Подготовка выставок','Культура',4),
    (205,'culture_books','Сбор книг и материалов','Культура',5),
    (301,'neighborhood_event','Организация дворового мероприятия','Соседские инициативы',1),
    (302,'neighborhood_help','Помощь соседям','Соседские инициативы',2),
    (303,'neighborhood_grounds','Благоустройство двора','Соседские инициативы',3),
    (401,'civic_cleanup','Уборка территории','Городские инициативы',1),
    (402,'civic_grounds','Благоустройство территории','Городские инициативы',2),
    (403,'civic_event','Организация мероприятий','Городские инициативы',3),
    (404,'civic_survey','Сбор обратной связи','Городские инициативы',4),
    (501,'volunteer_people','Помощь людям','Волонтёрство',1),
    (502,'volunteer_animals','Помощь животным','Волонтёрство',2),
    (503,'volunteer_event','Сопровождение мероприятий','Волонтёрство',3),
    (504,'volunteer_charity','Благотворительная помощь','Волонтёрство',4),
    (601,'urban_grounds','Благоустройство территории','Городская среда',1),
    (602,'urban_paint','Покраска объектов','Городская среда',2),
    (603,'urban_repair','Мелкий ремонт','Городская среда',3),
    (604,'urban_inspection','Обследование территории','Городская среда',4),
    (701,'sport_compete','Участие в соревнованиях','Спорт',1),
    (702,'sport_event','Организация мероприятий','Спорт',2),
    (703,'sport_help','Помощь участникам','Спорт',3),
    (801,'survey_form','Анкетирование','Опросы',1),
    (802,'survey_vote','Голосование','Опросы',2),
    (803,'survey_feedback','Предоставление обратной связи','Опросы',3),
    (901,'restricted_data','Сбор сведений','Сбор персональных данных',1),
    (902,'restricted_funds','Организация сбора средств','Несогласованные сборы средств',1);
INSERT OR IGNORE INTO work_types(code,name,category,display_order)
    SELECT 'legacy_'||hex(name),'Организационная помощь',name,1 FROM work_categories c
    WHERE NOT EXISTS (SELECT 1 FROM work_types w WHERE w.category=c.name);
CREATE UNIQUE INDEX task_version_category ON task_versions(id,category);
CREATE TABLE task_work_types (
    version_id INTEGER NOT NULL,
    work_type_id INTEGER NOT NULL,
    category TEXT NOT NULL,
    PRIMARY KEY (version_id,work_type_id),
    FOREIGN KEY (version_id,category) REFERENCES task_versions(id,category),
    FOREIGN KEY (work_type_id,category) REFERENCES work_types(id,category)
);
CREATE INDEX task_work_types_filter ON task_work_types(work_type_id,version_id);

-- +goose Down
DROP TABLE task_work_types;
DROP INDEX task_version_category;
DROP TABLE work_types;
DROP TABLE work_categories;
DROP INDEX participation_seats;
ALTER TABLE task_versions DROP COLUMN capacity;
