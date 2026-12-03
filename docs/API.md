# HTTP и SQLite

## Границы и владение

| Модуль | Владелец | Контракт |
|---|---|---|
| HTTP, сессии, задачи, участие, баллы, награды, оболочка Svelte и миграции | Б | HTTP проверяет роль, доменный сервис проверяет владельца и переход состояния. SQLite — источник состояния. |
| Модерация, семантика, агенты, воркер, экран модерации | А | Заявка передаётся по ID редакции. Семантика возвращает совпадения с ID доказательств, агенты — структурированные выводы и трассу. Decision Engine возвращает исход и объяснение. Commit сверяет редакцию, статус, lease и политику. |
| Интеграция | Б | А согласует новые миграции и маршруты с Б. Модели и их инструменты не пишут в таблицы ядра. Сетевые вызовы выполняются вне транзакций. |

## HTTP-контракт

Префикс `/api/v1`. Идентификаторы — целые числа, время — Unix seconds UTC, имена полей — snake_case. Успешная запись возвращает объект ресурса, удаление сессии — 204. Ошибки имеют вид `{"code":"invalid_request","message":"…","details":{}}`. Используются 400 для некорректного запроса, 401 для отсутствующей сессии, 403 для запрещённой роли, 404 для недоступного ресурса и 409 для конфликта состояния.

Сессия передаётся в HttpOnly SameSite=Lax cookie. Мутации браузера проверяют origin. `GET /healthz` проверяет приложение и SQLite.

| Метод и путь | Доступ | Тело или результат |
|---|---|---|
| GET /demo/accounts | demo mode | Массив `{id,name,role,organization}` |
| POST /session | demo mode | `{user_id}` → аккаунт и cookie |
| GET /me, DELETE /session | сессия | Аккаунт или 204 |
| GET /tasks, GET /tasks/{id} | житель | Опубликованные задания |
| GET /organizer/tasks | организатор | Свои задания |
| POST /tasks, PATCH /tasks/{id} | организатор | Поля TaskInput; PATCH отправляет полную форму черновика или новой редакции |
| POST /tasks/{id}/submit | владелец | `{version_id}` → задача |
| GET /moderation/tasks | модератор | Очередь и последнее решение по редакции |
| POST /moderation/tasks/{id}/decision | модератор | `{version_id,action,reason}`; action: `approve`, `return`, `reject` |
| POST /tasks/{id}/participations | житель | → Participation, повтор возвращает существующую запись |
| GET /me/participations | житель | Массив Participation |
| POST /participations/{id}/report | владелец | `{text,attachment_ids?}` → Participation |
| POST /participations/{id}/survey | владелец | `{answers:{"question_id":"option_id"}}` → Participation |
| GET /organizer/tasks/{id}/participations | организатор | Очередь своего задания |
| POST /participations/{id}/review | организатор | `{action,reason}`; action: `approve`, `return`, `reject` |
| GET /me/points | житель | `{balance}` |
| GET /rewards | житель | Массив `{id,name,price,stock}` |
| POST /rewards/{id}/redeem | житель | `{idempotency_key}` → Redemption. Ключ привязан к жителю, повтор с другой наградой даёт 409. |
| GET /me/redemptions | житель | Массив Redemption |

`TaskInput` содержит `title,description,category,points,starts_at,ends_at,location,steps`. Задача добавляет `id,version_id,revision,organizer_id,status,decision?`. `steps` — упорядоченный список объектов `{id,type,questions?,photo_required?,minimum_seconds?}`. В первом сквозном сценарии используется один шаг `report` или `survey`. Вопрос опроса задаётся объектом `{id,text,options:[{id,text}]}` с обязательным выбором одного варианта.

`Participation` содержит `id,task_id,version_id,resident_id,status,report?,review_reason?`. `Redemption` содержит `id,reward_id,price,code,created_at`.

Следующие операции по PLAN.md используют тот же префикс и правила доступа.

