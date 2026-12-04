package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type impactFixture struct {
	title, location, district, category, description string
	workType                                         int64
	metric                                           ImpactMetric
}

func (s Store) SeedDemoImpact(ctx context.Context, image io.Reader) error {
	const key = "impact-v1"
	var seeded bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM demo_seed_runs WHERE key=?)", key).Scan(&seeded); err != nil || seeded {
		return err
	}
	var photo storedPhoto
	var err error
	if image != nil {
		photo, err = s.savePhoto(image, MaxImpactPhotoBytes)
		if err != nil {
			return err
		}
	}
	usedPhoto := false
	defer func() {
		if photo.Key != "" && !usedPhoto {
			_ = os.Remove(filepath.Join(s.UploadDir, photo.Key))
		}
	}()
	fixtures := []impactFixture{
		{"Субботник в парке Горького", "Парк Горького", "vakhitovsky", "Экология", "Волонтёры расчистили прогулочные дорожки и собрали мусор у скамеек. Стекло и пластик передали на сортировку.", 101, ImpactMetric{Label: "Собрано отходов", Unit: "кг", Value: 38}},
		{"Уборка берега Казанки", "Набережная Казанки", "novo-savinosky", "Экология", "Команды прошли вдоль берега от велосипедной дорожки до спуска к воде. Пластик собрали отдельно.", 103, ImpactMetric{Label: "Очищено береговой линии", Unit: "м", Value: 620}},
		{"Деревья для двора", "Двор на улице Чуйкова", "novo-savinosky", "Экология", "Жители высадили молодые рябины вдоль пешеходной аллеи. За поливом следит дворовая команда.", 102, ImpactMetric{Label: "Посажено деревьев", Unit: "шт.", Value: 14}},
		{"Тёплый день в приюте", "Приют в Авиастроительном районе", "aviastroitelny", "Волонтёрство", "Волонтёры подготовили тёплые подстилки, пополнили запас корма и помогли убрать вольеры.", 502, ImpactMetric{Label: "Передано корма", Unit: "кг", Value: 52}},
		{"Волонтёры городского фестиваля", "Парк Чёрное озеро", "vakhitovsky", "Культура", "Команда встречала гостей, помогала с навигацией и организовала тихую зону отдыха.", 201, ImpactMetric{Label: "Обращений гостей", Unit: "шт.", Value: 96}},
		{"Обновили дворовую площадку", "Двор на улице Восстания", "moskovsky", "Городская среда", "Участники очистили игровые элементы, обновили покрытие скамеек и собрали оставшийся инвентарь.", 602, ImpactMetric{Label: "Обновлено объектов", Unit: "шт.", Value: 7}},
		{"Опрос о маршрутах к остановкам", "Советский район", "sovetsky", "Опросы", "Жители отметили неудобные переходы и предложили места для дополнительных указателей. Собрали сводку без персональных данных.", 801, ImpactMetric{Label: "Собрано анкет", Unit: "шт.", Value: 43}},
		{"Городская эстафета", "Парк Победы", "novo-savinosky", "Спорт", "Волонтёры помогли разметить маршрут, выдавали номера и сопровождали участников на двух поворотах.", 702, ImpactMetric{Label: "Команд на старте", Unit: "шт.", Value: 12}},
		{"Книжный обмен в библиотеке", "Библиотека Кировского района", "kirovsky", "Культура", "Участники рассортировали книги, оформили полки и помогли посетителям подобрать издания.", 205, ImpactMetric{Label: "Книг передано новым читателям", Unit: "шт.", Value: 73}},
		{"Соседская мастерская", "Двор на улице Мира", "sovetsky", "Соседские инициативы", "Соседи собрали уличные ящики для рассады и подготовили общий набор инструментов для ухода за двором.", 303, ImpactMetric{Label: "Собрано ящиков", Unit: "шт.", Value: 8}},
	}
	var inserted bool
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "INSERT INTO demo_seed_runs(key) VALUES (?) ON CONFLICT DO NOTHING", key)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		selectIDs := func(query string) ([]int64, error) {
			rows, err := tx.QueryContext(ctx, query)
			if err != nil {
				return nil, err
			}
			return collect(rows, func(row scanner) (id int64, err error) { err = row.Scan(&id); return id, err })
		}
		organizers, err := selectIDs(`SELECT u.id FROM users u WHERE u.role='organizer'
			AND (u.id=2 OR EXISTS(SELECT 1 FROM demo_community_accounts c WHERE c.user_id=u.id)) ORDER BY u.id`)
		if err != nil {
			return err
		}
		residents, err := selectIDs(`SELECT u.id FROM users u JOIN demo_community_accounts c ON c.user_id=u.id
			WHERE u.role='resident' ORDER BY u.id`)
		if err != nil {
			return err
		}
		if len(organizers) < 3 || len(residents) < 8 {
			return fmt.Errorf("demo impact requires three organizers and eight community residents")
		}
		const steps = `[{"id":"report","type":"report"}]`
		const points = 10
		for i, fixture := range fixtures {
			organizer := organizers[i%len(organizers)]
			published := s.Now().AddDate(0, 0, -1-i*2).Truncate(time.Hour)
			start, end := published.Add(-5*time.Hour).Unix(), published.Add(-3*time.Hour).Unix()
			var task, version, post int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO tasks(organizer_id,status,current_version_id) VALUES (?,'COMPLETED',0) RETURNING id`, organizer).Scan(&task); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO task_versions(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json,district_code,capacity,customer)
				VALUES (?,1,?,?,?,?,?,?,?,?,?,?,(SELECT organization FROM users WHERE id=?)) RETURNING id`,
				task, fixture.title, fixture.description, fixture.category, points, start, end, fixture.location, steps, fixture.district, 12, organizer).Scan(&version); err != nil {
				return err
			}
			if err := setWorkTypes(ctx, tx, version, fixture.category, []int64{fixture.workType}); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE tasks SET current_version_id=? WHERE id=?", version, task); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,created_at)
				VALUES (?,3,'PUBLISHED','HUMAN','Демонстрационное задание',?)`, version, start-3600); err != nil {
				return err
			}
			metrics, err := json.Marshal([]ImpactMetric{fixture.metric})
			if err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `INSERT INTO impact_posts(task_id,version_id,description,metrics_json,gratitude,created_at,demo)
				VALUES (?,?,?,?,'Спасибо жителям за работу и заботу о городе!',?,1) RETURNING id`, task, version, fixture.description, string(metrics), published.Unix()).Scan(&post); err != nil {
				return err
			}
			if i == 0 && photo.Key != "" {
				if _, err := tx.ExecContext(ctx, "INSERT INTO impact_photos(post_id,storage_key,content_type,bytes) VALUES (?,?,?,?)", post, photo.Key, photo.Type, photo.Bytes); err != nil {
					return err
				}
			}
			for j := 0; j < 3+i%6; j++ {
				resident := residents[(i*3+j)%len(residents)]
				var participation int64
				if err := tx.QueryRowContext(ctx, `INSERT INTO participations(resident_id,task_id,version_id,status)
					VALUES (?,?,?,'REWARDED') RETURNING id`, resident, task, version).Scan(&participation); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at)
					VALUES (?,?,'SUBMITTED','Помог выполнить работу на мероприятии.',?),(?,?,'APPROVED','',?)`,
					participation, resident, end, participation, organizer, end+60); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO verification_results(participation_id,step_id,evidence_json) VALUES (?,'report','{"review":"APPROVED"}')`, participation); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(resident_id,delta,participation_id,created_at) VALUES (?,?,?,?)`, resident, points, participation, end+60); err != nil {
					return err
				}
			}
			for j := 0; j < 2+(i*3)%7; j++ {
				if _, err := tx.ExecContext(ctx, "INSERT INTO impact_reactions(post_id,user_id) VALUES (?,?)", post, residents[(i+j*2)%len(residents)]); err != nil {
					return err
				}
			}
		}
		inserted = true
		return nil
	})
	usedPhoto = err == nil && inserted
	return err
}

// AddDemoImpactPhoto fills an illustration slot on a seeded publication while preserving its existing photos.
func (s Store) AddDemoImpactPhoto(ctx context.Context, title string, image io.Reader) error {
	if image == nil {
		return nil
	}
	const target = `SELECT p.id FROM impact_posts p JOIN task_versions v ON v.id=p.version_id
		WHERE p.demo=1 AND v.title=? AND NOT EXISTS (SELECT 1 FROM impact_photos f WHERE f.post_id=p.id)`
	var postID int64
	if err := s.DB.QueryRowContext(ctx, target, title).Scan(&postID); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	photo, err := s.savePhoto(image, MaxImpactPhotoBytes)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(filepath.Join(s.UploadDir, photo.Key))
		}
	}()
	result, err := s.DB.ExecContext(ctx, `INSERT INTO impact_photos(post_id,storage_key,content_type,bytes)
		SELECT id,?,?,? FROM impact_posts WHERE id=? AND NOT EXISTS (SELECT 1 FROM impact_photos WHERE post_id=?)`,
		photo.Key, photo.Type, photo.Bytes, postID, postID)
	if err != nil {
		return err
	}
	written, err := result.RowsAffected()
	keep = err == nil && written != 0
	return err
}
