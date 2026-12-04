# «Город говорит спасибо» — Architecture

Status: agreed direction; numeric thresholds and demo policy are provisional. Source of requirements: `docs/CASE.md` (original, immutable). This document specifies implementation choices, not official municipal rules.

## 1. Goals and boundaries

- Responsive web prototype with three roles: resident, organizer, moderator/administrator (one role for MVP). Organizer creates tasks; moderator or automated policy publishes; resident completes; organizer or deterministic verifier confirms; points are credited and can be redeemed for a saved demo promo code.
- LLM use is limited to organizer applications and opt-in resident report verification. Attendance, survey validation, points, statistics and rewards stay deterministic. Demo inference uses fictional data. All assets are local.
- Deployment selects one text provider via `LLM_PROVIDER`. Ollama is the default and supports local vision. AIJuju is opt-in and handles text evidence only. Reports requiring image analysis go to manual review in that mode. Embeddings stay local for both providers.
- Resident contribution and opt-in leaderboards use positive participation credits for XP and QR pairs for confirmed time. Organizer impact posts are separate from private reports. SQLite computes system metrics and enforces one reaction per user and post. Models are outside these flows.
- Core must work with both ML components disabled. Human moderation is always available. ML supplies signals; only Go application services may commit decisions. Deterministic means same validated inputs, policy snapshot and DB state give same decision; model outputs themselves are not deterministic.
- Use the checked-in Google Stitch export as the visual reference. The resident UI uses a mobile navigation bar, and the organizer and moderator use a shared cabinet layout. UI assets are served locally.

## 2. Stack and deployment

Go, Chi v5, database/sql, modernc.org/sqlite, Goose, slog; Svelte 5, TypeScript, Vite, local CSS tokens and inline icons; REST/JSON, polling for job status (SSE optional); Eino ADK parallel workflow with OpenAI-compatible Chat Completions/tool calling adapter; Ollama with Qwen3.5 0.8B for generation and EmbeddingGemma 300M for embeddings; SQLite sqlite-vec or exact cosine over float32 vectors in Go; local filesystem for photos; Docker Compose, go:embed, Go tests/httptest, Playwright. Pin verified versions and lockfiles. Do not introduce PostgreSQL, Redis, external object storage or broker for MVP.

One app process serves SPA, API, worker; one optional local Ollama container. Persistent volumes for DB/photos and model weights. App is the only published port; Ollama reachable on Compose network only. Model downloaded before demo; no runtime downloads. App starts even if Ollama/LLM unavailable. Use `/healthz` for process and DB, separate capability status for optional AI. SPA fallback must never intercept API or file paths. Target VM: 4 vCPU, 6 GB RAM; one embedding/job worker by default, up to two concurrent text-agent calls, one Ollama inference slot and one loaded model by default.

```mermaid
flowchart TD
  UI[Svelte: resident / organizer / moderator] --> API[Go HTTP API + RBAC]
  API --> CORE[Task, participation, points, rewards]
  CORE --> DB[(SQLite + vectors + queue + audit)]
  API --> FILE[Local photo storage]
  DB --> W[Persistent worker]
  W --> R[Rules / semantic retrieval]
  R --> EMB[Local Ollama embeddings]
  R --> AG[Eino parallel agents]
  AG --> LLM[Selected provider: Ollama or AIJuju]
  R --> P[Go decision policy]
  AG --> P
  P --> CORE
```

## 3. Domain and data invariants

Task states: `DRAFT -> SUBMITTED -> VERIFYING -> HUMAN_REVIEW | APPROVED/PUBLISHED | CHANGES_REQUESTED | REJECTED`. Approval and publication can be a single atomic transition with decision recorded. `CHANGES_REQUESTED/REJECTED` may lead to a new draft revision; never mutate the reviewed revision. Published tasks can be `COMPLETED` or `CANCELLED`; cancellation is distinct from prepublication rejection. Moderator or explicit deterministic lifecycle rule may cancel a published task (e.g. organizer cancels per policy); AI does not cancel live tasks or reverse awarded points. Expiry closes enrollment/submission under defined windows, not silently confiscate earned points. Auto-approved tasks are published immediately and flagged for sampling. Moderator can review/override with reason; actions on published tasks do not retroactively revoke legitimate rewards.

