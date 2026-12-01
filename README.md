<p align="right">
  <strong>English</strong> · <a href="README.vi.md">Tiếng Việt</a>
</p>

# agy-byom — Bring Your Own Models, Keys & ChatGPT Accounts into Google Antigravity

[![CI](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg)](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver)](https://github.com/minhdevtry/agy-byom/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Stars](https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social)](https://github.com/minhdevtry/agy-byom/stargazers)

**Use your own API keys, local LLMs (Ollama / LM Studio / vLLM), or ChatGPT Subscription accounts (Free / Plus / Pro) right inside the official Google Antigravity App 2.0, IDE, and CLI** — side-by-side with native Gemini, Claude, and GPT models in the **Model Picker**, **Orchestrator**, and **Executor** slots.

No binary patching. No cloud relay. Everything runs locally on `127.0.0.1` with a native **BYOM Studio** side panel built for Antigravity.

<p align="center">
  <img src="docs/images/byom-studio.png" alt="BYOM Studio sidecar inside Google Antigravity" width="720" />
</p>

> **Zero Binary Patching** · **Safe & Transparent** · **Anthropic + OpenAI + Responses API** · **ChatGPT Multi-Account Pool & Live Quota** · **Linux / macOS / Windows**

---

## Is It Safe? (Official Antigravity Terms — Section 6)

> **Short answer: Yes.** `agy-byom` is built specifically to stay on the safe side of Google Antigravity's official **Additional Terms of Service** ([antigravity.google/terms](https://antigravity.google/terms/)).

Section 6 (**Acceptable Use / No Abuse or Third-Party Wrappers**) defines clear boundaries against external wrappers that hijack or piggyback on Antigravity's Google OAuth tokens/entitlements from outside the official app. Importantly, Google also clarifies that any enforcement under Antigravity's Additional Terms is **scoped to Antigravity / Gemini CLI / Code Assist only** — it is **isolated from and does not affect your main Google Account (Gmail, Google Drive, Photos, etc.)**.

`agy-byom` works in the **opposite direction** of abusive wrappers:

| What risky third-party wrappers do | What `agy-byom` does instead |
|---|---|
| Extract or replay your Google OAuth token in an unofficial external client | **Never reads, stores, or exports your Google OAuth tokens.** You stay 100% inside the official Antigravity App 2.0 / IDE / CLI |
| Piggyback on or abuse Google's free Antigravity quota | **Brings *your own* external models in** (your API keys, local GPUs, or your own ChatGPT accounts) — reducing load on Google quota |
| Patch `Antigravity.app`, `app.asar`, or `language_server` binaries | **Zero binary patching.** Your official Antigravity install stays byte-for-byte untouched and auto-updates safely |
| Phone home or route prompts through a third-party cloud server | **100% local loopback (`127.0.0.1:24180`).** Open-source single Go binary, `0600` local credential vault, zero prompt logging |
| Hard to undo | **Clean 1-command uninstall** (`agy-byom uninstall`) + automatic `.agy-byom.bak` backups of touched settings |

---

## Why People Use agy-byom

- **Mix & Match Orchestrator + Executor:** Plan with a top-tier native model (e.g., **Gemini 4 Neon**) and execute edits/builds/tests with your own fast or unlimited BYOM model (**GPT-6-Luna**, **Qwen 4 Max**, **MiniMax**, **DeepSeek**, **Ollama**, etc.) — without hitting cross-model `INVALID_THOUGHT_SIGNATURE` errors.
- **ChatGPT Subscription Multi-Account Pool + Live Quota:** Sign in with one or more ChatGPT accounts (**Free, Plus, or Pro** via Codex OAuth, or import `~/.codex/auth.json`). Supports **Fill-First** or **Round-Robin** (with sticky window for prompt cache reuse), automatic cooldown & failover on HTTP 429, and **live remaining quota bars + reset countdowns per account** inside BYOM Studio.
- **Dedicated Usage Tab (Per-Provider & Per-Account):** Click any provider (**MiniMax**, **Qwen**, **ChatGPT**, **OpenRouter**, **Ollama**, etc.) to expand detailed stats — requests, errors, prompt cache hit rate, average latency/TTFT, token totals, per-model breakdown, and per-account ChatGPT quotas.
- **Native BYOM Studio UI Inside Antigravity:** Clean 4-tab layout (**Models · Usage · Connect · More**) that automatically inherits Antigravity's light/dark theme. Toggle any model on/off with instant auto-apply, keep everyday setup upfront, and tuck expert knobs cleanly behind progressive disclosure.
- **Every Major Protocol & 1-Click Local LLMs:** Native **Anthropic Messages** (`/v1/messages` with sliding prompt-cache breakpoints & adaptive thinking), **OpenAI Chat Completions** (`/v1/chat/completions`), **OpenAI Responses API** (`/v1/responses` with server-side encrypted reasoning replay), plus 1-click auto-detection for **Ollama**, **LM Studio**, **vLLM**, and **llama.cpp**.
- **Built-in Tool-Calling Check & Agent-Friendly CLI:** Verify real function-calling compatibility before using a model in agent loops (`Test Tools` in UI or `agy-byom test-tools --json`), plus read-only MCP tools (`byom_status`, `byom_stats`, `byom_routes`).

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

What this does automatically:
1. Downloads the latest [release binary](https://github.com/minhdevtry/agy-byom/releases/latest) and verifies its **SHA-256 checksum** (fails closed if missing or mismatched; no Go toolchain needed).
2. Installs and starts the local background service (`systemd --user` on Linux, `LaunchAgent` on macOS, Startup launcher on Windows).
3. Installs the **BYOM Studio** plugin (Sidecar UI, MCP server, Rules, Skill) and syncs Antigravity App 2.0 / IDE / CLI safely.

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

## Connect Your First Model in 30 Seconds

### Option A: Inside BYOM Studio (Recommended)
1. Open the **BYOM Studio** side panel inside Antigravity.
2. Open the **Connect** tab and choose how you want to connect:
   - **API Provider (URL & Key):** Pick a preset (**OpenAI**, **OpenAI Responses**, **Anthropic**, **OpenRouter**, **DeepSeek**, **Groq**, **Together**, **Fireworks**, **Google AI Studio**, **Qwen**, **Z.ai/GLM**, **Kimi**, **Ollama**, **LM Studio**), paste your key, and click **Fetch models** → **Test** / **Test tools**.
   - **Local LLMs:** Click **Detect local** to auto-import running Ollama / LM Studio / vLLM / llama.cpp models.
   - **ChatGPT Account:** Click **+ Add account** (or **Import `~/.codex`**) → **Fetch & add models**. Add multiple accounts anytime for automatic rotation.
3. Click **Save & Apply** (and restart Antigravity only when the subtle hint says settings changed on disk).
4. Manage everything daily from **Models** (instant on/off toggles + quick test) and monitor per-provider & per-account quotas from **Usage**.

### Option B: CLI / Automation (`--json` supported)

```bash
# 1. Auto-detect local Ollama / LM Studio / vLLM and sync to Antigravity
agy-byom detect-local --add --sync --json

# 2. Add any cloud provider non-interactively (reads secret from env var)
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync --json

# 3. Verify function-calling compatibility
agy-byom test-tools --provider openrouter --model anthropic/claude-sonnet-4.5 --json

# 4. Sign in with ChatGPT Subscription (Codex OAuth)
agy-byom chatgpt login
agy-byom chatgpt models --add --sync

# 5. Run health & live probe diagnostics
agy-byom doctor --json
```

Supported `--preset` values: `anthropic`, `openai`, `openai-responses`, `openrouter`, `deepseek`, `groq`, `together`, `fireworks`, `gemini`, `qwen`, `zai`, `kimi`, `ollama`, `lmstudio`, `chatgpt`.

---

## Screenshots

### Custom BYOM models alongside native models — App 2.0 & IDE

**Antigravity App 2.0:**

![Antigravity App 2.0 model picker showing custom BYOM models alongside native Gemini and Claude models](docs/images/model-picker.png)

**Antigravity IDE:**

![Antigravity IDE model picker showing custom BYOM models with thinking effort levels alongside native models](docs/images/ide-model-picker.png)

### Mix & match in Orchestrator Settings

![Antigravity Orchestrator Settings with custom model selected alongside native Gemini and Claude options](docs/images/executor-model.png)

---

## CLI Reference

| Command | Description |
|---|---|
| `agy-byom serve` | Start local loopback gateway (`127.0.0.1:24180`) |
| `agy-byom add-provider [flags]` | Add or update a provider & models (`--preset`, `--api-key-env`, `--sync`, `--json`) |
| `agy-byom detect-local [--add] [--sync]` | Discover local Ollama / LM Studio / vLLM / llama.cpp runtimes |
| `agy-byom test-tools --provider <id>` | Verify tool-calling compatibility with Antigravity's tool schema |
| `agy-byom chatgpt <login\|status\|models\|use\|logout>` | Manage ChatGPT OAuth accounts, pool, and models |
| `agy-byom agy [--model ...]` | Launch an isolated `agy` CLI session routed through `agy-byom` |
| `agy-byom sync-antigravity [--remove]` | Apply or cleanly remove integration across App 2.0 / IDE / CLI |
| `agy-byom status` / `doctor [--json]` | Live status, sync state, and upstream probe diagnostics |
| `agy-byom install` / `uninstall [--purge]` | Install or cleanly remove background service + integrations |
| `agy-byom install-plugin` | Install or update the BYOM Studio Antigravity plugin |
| `agy-byom mcp` | Run stdio MCP server (`byom_status`, `byom_stats`, `byom_routes`) |

---

## Architecture

```mermaid
flowchart LR
    A["Antigravity App 2.0 / IDE / CLI"] -->|"Gemini wire"| B["agy-byom (127.0.0.1:24180)"]
    A -->|"CloudCode / AICode"| C["Catalog + Orchestrator & Executor Roles"]
    B --> D["Guardrails + Smart Router"]
    D --> E["Protocol Translator + ReplayCache\n(Anthropic / OpenAI Chat / Responses)"]
    E -->|"HTTPS + SSRF guard"| F["Your API Keys / Local LLMs / ChatGPT Pool"]
    C -.->|"Direct OAuth passthrough"| G["Native Google / Claude / GPT"]
    B --> H["BYOM Studio (Models · Usage · Connect · More) + MCP"]
```

Native model traffic bypasses the translator and keeps using your official Antigravity session directly. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) (including protocol invariants & lessons learned) and [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md) for deep technical details.

## License

[MIT](LICENSE)
