# «Город говорит спасибо» — Implementation plan for Codex

Read `docs/CASE.md`, `docs/ARCHITECTURE.md`, `docs/STACK.md` (if present) and root `AGENTS.md`. The case remains the source of requirements. Architecture overrides older proposed choices (no AI for resident submissions; local embeddings permitted). Reconcile STACK/REQUIREMENTS only with agreed architecture; do not rewrite CASE. Two developers + AI, timeboxed hackathon. Plan below is a target of 4h40 elapsed parallel work, not an estimate of actual time remaining. Recompute against official submission cutoff and lunch; preserve last 30–40 minutes for submission and smoke tests. Earlier schedule says Dec 3 17:59 Kazan time; verify organizer instructions. Do not change code after cutoff.

## Ownership and integration

- Developer A (AI/moderation): policy evaluator, moderation settings/decisions, worker, embeddings/vector search, Eino, historical seed, trace endpoints, moderator view. Owns AI integration tests.
- Developer B (core/frontend): task + participation domain, sessions/RBAC, survey/report/code/QR, points/rewards, local uploads, resident/organizer UI, Docker integration. Owns shared migrations and API contract coordination, or assign explicitly at kickoff.
- A contributes moderation UI and owns own files; both use Codex independently. Shared branch contract before writing; separate branches/worktrees or explicit file ownership. Do not edit same migrations/route registry/frontend shell simultaneously. One person integrates shared files. Commit small working increments; no forced push/reset. If team structure differs, split by module, not by layer.
- Single main coding agent per developer; specialists only if useful, target <=2 launches, max 4 per session without approval, reserve judge review, no nesting. Read only relevant docs and files. No fake success; run real tests. Update STATUS with completed, blocked, next, tests, current branch. Stop expanding scope at feature freeze.

## Parallel timeboxes

| Elapsed | Developer A | Developer B | Integration gate |
|---|---|---|---|
| 0:00–0:20 | Spike Eino adapter/tool call + sqlite-vec + Ollama; start model download if permitted | Skeleton, confirm Go/Node/Docker, API/SQL contract, UI shell | Agree DTOs/schema/ownership, real provider/model availability, fallback plan |
| 0:20–1:10 | L0 policy, settings, job claim/lease, decision service, seed | Sessions/RBAC, tasks/versions, manual moderation endpoint + basic resident/organizer UI | Manual create/publish visible to resident; jobs can be disabled |
| 1:10–2:10 | Embedding interface + local model + exact cosine fallback, trusted references, semantic auto-approval, audit | Participation, report/photo, organizer review, survey, atomic points/rewards + simple UI | Manual full path and survey earn/redeem; semantic auto-publish no LLM |
| 2:10–3:10 | Eino fixed parallel specialists, typed outputs, aggregate + threshold rejection/approval, trace | Code and dynamic QR attendance, step constructor, upload validation, negative cases | Real tool calls and decision traces; QR and report rules pass |
| 3:10–4:00 | Moderator queue/settings/audit + calibration and AI failure cases | Finish three-role UX, integration/E2E, Docker volumes and health | Full demo and restart; no new dependencies after this |
| 4:00–4:40 | Review policy/agent correctness, fix blockers; judge review | Smoke test, demo seed reset instructions, README, submission preparation | Feature freeze; test/run evidence and deliverable links |

If only ~4h remain, cut optional fourth agent, SSE, analytics polish, advanced builder UI; keep simple AND presets/checklists. If AI integration fails, show explicit degraded/manual mode and actual partial capability; never simulate agent results as live. If sqlite-vec fails, exact Go search is preferred over switching to Postgres. If QR camera fails, use valid token via copy/paste or QR link; actual backend checks remain. If time severely limited, prioritize case-required manual + survey + points and one real agent/semantic path; explicitly report unmet agreed features instead of claiming done.

## Work packages and priority

