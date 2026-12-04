# HTTP и SQLite

## Границы и владение

Один разработчик владеет всеми модулями. HTTP проверяет роль, доменный сервис проверяет владельца и переход состояния. SQLite — источник состояния. Модели и их инструменты не пишут в таблицы ядра. Сетевые вызовы выполняются вне транзакций. Commit проверяет редакцию, статус, lease и политику.

## HTTP-контракт

Префикс `/api/v1`. Идентификаторы — целые числа, время — Unix seconds UTC, имена полей — snake_case. Успешная запись возвращает объект ресурса, удаление сессии — 204. Ошибки имеют вид `{"code":"invalid_request","message":"…","details":{}}`. Используются 400 для некорректного запроса, 401 для отсутствующей сессии, 403 для запрещённой роли, 404 для недоступного ресурса и 409 для конфликта состояния.

Сессия передаётся в HttpOnly SameSite=Lax cookie. Мутации браузера проверяют origin. `GET /healthz` проверяет приложение и SQLite.

| Метод и путь | Доступ | Тело или результат |
|---|---|---|
| GET /demo/accounts | demo mode | Массив `{id,name,role,organization,district?}` |
| POST /session | demo mode | `{user_id}` → аккаунт и cookie |
| GET /me, DELETE /session | сессия | Аккаунт или 204 |
| GET /work-types | сессия | Активные типы работ с `id,code,name,category,order`. |
| GET /catalog | житель | Полный отфильтрованный каталог с данными о местах. |
| GET /tasks, GET /tasks/{id} | житель | Каталог и карточка содержат `customer`, имя автора `organizer_person` и организацию `organizer_organization`. Итоги модерации заявки недоступны жителю. Записанный житель также может открыть отменённое или завершённое задание. |
| GET /me/calendar?from={unix}&to={unix}&scope={all\|mine} | житель | События с `id,title,category,location,points,starts_at,ends_at,schedule,status,capacity,occupied,work_types?,available,participation?`. `all` показывает опубликованные доступные задания. `mine` включает собственные записи, в том числе отменённые. Без `scope` возвращается объединение для главной и профиля. |
| GET /organizer/tasks | организатор | Свои задания |
| GET /organizer/tasks/{id} | владелец | `{task,history,confirmed_participants}` с решениями по редакциям и комментариями модерации. Для завершённого задания возвращается число подтверждённых участников. Чужое задание возвращает 404 и при общей организации. |
| POST /tasks, PATCH /tasks/{id} | организатор | Полная форма TaskInput. При создании пустой `customer` заполняется из текущей организации аккаунта. Можно указать другого заказчика. Значение хранится в редакции. Старые записи без заказчика можно редактировать. `expected_minutes` — необязательная оценка для `untimed`; она не ограничивает выполнение. |
| POST /tasks/{id}/submit | владелец | `{version_id}` → задача |
| GET /moderation/tasks | модератор | Очередь и последнее решение по редакции. `review_status` — состояние фоновой задачи, `review_stage` — активный `L1` или `L2`. Проверки L0 выполняются при отправке и видны в трассе. `organizer_name` берётся из профиля организатора, `similarity` и `risk_verdict` — из фактического результата L1/L2 при его наличии. |
| POST /moderation/tasks/{id}/decision | модератор | `{version_id,action,reason?}`, где `reason` — необязательный комментарий. Действия `approve`, `reject`. Отклонённую заявку можно исправить и отправить новой редакцией. |
| PATCH /moderation/tasks/{id}/event | модератор | `{version_id,description,location,starts_at,ends_at,schedule?,report_due_at?,capacity?}` → согласованная новая редакция опубликованного мероприятия с уведомлением записанным жителям. |
| POST /tasks/{id}/participations | житель | → Participation, повтор активной записи возвращает существующее участие. При полном мероприятии или прекращённом участии — 409. |
| GET /me/participations | житель | Свои участия с текущим `status`, `review_result` для актуального отчёта, последним комментарием `review_reason` и начисленными баллами `awarded_points`. `review_history` доступна организатору-владельцу. |
| GET /me/notifications?before={id} | сессия | `{items,unread,next_before?}`. Событие содержит `id,task_id,kind,title,body,created_at,read`. |
| PUT /me/notifications/{id}/read, PUT /me/notifications/read-all | сессия | Отметка одного собственного или всех собственных уведомлений. |
| POST /participations/{id}/report | владелец | `{text,attachment_ids?}` → Participation. Для шага с обязательным фото нужен ID загруженного вложения. |
| POST /participations/{id}/evidence | владелец | `{kind,attachment_ids?}`, `kind=photo` или `manual`. Каждый шаг отправляется на проверку организатору. |
| DELETE /attachments/{id} | житель | Удаляет собственное вложение, если оно ещё не вошло в отчёт. |
| POST /participations/{id}/survey | владелец | `{answers:{"question_id":"option_id"}}` → Participation |
| GET /organizer/participations | организатор | Участия по всем своим заданиям для кабинета и очереди отчётов. |
| GET /organizer/tasks/{id}/participations | организатор | Очередь своего задания |
| GET /organizer/reports | организатор | Краткие карточки текущих редакций отправленных отчётов. |
| GET /organizer/reports/{id} | владелец задания | Текущая редакция по `report_id`, условия, фотоматериалы, ответы на опрос, критерии и история решений. Чужая или устаревшая редакция возвращает 404. |
| GET /organizer/reports/{id}/verification | владелец задания | ID события отправки `report_id`. Возвращает `{status,latest,attempts}` со структурированными заключениями, вызовами и длительностью. Чужой отчёт или отсутствующая проверка возвращает 404. |
| POST /participations/{id}/review | организатор | `{action,reason?,report_id?}`. Действия `approve` и `reject`. `return` поддерживается для прежних клиентов. |
| GET /leaderboard?period=month\|all | житель | `{period,entries,profile,xp,place?}` |
| PUT /me/leaderboard | житель | `{enabled}` → согласие и присвоенный псевдоним при публикации |
| POST /organizer/tasks/{id}/complete | владелец | `{version_id}` → завершённое задание. Доступно после окончания и разбора ожидающих отчётов. |
| POST /organizer/tasks/{id}/impact | владелец | Multipart `result`: JSON `{version_id,description,gratitude,metrics:[{label,value,unit}]}` с 1–5 показателями. Необязательные `photos` — до трёх PNG/JPEG по 5 МиБ. |
| GET /impact | сессия | `{posts,next_before?,summary,categories}` с фильтрами `category,district,before`. Флаг `demo` отмечает вымышленную демонстрационную публикацию. Сводка и категории возвращаются на первой странице. |
| GET /impact/{id} | сессия | Опубликованный результат по ID в том же формате, что элемент ленты. В заданиях `impact_published`, `result_post_id` и `results_published_at` выводятся из той же строки SQLite. Событие личного календаря возвращает `impact_published`. |
| GET /impact/photos/{id} | сессия | Фото, отдельно загруженное в опубликованные итоги. |
| PUT /impact/{id}/thanks, DELETE /impact/{id}/thanks | сессия | Установить или убрать «Спасибо». Повторы идемпотентны, ответ `{thanks,thanked}`. |
| GET /districts | сессия | Районы по убыванию XP. Каждый результат содержит код, название, XP, число подтверждений, уникальных участников и историческое время участия. |
| POST /participations/{id}/exclude | организатор | Исключает участника из своего задания, сохраняя историю и начисления. |
| POST /participations/{id}/withdraw | житель | Отменяет собственное незавершённое участие. |
| GET /me/points | житель | `{balance}` |
| GET /me/points/history?before={id} | житель | `{items,next_before?}`. Запись содержит `id,title,task_id?,delta,created_at`. История доступна только её владельцу. |
| GET /me/contribution | житель | `{balance,earned,spent,completed,rewards,time_seconds,xp,categories,months,level,achievements}` |
| GET /rewards | житель | Массив `{id,name,price,stock}` |
| POST /rewards/{id}/redeem | житель | `{idempotency_key}` → Redemption. Ключ привязан к жителю, повтор с другой наградой даёт 409. |
| GET /me/redemptions | житель | Массив Redemption |

