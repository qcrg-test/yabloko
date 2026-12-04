package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type demoPerson struct{ name, district string }

func SeedDemoCommunity(ctx context.Context, db *sql.DB, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO demo_seed_runs(key) VALUES ('community-v1') ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		return err
	}
	insertUser := func(name, role, organization, district string) (int64, error) {
		var id int64
		if err := tx.QueryRowContext(ctx, "INSERT INTO users(name,role,organization) VALUES (?,?,?) RETURNING id",
			name, role, organization).Scan(&id); err != nil {
			return 0, err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO demo_community_accounts(user_id,district_code) VALUES (?,NULLIF(?,''))", id, district)
		return id, err
	}
	organizers := []int64{2}
	for _, person := range []struct{ name, organization string }{
		{"Лейсан Ахметова", "Эковолонтёры Казани"}, {"Руслан Сафин", "Культурные инициативы Казани"},
	} {
		id, err := insertUser(person.name, "organizer", person.organization, "")
		if err != nil {
			return err
		}
		organizers = append(organizers, id)
	}
	if _, err := insertUser("Динара Каримова", "moderator", "", ""); err != nil {
		return err
	}

	profiles := []demoPerson{
		{"Айгуль Хайруллина", "vakhitovsky"}, {"Тимур Галимов", "kirovsky"}, {"Елена Смирнова", "sovetsky"},
		{"Илья Соколов", "moskovsky"}, {"Марат Закиров", "privolzhsky"}, {"Камиль Петров", "aviastroitelny"},
		{"Анна Лебедева", "novo-savinosky"}, {"Гузель Нуриева", "vakhitovsky"}, {"Булат Валиуллин", "sovetsky"},
	}
	ideas := []struct{ title, location, category, district, description string }{
		{"Уход за городским сквером", "Сквер Татарстан", "Экология", "vakhitovsky", "Уберём мусор с дорожек и приведём в порядок клумбы у входа."},
		{"Сбор книг для обмена", "Дворец культуры железнодорожников", "Культура", "kirovsky", "Разложим книги по темам и подготовим полки для городского обмена."},
		{"Помощь на дворовом празднике", "Парк по улице Мира", "Соседские инициативы", "sovetsky", "Подготовим площадку, расставим столы и поможем гостям найти нужную зону."},
	}
	workTypes := map[string]int{"Экология": 101, "Культура": 205, "Соседские инициативы": 301}
	const report = `[{"id":"report","type":"report"}]`
	const survey = `[{"id":"survey","type":"survey","questions":[{"id":"attended","text":"Какую работу вы выполнили?","options":[{"id":"collect","text":"Собрал материалы для передачи"},{"id":"sort","text":"Помог на пункте сортировки"}]}]}]`
	insertTask := func(org int64, status, title, description, area, category, district, steps string, points int, starts, ends time.Time) (id, version int64, err error) {
		if err = tx.QueryRowContext(ctx, "INSERT INTO tasks(organizer_id,status,current_version_id) VALUES (?,?,0) RETURNING id",
			org, status).Scan(&id); err != nil {
			return
		}
		if err = tx.QueryRowContext(ctx, `INSERT INTO task_versions
			(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json,district_code,customer)
			VALUES (?,1,?,?,?,?,?,?,?,?,?,(SELECT organization FROM users WHERE id=?)) RETURNING id`, id, title, description,
			category, points, starts.Unix(), ends.Unix(), area, steps, district, org).Scan(&version); err != nil {
			return
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO task_work_types(version_id,work_type_id,category) VALUES (?,?,?)`,
			version, workTypes[category], category); err != nil {
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE tasks SET current_version_id=? WHERE id=?", version, id); err != nil {
			return
		}
		if status != "SUBMITTED" {
			_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,created_at)
				VALUES (?,3,'PUBLISHED','HUMAN','Демонстрационное задание проверено',?)`, version, starts.Add(-time.Hour).Unix())
		}
		return
	}

	var taskIDs, versions [3]int64
	for j, idea := range ideas {
		taskIDs[j], versions[j], err = insertTask(organizers[j], "PUBLISHED", idea.title, idea.description,
			idea.location, idea.category, idea.district, report, 25+j*5, now.Add(-time.Hour), now.AddDate(0, 0, 14+j))
		if err != nil {
			return err
		}
	}
	var upcomingIDs, upcomingVersions [3]int64
	for j, idea := range ideas {
		starts := now.AddDate(0, 0, 1+j).Truncate(time.Hour)
		upcomingIDs[j], upcomingVersions[j], err = insertTask(organizers[j], "PUBLISHED", "Встреча волонтёров · "+idea.title,
			idea.description, idea.location, idea.category, idea.district, report, 20+j*5, starts, starts.Add(2*time.Hour))
		if err != nil {
			return err
		}
	}
	var museumReward int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO rewards(name,price) VALUES ('Билет в городской музей',15) RETURNING id`).Scan(&museumReward); err != nil {
		return err
	}
	for i, profile := range profiles {
		resident, err := insertUser(profile.name, "resident", "", profile.district)
		if err != nil {
			return err
		}
		orgIndex := i % 3
		var active int64
		status := "IN_PROGRESS"
		if i < 6 {
			status = "PENDING_REVIEW"
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO participations(resident_id,task_id,version_id,status)
			VALUES (?,?,?,?) RETURNING id`, resident, taskIDs[orgIndex], versions[orgIndex], status).Scan(&active); err != nil {
			return err
		}
		if status == "PENDING_REVIEW" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at)
				VALUES (?,?,'SUBMITTED','Разложил материалы на группы, подготовил их к передаче координатору.',?)`, active, resident, now.Unix()); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO participations(resident_id,task_id,version_id,status)
			VALUES (?,?,?,'IN_PROGRESS')`, resident, upcomingIDs[orgIndex], upcomingVersions[orgIndex]); err != nil {
			return err
		}
		for j := 0; j <= i%3; j++ {
			idea := ideas[(i+j)%3]
			starts := now.AddDate(0, 0, -(i + j + 1))
			points := 20 + i*4 + j*3
			task, version, err := insertTask(organizers[(i+j)%3], "COMPLETED", idea.title+" · завершённая встреча",
				"Участник выполнил работу и заполнил встроенный опрос.", idea.location, idea.category, idea.district, survey, points, starts, starts.Add(2*time.Hour))
			if err != nil {
				return err
			}
			var participation int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO participations(resident_id,task_id,version_id,status)
				VALUES (?,?,?,'REWARDED') RETURNING id`, resident, task, version).Scan(&participation); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO verification_results(participation_id,step_id,evidence_json)
				VALUES (?,'survey','{"attended":"collect"}')`, participation); err != nil {
				return err
			}
			credited := starts.Add(time.Hour).Unix()
			if _, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(resident_id,delta,participation_id,created_at)
				VALUES (?,?,?,?)`, resident, points, participation, credited); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO resident_notifications
				(resident_id,task_id,kind,event_key,title,body,created_at,read_at)
				VALUES (?,?,'POINTS_EARNED',?,'Баллы начислены',?,?,CASE WHEN ?=0 THEN ? END)`,
				resident, task, fmt.Sprint(participation), fmt.Sprintf("Начислено баллов: %d.", points), credited, (i+j)%3, credited); err != nil {
				return err
			}
		}
		if i%2 == 0 && i > 0 {
			var code, redemption int64
			if err := tx.QueryRowContext(ctx, "INSERT INTO reward_codes(reward_id,code) VALUES (?,?) RETURNING id",
				museumReward, fmt.Sprintf("KZN-STORY-%02d", i)).Scan(&code); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO redemptions(resident_id,reward_id,code_id,idempotency_key,price,created_at)
				VALUES (?,?,?,'demo-history',15,?) RETURNING id`, resident, museumReward, code, now.Add(-time.Hour).Unix()).Scan(&redemption); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(resident_id,delta,redemption_id,created_at)
				VALUES (?,-15,?,?)`, resident, redemption, now.Add(-time.Hour).Unix()); err != nil {
				return err
			}
		}
		if i < 8 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO leaderboard_profiles(resident_id,pseudonym,enabled)
				VALUES (?,'Волонтёр '||upper(hex(randomblob(6))),1)`, resident); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO resident_notifications
			(resident_id,task_id,kind,event_key,title,body,created_at,read_at)
			VALUES (?,?,'ENROLLED',?,'Вы записались на мероприятие',?,?,CASE WHEN ?=0 THEN ? END)`,
			resident, taskIDs[orgIndex], fmt.Sprint(active), ideas[orgIndex].title, now.Unix(), i%2, now.Unix()); err != nil {
			return err
		}
	}
	idea := ideas[0]
	photoStart := now.AddDate(0, 0, 4).Truncate(time.Hour)
	const photoStep = `[{"id":"photo","type":"photo","photo_required":true,"photo_min":1,"photo_max":3,"photo_requirements":"Снимите очищенную дорожку и собранный мусор."}]`
	_, photoVersion, err := insertTask(organizers[1], "PUBLISHED", "Уборка дорожек с фотоотчётом", idea.description, idea.location,
		idea.category, idea.district, photoStep, 25, photoStart, photoStart.Add(2*time.Hour))
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE task_versions SET capacity=12,report_verification_json=? WHERE id=?`,
		`{"enabled":true,"mode":"recommend","criteria":[{"kind":"visual","text":"На фотографии видна очищенная дорожка и собранный мусор."}],"approve_threshold":0.9,"allow_reject":false,"reject_threshold":0.95}`, photoVersion); err != nil {
		return err
	}
	for i := 1; i <= 8; i++ {
		if _, err := tx.ExecContext(ctx, "INSERT INTO reward_codes(reward_id,code) VALUES (?,?)", museumReward, fmt.Sprintf("KZN-MUSEUM-%02d", i)); err != nil {
			return err
		}
	}
	var reward int64
	if err := tx.QueryRowContext(ctx, "INSERT INTO rewards(name,price) VALUES ('Экскурсия по Казани',25) RETURNING id").Scan(&reward); err != nil {
		return err
	}
	for i := 1; i <= 15; i++ {
		if _, err := tx.ExecContext(ctx, "INSERT INTO reward_codes(reward_id,code) VALUES (?,?)", reward, fmt.Sprintf("KZN-COMMUNITY-%02d", i)); err != nil {
			return err
		}
	}
	if err := linkDemoOrganizations(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
