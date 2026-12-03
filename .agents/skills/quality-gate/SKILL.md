---
name: quality-gate
description: Run deterministic checks and fix confirmed MVP defects.
---

# quality-gate

Follow the lean rules in AGENTS.md.

Run applicable Go tests, frontend typecheck/build, smoke test and one critical browser flow. Inspect only failing output. Fix confirmed blockers with main agent. Use qa-expert or code-reviewer only for a specific unresolved high-risk issue, not both by default. No blanket audit or automatic retry loops. Record actual results and untested areas.