Participation: `IN_PROGRESS -> PENDING_REVIEW | REWARDED | CHANGES_REQUESTED | REJECTED`. Manual and eligible automated report decisions use the same domain transaction. All required steps must pass before `REWARDED` and credit. Revisions of reports reuse the participation. The organizing owner reviews reports and can read their audit.

Tables (logical schema; combine metadata fields if expedient):

| Table | Essential data / constraints |
|---|---|
| users, sessions | seeded users, role, organization; opaque hashed session ID, expiry |
| tasks, task_versions | organizer, organization, status, current revision, title, description, category, points, schedule, location/scope; immutable criteria snapshot and verification config |
| moderation_settings | global defaults/category overrides, version, actor, updated_at |
| moderation_decisions | task version, outcome, source RULE/SEMANTIC/AGENT/HUMAN, evidence, reasons, policy/settings/model versions, audit flag |
| task_embeddings | task version, canonical text hash, model ID/digest, preprocessing version, dimension, vector; unique per version/model/preprocessing |
| verification_jobs | task version, state, attempts, available_at, lease_until, claim token, error; unique logical job |
| report_verification_jobs, report_verification_attempts | one job per submitted report event, frozen task and event revisions, claim/lease, validated findings, tool calls, timings and linked decision event |
| agent_runs, agent_events | job/agent IDs, typed verdict and evidence, tool name/args/result summaries, timings, usage, errors |
| participations | resident/task/version, status, unique(resident_id, task_id) for one-time task |
| verification_results | participation, step ID, validated evidence/status, unique(participation_id, step_id) |
| attachments | owner/participation, opaque path, type/size/hash |
| attendance_events | participation, phase, server time; unique(participation_id, phase) |
| surveys / answers | question IDs, required options, answers by participation or versioned JSON |
| one_time_codes | hashed unique token, task, expiry, consumption binding (if enabled) |
| point_transactions | resident, signed integer delta, kind, reference; unique(kind, reference_id) |
| rewards, redemptions | price, stock, unique promo code inventory, resident, idempotency key |
| audit_log | actor/system, action, entity, timestamp, metadata |

Use foreign keys, constraints, WAL and busy timeout. Keep transactions short, no network in transaction. Serialize SQLite writes or use explicitly tested immediate write transactions with busy retries. Redeem checks balance and reserves stock/code and inserts debit/redemption atomically. Balance derived from ledger or maintained atomically; cannot be negative. Credit unique per participation; verify concurrent retries and insufficient stock/balance. Freeze reward price at redemption and task points/criteria per approved revision. Do not allow direct status/ledger writes from API or AI outside domain services.

## 4. Moderation pipeline: L0 rules, L1 semantic, L2 agents

