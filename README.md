# agy-byom — Local BYOM Gateway & Studio for Antigravity

A **single-binary, zero-dependency Go** gateway running strictly on loopback (`127.0.0.1`) for **Linux, macOS, and Windows**. It brings custom/OMP providers (such as Anthropic Messages and OpenAI-compatible endpoints) into **Google Antigravity** (`agy` CLI & Desktop App) **alongside your native Google OAuth models** without patching application binaries.

---

## Architecture Overview

```mermaid
flowchart LR
    A["Antigravity CLI / Desktop App"] -->|"Gemini wire (/v1beta/*, /models/*)"| B["agy-byom Gateway (127.0.0.1:24180)"]
    A -->|"CloudCode / AICode (/v1internal:*, /v1alpha:fetchConfig)"| C["Catalog & Role Injector"]
    B --> D["Guard (Rate Limit + Concurrency + Half-Open Breaker)"]
    D --> E["Smart Router (Tier / Background Guard / Multimodal / Fallback)"]
    E --> F["Protocol Translator (Gemini ↔ Anthropic / OpenAI + Sanitizer)"]
    F -->|"HTTPS + CheckRedirect SSRF Guard"| G["Upstream Providers"]
    B --> H["Embedded Web UI Studio (/ui/) + Live SSE (/api/v1/events)"]
    B --> I["Read-Only Observability Plugin (Sidecar / MCP / SessionStart)"]
    C -.->|"Direct OAuth Passthrough for Native Models"| J["Google CloudCode / AICode"]
```

- **Zero interference with native models:** `agy-byom` only injects `byom/<alias>` entries into unused placeholder enum slots (`MODEL_PLACEHOLDER_M334..M365`) and `orchestrator-model-roles.executors`. All requests targeting native Google/Claude/GPT models pass straight through with your session OAuth headers untouched.

---

## Key Features

- **1-Hop Protocol Translation (`Gemini ↔ Anthropic Messages` & `OpenAI-compatible`):**
  - Handles `:streamGenerateContent?alt=sse`, `:streamGenerateContent` (JSON array), `:generateContent`, `:countTokens`, and `GET /v1beta/models`.
  - Supports **Adaptive Thinking / Effort** (`minimal` → `max`) and `enabled` thinking budgets (clamped so `budget_tokens < max_tokens`), **Tool Calling** (`parameters` & `parametersJsonSchema`, never emits `args: null`), **Multimodal** inputs (images/video), and **Sliding Prompt Cache Control** (`ephemeral`).
  - Repairs orphaned tool calls/results after context summarization (`sanitizeToolPairs`, `neutralizeDegradedToolCalls`, `sanitizeOpenAIMessages`).
- **Smart Routing & Guardrails:**
  - **Tier Routing:** maps `flash` / `flash_lite` / `byom-fast` and `pro` / `byom-pro` to configured providers/models.
  - **Background Guard:** detects lightweight background utility calls (e.g., conversation title generation, `/compact` summaries) and routes them to a fast model at `minimal` effort without polluting main-session prompt cache.
  - **Multimodal Auto-Router:** reroutes requests containing images or video to a capable multimodal model when the active model is text-only.
  - **Circuit Breaker & Rate Limiting:** sliding 60s request cap, concurrency cap, single-probe half-open recovery, and automatic fallback on `429`/`5xx`/stream failures.
- **All-in-One BYOM Studio Plugin (`plugin/`):**
  - Open **BYOM Studio** directly inside Antigravity IDE (no external browser needed): view live KPIs/charts/feeds, add or edit **any provider & API mode** (`anthropic-messages` / `openai-compatible`), configure auth/custom headers/thinking modes, tune smart routing & guardrails, and sync Antigravity settings.
  - Also includes stdio MCP observability tools (`byom_status`, `byom_stats`, `byom_routes`) and a lightweight `SessionStart` status banner.
- **Standalone Web UI (`http://127.0.0.1:24180/ui/`):**
  - Full control-plane UI embedded directly in the Go binary for headless/CLI environments.
- **Local-First Security:**
  - Strictly loopback-bound (`127.0.0.1`, `localhost`, `::1`); `0.0.0.0` is rejected on both `Save()` and `Load()`.
  - Admin API (`/api/v1/*`) validates loopback `Host` (DNS rebinding protection), `Origin`, `Sec-Fetch-Site`, JSON `Content-Type` on mutations, and enforces `POST` on all state-changing endpoints.
  - SSRF protection on configured URLs and outbound redirects (`CheckRedirect` blocks pivots to loopback/metadata/private ranges and strips credentials across hosts).
  - `0600` config vault inside `0700` directory, atomic symlink-checked writes, masked `APIKey` and `CustomHeaders` over HTTP/JSON, and prompt-free telemetry persistence.