`TaskInput` содержит `title,description,category,work_type_ids,points,capacity?,starts_at,ends_at,schedule?,report_due_at?,location,district?,steps`. Необязательный код `district` маркирует район задания для статистики. Задача добавляет `id,version_id,revision,organizer_id,status,decision?`. `steps` — упорядоченный список из одного–четырёх разных типов `report`, `photo`, `survey`, `manual`. `photo` принимает `photo_required,photo_min,photo_max,photo_requirements`. `photo_max` от 1 до 5, `photo_min` от 0 до максимума. Обязательные фото требуют положительного минимума. Для необязательного шага минимум применяется при выборе хотя бы одного фото. Новые редакции с `code` и `attendance` отклоняются, обработчики сохранены для исторических редакций. Участник подтверждает шаги последовательно. Вопрос опроса задаётся объектом `{id,text,options:[{id,text}]}` с обязательным выбором одного варианта.


Поля `capacity`, `occupied` и `free?` показывают лимит, занятость и свободные места. Лимит 0 означает отсутствие ограничения. Новое задание требует минимум один активный ID в `work_type_ids` из своей категории. В ответе `work_types` содержит названия типов. Существующие заявки без классификации читаются как прежде. При изменении опубликованного мероприятия через модератора типы сохраняются в новой редакции.