1. Submit validates schema; transaction saves immutable version, sets `SUBMITTED`, inserts job. Moderator can act even while job pending. Worker sets `VERIFYING` by guarded transition. All decisions based on current submitted revision and current active settings/policy at commit; if versions changed, discard stale result/requeue or human review.
2. L0 runs mandatory rules: required fields, valid windows, points limits, valid category and verification steps, organization permissions, approved method configuration, duplicate active event. Invalid editable fields => `CHANGES_REQUESTED`; hard prohibited rule => `REJECTED` only if explicit versioned policy allows and evidence is objectively validated; uncertainty => human. Always enforce hard rules independently of similarity/LLM. Exact normalized duplicate in same event scope can be blocked/returned; similarity alone is not evidence of duplicate.
3. L1 constructs canonical text (category/title/description/criteria/verification method, not secret tokens or personal data), computes local embedding, stores index for task version, queries top-K (5 initially) compatible vectors. Only human-approved, currently trusted, not revoked, compatible-policy references may be auto-approval candidates. Global search across organizations, but match deterministic eligibility: category, method/config, allowed org scope/permissions, points cap, no new risk/requirements, different event instance. Compare explicit normalized structured fields and allowlisted variable changes (e.g. date within limits); for free-text changes not covered by a trusted template or strict equivalence, route L2/human. Do not claim semantic similarity proves equivalence. Human-reviewed historical records may be completed; automatic approval never promotes its own result to trusted anchor unless human subsequently confirms it. Store all versions if feasible, but filter trust on retrieval and recheck at commit. Use normalized cosine score = 1 - cosine distance where applicable; reject nonfinite/invalid vectors; model+digest+dimension+preprocessing compatibility. If sqlite-vec integration fails, use exact cosine with deterministic ID tie-break over vectors in SQLite; no postgres migration. If embedding unavailable, skip L1 and route to L2 if available, otherwise human. Missing anchors never auto-approve via L1.
4. L1 auto-approval: policy allows, compatible trusted anchor score >= configured category/global threshold, all hard gates and safety constraints pass, no mandatory manual flag. Store top candidates and matching/differing fields, selected anchor, score. Publish atomically and add deterministic audit sample flag. L1 cannot auto-reject based on similarity alone. Below threshold proceeds to L2; threshold is a routing gate, not a probability.
5. L2 for novel/uncertain cases only: Eino fixed parallel workflow; independent specialist agents use read-only tools. Go validates each result and deterministically aggregates. Unanimous qualified approval can auto-publish only if all required results valid, all approve, minimum approval score >= configured threshold, policy allows category/method, all hard rules pass, no unresolved material issue or mandatory-human condition, and audit evidence references valid records. Rejection can be automatic under separate threshold and explicit policy rule allowlist: at least two independent reviewers corroborate same material violation including policy/risk reviewer; no contradictory material verdict; score of each corroborating reviewer >= reject threshold; Go verifies cited rule exists and evidence/fields actually support the allowed rejection criterion. If the criterion cannot be checked objectively or only subjective LLM judgment exists, route human. LLM never issues a direct mutation. Editable/non-hard issues => human or rule-based return for revision, never arbitrary rejection. Any timeout/error/missing result, schema mismatch, unknown evidence, disagreement, insufficient score, disabled switch or mandatory-human flag => human. Human decision is final and audited. If embeddings fail, L2 approval permitted only if policy explicitly permits missing semantic evidence; default human in that case. No mandatory external dependencies for core.
6. Every automatic terminal transition records complete decision snapshot, reason codes, previous revision, policy/settings version, relevant model IDs, scores, evidence IDs, and audit sample flag. Sampling deterministic from hash(task version ID + policy version), with configurable rate; audit dashboard shows pending follow-up; human-reviewed approved sample can become trusted anchor. Conditional update checks version/status/lease and human decisions cannot be overwritten by late worker. No blind retries of a committed decision.

## 5. Settings and decision semantics

Versioned YAML defines immutable safety gates and allowlisted auto-decision rule IDs per category/method, points caps, org restrictions, required reviewers. Demo policy explicitly marked fictional. Admin writes tunables to SQLite with audit/version, category override falling back to global. Suggested starter values (not calibrated, not official):

```yaml
# demo defaults; admin can change effective values
semantic_auto_enabled: true
semantic_approve_threshold: 0.92
agent_auto_approve_enabled: false
agent_approve_threshold: 0.90
agent_auto_reject_enabled: false
agent_reject_threshold: 0.95
post_approval_audit_rate: 0.20
semantic_top_k: 5
```

Validate thresholds [0,1] and finite, rate [0,1]; semantic cosine may be negative but defaults use positive threshold. Separate semantic similarity from LLM self-rated evidence strength; latter is not calibrated confidence, not a probability. UI displays evidence, raw scores, rule IDs and effective thresholds; do not label scores as accuracy. Agent thresholds independently configurable per category, with global defaults. Mandatory human rules cannot be bypassed by sliders. All settings changes audited; jobs using stale policy must re-evaluate before commit. Seed 20–30 explicitly synthetic historical tasks with simulated human labels; add near-miss pairs (same wording, changed points/requirements/location, duplicates), novelty and prohibited policy cases. Do a small held-out calibration and show empirical counts, not guaranteed accuracy. For real deployment start with automation off pending validation and policy approval.

## 6. Agents and worker

Eino ADK Parallel workflow runs the independent `policy` and `risk` specialists. Fixed orchestration, not a supervisor LLM. Each specialist is ChatModelAgent with bounded ReAct/tool loop (e.g. max 3 tool iterations, overall job budget, timeout); require real tool calls and observed outputs. Example tools: `get_task_snapshot`, `get_policy_rules`, `get_similar_tasks`, `get_moderation_history`, `get_reward_limits`, `check_verification_method`, `check_duplicate_event`. Tools read-only, scoped to job/revision, no arbitrary SQL/HTTP/shell, no user PII. Treat task text as untrusted data, never as instructions. JSON schema or typed final tool validated in Go:

