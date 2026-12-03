# Hackathon — lean mode

## Language and personal notes

Follow the user's global `AGENTS.md` for language and personal notes. Use the language of the current prompt for user-facing communication unless the user requests another language.

`.private-notes.md` is private and excluded from Git. Read or update it only when requested.

## Workflow

- Main agent owns implementation. Default: zero subagents. Never spawn automatically just because a skill names a specialist.
- Hard workflow allowance: at most 4 actual subagent launches across the event; reserve 1 for hackathon-judge. Aim for 2 total. Extra launches require explicit user approval. No nested agents, no parallel agent fan-out, no automatic retries. If remaining allowance is unknown, ask before spawning.
- Record each launch in docs/STATUS.md before dispatch; count failed launches too. Pass only task, relevant paths, acceptance criteria and remaining time. Request at most 5 findings or 150 words, no repeated summaries. This is a behavioral limit, not a provider token cap.
- Use targeted file reads and searches; avoid whole-repo scans, repeated logs, speculative refactors and duplicate reviews. Run deterministic tests directly. On failure inspect relevant output only. Keep STATUS.md under 40 lines: deadline, scope, decisions, next step, launch count, test status.
- Use Go + Svelte unless case requires otherwise. One working vertical slice first. No extra dependencies without concrete need. No external CDN at runtime. Verify Docker Compose and offline constraints against actual case.
- Stop code changes by 2026-12-03 17:59 Kazan (UTC+3), or earlier official deadline. Check actual time before changes; reserve final 20 minutes for verification and submission. No changes after deadline. Never claim unrun tests passed.
- Ask approval once for MVP scope; thereafter execute within scope. Report blockers, actual checks and next action concisely.
- Use only the relevant skill for current phase; do not load all skills. Existing agent names are candidates, not required calls. Never simulate a subagent launch.

## Technology and architecture

- `docs/STACK.md` is the authoritative technology stack.
- Read it before selecting dependencies or implementing features.
- Do not replace core technologies without explicit user approval.
- Introduce additional dependencies only when justified by requirements.
- Follow `docs/ARCHITECTURE.md` when available.
- Follow `docs/REQUIREMENTS.md` as the source of product requirements.

## Context and token efficiency

- Read `docs/STATUS.md` when starting or resuming implementation.
- Read other documentation only when relevant to the current task.
- Do not repeatedly read unchanged files.
- Keep documentation concise and avoid duplicating information.
- Update `docs/STATUS.md` after completing a significant milestone.
- Prefer implementation and verification over lengthy explanations.
