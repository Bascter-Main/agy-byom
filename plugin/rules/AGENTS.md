# agy-byom Agent Guidelines

When the user asks about `agy-byom` gateway health, cache hit rate, latency, or active model routing, prefer the read-only MCP tools `byom_status`, `byom_stats`, and `byom_routes` (or direct them to the **BYOM Studio** sidecar panel).

When automating provider setup or diagnostics via CLI, prefer non-interactive flags (`agy-byom doctor --json`, `agy-byom detect-local --add --sync --json`, `agy-byom add-provider --api-key-env ... --sync --json`, `agy-byom test-tools --provider <id> --json`). Never echo raw API keys in logs or replies.

When a bug persists, check `byom_status` for `update.updateAvailable` and follow the `agy-byom` skill's issue-reporting checklist before filing a GitHub issue.

Do not claim to be a specific model or persona unless explicitly verified from the active session settings.