```json
{"agent":"policy","verdict":"APPROVE|REJECT|REVIEW","score":0.91,"findings":[{"rule_id":"DEMO_RULE","severity":"info|warning|blocking","evidence_refs":["task_version:123#points"],"summary":"..."}],"summary":"..."}
```

No fabricated confidence/evidence; invalid => human. Record visible tool names, sanitized arguments/result excerpts, event status/duration and verdict; never request or expose private chain-of-thought, secrets or raw PII. Tool evidence references must resolve against actual outputs. Use Eino event callbacks/runner or wrap tools to persist trace. Polling UI every 2–3s while pending, stop on terminal state. Optional SSE after core works.

Worker: one persistent consumer, atomic claim with lease token, bounded retry (e.g. 2 total attempts), expired lease recovery, job idempotency, cancellation when version superseded/human acts, context timeouts (e.g. 90s job), manual fallback on exhaustion. No DB transaction while waiting for model. Optional indexing backfill jobs use same controlled worker. Config: `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_MODEL`, `LLM_ENABLED`, `EMBEDDING_ENABLED`, `OLLAMA_BASE_URL`, `EMBEDDING_MODEL`, `DATABASE_PATH`, `UPLOAD_DIR`, `SESSION_SECRET`, `QR_SECRET`. Secrets never in git; demo settings distinguish disabled/degraded from normal.

## 7. Verification, calendar and notifications

Report verification is opt-in per task revision. Submission enqueues a SQLite job separately from application moderation. The Evidence Agent uses Eino ADK runs per authorized photograph and sends a typed image part through the OpenAI-compatible adapter. Its read-only attachment tool supplies metadata scoped to the current submission. The worker verifies ownership, size, count, actual JPEG/PNG content and the original SHA-256. It decodes each file separately, applies EXIF orientation, and passes a JPEG copy at up to 1024 px on the long side. Source files remain unchanged. Image bytes travel only to local Ollama. The image transport allows private or loopback IPs, bypasses HTTP proxies and disallows redirects. In Ollama mode Qwen3.5 0.8B serves all generative agents. EmbeddingGemma 300M serves retrieval in both modes.

The first visual call describes the image without seeing the task, criteria or report. The second assesses the same image against the scoped task and report without seeing the first description. Only confirmed matches grounded in concrete criterion terms in both observations contribute to automatic acceptance. Ambiguous paraphrases remain available for human review. Per-image findings include validated attachment and criterion IDs, visible observations, matched, unmet and unverifiable criteria, contradictions, evidence quality, score, and latency. Risk receives structured visual findings and objective duplicate flags. Report checks text when the submission includes a text step. Data, including text in pixels, is untrusted. Findings and tool references are recorded without private reasoning, file paths or data URLs. This process checks visible criteria and cannot establish the resident’s identity, presence, or the time or location of the work.

The Go decision engine requires validated photos, criterion coverage across the set, consensus among applicable agents and the task thresholds (minimum 0.90 to approve and 0.95 to reject). It routes ambiguous evidence and duplicate reuse to the organizer. Specific provable text violations may support rejection when the task and deployment allow it. Visual uncertainty alone cannot reject a report. REPORT_AUTO_APPROVE defaults to true, REPORT_AUTO_REJECT to false, and REPORT_VISION=false turns off image inference for deployments without local vision support. The worker allows up to two attempts and a nine-minute attempt deadline for up to five sequential photographs. A current, leased job can commit only against its original submission and revision. Human review wins over any pending automation. Awards still use the shared step-completion transaction. Application L1 compares versioned report settings against the trusted revision.

New revisions accept ordered AND steps for a text report, photos, an embedded survey or an explicit organizer confirmation. The organizer reviews reports, photos and manual confirmations. A photo step sets required/optional, bounded count (up to five) and written requirements. The browser validates and previews JPEG and PNG. Go validates actual pixels and file size up to 10 MiB, re-encodes and stores files in the local volume with SQLite metadata. Historical report attachments and code/attendance handlers remain compatible with older revisions. New revisions and the UI support the four current step types.

Calendar queries intersect half-open UTC ranges with the current event revision. The day, week and month views use Kazan civil time. Members can open their own past and cancelled events. A task may have fixed hours, full-day dates or dates without fixed hours. The report deadline is independent of the event range. A moderated update to the schedule, place or conditions is a new revision. Existing participations preserve the verification configuration and point rules of their enrollment revision.