P0 (release blockers):
- Core offline: three roles with server sessions; create/moderate/publish task; resident report and organizer decision; automatic embedded survey; credit once, redeem atomic promo; persistence; minimal adaptive UI and Compose startup.
- Moderation differentiator: L0 hard checks; local embeddings and trusted historical retrieval; settings global/category overrides for similarity and agent approve/reject; audit; Eino fixed parallel >=2 specialists with real tools, structured results, safe auto approval/rejection/route to human; worker durable and manual fallback. No resident AI.
- Agreed extended scope, do immediately after core gates: simple universal AND step constructor, text/photo uploads, one-time code, dynamic common QR in/out + min duration, agent trace cards. These are planned deliverables, not optional user preferences; reduced implementations are acceptable, disclose omissions if forced by time.

P1 after above: third/fourth specialist (third preferred); audit metrics and empirical threshold tuning detail; more tests, upload metadata polish. P2: SSE, charts, advanced DSL, native app, partner cabinet, real auth/integrations (out of scope unless explicitly requested).

## Required testing before demo

- `go test ./...` (+ race/targeted parallel tests if feasible), `npm ci`, `npm run check` (configure svelte-check), `npm run build`, Playwright smoke if available; `docker compose config`, `docker compose up --build -d`, curl `/healthz`, actual web scenario, restart volume persistence. Record exactly what ran and failed. Build dependencies/model prepared before offline demo. No runtime external CDN or download. No secrets in repo.
- Domain tests: status transitions, RBAC/ownership, transactions/concurrent double credit, double redeem, insufficient balance, stock=0, review returned/retry, survey required answers, code reuse, QR expired/signature/phase/min duration/multi-resident/replay, photo size/type/path, snapshot stale job, worker recovery.
- Policy table tests: hard reject wins despite similarity; missing trust/no match/negative near miss; threshold equality; global/category settings; unanimous valid approvals, low score and contradictory agent findings, grounded corroborated reject vs invented evidence, malformed/timeout, no AI cannot block manual. Tests can use fake interfaces; demo must use real provider and real embeddings where shown.
- Calibration: 20–30 synthetic reviewed tasks + held-out pairs (same intent, changed criteria/points, duplicate event, novel). Record actual score ranges and auto decisions/false auto-approvals observed; avoid claims of accuracy from tiny sample. No auto-approved tasks inserted as human-approved anchors. Seed command idempotent and demo-only.

## Demo script (target 4–5 minutes)

1. Switch organizer, submit ordinary task similar to trusted historical sample. Show local similarity and matching fields, auto-published by policy; LLM call count zero. Show category threshold change and new submission routed differently (same fixture if repeat would create a duplicate; use distinct event).
2. Submit novel application: Eino agents run in parallel, call tools, show verdicts/evidence/timing; high valid unanimous result auto-publishes or conflicting/low results go to moderator. Show allowed automatic rejection from a grounded policy violation (agent route if valid demo model outputs; deterministic rejection example separately), with thresholds and audit reasons. Never force scores via hidden overrides.
3. Resident completes real text/photo task; organizer returns incomplete report or rejects; corrected report confirmed +25. Resident submits embedded survey +5. Replay report/survey cannot earn again. Redeem 25 promo; balance 5; reward visible in profile. Try insufficient balance or unavailable reward -> no debit.
4. Organizer displays rotating QR check-in/out; resident uses token (camera optional); demo min duration configured transparently; before minimum checkout rejected, valid checkout once accepted, repeat blocked. Show audit queue and optional AI disabled/manual path. QR can be a separate user/task to preserve the 30−25=5 scenario.

## Delivery files and decisions

Maintain `README.md` (commands, demo accounts, env setup, local Qwen3 0.6B and EmbeddingGemma bootstrap, offline operation and degraded mode), `docs/STATUS.md` (actual state), `docs/API.md` (frozen contract), `docs/ARCHITECTURE.md`, `docs/PLAN.md`, optional `docs/DEMO.md` extracted from above. Preserve original CASE. Git commit locked dependencies, migrations, seeds, demo policy, env example, Compose; no .env/key/db/photos. Mention real limitations: demo-only auth, threshold calibration sample, no physical-presence guarantee, policy synthetic, no full production integration. Validate official submission rules and time before finalizing.