| Метод и путь | Тело или результат |
|---|---|
| GET /moderation/tasks/{id}/runs | Модератор получает запуск проверки текущей редакции |
| GET /moderation/settings, PATCH /moderation/settings | Версия, глобальные пороги и настройки по категории |
| GET /moderation/stats | Счётчики решений и очередь аудита |
| POST /participations/{id}/attachments, GET /attachments/{id} | Multipart `file` → `{id}`; выдача ограничена владельцем и организатором |
| POST /participations/{id}/code | `{step_id,code}` → Participation |
| POST /organizer/tasks/{id}/attendance/phase | `{phase,action}`, фаза `check_in` или `check_out`, действие `open` или `close` |
| GET /organizer/tasks/{id}/attendance/qr | `{token,expires_at}` |
| POST /participations/{id}/attendance | `{step_id,token}` → Participation |

Текущий ответ `runs` содержит `version_id,status,model,agents`. Статус запуска принимает значения `NONE,QUEUED,RUNNING,DONE,FAILED,CANCELLED`. Агент возвращает `name,status,verdict?,evidence_id?,summary?,events`. Событие фиксирует фактический вызов Go-инструмента и возвращённую ссылку на доказательство `{tool,evidence_id}`. По завершении или сбое заявка переходит в `HUMAN_REVIEW`. Решение модератора во время проверки отменяет её для этой редакции.

Расширение ответа `runs` для L0/L1 содержит `version_id,status,policy_version,settings_version,rules,matches,agents`. Совпадение содержит `version_id,score,matching_fields,changed_fields,eligible`. Агент содержит `name,status,verdict,score,findings,events`. Элемент `findings` содержит `rule_id,severity,evidence_refs,summary`, событие инструмента содержит `tool,status,duration_ms,summary`.

Настройки передаются как `{version,global,categories}`, где ключи `categories` — категории заявки. Глобальные настройки поддерживают `semantic_auto_enabled,semantic_approve_threshold,agent_auto_approve_enabled,agent_approve_threshold,agent_auto_reject_enabled,agent_reject_threshold,post_approval_audit_rate,semantic_top_k`. Категория переопределяет только переданные поля. PATCH содержит ожидаемую версию и изменения. Устаревшая версия даёт 409.

## SQL-схема ядра

Исполняемая схема — миграция [00001_core.sql](../internal/storage/migrations/00001_core.sql). Редакция фиксируется при отправке. Возврат и повторная подача создают новую редакцию. Баланс считается по реестру. Начисление и обмен фиксируются короткими транзакциями.