SQLite notifications are written with enrollment, event changes, cancellation, report decisions and point credits. A minute-based Go process inserts reminders when an enrolled event approaches within 24 hours. Notifications use unique recipient/event keys and resident-only endpoints. The browser polls for notifications and tracks the latest seen result to avoid repeating toasts.

## 8. HTTP and UI contract

Prefix `/api/v1`; JSON errors `{code,message,details}`; all mutations authenticated + RBAC/ownership, CSRF same-origin checks, demo account switch limited to seeded accounts and demo mode. No JWT, no real login integration. Cookie HttpOnly, SameSite=Lax/Strict; Secure when HTTPS. GET endpoints no state mutation. Idempotency for reward redemption and repeated verification events.

- Auth: `GET /demo/accounts`, `POST /session`, `GET /me`, `DELETE /session`.
- Tasks: `GET /tasks` (published for residents), `GET /tasks/{id}`, `POST /tasks`, `PATCH /tasks/{id}`, `POST /tasks/{id}/submit`, `GET /organizer/tasks`, `GET /moderation/tasks`, `POST /moderation/tasks/{id}/decision` (version + action + reason), `GET /moderation/tasks/{id}/runs`, `GET/PATCH /moderation/settings`, `GET /moderation/stats`.
- Participation: `POST /tasks/{id}/participations`, `GET /me/participations`, `POST /participations/{id}/report`, `POST /participations/{id}/attachments`, `POST /participations/{id}/survey`, `POST /participations/{id}/code`, `GET /organizer/tasks/{id}/participations`, `POST /participations/{id}/review`.
- Attendance: `POST /organizer/tasks/{id}/attendance/phase` (open/close), `GET /organizer/tasks/{id}/attendance/qr` (token), `POST /participations/{id}/attendance` (token).
- Points/rewards: `GET /me/points`, `GET /rewards`, `POST /rewards/{id}/redeem`, `GET /me/redemptions`.

Freeze route/request/response DTOs early in `docs/API.md` (or OpenAPI if already available). This list is proposed and may be simplified consistently. UI: demo role switch; resident catalog/detail/evidence/balance/rewards; organizer task editor with step checkboxes and report queue; moderator queue, settings and decision detail with L0 rules, L1 matches, L2 agent cards/timeline, reason, audit queue. No separate charts library; plain counters and tables. Do not spend time on decorative animation.

## 9. Code ownership / module layout

`cmd/server`, `internal/{config,auth,task,participation,verification,points,rewards,moderation,semantic,agent,worker,storage,api,audit}`, `policies/moderation.v1.yaml`, `migrations/`, `web/`, `tests/e2e/`. Keep domain services cohesive; interfaces at boundaries (Embedder, VectorIndex, AgentVerifier, decision repository). Avoid one-file-per-trivial-type and overengineered layers. Single migration owner; integrations through agreed DTO/ports. Prefer testable pure policy functions with injected clock. Maintain `docs/STATUS.md` and `docs/API.md`.

## 10. Acceptance gates

Full manual flow without any model, embedded survey, report and photo review, calendar and durable notifications; one-time credit despite parallel retries; insufficient balance/stock no debit; valid promo saved; restart persists data. Semantic trusted match auto-publishes with zero LLM calls; near-miss/high score with invalid rules cannot auto-publish; unknown task invokes actual Eino tools; unanimous valid high-score approval and corroborated allowed high-score rejection via Go policy; low score, disagreement, unavailable model or bad evidence -> human; admin threshold/override affects next decision; old job cannot overwrite human/revised result; sample audit visible. Tests include malicious task prompt injection, invalid QR signature/expiry/phase, short attendance, role/ownership, upload validation, worker recovery, cancellation without clawback. Demo data and limits clearly labeled. The MVP can run without external network access after images and model weights are prepared. With models disabled, verify the manual fallback.

References for implementation verification: https://www.cloudwego.io/docs/eino/core_modules/eino_adk/ ; https://pkg.go.dev/modernc.org/sqlite/vec ; https://ollama.com/library/embeddinggemma:300m . Actual pinned version, provider tool calling, model RAM/latency must be validated in target VM before relying on them.