Каталог поддерживает `q,category,district,only_free,not_enrolled,from,to,min_points,max_points` и повторяемый параметр `work_type`. Каталог и календарь принимают `category` и `work_type`. Совпадение с одним выбранным типом достаточно, остальные группы фильтров объединяются через AND. Поиск по названию и описанию учитывает регистр кириллицы. Полное мероприятие остаётся в календаре, `available` показывает возможность записи.

Границы календаря `from` и `to` передаются парой в Unix-секундах UTC, максимальный диапазон 62 дня. Событие включается при `starts_at < to && ends_at > from`. Событие, которое заканчивается на левой границе или начинается на правой, исключается. Запрос без границ поддерживается для главной и профиля.

`starts_at` и `ends_at` задают период проведения мероприятия. Окончание строго позже начала. `schedule` принимает `timed`, `all_day` и `untimed`. По умолчанию используется `timed`. Для двух форматов без часов границы задаются в полночь по Казани (`Europe/Moscow`), правая граница — полночь после последнего дня. `report_due_at` задаёт отдельный срок подтверждения в Unix-секундах UTC и может совпадать с окончанием события или следовать за ним. При отсутствии срока действуют прежние границы. Организатор завершает задание после истечения срока и проверки ожидающих отчётов. В PATCH мероприятия отсутствие поля сохраняет текущий срок, а значение 0 сбрасывает его.

`Participation` содержит `id,task_id,version_id,resident_id,status,report?,report_id?,review_reason?,review_history?`. При проверке передавайте текущий `report_id` и необязательный `reason`. Действие `reject` разрешает повторную отправку. История содержит дату, действие и комментарий. `Redemption` содержит `id,reward_id,price,code,created_at`.

Проверка заявок и дополнительные способы подтверждения участия используют тот же префикс и правила доступа.

| Метод и путь | Тело или результат |
|---|---|
| GET /moderation/tasks/{id}/runs | Модератор получает запуск проверки текущей редакции и `author: {name, organization?}` из профиля организатора, создавшего задание. |
| GET /moderation/settings, PATCH /moderation/settings | Версия, глобальные пороги и настройки по категории |
| GET /moderation/stats | `{semantic_publications,pending_audit,auto_publications,auto_rejections,days,sources}`. `days` — автоматические и ручные решения за семь дней по Казани. `sources` содержит итоги по источникам решений. |
| PATCH /moderation/tasks/{id}/trust | `{version_id,trusted}` для редакции, согласованной или подтверждённой аудитом человеком |
| POST /moderation/tasks/{id}/audit | `{version_id,reason}` → подтверждение аудита публикации |
| POST /moderation/tasks/{id}/cancel, POST /organizer/tasks/{id}/cancel | `{version_id,reason}` → отменённое задание. Начисленные баллы сохраняются. |
| POST /participations/{id}/attachments, GET /attachments/{id} | Multipart `file` → `{id}`; выдача ограничена владельцем и организатором |
| POST /organizer/tasks/{id}/codes | → `{token,expires_at}`, одноразовый код сроком до 15 минут |
| POST /participations/{id}/code | `{step_id,code}` → Participation |
| POST /organizer/tasks/{id}/attendance/phase | `{phase,action}`, фаза `check_in` или `check_out`, действие `open` или `close` |
| GET /organizer/tasks/{id}/attendance/qr | `{token,expires_at,qr_image}`, где `qr_image` — PNG data URL |
| POST /participations/{id}/attendance | `{step_id,token}` → Participation |

