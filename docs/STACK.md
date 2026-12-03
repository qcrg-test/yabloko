# Technology Stack

## Core

- Go + Chi v5
- Eino ADK / ChatModelAgent
- Eino OpenAI-compatible ChatModel adapter
- Provider-independent LLM configuration
- SQLite + modernc.org/sqlite + database/sql
- Goose SQL migrations
- Svelte 5 + TypeScript + Vite
- Tailwind CSS 4 + shadcn-svelte
- Lucide Svelte
- REST API + SSE
- Go embed
- Docker multi-stage build + Docker Compose
- slog structured logging
- Environment-based configuration
- Go testing + httptest + Playwright
- Git + Makefile

## Architecture

- Modular monolith.
- Single application container.
- Persistent SQLite volume.
- Frontend embedded into Go binary.
- Single-origin HTTP API.
- One primary agent with domain-specific tools.
- Bounded agent execution.
- Observable tool calls and execution events.
- Human approval for critical actions.
- Context cancellation, timeouts and error handling.
- No hardcoded LLM provider or model.
- No external runtime dependencies except the configured LLM API.
- No external CDN assets.
- Pin dependency versions and commit lockfiles.

## Constraints

- Target environment: 4 vCPU, 6 GB RAM.
- Prioritize simplicity, reliability and implementation speed.
- Avoid unnecessary abstractions and dependencies.
- Introduce additional technologies only when required by the task.
- Do not use multi-agent orchestration without a clear functional benefit.
- Keep the application easy to build, test, run and demonstrate locally.
