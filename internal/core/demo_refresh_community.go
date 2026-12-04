package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/qcrg-test/yabloko/internal/reportverify"
)

func (r demoRefresh) seedTextReports(ctx context.Context) error {
	fixtures := []struct {
		owner, work                                              int64
		title, category, location, district, phrase, description string
		bodies                                                   [5]string
		summaries                                                [5]string
		risk                                                     [5]string
		correction                                               string
	}{
		{2, 604, "Опись состояния остановок у площади Тукая", "Городская среда", "Площадь Тукая", "vakhitovsky", "схема маршрутов",
			"Проверьте читаемость навигации. Укажите состояние обязательного элемента «схема маршрутов».",
			[5]string{"Схема маршрутов читается, верхний угол отходит от рамки. Передал координатору номер стойки.",
				"На остановке чисто, скамейка целая, замечаний к навесу нет.",
				"Указатели автобусов на табло разобрал. На этом осмотр закончил.",
				"Схема маршрутов частично закрыта объявлением, видны только две строки.", "Номер остановки проверила по вывеске, на табло отключена подсветка."},
			[5]string{"Названы читаемость схемы и конкретный дефект её крепления.", "Проверены скамейка и навес. О состоянии обязательной схемы сведений нет.",
				"Вместо схемы описано электронное табло. Эти объекты выполняют разные функции.",
				"Отчёт указывает конкретную причину неполной читаемости схемы.", "Зафиксированы номер и подсветка табло. Обязательная схема в отчёте отсутствует."},
			[5]string{"Отчёт различает состояние схемы и её крепление, не заявляя, что дефект устранён.", "Осмотр других объектов не закрывает обязательный пункт. Причин считать сообщение ложным нет.",
				"По тексту нельзя установить, проверялась ли стационарная схема. Требуется уточнение объекта осмотра.",
				"Объявление объясняет, почему виден только фрагмент схемы. Противоречий в описании нет.", "Вывеска и табло не позволяют судить о наличии бумажной схемы."},
			"Уточняю. Схема маршрутов читается целиком, нашёл её на торце остановки, отдельно от электронного табло."},
		{4, 103, "Учёт отдельно собранных бутылок на точке приёма", "Экология", "Пункт приёма на улице Декабристов", "moskovsky", "пластиковые бутылки",
			"Отдельно перечислите материалы. Для фракции «пластиковые бутылки» укажите, куда её сложили.",
			[5]string{"Пластиковые бутылки переложены в отдельный жёлтый контейнер; стекло оставил у другой стойки.",
				"Отнёс на сдачу три пакета. Всё сложил возле приёмного стола.",
				"Бумагу сложила отдельно, стекло отнесла в ящик с перегородками.",
				"Пластиковые бутылки собрала отдельно и переставила к жёлтой урне.", "Промыла банки и сняла с них крышки, передала всё координатору."},
			[5]string{"Названа нужная фракция и место размещения. Отдельно указано, куда пошло стекло.",
				"Указаны три пакета, но не названы материалы и нет сведений о раздельном размещении бутылок.",
				"Описаны бумага и стекло. В обязательной части требуется отчёт о бутылках.",
				"Есть прямая связь между материалом и выделенным местом сбора.", "Описана подготовка банок. Вторая фракция, требуемая заданием, не названа."},
			[5]string{"Разделение стекла и бутылок описано последовательно. Объём и вывоз отдельно не подтверждались.",
				"Число пакетов не позволяет вывести их состав. Уточнение требуется только по конкретной фракции.",
				"Перечень согласован, но не покрывает обязательную часть. Это поправимый пробел.",
				"Указанное место согласуется с отчётом об отдельной фракции. Факт вывоза не заявлен.", "Нельзя подменять проверку бутылок сведениями о металлической таре."},
			"После пересчёта уточняю: пластиковые бутылки лежат в жёлтом контейнере; бумага осталась в коробке."},
		{5, 204, "Подготовка материалов для районной выставки", "Культура", "Выставочный зал на улице Кремлёвской", "vakhitovsky", "этикетки экспонатов",
			"Подготовьте стойку и укажите в отчёте, где размещены этикетки экспонатов.",
			[5]string{"Этикетки экспонатов закреплены рядом с тремя витринами, проверил соответствие номеров списку.",
				"Поставила складные стойки и выровняла светильники с левой стороны.",
				"Протёр витрины и убрал коробки с прохода. Зал готов к открытию.",
				"Этикетки экспонатов разложила слева от предметов, оставила проход открытым.", "Напечатал программу открытого показа и раздал её у входа."},
			[5]string{"Указано расположение этикеток и способ сверки с экспозиционным списком.",
				"Отчёт подробно описывает стойки и свет, но не затрагивает подписи к экспонатам.",
				"Описана подготовка прохода. Текст не подтверждает, что посетители смогут опознать предметы.",
				"Слева от предметов названо конкретное место, где посетитель найдёт этикетку.", "Готовая программа предназначена зрителям, но сама по себе не подтверждает подписи у витрин."},
			[5]string{"Номера сверены по сообщению жителя. Вывод ограничивается выполнением формулировки задания.",
				"Освещение не заменяет этикетки. Не хватает одного конкретного пункта результата.",
				"Свободный проход описан отдельно от подписей. Отчёт можно исправить без переделки всей работы.",
				"Размещение и свободный проход логически совместимы. Объём выставки не оценивался.", "Программа показа не определяет, подписаны ли отдельные экспонаты."},
			"Уточняю: этикетки экспонатов закрепила справа от витрин по номерам из ведомости."},
	}
	for i, f := range fixtures {
		s := r.clock(r.at(-3, 9))
		owner, err := demoOrganizer(ctx, s, f.owner)
		if err != nil {
			return err
		}
		input := TaskInput{Title: f.title, Description: f.description, Category: f.category, WorkTypeIDs: []int64{f.work},
			Location: f.location, District: f.district, Points: 33 + int64(i*4), Capacity: 10, Schedule: "untimed", ExpectedMinutes: 40,
			StartsAt: r.at(-3, 0).Unix(), EndsAt: r.at(6, 0).Unix(), Steps: []Step{{ID: "report", Type: "report"}},
			ReportVerification: &reportverify.Settings{Enabled: true, Mode: "automatic", AllowReject: true,
				Criteria: []reportverify.Criterion{{Kind: "exact_text", Text: f.description, Value: f.phrase}}}}
		task, err := publishDemoTask(ctx, s, fmt.Sprintf("REPORT-text-%d", i+1), owner, input, "Для отчёта задан один измеримый текстовый критерий.")
		if err != nil {
			return err
		}
		residents := [3][5]int64{{7, 8, 9, 10, 1}, {10, 11, 12, 14, 13}, {13, 14, 7, 1, 15}}
		for n, body := range f.bodies {
			resident := residents[i][n]
			clock := r.clock(r.at(-2, 10+n))
			action := "auto-approve"
			if n == 1 || n == 2 || n == 4 {
				action = "auto-reject"
			}
			sample := demoReport{body: body, reportSummary: f.summaries[n], riskSummary: f.risk[n], action: action}
			p, err := clock.Enroll(ctx, resident, task.ID)
			if err != nil {
				return err
			}
			alreadyCorrected := p.Report == f.correction
			if !alreadyCorrected {
				if err := r.runReport(ctx, clock, task, owner, resident, sample, ""); err != nil {
					return fmt.Errorf("%s: %w", f.title, err)
				}
			}
			if n == 2 {
				latest, err := clock.Enroll(ctx, resident, task.ID)
				if err != nil {
					return err
				}
				prepared, err := isPreparedDemoReport(ctx, clock, latest.ReportID)
				if err != nil {
					return err
				}
				if !prepared || (!alreadyCorrected && latest.Status != "CHANGES_REQUESTED") {
					continue
				}
				corrected := demoReport{body: f.correction, reportSummary: []string{
					"В уточнении названа бумажная схема, место её установки и состояние читаемости.",
					"В исправлении перечислены две раздельные фракции и место хранения каждой.",
					"В исправлении указаны нумерация и место размещения этикеток рядом с витринами.",
				}[i], riskSummary: []string{
					"Схема на торце отделена в тексте от электронного табло. Неясность объекта осмотра устранена.",
					"Жёлтый контейнер и отдельная коробка делают описание сортировки согласованным.",
					"Указана ведомость как основа сверки. Дополнительных утверждений о готовности зала нет.",
				}[i], action: "auto-approve"}
				later := r.clock(r.at(-1, 14+i))
				p, files, err := r.sendReport(ctx, later, task, resident, corrected, !alreadyCorrected)
				if err != nil {
					return err
				}
				if p.Status == "PENDING_REVIEW" {
					if err := r.assessReport(ctx, later, p, corrected, "", files); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (r demoRefresh) refreshCommunity(ctx context.Context) error {
	s := r.store
	for i, sample := range []struct {
		owner, work                                      int64
		title, category, location, district, description string
	}{
		{2, 303, "Разметка дорожки у дворовой площадки", "Соседские инициативы", "Двор у улицы Чуйкова", "novo-savinosky", "Отметьте границы пешеходной зоны и опишите, где поставлены временные указатели."},
		{4, 104, "Полив клумб у входа в парк", "Экология", "Парк Урицкого", "moskovsky", "Полейте выделенные клумбы. В отчёте перечислите обработанные участки и пропущенные места."},
		{5, 201, "Раскладка материалов для детской лекции", "Культура", "Районная библиотека", "kirovsky", "Подготовьте материалы для встречи. Укажите число готовых мест и состав одного комплекта."},
	} {
		historical := r.clock(r.at(-4, 9))
		owner, err := demoOrganizer(ctx, s, sample.owner)
		if err != nil {
			return err
		}
		input := TaskInput{Title: sample.title, Description: sample.description, Category: sample.category, Location: sample.location, District: sample.district,
			WorkTypeIDs: []int64{sample.work}, Points: 21 + int64(i*3), Capacity: 8, StartsAt: r.at(-3, 14).Unix(), EndsAt: r.at(-3, 16).Unix(),
			ReportDueAt: r.at(3, 19).Unix(), Steps: []Step{{ID: "report", Type: "report"}}}
		task, err := publishDemoTask(ctx, historical, fmt.Sprintf("MANUAL-%d", i), owner, input, "Работа и проверка отчёта согласованы с организатором.")
		if err != nil {
			return err
		}
		type manualCase struct{ body, comment string }
		authored := [][4]manualCase{
			{{"Поставила указатели у входа и за лавкой, оставила центральную дорожку свободной.", "Расположение указателей совпало со схемой двора."},
				{"Отметил поворот у стенда и выход к тротуару. Ленту на проход не натягивал.", "Обе точки подтверждены в осмотре участка."},
				{"Подготовил таблички дома, поставить их не успел.", "Пожалуйста, отправьте отчёт после установки хотя бы одной таблички."},
				{"Поставила указатель у угла площадки, вторую точку ещё сверяю со схемой.", ""}},
			{{"Полила две клумбы у входа. Западную часть не трогала, там работала другая группа.", "Указаны обе обработанные клумбы и граница участка."},
				{"Полил восточную клумбу вдоль ограды и короткую полосу у главной дорожки.", "Оба участка найдены в списке полива."},
				{"Подготовил шланг и ведро, сам полив пока не проводил.", "Вернитесь к отчёту после полива и перечислите клумбы."},
				{"Успел полить клумбу под указателем, северная ещё осталась.", ""}},
			{{"Разложила карточки, карандаши и листы на восемь мест в первом ряду.", "Восемь полных комплектов зафиксированы."},
				{"На шести столах по два комплекта: карточка, ручка и запасной лист.", "Организатор сверил 12 подготовленных комплектов."},
				{"Привёз материалы в коробке, на столах ещё ничего не разложено.", "Добавьте количество мест после раскладки."},
				{"Подготовил карточки и ручки на половине столов, сверю запасные листы.", ""}},
		}
		for n, c := range authored[i] {
			action := []string{"approve", "approve", "reject", "pending"}[n]
			fixture := demoReport{body: c.body, reportSummary: c.comment, action: action}
			if err := r.runReport(ctx, r.clock(r.at(-3, 14).Add(time.Duration(n*15)*time.Minute)), task, owner, demoResidents[(i*3+n)%len(demoResidents)], fixture, ""); err != nil {
				return err
			}
		}
		input.Title = []string{"Расстановка указателей на ярмарке", "Утренний сбор упаковки у парка", "Экскурсия по залам районной библиотеки"}[i]
		input.Description = []string{"Расставьте временные стрелки к входу. Отметьте проходимость маршрута в отчёте.",
			"Помогите разобрать упаковку с площадки и укажите выбранную фракцию.", "Встретьте гостей у входа и укажите, какие залы посетила группа."}[i]
		input.WorkTypeIDs = []int64{[]int64{301, 103, 203}[i]}
		input.StartsAt = r.at([]int{0, 1, 7}[i], []int{12, 11, 11}[i]).Unix()
		input.EndsAt = r.at([]int{0, 1, 7}[i], []int{14, 13, 14}[i]).Unix()
		input.ReportDueAt = 0
		if i == 1 {
			input.Capacity = 3
		}
		upcoming, err := publishDemoTask(ctx, s, fmt.Sprintf("CALENDAR-%d", i), owner, input, "Маршрут и лимит участников согласованы.")
		if err != nil {
			return err
		}
		if r.realTime.Unix() < upcoming.EndsAt && upcoming.Status == "PUBLISHED" {
			for n := 0; n < 3; n++ {
				if _, err := s.Enroll(ctx, demoResidents[(i*3+n)%len(demoResidents)], upcoming.ID); err != nil && !errors.Is(err, ErrConflict) {
					return err
				}
			}
		}
	}
	// Only the three original placeholder labels are replaced.
	if _, err := s.DB.ExecContext(ctx, `UPDATE users SET name=CASE id
		WHEN 1 THEN 'Алина Валеева' WHEN 2 THEN 'Ильдар Садыков' ELSE 'Наталья Крылова' END
		WHERE (id=1 AND name='Житель' AND role='resident')
		   OR (id=2 AND name='Организатор' AND role='organizer')
		   OR (id=3 AND name='Модератор' AND role='moderator')`); err != nil {
		return err
	}
	overlapOwner, err := demoOrganizer(ctx, s, 5)
	if err != nil {
		return err
	}
	overlap, err := publishDemoTask(ctx, s, "CALENDAR-overlap", overlapOwner, TaskInput{
		Title: "Подготовка стойки на книжной встрече", Description: "Разложите памятки на входной стойке. В отчёте укажите число готовых комплектов.",
		Category: "Культура", WorkTypeIDs: []int64{201}, Location: "Районная библиотека на Кировской дамбе", District: "kirovsky",
		StartsAt: r.at(0, 13).Unix(), EndsAt: r.at(0, 15).Unix(), Capacity: 8, Points: 18, Steps: []Step{{ID: "report", Type: "report"}},
	}, "Согласованы место встречи и состав комплекта.")
	if err != nil {
		return err
	}
	if s.Now().Unix() < overlap.EndsAt && overlap.Status == "PUBLISHED" {
		if _, err := s.Enroll(ctx, 7, overlap.ID); err != nil {
			return err
		}
	}
	if err := r.refreshRewards(ctx); err != nil {
		return err
	}
	var reward int64
	if err := s.DB.QueryRowContext(ctx, `SELECT reward_id FROM reward_codes WHERE code='DEMO-GIFT-01-01'`).Scan(&reward); err != nil {
		return err
	}
	for _, id := range demoResidents {
		if _, err := s.SetLeaderboardProfile(ctx, id, true); err != nil {
			return err
		}
		if _, err := s.Redeem(ctx, id, reward, fmt.Sprintf("demo-refresh-v1-resident-%d", id)); err != nil && !errors.Is(err, ErrConflict) {
			return err
		}
	}
	for i, f := range []struct {
		id, owner                                          int64
		title, description, gratitude, metric, unit, photo string
		value                                              float64
	}{
		{7, 2, "Уход за городским сквером · завершённая встреча", "После обхода собрали список точек для ближайшего ухода за сквером. Схему передали координатору.", "Спасибо за точные замечания по маршруту.", "Отмечено участков", "уч.", "park", 4},
		{8, 4, "Сбор книг для обмена · завершённая встреча", "Разобрали первые поступления для обмена и выделили отдельную полку детских книг.", "Спасибо за помощь с разбором и учётом.", "Подготовлено к обмену", "книг", "culture", 18},
		{9, 5, "Помощь на дворовом празднике · завершённая встреча", "Проверили схему входа и места стоек. Опрос участника подтвердил, что по маршруту можно пройти без обхода.", "Спасибо за проверку маршрута.", "Проверено точек", "точек", "neighborhood", 3},
		{12, 4, "Сбор книг для обмена · завершённая встреча", "Вторую партию распределили по двум полкам. Для непринятых изданий выделили коробку возврата.", "Спасибо за аккуратную сортировку.", "Разобрано поступлений", "книг", "culture", 14},
		{16, 5, "Помощь на дворовом празднике · завершённая встреча", "После встречи собрали обратную связь о расположении стоек. Координатор отметил два места, где стоит расширить проход.", "Спасибо за предложения по организации двора.", "Подготовлено предложений", "шт.", "neighborhood", 2},
	} {
		task, err := scanTask(s.DB.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.organizer_id=? AND v.title=? AND t.status='COMPLETED'", f.id, f.owner, f.title))
		if errors.Is(err, ErrMissing) {
			continue
		}
		if err != nil {
			return err
		}
		if err := r.publishPost(ctx, task, f.owner, f.description, f.gratitude, ImpactMetric{Label: f.metric, Unit: f.unit, Value: f.value}, f.photo, i); err != nil {
			return err
		}
	}
	for _, fixture := range []struct{ title, asset string }{
		{"Уборка берега Казанки", "park"}, {"Деревья для двора", "park"},
		{"Волонтёры городского фестиваля", "culture"}, {"Обновили дворовую площадку", "neighborhood"},
		{"Опрос о маршрутах к остановкам", "neighborhood"}, {"Городская эстафета", "volunteer"},
	} {
		file, err := r.publicPhoto(fixture.asset)
		if err != nil {
			return err
		}
		err = s.AddDemoImpactPhoto(ctx, fixture.title, file)
		file.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
