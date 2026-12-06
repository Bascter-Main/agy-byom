---
name: agy-byom
description: Configure, monitor, update, and diagnose the local agy-byom gateway for custom BYOM/BYOK models, local LLMs, and ChatGPT subscriptions in Google Antigravity. Use for provider setup, gateway health, cache hit rate, latency, routing, version and update checks, and filing a GitHub issue for a persistent bug.
---

# agy-byom Agent Playbook

Use this skill when the user asks to configure third-party or local models in Antigravity, inspect gateway health, check cache hit rate / latency / routing, update agy-byom, or report a persistent bug.

## 1. Read-Only Observability (MCP First)

When the `agy-byom-telemetry` MCP server is enabled, prefer its read-only tools first:

- `byom_status` — gateway endpoint (`gateway`), uptime, active in-flight count, provider & circuit-breaker health, model summary, Antigravity sync state (`cli`, `hub`, `ide`, `desktopHook`), and an `update` object when a newer release exists
- `byom_stats` — request totals, cache hit rate, average latency, per-model/account breakdown, and capped recent request metadata
- `byom_routes` — active tier mappings (`flash`, `flash_lite`, `pro`), background guard, multimodal auto-route, fallback order

## 2. Non-Interactive CLI for Agents (`--json`)

When shell access is available, all common setup and diagnostics tasks run cleanly in one command:

- **Full diagnostics**: `agy-byom doctor --json` (masks every API key and token)
- **Auto-detect & add local runtimes** (Ollama, LM Studio, vLLM, llama.cpp): `agy-byom detect-local --add --sync --json`
- **Add any cloud provider** (using env var for secret safety):
  `agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY --model anthropic/claude-sonnet-4.5 --sync --json`
  Supported presets: `anthropic`, `openai`, `openai-responses`, `openrouter`, `deepseek`, `groq`, `together`, `fireworks`, `gemini`, `qwen`, `zai`, `kimi`, `kiro`, `ollama`, `lmstudio`, `chatgpt`
- **Verify tool-calling compatibility**: `agy-byom test-tools --provider <id> --model <modelId> --json`
- **ChatGPT Subscription OAuth**: `agy-byom chatgpt status --json` / `agy-byom chatgpt models --add --sync --json`
- **Sync Antigravity (App 2.0 / IDE / CLI)**: `agy-byom sync-antigravity`

## 3. UI Control Planes

- **BYOM Studio Sidecar** inside Antigravity (App 2.0 / IDE, right pane) — tabs `Models`, `Usage`, `Connect`, `More`, `Advanced`. Model toggles save and apply immediately; `Connect` adds providers, ChatGPT/Kiro sign-in, and local-runtime detection; `Advanced` holds Orchestrator unlocking and the update check.
- **Browser Studio** — the same page at `http://127.0.0.1:24180/studio` (loopback only), for users who prefer a tab.

## 4. Update Awareness

- `byom_status` carries an `update` object (`currentVersion`, `latestVersion`, `updateAvailable`, `releaseUrl`) whenever the gateway knows about a newer release.
- When `updateAvailable` is true, tell the user the version jump and offer the one-line update:
  - macOS / Linux: `curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash`
  - Windows: `irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex`
- `agy-byom check-update` forces an on-demand check; `AGY_BYOM_NO_UPDATE_CHECK=1` turns the check off entirely.

## 5. Troubleshooting & Filing a GitHub Issue

**Step 1 — Check the version before diagnosing.** Read `update.updateAvailable` from `byom_status`, and run `agy-byom --version` plus `agy-byom doctor --json`. When an update is available, say so and recommend updating first: an outdated build is the cheapest fix.

**Step 2 — Collect a redacted diagnostic summary.** Include all of:

- OS and architecture (e.g. `macOS 14.7 arm64`, `Ubuntu 24.04 x86_64`)
- `agy-byom --version` output
- Whether the user runs the Antigravity **Desktop App** or the Antigravity **IDE**
- `agy-byom doctor --json` output
- The relevant `byom_stats` / `byom_routes` output for the failing request
- The exact error text — the Studio **Copy debug info** payload when available
- Steps to reproduce

Before anything leaves the machine, strip API keys, OAuth tokens, cookies, personal email addresses, and private hostnames or paths.

**Step 3 — File it, with the user's confirmation.** When the `gh` CLI and git are available, draft a clear title and body, show both to the user, and file only after the user confirms:

```bash
gh issue create --repo minhdevtry/agy-byom --title "<title>" --body "<body>"
```

Without `gh`, hand the user the same title and body to paste into the [bug report template](https://github.com/minhdevtry/agy-byom/issues/new?template=bug_report.md).

Done means: the issue is filed — or handed over as ready-to-paste text — with a redacted diagnostic summary and reproducible steps, and the user knows what happens next.
