# Hackathon status

- Development deadline: 2026-12-03 17:59 Kazan (14:59 UTC), pending confirmation against the official rules.
- Scope: environment preparation. Case and MVP approval pending.
- Subagent launches: 0 used, target 2, maximum 4. Reserve 1 for hackathon-judge.
- Next: verify the official rules and template eligibility, then run hackathon-start when the case arrives.

## Preparation checks

- Go execution, Svelte 5 compilation, Vite build, and Playwright with host Chromium passed using temporary fixtures.
- Codex CLI detects all five project skills. Zed's installed ACP adapter initialized and opened a repository session.
- The project config sets medium reasoning and max agent depth 1. Codex reports the project layer disabled until workspace trust is configured. All 14 agent TOMLs validate with medium reasoning. Native dispatch is untested.
- Host Podman Compose parsed a temporary service definition and ran an offline smoke container. The managed sandbox cannot access the host Podman runtime.
- GigaChat authentication, TLS, streaming, and tool calling remain unverified. No configured GigaChat token was detected in the checked environment variables.
- Official rules and template eligibility remain unverified. No application scaffold was added.