Ответ `runs` содержит `version_id,status,task_status,model?,policy_version?,rules,history,agents,semantic?,automation?,route_reason?`. Статус запуска принимает значения `NONE,QUEUED,RUNNING,DONE,FAILED,CANCELLED`. `rules` хранит фактические проверки L0 как `{id,status,detail}`, включая пропуски после блокирующего правила. `history` содержит решения всех редакций заявки в обратном порядке записи. `automation` хранит версию настроек и переключатели с порогами L2 на момент запуска. Для старых записей без этих полей интерфейс показывает только сохранённые доказательства.

Источники решений `RULE`, `SEMANTIC` и `AGENT` соответствуют L0, L1 и L2. После завершённого L2 в историю пишется один из исходов `PUBLISHED`, `REJECTED` или `HUMAN_REVIEW` с источником `AGENT` и причиной. Сбой сохраняется в трассе запуска. При отключённом автосогласовании L1 семантический поиск остаётся источником доказательств для L2.

Семантический отчёт содержит `status,model,digest,preprocessing,threshold,settings_version,matches,selected_version_id?`. Совпадение содержит `version_id,title,score,eligible,changed_fields`. Агент возвращает `name,status,verdict?,score?,rule_id?,evidence_id?,summary?,duration_ms?,events`. Событие фиксирует вызов Go-инструмента и возвращённую ссылку `{tool,evidence_id}`. При недостаточных доказательствах заявка переходит в `HUMAN_REVIEW`. Решение модератора во время проверки отменяет её для этой редакции.

Настройки передаются как `{version,global,categories}`, где ключи `categories` — категории заявки. Глобальные настройки поддерживают `semantic_auto_enabled,semantic_approve_threshold,agent_auto_approve_enabled,agent_approve_threshold,agent_auto_reject_enabled,agent_reject_threshold,post_approval_audit_rate,semantic_top_k`. Категория переопределяет только переданные поля. PATCH содержит ожидаемую версию и полный новый объект настроек. Устаревшая версия даёт 409.

Вложения принимаются в поле `file` в PNG или JPEG размером до 10 МиБ. Сервер декодирует и повторно кодирует картинку. Организатор получает доступ к фото после включения его в отправленный отчёт.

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
    schedule TEXT NOT NULL DEFAULT 'timed' CHECK (schedule IN ('timed', 'all_day', 'untimed')),
    report_due_at INTEGER CHECK (report_due_at IS NULL OR report_due_at >= ends_at),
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

Миграция [00004_semantic_policy.sql](../internal/storage/migrations/00004_semantic_policy.sql) хранит доверие к конкретной редакции, версии настроек и аудит изменений.

```sql
CREATE TABLE moderation_anchors (
    version_id INTEGER PRIMARY KEY REFERENCES task_versions(id),
    actor_id INTEGER NOT NULL REFERENCES users(id),
    policy_version TEXT NOT NULL,
    trusted INTEGER NOT NULL CHECK (trusted IN (0,1)),
    updated_at INTEGER NOT NULL
);
CREATE TABLE moderation_config (
    id INTEGER PRIMARY KEY CHECK (id=1),
    version INTEGER NOT NULL CHECK (version>0),
    settings_json TEXT NOT NULL CHECK (json_valid(settings_json))
);
CREATE TABLE moderation_audit (
    id INTEGER PRIMARY KEY,
    actor_id INTEGER NOT NULL REFERENCES users(id),
    action TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    details_json TEXT NOT NULL CHECK (json_valid(details_json)),
    created_at INTEGER NOT NULL
);
```

Миграция [00005_participation_methods.sql](../internal/storage/migrations/00005_participation_methods.sql) добавляет загрузку фото, одноразовые коды, QR-сессии и пофазные события участия.

```sql
CREATE TABLE attachments (
    id INTEGER PRIMARY KEY,
    participation_id INTEGER NOT NULL REFERENCES participations(id),
    owner_id INTEGER NOT NULL REFERENCES users(id),
    storage_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    bytes INTEGER NOT NULL CHECK (bytes > 0),
    content_hash BLOB NOT NULL
);
CREATE TABLE report_attachments (
    report_id INTEGER NOT NULL REFERENCES report_events(id),
    attachment_id INTEGER NOT NULL REFERENCES attachments(id),
    PRIMARY KEY (report_id, attachment_id)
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
CREATE TABLE app_secrets (
    name TEXT PRIMARY KEY,
    value BLOB NOT NULL
);
```

