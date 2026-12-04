package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/reportverify"
)

const taskQuery = `SELECT t.id, t.organizer_id, t.status, v.id, v.revision, v.title, v.description,
	v.category, v.points, v.starts_at, v.ends_at, v.schedule, COALESCE(v.report_due_at,0), v.location, COALESCE(v.district_code,''), v.verification_json,v.capacity,v.customer,v.expected_minutes,v.report_verification_json,` + occupiedSeats + `,` + workTypeJSON + `,
	d.outcome, d.source, d.reason, COALESCE(d.audit_pending,0),
 COALESCE(a.trusted,0),COALESCE(json_extract(d.evidence_json,'$.rule_id'),''),
 i.id IS NOT NULL, COALESCE(i.id,0), COALESCE(i.created_at,0), COALESCE(j.status,''),
 CASE WHEN j.status='RUNNING' THEN COALESCE(j.active_stage,'') ELSE '' END,
 COALESCE(NULLIF(` + OrganizationNameSQL + `,''),u.name),u.name,` + OrganizationNameSQL + `,
 json_extract(j.result_json,'$.semantic.matches[0].score'),
 COALESCE((SELECT json_extract(value,'$.verdict') FROM json_each(j.result_json,'$.agents')
   WHERE json_extract(value,'$.name')='risk' LIMIT 1),'') FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
	LEFT JOIN moderation_decisions d ON d.id=(SELECT MAX(id) FROM moderation_decisions WHERE version_id=v.id)
 LEFT JOIN moderation_anchors a ON a.version_id=v.id
 LEFT JOIN verification_jobs j ON j.version_id=v.id
 LEFT JOIN impact_posts i ON i.task_id=t.id JOIN users u ON u.id=t.organizer_id`

func scanTask(row scanner) (Task, error) {
	var task Task
	var raw, workJSON, reportSettings string
	var outcome, source, reason sql.NullString
	var auditPending bool
	var ruleID string
	err := row.Scan(&task.ID, &task.OrganizerID, &task.Status, &task.VersionID, &task.Revision, &task.Title,
		&task.Description, &task.Category, &task.Points, &task.StartsAt, &task.EndsAt, &task.Schedule, &task.ReportDueAt, &task.Location, &task.District, &raw, &task.Capacity, &task.Customer, &task.ExpectedMinutes, &reportSettings, &task.Occupied, &workJSON,
		&outcome, &source, &reason, &auditPending, &task.ReferenceTrusted, &ruleID, &task.ImpactPublished, &task.ResultPostID, &task.ResultsPublishedAt,
		&task.ReviewStatus, &task.ReviewStage, &task.OrganizerName, &task.OrganizerPerson, &task.OrganizerOrganization, &task.Similarity, &task.RiskVerdict)
	if err != nil {
		return task, missing(err)
	}
	if err := json.Unmarshal([]byte(workJSON), &task.WorkTypes); err != nil {
		return task, err
	}
	for _, work := range task.WorkTypes {
		task.WorkTypeIDs = append(task.WorkTypeIDs, work.ID)
	}
	if reportSettings != "{}" {
		var settings reportverify.Settings
		if err := json.Unmarshal([]byte(reportSettings), &settings); err != nil {
			return task, err
		}
		task.ReportVerification = &settings
	}
	task.updateFree()
	task.Steps, err = parseSteps(raw)
	if outcome.Valid {
		task.Decision = &Decision{Outcome: outcome.String, Source: source.String, Reason: reason.String, AuditPending: auditPending, RuleID: ruleID}
	}
	return task, err
}

func (task *Task) updateFree() {
	task.Free = nil
	if task.Capacity > 0 {
		free := max(0, task.Capacity-task.Occupied)
		task.Free = &free
	}
}

func scanPublicTask(row scanner) (Task, error) {
	task, err := scanTask(row)
	task.Decision, task.Similarity, task.ReferenceTrusted = nil, nil, false
	task.ReportVerification = nil
	task.ReviewStatus, task.ReviewStage, task.RiskVerdict = "", "", ""
	return task, err
}

func (s Store) Tasks(ctx context.Context, actor Account) ([]Task, error) {
	query := taskQuery
	var args []any
	switch actor.Role {
	case "resident":
		query += " WHERE t.status='PUBLISHED'"
	case "organizer":
		query += " WHERE t.organizer_id=?"
		args = append(args, actor.ID)
	case "moderator":
		query += " WHERE t.status<>'DRAFT'"
	default:
		return nil, ErrInvalid
	}
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY t.id DESC", args...)
	if err != nil {
		return nil, err
	}
	tasks, err := collect(rows, scanTask)
	if actor.Role == "resident" {
		for i := range tasks {
			tasks[i].Decision = nil
			tasks[i].ReportVerification = nil
			tasks[i].ReferenceTrusted = false
			tasks[i].ReviewStatus, tasks[i].ReviewStage, tasks[i].RiskVerdict = "", "", ""
			tasks[i].Similarity = nil
		}
	}
	return tasks, err
}