```sql
CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('resident','organizer','moderator')),
    organization TEXT NOT NULL DEFAULT ''
);
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    expires_at INTEGER NOT NULL
);
CREATE TABLE tasks (
    id INTEGER PRIMARY KEY,
    organizer_id INTEGER NOT NULL REFERENCES users(id),
    status TEXT NOT NULL CHECK (status IN ('DRAFT','SUBMITTED','VERIFYING','HUMAN_REVIEW',
        'PUBLISHED','CHANGES_REQUESTED','REJECTED','COMPLETED','CANCELLED')),
    current_version_id INTEGER NOT NULL,
    FOREIGN KEY (id, current_version_id) REFERENCES task_versions(task_id, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE task_versions (
    id INTEGER PRIMARY KEY,
    task_id INTEGER NOT NULL REFERENCES tasks(id),
    revision INTEGER NOT NULL CHECK (revision > 0),
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    category TEXT NOT NULL,
    points INTEGER NOT NULL CHECK (points > 0),
    starts_at INTEGER NOT NULL,
    ends_at INTEGER NOT NULL CHECK (ends_at > starts_at),
    location TEXT NOT NULL,
    verification_json TEXT NOT NULL CHECK (json_valid(verification_json)),
    UNIQUE (task_id, revision),
    UNIQUE (task_id, id)
);
CREATE TABLE moderation_decisions (
    id INTEGER PRIMARY KEY,
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    actor_id INTEGER REFERENCES users(id),
    outcome TEXT NOT NULL CHECK (outcome IN ('PUBLISHED','CHANGES_REQUESTED','REJECTED','HUMAN_REVIEW','CANCELLED')),
    source TEXT NOT NULL CHECK (source IN ('HUMAN','RULE','SEMANTIC','AGENT')),
    reason TEXT NOT NULL,
    evidence_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(evidence_json)),
    policy_version TEXT,
    settings_version INTEGER,
    audit_pending INTEGER NOT NULL DEFAULT 0 CHECK (audit_pending IN (0,1)),
    created_at INTEGER NOT NULL
);
CREATE TABLE participations (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    task_id INTEGER NOT NULL,
    version_id INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('IN_PROGRESS','PENDING_REVIEW','REWARDED','CHANGES_REQUESTED','REJECTED')),
    UNIQUE (resident_id, task_id),
    FOREIGN KEY (task_id, version_id) REFERENCES task_versions(task_id, id)
);
CREATE TABLE verification_results (
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    step_id TEXT NOT NULL,
    evidence_json TEXT NOT NULL CHECK (json_valid(evidence_json)),
    PRIMARY KEY (participation_id, step_id)
);
CREATE TABLE report_events (
    id INTEGER PRIMARY KEY,
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    actor_id INTEGER NOT NULL REFERENCES users(id),
    action TEXT NOT NULL CHECK (action IN ('SUBMITTED','APPROVED','CHANGES_REQUESTED','REJECTED')),
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE TABLE rewards (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    price INTEGER NOT NULL CHECK (price > 0)
);
CREATE TABLE reward_codes (
    id INTEGER PRIMARY KEY,
    reward_id INTEGER NOT NULL REFERENCES rewards(id),
    code TEXT NOT NULL UNIQUE,
    UNIQUE (id, reward_id)
);
CREATE TABLE redemptions (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    reward_id INTEGER NOT NULL REFERENCES rewards(id),
    code_id INTEGER NOT NULL UNIQUE,
    idempotency_key TEXT NOT NULL,
    price INTEGER NOT NULL CHECK (price > 0),
    created_at INTEGER NOT NULL,
    FOREIGN KEY (code_id, reward_id) REFERENCES reward_codes(id, reward_id),
    UNIQUE (resident_id, idempotency_key)
);
CREATE TABLE point_transactions (
    id INTEGER PRIMARY KEY,
    resident_id INTEGER NOT NULL REFERENCES users(id),
    delta INTEGER NOT NULL,
    participation_id INTEGER UNIQUE REFERENCES participations(id),
    redemption_id INTEGER UNIQUE REFERENCES redemptions(id),
    created_at INTEGER NOT NULL,
    CHECK ((delta > 0 AND participation_id IS NOT NULL AND redemption_id IS NULL) OR
           (delta < 0 AND participation_id IS NULL AND redemption_id IS NOT NULL))
);
CREATE INDEX points_by_resident ON point_transactions(resident_id);
CREATE INDEX tasks_by_status ON tasks(status);
CREATE INDEX participations_by_task ON participations(task_id);
```

Миграция [00002_embeddings.sql](../internal/storage/migrations/00002_embeddings.sql) хранит float32-векторы в SQLite. Ключ области проверки — `task_versions.id`. Пространство векторов определяется моделью, digest, размерностью и версией предобработки.

```sql
CREATE TABLE task_embeddings (
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    text_hash BLOB NOT NULL,
    model TEXT NOT NULL,
    digest TEXT NOT NULL,
    preprocessing TEXT NOT NULL,
    dimension INTEGER NOT NULL CHECK (dimension > 0),
    vector BLOB NOT NULL CHECK (length(vector) = 4 * dimension),
    PRIMARY KEY (version_id, model, digest, preprocessing)
);
```

Миграция [00003_review_jobs.sql](../internal/storage/migrations/00003_review_jobs.sql) хранит очередь, lease и результаты локальной проверки по редакции.

