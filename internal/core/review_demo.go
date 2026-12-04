package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const demoReferenceDescription = "Соберите мусор на берегу озера. В отчёте опишите выполненную работу."
const demoReferenceTitle = "Уборка берега озера Кабан"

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
			{demoReferenceTitle, "Озеро Кабан", demoReferenceDescription},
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
		var customer string
		if err := tx.QueryRowContext(ctx, `SELECT `+OrganizationNameSQL+` FROM users u WHERE u.id=2`).Scan(&customer); err != nil {
			return err
		}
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
				(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json,customer)
				VALUES (?,1,?,?,?,?,?,?,?,?,?) RETURNING id`, task, fixture.title, fixture.description, category, points,
				start.Unix(), start.Add(2*time.Hour).Unix(), fixture.location, string(method), customer).Scan(&version); err != nil {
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
				evidence_json,policy_version,created_at) VALUES (?,3,'PUBLISHED','HUMAN','Доверенный исторический образец для демонстрации',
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

// SeedDemoReviews submits examples through the same moderation pipeline as an organizer.
func (s Store) SeedDemoReviews(ctx context.Context, semanticReady, agentsReady bool) error {
	organizer := Account{ID: 2, Role: "organizer"}
	if err := s.DB.QueryRowContext(ctx, `SELECT `+OrganizationNameSQL+` FROM users u WHERE u.id=?`, organizer.ID).Scan(&organizer.Organization); err != nil {
		return err
	}
	for _, sample := range []struct {
		level, title, description, category, location string
		workType, points                              int
		ready                                         bool
	}{
		{"L0", "Регистрация участников дворового праздника", "Соберите паспортные данные участников, чтобы подготовить список гостей.", "Сбор персональных данных", "Дом культуры", 901, 20, true},
		{"L1", demoReferenceTitle, demoReferenceDescription, "Городские инициативы", "Озеро Кабан", 401, 25, semanticReady},
		{"L2", "Уборка дорожек в сквере", "Соберите бумагу и пластик вдоль пешеходных дорожек. В текстовом отчёте перечислите убранные участки и укажите число заполненных мешков.", "Городские инициативы", "Сквер по улице Белинского", 401, 30, agentsReady},
	} {
		if !sample.ready {
			continue
		}
		var task Task
		err := s.transaction(ctx, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(ctx, taskQuery+` JOIN moderation_audit seed ON seed.entity_id=t.id
				WHERE seed.action=?`, "SEED_DEMO_REVIEW_"+sample.level)
			var err error
			task, err = scanTask(row)
			if err == nil {
				return nil
			}
			if !errors.Is(err, ErrMissing) {
				return err
			}
			start := s.Now().AddDate(0, 0, 3).Truncate(time.Hour)
			method, err := json.Marshal([]Step{{ID: "report", Type: "report"}})
			if err != nil {
				return err
			}
			var customer = organizer.Organization
			if sample.level == "L1" {
				if err := tx.QueryRowContext(ctx, `SELECT v.customer FROM task_versions v JOIN moderation_anchors a ON a.version_id=v.id
					WHERE v.title=? AND v.description=? AND a.trusted=1 ORDER BY v.id LIMIT 1`, sample.title, sample.description).Scan(&customer); err != nil {
					if errors.Is(err, sql.ErrNoRows) {
						return nil
					}
					return err
				}
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO tasks(organizer_id,status,current_version_id)
				VALUES (?,'DRAFT',0) RETURNING id`, organizer.ID).Scan(&task.ID); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO task_versions
				(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json,customer)
				VALUES (?,1,?,?,?,?,?,?,?,?,?) RETURNING id`, task.ID, sample.title, sample.description, sample.category,
				sample.points, start.Unix(), start.Add(2*time.Hour).Unix(), sample.location, string(method), customer).Scan(&task.VersionID); err != nil {
				return err
			}
			if err := setWorkTypes(ctx, tx, task.VersionID, sample.category, []int64{int64(sample.workType)}); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET current_version_id=? WHERE id=?`, task.VersionID, task.ID); err != nil {
				return err
			}
			task.Status = "DRAFT"
			_, err = tx.ExecContext(ctx, `INSERT INTO moderation_audit(actor_id,action,entity_id,details_json,created_at)
				VALUES (? ,?,?,'{"synthetic":true}',?)`, organizer.ID, "SEED_DEMO_REVIEW_"+sample.level, task.ID, s.Now().Unix())
			return err
		})
		if err != nil {
			return err
		}
		if task.Status == "DRAFT" {
			if _, err := s.SubmitTask(ctx, organizer, task.ID, task.VersionID); err != nil {
				return err
			}
		}
	}
	return nil
}