func (s Store) PublishedTask(ctx context.Context, id int64) (Task, error) {
	return scanPublicTask(s.DB.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.status='PUBLISHED'", id))
}

func (s Store) SaveTask(ctx context.Context, actor Account, id int64, input TaskInput) (Task, error) {
	return s.saveTask(ctx, actor, id, input, "")
}

func (s Store) saveTask(ctx context.Context, actor Account, id int64, input TaskInput, demoKey string) (task Task, err error) {
	if input.Schedule == "" {
		input.Schedule = "timed"
	}
	input.Customer = strings.TrimSpace(input.Customer)
	reportSettings := "{}"
	if input.ReportVerification != nil {
		settings := *input.ReportVerification
		settings.Criteria = slices.Clone(settings.Criteria)
		if !settings.Normalize() || settings.Enabled && !slices.ContainsFunc(input.Steps, func(step Step) bool {
			return step.Type == "report" || step.Type == "photo" || step.Type == "manual"
		}) {
			return task, ErrInvalid
		}
		if settings.Enabled && slices.ContainsFunc(input.Steps, func(step Step) bool {
			return (step.Type == "photo" || step.Type == "report") && step.PhotoRequired
		}) && !slices.ContainsFunc(settings.Criteria, func(criterion reportverify.Criterion) bool {
			return criterion.Kind == "visual"
		}) {
			return task, ErrInvalid
		}
		raw, err := json.Marshal(settings)
		if err != nil {
			return task, err
		}
		reportSettings = string(raw)
	}
	if !validateTask(input) || (id == 0 && len(input.WorkTypeIDs) == 0) {
		return task, ErrInvalid
	}
	steps, err := json.Marshal(input.Steps)
	if err != nil {
		return task, err
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		compatible, err := compatibleWorkTypes(ctx, tx, input.Category, input.WorkTypeIDs)
		if err != nil {
			return err
		}
		if !compatible {
			return ErrInvalid
		}
		if input.District != "" {
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM city_districts WHERE code=?)", input.District).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrInvalid
			}
		}
		revision := 1
		if id == 0 {
			if input.Customer == "" {
				if err := tx.QueryRowContext(ctx, "SELECT "+OrganizationNameSQL+" FROM users u WHERE u.id=? AND u.role='organizer'", actor.ID).Scan(&input.Customer); err != nil {
					return missing(err)
				}
				input.Customer = strings.TrimSpace(input.Customer)
				if input.Customer == "" || !validateTask(input) {
					return ErrInvalid
				}
			}
			row := tx.QueryRowContext(ctx, "INSERT INTO tasks(organizer_id,status,current_version_id) VALUES (?,'DRAFT',0) RETURNING id", actor.ID)
			if err := row.Scan(&id); err != nil {
				return err
			}
		} else {
			current, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.organizer_id=?", id, actor.ID))
			if err != nil {
				return err
			}
			if input.Customer == "" && current.Customer != "" {
				return ErrInvalid
			}
			if len(input.WorkTypeIDs) == 0 && (len(current.WorkTypes) > 0 || input.Category != current.Category) {
				return ErrInvalid
			}
			if input.Capacity > 0 && input.Capacity < current.Occupied {
				return ErrConflict
			}
			switch current.Status {
			case "DRAFT", "CHANGES_REQUESTED", "REJECTED":
				revision = current.Revision + 1
			default:
				return ErrConflict
			}
		}
		var version int64
		err = tx.QueryRowContext(ctx, `INSERT INTO task_versions
			(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json,district_code,schedule,report_due_at,capacity,customer,expected_minutes,report_verification_json)
			VALUES (?,?,?,?,?,?,?,?,?,?,NULLIF(?,''),?,NULLIF(?,0),?,?,?,?) RETURNING id`, id, revision, input.Title, input.Description,
			input.Category, input.Points, input.StartsAt, input.EndsAt, input.Location, string(steps), input.District, input.Schedule, input.ReportDueAt, input.Capacity, input.Customer, input.ExpectedMinutes, reportSettings).Scan(&version)
		if err != nil {
			return err
		}
		if err := setWorkTypes(ctx, tx, version, input.Category, input.WorkTypeIDs); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE tasks SET status='DRAFT',current_version_id=? WHERE id=?", version, id); err != nil {
			return err
		}
		if demoKey != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_audit(actor_id,action,entity_id,details_json,created_at)
				VALUES (?,?,?,'{"synthetic":true}',?)`, actor.ID, demoKey, id, s.Now().Unix()); err != nil {
				return err
			}
		}
		task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
		return err
	})
	return task, err
}

func (s Store) SubmitTask(ctx context.Context, actor Account, id, version int64) (task Task, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.organizer_id=?", id, actor.ID))
		if err != nil {
			return err
		}
		if task.VersionID != version || task.Status != "DRAFT" || task.EndsAt <= s.Now().Unix() {
			return ErrConflict
		}
		compatible, err := compatibleWorkTypes(ctx, tx, task.Category, task.WorkTypeIDs)
		if err != nil {
			return err
		}
		if !compatible {
			return ErrInvalid
		}
		task.Status = "SUBMITTED"
		decision, checks, err := s.evaluateSubmission(ctx, tx, task, actor.Organization)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(checks)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_submission_trace(version_id,policy_version,checks_json)
			VALUES (?,?,?)`, version, s.Policy.Version, string(raw)); err != nil {
			return err
		}
		if decision != nil {
			evidence, err := json.Marshal(decision.Evidence)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions
				(version_id,outcome,source,reason,evidence_json,policy_version,created_at)
				VALUES (?,?,'RULE',?,?,?,?)`, version, decision.Outcome, decision.Reason,
				string(evidence), s.Policy.Version, s.Now().Unix())
			if err != nil {
				return err
			}
			task.Status = decision.Outcome
			task.Decision = &Decision{Outcome: decision.Outcome, Source: "RULE", Reason: decision.Reason}
		}
		if decision == nil && s.Policy.ProhibitedCategory(task.Category) {
			const reason = "Демонстрационная политика запрещает публикацию в этой категории"
			_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,outcome,source,reason,
				evidence_json,policy_version,created_at) VALUES (?,'HUMAN_REVIEW','RULE',?,?,?,?)`,
				version, reason, `{"rule_id":"DEMO_PROHIBITED_CATEGORY"}`, s.Policy.Version, s.Now().Unix())
			if err != nil {
				return err
			}
			task.Decision = &Decision{Outcome: "HUMAN_REVIEW", Source: "RULE", Reason: reason, RuleID: moderation.ProhibitedCategoryRule}
			if !s.ReviewEnabled {
				task.Status = "HUMAN_REVIEW"
			}
		}
		if s.ReviewEnabled && task.Status == "SUBMITTED" {
			if _, err := tx.ExecContext(ctx, "INSERT INTO verification_jobs(version_id,status,available_at) VALUES (?,'QUEUED',?)",
				version, s.Now().Unix()); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, "UPDATE tasks SET status=? WHERE id=?", task.Status, id); err != nil {
			return err
		}
		return s.taskDecisionNotification(ctx, tx, version, task.Status)
	})
	return task, err
}