```sql
CREATE TABLE verification_jobs (
    id INTEGER PRIMARY KEY,
    version_id INTEGER NOT NULL UNIQUE REFERENCES task_versions(id),
    status TEXT NOT NULL CHECK (status IN ('QUEUED','RUNNING','DONE','CANCELLED','FAILED')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 2),
    available_at INTEGER NOT NULL,
    lease_until INTEGER,
    claim_token TEXT,
    model TEXT,
    result_json TEXT CHECK (result_json IS NULL OR json_valid(result_json)),
    CHECK (status <> 'RUNNING' OR (lease_until IS NOT NULL AND claim_token IS NOT NULL))
);
CREATE INDEX verification_jobs_ready ON verification_jobs(status, available_at);
```

Таблицы следующей миграции модерации

| Таблица | Ключи и данные |
|---|---|
| `moderation_settings` | Версия, область (глобальная или категория), настройки, автор и время; версия используется при фиксации решения |
| `agent_runs`, `agent_events` | Задача проверки, номер попытки и агент; вывод, доказательства, время; дочерние события содержат имена инструментов и очищенные выдержки из результатов |
| `audit_log` | Актор, действие, сущность, время, детали |

Миграция участия добавит вложения, одноразовые коды, QR-сессии и события посещения, уникальные по участию и фазе.

### Проект SQL для следующих миграций

```sql
CREATE TABLE moderation_settings (
    version INTEGER NOT NULL,
    category TEXT NOT NULL DEFAULT '',
    config_json TEXT NOT NULL CHECK (json_valid(config_json)),
    actor_id INTEGER NOT NULL REFERENCES users(id),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (version, category)
);
CREATE TABLE agent_runs (
    id INTEGER PRIMARY KEY,
    job_id INTEGER NOT NULL REFERENCES verification_jobs(id),
    attempt INTEGER NOT NULL,
    agent TEXT NOT NULL,
    model TEXT NOT NULL,
    status TEXT NOT NULL,
    verdict_json TEXT CHECK (verdict_json IS NULL OR json_valid(verdict_json)),
    started_at INTEGER NOT NULL,
    finished_at INTEGER,
    UNIQUE (job_id, attempt, agent)
);
CREATE TABLE agent_events (
    run_id INTEGER NOT NULL REFERENCES agent_runs(id),
    seq INTEGER NOT NULL,
    type TEXT NOT NULL,
    tool TEXT,
    sanitized_json TEXT NOT NULL CHECK (json_valid(sanitized_json)),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (run_id, seq)
);
CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY,
    actor_id INTEGER REFERENCES users(id),
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    metadata_json TEXT NOT NULL CHECK (json_valid(metadata_json)),
    created_at INTEGER NOT NULL
);
CREATE TABLE attachments (
    id INTEGER PRIMARY KEY,
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    owner_id INTEGER NOT NULL REFERENCES users(id),
    storage_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    bytes INTEGER NOT NULL CHECK (bytes > 0),
    content_hash BLOB NOT NULL
);
CREATE TABLE one_time_codes (
    token_hash BLOB PRIMARY KEY,
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    step_id TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    consumed_by INTEGER REFERENCES participations(id),
    consumed_at INTEGER,
    CHECK ((consumed_by IS NULL) = (consumed_at IS NULL))
);
CREATE TABLE attendance_sessions (
    id INTEGER PRIMARY KEY,
    version_id INTEGER NOT NULL REFERENCES task_versions(id),
    step_id TEXT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN ('check_in','check_out')),
    opened_at INTEGER NOT NULL,
    closed_at INTEGER
);
CREATE UNIQUE INDEX one_active_attendance_phase
    ON attendance_sessions(version_id, step_id) WHERE closed_at IS NULL;
CREATE TABLE attendance_events (
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    session_id INTEGER NOT NULL REFERENCES attendance_sessions(id),
    step_id TEXT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN ('check_in','check_out')),
    occurred_at INTEGER NOT NULL,
    PRIMARY KEY (participation_id, step_id, phase)
);
```
