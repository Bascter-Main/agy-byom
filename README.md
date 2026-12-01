# agy-byom — BYOM / BYOK & ChatGPT Subscription for Google Antigravity

[![CI](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg)](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver)](https://github.com/minhdevtry/agy-byom/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Stars](https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social)](https://github.com/minhdevtry/agy-byom/stargazers)

**Bring Your Own Model, Key, Local LLM, or ChatGPT Subscription into Google Antigravity — App 2.0, IDE, and CLI.**  
Run **Anthropic Messages**, **OpenAI Chat Completions**, **OpenAI Responses API**, **Ollama / LM Studio / vLLM**, and **ChatGPT Plus/Pro OAuth** models **side-by-side with native Gemini, Claude, and GPT models** — in the **model picker**, **Orchestrator (Planner)**, and **Executor** slots.

**Zero Antigravity binary patching.** Your official app stays intact, auto-updates safely, and your Google OAuth session is never touched.

<p align="center">
  <img src="docs/images/byom-studio.png" alt="BYOM Studio sidecar inside Antigravity IDE — live KPIs, cache hit rate, traffic chart, and context window" width="720" />
</p>

> **BYOM** (Bring Your Own Model) · **BYOK** (Bring Your Own Key) · **No Binary Patching** · **Native Anthropic + OpenAI + Responses** · **Linux / macOS / Windows**

---

## Why agy-byom?

| Feature | How `agy-byom` handles it |
|---|---|
| **No binary patching** | Runs as a single-binary local gateway + plugin; never modifies `Antigravity.app`, `app.asar`, or `language_server`, so Antigravity updates never break your setup |
| **Native Anthropic + OpenAI + Responses** | Speaks native **Anthropic Messages** (`/v1/messages` with adaptive thinking & prompt cache control), **OpenAI Chat Completions** (`/v1/chat/completions`), and **OpenAI Responses** (`/v1/responses` with encrypted reasoning replay) |
| **ChatGPT Subscription (Optional OAuth)** | Sign in with your ChatGPT Plus/Pro account via OpenAI's PKCE OAuth flow (`agy-byom chatgpt login` or BYOM Studio) — no separate API billing needed |
| **1-click Local LLMs** | Auto-detects **Ollama**, **LM Studio**, **vLLM**, and **llama.cpp** running on localhost (`Detect Local` in UI or `agy-byom detect-local --add --sync`) |
| **Picker + Orchestrator + Executor** | Registers BYOM models in unused catalog slots and `orchestrator-model-roles` (`orchestrators` + `executors`) — mix and match native and custom models in either role |
| **App 2.0 + IDE + CLI** | One `Save & Apply` syncs all three Antigravity surfaces safely with `.agy-byom.bak` backups |
| **Tool-calling verification** | Built-in **Test Tools** probe verifies function-calling compatibility before you rely on a model for agent loops |
| **Agent-friendly CLI & MCP** | Non-interactive `--json` commands (`add-provider`, `detect-local`, `test-tools`, `doctor --json`) plus read-only MCP telemetry (`byom_status`, `byom_stats`, `byom_routes`) |

---

## Quick Start (1-Line Install)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Downloads the latest [release binary](https://github.com/minhdevtry/agy-byom/releases/latest) (SHA-256 verified against the release's `SHA256SUMS.txt` — the install aborts if the checksums are missing or don't match, unless you explicitly opt out with `AGY_BYOM_SKIP_CHECKSUM=1`; no Go required), installs the background service + Antigravity integration (App 2.0 / IDE / CLI), and installs the **BYOM Studio** plugin.

<details>
<summary>Build from source instead (Go 1.26+)</summary>

**Linux / macOS:**

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom
./install.sh              # or: make setup
```

**Windows (PowerShell):**

```powershell
git clone https://github.com/minhdevtry/agy-byom.git; cd agy-byom
.\install.ps1
```

</details>

---

## Connect Models in 30 Seconds

Pick whichever workflow fits you best:

### Option A: Inside BYOM Studio / Web Dashboard
1. Open **Antigravity IDE → right pane → BYOM Studio** (or open `http://127.0.0.1:24180/ui/` in any browser).
2. In **Providers & APIs**, do one of:
   - Choose a preset (**OpenAI**, **OpenAI Responses**, **Anthropic**, **OpenRouter**, **DeepSeek**, **Groq**, **Together**, **Fireworks**, **Google AI Studio**, **Qwen**, **Z.ai/GLM**, **Kimi**, **Ollama**, **LM Studio**), paste your API key, click **Fetch models** → **Probe** / **Test Tools**.
   - Click **Detect Local** to auto-import running Ollama / LM Studio / vLLM / llama.cpp models.
   - Click **Sign in with ChatGPT** → **Add Subscription Models** to use your ChatGPT Plus/Pro quota.
3. Click **Save & Apply** and restart Antigravity once — your models appear in the **model picker**, **Orchestrator**, and **Executor** dropdowns.

### Option B: CLI / AI Agent Quick Setup (`--json` supported)

```bash
# 1. Auto-detect local Ollama / LM Studio / vLLM and sync to Antigravity
agy-byom detect-local --add --sync --json

# 2. Add any cloud provider non-interactively (reads secret from env var)
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync --json

# 3. Verify tool-calling compatibility
agy-byom test-tools --provider openrouter --model anthropic/claude-sonnet-4.5 --json

# 4. Or sign in with ChatGPT Subscription
agy-byom chatgpt login
agy-byom chatgpt models --add --sync
```

Supported `--preset` values: `anthropic`, `openai`, `openai-responses`, `openrouter`, `deepseek`, `groq`, `together`, `fireworks`, `gemini`, `qwen`, `zai`, `kimi`, `ollama`, `lmstudio`, `chatgpt`.

---

## Screenshots

### BYOM models in the Antigravity model picker — App 2.0 **and** IDE

**Antigravity App 2.0:**

![Antigravity App 2.0 model picker showing custom BYOM models alongside native Gemini and Claude models](docs/images/model-picker.png)

**Antigravity IDE:**

![Antigravity IDE model picker showing custom BYOM models with thinking effort levels alongside native models](docs/images/ide-model-picker.png)

### Custom models in Orchestrator Settings

![Antigravity Orchestrator Settings with custom model selected alongside native Gemini and Claude options](docs/images/executor-model.png)

---

## Key Features

- **Multi-dialect protocol translator:** Gemini wire ↔ **Anthropic Messages** (`/v1/messages`), **OpenAI Chat Completions** (`/v1/chat/completions`), and **OpenAI Responses** (`/v1/responses`), with streaming SSE, tool calling, multimodal images/video, thinking efforts, encrypted reasoning replay, and prompt caching.
- **Orchestrator & Executor ready:** Injects enabled BYOM models into `orchestrator-model-roles` (`orchestrators` and `executors`), pads catalog `maxTokens` for Antigravity's compaction reserve, and handles Gemini `thoughtSignature` placeholders across mixed native/BYOM sessions.
- **Smart routing & guardrails:** Tier mapping (`flash`, `flash_lite`, `pro`), background-request guard (routes title/`/compact` calls cheaply), multimodal auto-reroute, circuit breaker, rate limiting, and automatic fallback on 429/5xx.
- **Local-first security:** Loopback-only binding (`127.0.0.1`), DNS-rebinding & CSRF checks on `/api/v1/*`, SSRF guards on upstream URLs and redirects, `0600` credential vault, masked secrets in all API/UI responses, and prompt-free telemetry.

---

## CLI Reference

| Command | Description |
|---|---|
| `agy-byom serve` | Start loopback gateway + Web UI dashboard (`http://127.0.0.1:24180/ui/`) |
| `agy-byom add-provider [flags]` | Add/update a provider & models non-interactively (`--preset`, `--api-key-env`, `--sync`, `--json`) |
| `agy-byom detect-local [--add] [--sync]` | Discover local Ollama / LM Studio / vLLM / llama.cpp runtimes |
| `agy-byom test-tools --provider <id>` | Verify function-calling compatibility against Antigravity's tool format |
| `agy-byom chatgpt <login\|status\|models\|use\|logout>` | Manage ChatGPT Subscription OAuth accounts & models |
| `agy-byom agy [--model ...]` | Launch isolated `agy` CLI session routed via `agy-byom` (OAuth untouched) |
| `agy-byom sync-antigravity [--remove]` | Sync or remove custom models across App 2.0 / IDE / CLI |
| `agy-byom status` / `doctor [--json]` | Live status / diagnostics & upstream probes |
| `agy-byom install` / `uninstall [--purge]` | Install or remove background service + integrations |
| `agy-byom install-plugin` | Install BYOM Studio plugin (Sidecar UI, MCP, Rules, Skill) |
| `agy-byom mcp` | Run stdio MCP telemetry server (`byom_status`, `byom_stats`, `byom_routes`) |

---

## Architecture

```mermaid
flowchart LR
    A["Antigravity App 2.0 / IDE / CLI"] -->|"Gemini wire"| B["agy-byom (127.0.0.1:24180)"]
    A -->|"CloudCode / AICode"| C["Catalog + Orchestrator & Executor Injector"]
    B --> D["Guardrails + Smart Router"]
    D --> E["Protocol Translator (Anthropic / Chat / Responses)"]
    E -->|"HTTPS + SSRF guard"| F["BYOK APIs / Local LLMs / ChatGPT OAuth"]
    C -.->|"OAuth passthrough"| G["Native Google / Claude / GPT"]
    B --> H["BYOM Studio Sidecar + Web UI + MCP"]
```

Native model requests never touch the translator — they pass straight through with your existing Google OAuth session. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md) for deep technical details.

## License

[MIT](LICENSE)