func (s Store) DecideTask(ctx context.Context, actor Account, id, version int64, action, reason string) (task Task, err error) {
	outcome := map[string]string{"approve": "PUBLISHED", "reject": "REJECTED"}[action]
	reason = strings.TrimSpace(reason)
	if outcome == "" || len(reason) > 2000 {
		return task, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
		if err != nil {
			return err
		}
		if task.VersionID != version {
			return ErrConflict
		}
		switch task.Status {
		case "SUBMITTED", "HUMAN_REVIEW", "VERIFYING":
		default:
			return ErrConflict
		}
		if outcome == "PUBLISHED" && (task.EndsAt <= s.Now().Unix() || s.Policy.ProhibitedCategory(task.Category)) {
			return ErrConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,created_at)
			VALUES (?,?,?,'HUMAN',?,?)`, version, actor.ID, outcome, reason, s.Now().Unix())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status='CANCELLED',lease_until=NULL,claim_token=NULL
			WHERE version_id=? AND status IN ('QUEUED','RUNNING')`, version); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE tasks SET status=? WHERE id=?", outcome, id); err != nil {
			return err
		}
		err = s.taskDecisionNotification(ctx, tx, version, outcome)
		task.Status = outcome
		task.Decision = &Decision{Outcome: outcome, Source: "HUMAN", Reason: reason}
		return err
	})
	return task, err
}

func (s Store) submissionDecision(ctx context.Context, tx *sql.Tx, task Task, organization string) (*moderation.Decision, error) {
	decision, _, err := s.evaluateSubmission(ctx, tx, task, organization)
	return decision, err
}

