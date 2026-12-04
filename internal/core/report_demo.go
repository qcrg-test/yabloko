package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/qcrg-test/yabloko/internal/reportverify"
)

func (s Store) SeedDemoReportTasks(ctx context.Context) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO demo_seed_runs(key) VALUES ('report-verification-tasks-v1')
			ON CONFLICT DO NOTHING`)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil || count == 0 {
			return err
		}
		now := s.Now()
		kazan := now.In(time.FixedZone("Казань", 3*60*60))
		today := time.Date(kazan.Year(), kazan.Month(), kazan.Day(), 0, 0, 0, 0, kazan.Location())
		start, end := today.Unix(), today.AddDate(0, 0, 21).Unix()
		for _, fixture := range []struct {
			organization, title, description, category, location, district string
			work                                                           int64
			step                                                           Step
			criterion                                                      reportverify.Criterion
		}{
			{"Городские инициативы", "Сортировка макулатуры в сквере",
				"Отделите бумагу от другого вторсырья и сложите её в синий мешок. Укажите в отчёте, какого цвета был мешок с бумагой.",
				"Экология", "Сквер по улице Белинского", "aviastroitelny", 103,
				Step{ID: "report", Type: "report"},
				reportverify.Criterion{Kind: "exact_text", Text: "В отчёте указан синий цвет мешка с собранной бумагой.", Value: "синий"}},
			{"Эковолонтёры Казани", "Сбор мусора у сквера с фотоотчётом",
				"Соберите мусор с дорожек и сложите его в чёрный мешок. Приложите фотографию результата.",
				"Экология", "Сквер Татарстан", "vakhitovsky", 101,
				Step{ID: "photo", Type: "photo", PhotoRequired: true, PhotoMin: 1, PhotoMax: 3, PhotoRequirements: "Приложите снимок, на котором виден чёрный мешок с собранным мусором."},
				reportverify.Criterion{Kind: "visual", Text: "На фотографии виден чёрный мешок для мусора."}},
			{"Культурные инициативы Казани", "Подготовка книг к обмену",
				"Распределите книги по жанрам и поставьте их на подписанные полки. Укажите в отчёте, как рассортировали книги.",
				"Культура", "Библиотека Кировского района", "kirovsky", 205,
				Step{ID: "report", Type: "report"},
				reportverify.Criterion{Kind: "exact_text", Text: "В отчёте указано, что книги рассортированы по жанрам.", Value: "книги по жанрам"}},
		} {
			var owner int64
			var customer string
			err := tx.QueryRowContext(ctx, `SELECT u.id,`+OrganizationNameSQL+` FROM users u
				WHERE u.role='organizer' AND u.organization=?
				AND (u.id=2 OR EXISTS (SELECT 1 FROM demo_community_accounts c WHERE c.user_id=u.id))
				ORDER BY u.id LIMIT 1`, fixture.organization).Scan(&owner, &customer)
			if err != nil {
				return fmt.Errorf("demo report task %q: %w", fixture.title, err)
			}
			settings := reportverify.Settings{Enabled: true, Mode: "automatic", Criteria: []reportverify.Criterion{fixture.criterion}}
			input := TaskInput{Title: fixture.title, Description: fixture.description, Category: fixture.category,
				Location: fixture.location, District: fixture.district, Customer: customer, WorkTypeIDs: []int64{fixture.work},
				Schedule: "untimed", StartsAt: start, EndsAt: end, ExpectedMinutes: 30, Capacity: 15, Points: 25,
				Steps: []Step{fixture.step}, ReportVerification: &settings}
			if !settings.Normalize() || !validateTask(input) {
				return fmt.Errorf("invalid demo report task %q", fixture.title)
			}
			steps, err := json.Marshal(input.Steps)
			if err != nil {
				return err
			}
			config, err := json.Marshal(settings)
			if err != nil {
				return err
			}
			var task, version int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO tasks(organizer_id,status,current_version_id)
				VALUES (?,'PUBLISHED',0) RETURNING id`, owner).Scan(&task); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO task_versions
				(task_id,revision,title,description,category,location,district_code,customer,schedule,starts_at,ends_at,expected_minutes,capacity,points,verification_json,report_verification_json)
				VALUES (?,1,?,?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`, task, input.Title, input.Description, input.Category,
				input.Location, input.District, input.Customer, input.Schedule, start, end, input.ExpectedMinutes, input.Capacity, input.Points, string(steps), string(config)).Scan(&version); err != nil {
				return err
			}
			if err := setWorkTypes(ctx, tx, version, input.Category, input.WorkTypeIDs); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE tasks SET current_version_id=? WHERE id=?", version, task); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,evidence_json,created_at)
				VALUES (?,3,'PUBLISHED','HUMAN','Демонстрационное задание с автопроверкой отчётов','{"synthetic":true}',?)`, version, now.Unix()); err != nil {
				return err
			}
		}
		return nil
	})
}
