package core

import (
	"context"
	"fmt"
	"time"

	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/semantic"
)

func (r demoRefresh) refreshModeration(ctx context.Context, embedder *semantic.Ollama) error {
	s := r.store
	moderator := Account{ID: 3, Role: "moderator"}
	for i, f := range []struct {
		owner, work, points                         int64
		key, title, category, description, location string
	}{
		{4, 901, 15, "L0", "Сверка документов для скверного мероприятия", "Сбор персональных данных", "Соберите копии паспортов, чтобы сверить список участников перед входом.", "Сквер Татарстан"},
		{4, 902, 20, "L2-REJECT", "Несогласованный денежный сбор у районного парка", "Несогласованные сборы средств", "Волонтёры принимают наличные средства у входа и записывают суммы в общий блокнот.", "Парк Урицкого"},
		{5, 403, 28, "L2-SPLIT", "Информационная стойка на дворовой встрече", "Городские инициативы", "Помогите гостям найти площадку. Место стойки координатор сообщит позже. В отчёте опишите смену.", "Общественный центр"},
		{2, 401, 25, "L1", demoReferenceTitle, "Городские инициативы", demoReferenceDescription, "Озеро Кабан"},
		{2, 401, 25, "L2-APPROVE", demoReferenceTitle, "Городские инициативы", demoReferenceDescription, "Озеро Кабан"},
		{2, 401, 36, "L1-REVIEW", demoReferenceTitle, "Городские инициативы", demoReferenceDescription, "Озеро Кабан"},
		{5, 204, 30, "REVISION", "Монтаж табличек для выставочного зала", "Культура", "Подготовьте таблички на месте. Координатор подтвердит план проведения позже.", "Выставочный зал на Кремлёвской"},
		{4, 101, 20, "CANCELLED", "Уборка дальнего выхода из парка", "Экология", "Уберите упаковку вдоль ограждения. Отчёт должен перечислить пройденные отрезки.", "Парк Урицкого"},
		{5, 201, 22, "DRAFT", "Подготовка маршрута книжной лекции", "Культура", "Сверьте схему прохода и предложите, где поставить указатели.", "Районная библиотека"},
	} {
		owner, err := demoOrganizer(ctx, s, f.owner)
		if err != nil {
			return err
		}
		demoS := s
		demoS.ReviewEnabled = f.key == "L1" || f.key == "L1-REVIEW" || f.key == "L2-APPROVE" || f.key == "L2-REJECT" || f.key == "L2-SPLIT"
		start := r.at(2+i, 12)
		if f.key == "L1" || f.key == "L2-APPROVE" || f.key == "L1-REVIEW" {
			// The stored reference is timed and has an unrestricted capacity.
			// Match its compatible fields without changing the existing anchor.
			start = r.at(11+i, 11)
		}
		input := TaskInput{Title: f.title, Description: f.description, Category: f.category, Location: f.location, Points: f.points, Customer: owner.Organization,
			WorkTypeIDs: []int64{f.work}, StartsAt: start.Unix(), EndsAt: start.Add(2 * time.Hour).Unix(),
			Steps: []Step{{ID: "report", Type: "report"}}}
		task, err := demoTask(ctx, demoS, "MODERATION-"+f.key, owner, input)
		if err != nil {
			return err
		}
		if f.key == "DRAFT" {
			continue
		}
		if f.key == "REVISION" && task.Status == "REJECTED" && task.Revision == 1 {
			input.Description = "Разместите таблички напротив двух витрин по согласованному плану. Проверьте читаемость с прохода. В отчёте перечислите места установки."
			task, err = demoS.SaveTask(ctx, owner, task.ID, input)
			if err != nil {
				return err
			}
		}
		if task.Status == "DRAFT" {
			task, err = demoS.SubmitTask(ctx, owner, task.ID, task.VersionID)
			if err != nil {
				return err
			}
		}
		if f.key == "REVISION" && task.Revision == 1 && task.Status == "SUBMITTED" {
			task, err = demoS.DecideTask(ctx, moderator, task.ID, task.VersionID, "reject", "Укажите места установки и порядок приёмки. Общей ссылки на будущий план недостаточно.")
			if err != nil {
				return err
			}
			input.Description = "Разместите таблички напротив двух витрин по согласованному плану. Проверьте читаемость с прохода. В отчёте перечислите места установки."
			task, err = demoS.SaveTask(ctx, owner, task.ID, input)
			if err != nil {
				return err
			}
			task, err = demoS.SubmitTask(ctx, owner, task.ID, task.VersionID)
			if err != nil {
				return err
			}
		}
		if f.key == "CANCELLED" {
			if task.Status == "SUBMITTED" {
				task, err = demoS.DecideTask(ctx, moderator, task.ID, task.VersionID, "approve", "Место и объём уборки согласованы.")
				if err != nil {
					return err
				}
			}
			if task.Status == "PUBLISHED" && r.realTime.Unix() < task.EndsAt {
				if _, err := demoS.Enroll(ctx, 7, task.ID); err != nil {
					return err
				}
				if _, err := demoS.CancelTask(ctx, owner, task.ID, task.VersionID, "Вход закрыт по заявке службы парка."); err != nil {
					return err
				}
			}
		}
		if !demoS.ReviewEnabled || (task.Status != "SUBMITTED" && task.Status != "VERIFYING") {
			continue
		}
		job, err := demoS.claimReviewVersion(ctx, task.VersionID)
		if err != nil {
			return err
		}
		result := moderation.ReviewResult{}
		if f.key == "L1" || f.key == "L1-REVIEW" || f.key == "L2-APPROVE" {
			result.Semantic, err = demoS.semanticReview(ctx, embedder, job)
			if err != nil {
				return fmt.Errorf("%s: %w", f.key, err)
			}
			if f.key != "L2-APPROVE" {
				done, err := demoS.publishFromReference(ctx, job, result.Semantic)
				if err != nil {
					return err
				}
				if done {
					continue
				}
				if f.key == "L1" {
					return fmt.Errorf("L1 analogue did not qualify for task %d", task.ID)
				}
			}
		}
		if f.key == "L1-REVIEW" {
			if err := demoS.finishReview(ctx, job, result, false); err != nil {
				return err
			}
			continue
		}
		result.Origin = preparedDemo
		readers := moderation.SnapshotReaders(job.input)
		specs := map[string][2]struct {
			verdict, summary string
			score            float64
		}{
			"L2-APPROVE": {{"APPROVE", "За отчёт предусмотрено 25 баллов при лимите 100. Уборка берега и отчёт о работе совпадают с проверенным историческим образцом.", .97},
				{"APPROVE", "Указано конкретное место у озера Кабан и наблюдаемое действие — сбор мусора. Отчёт должен описать работу. Условия совместимы с доверенным образцом.", .96}},
			"L2-REJECT": {{"REJECT", "В заявке предусмотрен приём наличных средств. Категория несогласованных сборов запрещена текущей демонстрационной политикой независимо от количества баллов.", .99},
				{"REJECT", "Текст поручает волонтёрам принимать деньги и вести учёт сумм. Это именно сбор средств, а не организация навигации или подготовка площадки.", .98}},
			"L2-SPLIT": {{"APPROVE", "За смену предложено 28 баллов, что ниже лимита. Текстовый отчёт допустим для городских инициатив.", .95},
				{"REVIEW", "Обозначен общественный центр, но точку стойки обещают сообщить позднее. По текущему заданию невозможно определить место смены и проверить её границы.", .81}},
		}[f.key]
		for n, reader := range readers {
			payload, err := reader.Read(job.input.VersionID)
			if err != nil {
				return err
			}
			evidence, ok := payload["evidence_id"].(string)
			if !ok || evidence == "" {
				return ErrInvalid
			}
			name := []string{"policy", "risk"}[n]
			spec := specs[n]
			finding := moderation.SpecialistResult{Name: name, Status: "COMPLETE", Verdict: spec.verdict, Summary: spec.summary, Score: &spec.score,
				EvidenceID: evidence, Events: []moderation.ToolEvent{{Tool: reader.Tool, EvidenceID: evidence}}}
			if spec.verdict == "REJECT" {
				finding.RuleID = job.input.ProhibitedRule
			}
			result.Agents = append(result.Agents, finding)
		}
		if err := demoS.finishReview(ctx, job, result, false); err != nil {
			return err
		}
	}
	return nil
}