func (s Store) evaluateSubmission(ctx context.Context, tx *sql.Tx, task Task, organization string) (*moderation.Decision, []RuleCheck, error) {
	checks := []RuleCheck{
		{ID: "TASK_WINDOW", Status: "PASS", Detail: "Срок задания действовал при подаче"},
		{ID: "DEMO_PERSONAL_DATA_CATEGORY", Status: "SKIPPED", Detail: "Запрет на сбор персональных данных"},
		{ID: "DEMO_POINTS_CAP", Status: "SKIPPED", Detail: fmt.Sprintf("Баллы заявки: %d. Лимит: %d", task.Points, s.Policy.MaxPoints)},
		{ID: "DEMO_DUPLICATE_EVENT", Status: "SKIPPED", Detail: "Поиск активного задания с тем же названием, местом и временем в организации"},
		{ID: moderation.ProhibitedCategoryRule, Status: "SKIPPED", Detail: "Запрет публикации в указанной категории"},
	}
	workCheck := RuleCheck{ID: "WORK_TYPES", Status: "SKIPPED", Detail: "В исторической редакции типы работ не указаны"}
	if len(task.WorkTypes) > 0 {
		names := make([]string, 0, len(task.WorkTypes))
		for _, work := range task.WorkTypes {
			names = append(names, work.Name)
		}
		workCheck.Status, workCheck.Detail = "PASS", strings.Join(names, ", ")
	}
	checks = append(checks, workCheck)

	if decision := s.Policy.HardCategoryDecision(task.Category); decision != nil {
		checks[1].Status, checks[1].Detail = "FAIL", decision.Reason
		return decision, checks, nil
	}
	checks[1].Status = "PASS"
	if decision := s.Policy.CheckPoints(task.Points); decision != nil {
		checks[2].Status = "FAIL"
		return decision, checks, nil
	}
	checks[2].Status = "PASS"
	rows, err := tx.QueryContext(ctx, `SELECT v.id, v.title, v.location
		FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
		JOIN users u ON u.id=t.organizer_id
		WHERE t.id<>? AND v.starts_at=? AND v.ends_at>? AND `+OrganizationNameSQL+`=?
		AND t.status IN ('SUBMITTED','VERIFYING','HUMAN_REVIEW','PUBLISHED')
		ORDER BY v.id`, task.ID, task.StartsAt, s.Now().Unix(), organization)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	title := normalize(task.Title)
	location := normalize(task.Location)
	for rows.Next() {
		var reference int64
		var candidateTitle, candidateLocation string
		if err := rows.Scan(&reference, &candidateTitle, &candidateLocation); err != nil {
			return nil, nil, err
		}
		if title == normalize(candidateTitle) && location == normalize(candidateLocation) {
			checks[3].Status = "FAIL"
			checks[3].Detail = fmt.Sprintf("Найдено совпадение с редакцией #%d", reference)
			return s.Policy.Duplicate(reference), checks, nil
		}
	}
	checks[3].Status = "PASS"
	checks[4].Status = "PASS"
	if s.Policy.ProhibitedCategory(task.Category) {
		checks[4].Status = "FAIL"
	}
	return nil, checks, rows.Err()
}

func normalize(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func (s Store) CancelTask(ctx context.Context, actor Account, id, version int64, reason string) (Task, error) {
	var task Task
	if !textValid(reason, 2000) {
		return task, ErrInvalid
	}
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var err error
		task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
		if err != nil {
			return err
		}
		if actor.Role != "moderator" && (actor.Role != "organizer" || task.OrganizerID != actor.ID) {
			return ErrMissing
		}
		if task.VersionID != version || task.Status != "PUBLISHED" {
			return ErrConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,
			policy_version,created_at) VALUES (?,?,'CANCELLED','HUMAN',?,?,?)`,
			version, actor.ID, reason, s.Policy.Version, s.Now().Unix())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE moderation_decisions SET audit_pending=0 WHERE version_id=?", version); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE moderation_anchors SET trusted=0 WHERE version_id=?", version); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE tasks SET status='CANCELLED' WHERE id=?", id)
		if err != nil {
			return err
		}
		if err := s.taskNotifications(ctx, tx, id, "TASK_CANCELLED", strconv.FormatInt(id, 10), "Мероприятие отменено", task.Title+" · "+reason); err != nil {
			return err
		}
		task.Status, task.ReferenceTrusted = "CANCELLED", false
		task.Decision = &Decision{Outcome: "CANCELLED", Source: "HUMAN", Reason: reason}
		return nil
	})
	return task, err
}