---

## Quick Start (Zero OMP Required)

> Requirements: **Go 1.26+** (to build from source) or prebuilt binaries from `make cross`.

### One-Command Setup (Human or AI Agent)

**Linux / macOS:**

```bash
git clone <your-repo-url> agy-byom && cd agy-byom
./install.sh              # or: make setup
```

**Windows (PowerShell):**

```powershell
git clone <your-repo-url> agy-byom; cd agy-byom
.\install.ps1
```

This single command builds `agy-byom`, initializes a `0600` config vault, installs the OS background service + Antigravity integration hook, and installs the **BYOM Studio** Antigravity plugin.

Then:
1. Open **Antigravity IDE** -> click **BYOM Studio** in the right sidecar pane (or `http://127.0.0.1:24180/ui/`).
2. Switch to **Providers & APIs**, choose an API preset (`OpenAI-Compatible`, `Anthropic Messages`, `OpenRouter`, `DeepSeek`, or `Local Ollama / vLLM`), paste your **Base URL** and **API key**, click **Fetch models** (or add model IDs manually), and click **Test**.
3. Click **Save & Apply** — your vault is saved and synced to Antigravity immediately. Restart Antigravity Desktop once if newly installed so custom models appear in the model picker alongside native Google models.

<details>
<summary>Manual per-OS commands &amp; optional OMP import</summary>

### Linux / macOS

```bash
make install-local        # Installs binary to ~/.local/bin/agy-byom
agy-byom install          # Installs systemd --user / LaunchAgent & Antigravity desktop hook
agy-byom install-plugin   # Installs BYOM Studio plugin to ~/.gemini/config/plugins/agy-byom
agy-byom doctor           # Verify vault security, Antigravity sync & live probes
```

### Windows (`amd64`)

```powershell
go build -trimpath -ldflags="-s -w" -o agy-byom.exe .\cmd\agy-byom
.\agy-byom.exe install          # Installs Startup launcher (%APPDATA%\...\Startup\agy-byom.vbs) & starts immediately
.\agy-byom.exe install-plugin
.\agy-byom.exe doctor
```

> On Windows, `install` / `sync-antigravity` also generates `%APPDATA%\agy-byom\launch-antigravity.cmd`, which automatically locates `Antigravity.exe` in `%LOCALAPPDATA%\Programs\Antigravity`, `%LOCALAPPDATA%\Antigravity`, or `%ProgramFiles%\Antigravity` and sets gateway variables only for that app session.
> Optional legacy migration: `agy-byom sync-omp` imports `~/.omp/agent/models.yml` if present.

</details>

See [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md) for OS-specific details and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for protocol and security internals.

---

## CLI Reference

| Command | Description |
|---|---|
| `agy-byom serve [--port 24180] [--config path]` | Start the loopback gateway + Web UI Studio at `http://127.0.0.1:24180/ui/` |
| `agy-byom agy [--model "..."] [args...]` | Launch an isolated `agy` CLI session routed through `agy-byom` (OAuth untouched) |
| `agy-byom sync-omp [--omp-path path]` | Import/refresh providers & models from `~/.omp/agent/models.yml` |
| `agy-byom sync-antigravity [--remove]` | Sync or remove `customModelsConfig` in `settings.json` and Desktop env hook |
| `agy-byom status` | Print JSON status of the gateway, circuit breakers, and Antigravity sync |
| `agy-byom doctor` | Validate config security, OMP source, sync state, and probe upstreams |
| `agy-byom install [--sync=true]` | Install OS background service (`systemd --user` / `LaunchAgent` / Windows Startup) |
| `agy-byom install-plugin [--source ./plugin]` | Install read-only Antigravity observability plugin |
| `agy-byom uninstall [--keep-settings] [--purge]` | Remove background service & hooks (`--purge` also deletes vault, metrics & plugin) |
| `agy-byom mcp` | Run stdio MCP telemetry server (`byom_status`, `byom_stats`, `byom_routes`) |
| `agy-byom hook <session-start\|pre-tool-use>` | Run Antigravity lifecycle hooks |

---

## Cross-Platform Builds

```bash
make cross
# Outputs to dist/ (git-ignored):
#   dist/agy-byom-linux-amd64
#   dist/agy-byom-linux-arm64
#   dist/agy-byom-darwin-amd64
#   dist/agy-byom-darwin-arm64
#   dist/agy-byom-windows-amd64.exe
```

## License

[MIT](LICENSE)