Миграция [00006_moderation_trace.sql](../internal/storage/migrations/00006_moderation_trace.sql) сохраняет фактически выполненные проверки L0, версию политики и проверки, пропущенные после блокирующего правила.

Представление [00007_confirmed_time.sql](../internal/storage/migrations/00007_confirmed_time.sql) суммирует фактические пары QR-входа и выхода подтверждённых участий. Вклад учитывает положительные начисления как XP. Обмен баллов уменьшает баланс, XP сохраняется.

Рейтинг [00008_leaderboard.sql](../internal/storage/migrations/00008_leaderboard.sql) показывает до десяти согласившихся псевдонимов с положительным XP. Порядок при равенстве XP определяется внутренним ID по возрастанию. Месяц начинается в полночь по Казани. Приватная позиция считается среди публичных участников и самого пользователя без раскрытия его профиля.

Миграция [00009_impact.sql](../internal/storage/migrations/00009_impact.sql) добавляет отдельные таблицы итогов, фотографий и реакций. У задания одна публикация. Фото хранятся в существующем томе и проходят проверку формата. Частные отчёты и их вложения недоступны через ленту.

[00010_districts.sql](../internal/storage/migrations/00010_districts.sql) добавляет справочник районов и необязательный район редакции задания. Район места задания указывает организатор. Район проживания жителя не собирается. [Справочник портала «Моя Казань»](https://my.kzn.ru/)

Миграции 00011–00013 добавляют этап активной проверки, персистентные уведомления и список новых демо-аккаунтов. Время в API остаётся Unix UTC, календарь и формы показывают время Казани. Сводка вклада скрывает потраченные баллы. Журнал списаний хранится для расчёта баланса.

### Проверка отчётов

`TaskInput.report_verification` задаёт `enabled`, `mode` (`recommend` или `automatic`), `criteria`, `approve_threshold`, `allow_reject` и `reject_threshold`. Критерий содержит `kind` (`text`, `exact_text` или `visual`), `text` до 300 символов и для `exact_text` поле `value` с обязательной фразой до 120 символов. При включении допускается от 1 до 8 критериев. Минимальные пороги и значения по умолчанию равны 0,90 и 0,95. Политика развёртывания имеет приоритет над настройками задания. Для обязательных фотографий активная настройка требует хотя бы один критерий `visual`. Отдельный шаг `photo` принимает доказательства без текста. Шаг `report` с `photo_required: true` принимает текст и фотографии одной отправкой. Техническая конфигурация отсутствует в API жителя.

Карточка отчёта содержит `report_verification_status` (`QUEUED`, `RUNNING`, `DONE`, `FAILED`, `CANCELLED`), `report_verification_outcome`, `agent_recommendation` и `automatic_decision`. Рекомендация появляется, когда текущая проверка завершилась и сохранила хотя бы одно заключение агента. Разногласия обозначаются `manual_review`. `automatic_decision` отмечает фактическую запись решения. История владельца связывает решения с `report_id` и отмечает `automatic`. Ручное решение доступно при `PENDING_REVIEW`. Поздняя попытка не меняет решение человека.


`GET /organizer/reports/{id}/verification` возвращает `status`, `latest` и `attempts`. Каждая попытка может содержать `photos` со следующими полями: `attachment_id`, `analysis_status` (`analyzed`, `unusable`, `invalid`, `unavailable`), `observed_content`, `matched_criteria`, `unmatched_criteria`, `unverifiable_criteria`, `inconsistencies`, `evidence_sufficient`, `recommendation`, `score`, `explanation`, `duration_ms`. Номера критериев начинаются с 1 и соответствуют редакции из `settings`. Миниатюры использует существующий защищённый `GET /attachments/{id}`. Фото и результаты закрыты от посторонних пользователей. Житель получает текущий результат проверки, комментарий и начисление через API участия. Для подготовленных демонстрационных попыток поле `origin` имеет значение `codex_demo`. Такие попытки не содержат названия генеративной модели или длительности. Модераторский запуск использует ту же отметку происхождения.
