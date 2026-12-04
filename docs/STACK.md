# Technology Stack

## Core

- Go + Chi v5
- Eino ADK Parallel workflow of ChatModelAgent specialists for organizer applications
- Eino OpenAI-compatible ChatModel adapter
- Provider-independent LLM configuration with local Ollama Qwen3.5 0.8B for the MVP
- SQLite + modernc.org/sqlite + database/sql with sqlite-vec and exact Go cosine over SQLite vectors as fallback
- Goose SQL migrations
- Svelte 5 + TypeScript + Vite
- Локальные CSS-токены и иконки Google Stitch
- REST/JSON with polling and optional SSE
- Go embed
- Docker multi-stage build + Docker Compose
- slog structured logging
- Environment-based configuration
- Go testing + httptest + Playwright
- Git + Makefile

## Architecture

- Modular monolith.
- One app container for API, SPA and worker and an optional local Ollama container.
- Persistent SQLite and photo storage plus a local Ollama model volume.
- Frontend embedded into Go binary.
- Single-origin HTTP API.
- Read-only moderation tools, versioned policies and deterministic Go Decision Engine.
- Bounded agent execution.
- Observable tool calls and execution events.
- Human moderation and audited override. Core workflows operate without models.
- Context cancellation, timeouts and error handling.
- No hardcoded LLM provider or model.
- Local Ollama serves Qwen3.5 0.8B for organizer applications and optional text/photo reports, and EmbeddingGemma 300M for embeddings.
- No external CDN assets.
- Pin dependency versions and commit lockfiles.

## Constraints

- Target environment: 4 vCPU, 6 GB RAM.
- Prioritize simplicity, reliability and implementation speed.
- Avoid unnecessary abstractions and dependencies.
- Introduce additional technologies only when required by the task.
- Keep the application easy to build, test, run and demonstrate locally.
