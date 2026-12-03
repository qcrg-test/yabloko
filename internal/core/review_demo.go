package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const demoReferenceDescription = "Соберите мусор на берегу озера. В отчёте опишите выполненную работу."

func (s Store) SeedDemoReferences(ctx context.Context) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var seeded bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM moderation_audit
			WHERE action='SEED_SYNTHETIC_REFERENCES')`).Scan(&seeded); err != nil || seeded {
			return err
		}
		method, err := json.Marshal([]Step{{ID: "report", Type: "report"}})
		if err != nil {
			return err
		}
		fixtures := []struct{ title, location, description string }{
			{"Уборка берега озера Кабан", "Озеро Кабан", demoReferenceDescription},
			{"Сбор мусора у озера Кабан", "Озеро Кабан", "Соберите мусор на берегу озера. В отчёте укажите число заполненных мешков."},
			{"Чистая набережная", "Набережная Казанки", "Соберите мусор вдоль пешеходных дорожек. Кратко опишите результат."},
			{"Субботник в парке", "Парк Горького", "Соберите мусор вокруг скамеек и у входа. Опишите очищенные участки."},
			{"Уборка прогулочной зоны", "Сад Эрмитаж", "Соберите бумагу и пластик вдоль дорожек. Опишите проведённую уборку."},
			{"Помощь на книжном обмене", "Национальная библиотека", "Разложите книги по разделам. Укажите разделы, с которыми работали."},
			{"Сортировка книг", "Библиотека № 24", "Разберите пожертвованные книги по жанрам. Опишите, что отсортировали."},
			{"Проверка велопарковок", "Улица Баумана", "Отметьте доступные велопарковки. Перечислите проверенные места."},
			{"Подготовка маршрута", "Кремлёвская набережная", "Проверьте указатели на маршруте. Укажите места, где не хватает навигации."},
			{"Осмотр остановки", "Площадь Тукая", "Отметьте читаемость расписания и схему маршрутов. Опишите состояние остановки."},
			{"Проверка указателей", "Старо-Татарская слобода", "Осмотрите указатели по улице. Укажите, какие таблички нуждаются в замене."},
			{"Уход за клумбами", "Парк Урицкого", "Полейте цветы на выделенных клумбах. Опишите, какие клумбы полили."},
			{"Посадка цветов", "Сквер по улице Белинского", "Посадите выданную рассаду на согласованной клумбе. Опишите выполненную работу."},
			{"Разметка дорожек события", "Парк Победы", "Расставьте временные указатели по схеме организатора. Укажите занятый участок."},
			{"Проверка доступности входа", "Центр семьи Казан", "Осмотрите подходы к входу. Укажите наличие пандуса и препятствий."},
			{"Сбор макулатуры", "Дом культуры", "Рассортируйте принесённую бумагу по коробкам. Укажите итоговое число коробок."},
			{"Навигация на экскурсии", "Казанский Кремль", "Помогите гостям найти точку встречи. Опишите участок дежурства."},
			{"Сбор пластика в парке", "Парк Сосновая роща", "Соберите чистый пластик на выделенном участке. Опишите, куда его передали."},
			{"Подготовка городской викторины", "Молодёжный центр", "Разложите карточки и ручки на столах. Укажите число готовых командных мест."},
			{"Проверка питьевых фонтанчиков", "Горкинско-Ометьевский лес", "Отметьте доступность фонтанчиков по маршруту. Перечислите осмотренные точки."},
		}
		const category = "Городские инициативы"
		now := s.Now()
		for n, fixture := range fixtures {
			var task, version int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO tasks(organizer_id,status,current_version_id)
				VALUES (2,'COMPLETED',0) RETURNING id`).Scan(&task); err != nil {
				return err
			}
			start := now.AddDate(0, 0, -30-n).Truncate(time.Hour)
			points := 25
			if n == 1 {
				points = 35
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO task_versions
				(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json)
				VALUES (?,1,?,?,?,?,?,?,?,?) RETURNING id`, task, fixture.title, fixture.description, category, points,
				start.Unix(), start.Add(2*time.Hour).Unix(), fixture.location, string(method)).Scan(&version); err != nil {
				return err
			}
			if n == 0 {
				if err := setWorkTypes(ctx, tx, version, category, []int64{401}); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, "UPDATE tasks SET current_version_id=? WHERE id=?", version, task); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,
				evidence_json,policy_version,created_at) VALUES (?,3,'PUBLISHED','HUMAN','Синтетический образец с имитацией ручной разметки',
				'{"synthetic":true}',?,?)`, version, s.Policy.Version, start.Unix()); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_anchors(version_id,actor_id,policy_version,trusted,updated_at)
				VALUES (?,3,?,1,?)`, version, s.Policy.Version, now.Unix()); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_audit(actor_id,action,entity_id,details_json,created_at)
			VALUES (3,'SEED_SYNTHETIC_REFERENCES',1,'{"synthetic":true,"count":20}',?)`, now.Unix())
		return err
	})
}
