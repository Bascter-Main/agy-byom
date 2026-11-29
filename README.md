# agy-byom — BYOM / BYOK for Google Antigravity

[![CI](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg)](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver)](https://github.com/minhdevtry/agy-byom/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Stars](https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social)](https://github.com/minhdevtry/agy-byom/stargazers)

**Bring Your Own Model & Key into Google Antigravity — App 2.0, IDE, and CLI.** Add any OpenAI-compatible or Anthropic Messages model — OpenRouter, DeepSeek, Ollama, vLLM, or your own API — to the **model picker** and **Executor Model** slot, running **side-by-side with native Gemini, Claude, and GPT models**. Your Google OAuth session stays untouched.

<p align="center">
  <img src="docs/images/byom-studio.png" alt="BYOM Studio sidecar inside Antigravity IDE — live KPIs, cache hit rate, traffic chart, and context window" width="720" />
</p>

> **BYOM** (Bring Your Own Model) · **BYOK** (Bring Your Own Key) · Local-first · Zero OAuth interference · Linux / macOS / Windows

---

## Why agy-byom?

Antigravity ships with excellent native models, but you may already pay for OpenRouter, DeepSeek, a local Ollama box, or a private Anthropic-compatible endpoint. **agy-byom** is a single-binary local gateway that registers those models into Antigravity's catalog so you can pick them like any built-in model — including as the **Executor** in Orchestrator mode — without replacing or interfering with your existing Google subscription.

| You get | How |
|---|---|
| **Custom models in the picker** | Injected into unused placeholder slots (`MODEL_PLACEHOLDER_M334..M365`) alongside Gemini / Claude / GPT |
| **Custom Executor Model** | Registered in `orchestrator-model-roles.executors` — pick your BYOK model for searches, edits, builds, and tests |
| **Native models untouched** | All Google/Claude/GPT requests pass through with your session OAuth headers intact |
| **App 2.0 + IDE + CLI** | One `Save & Apply` syncs all three Antigravity surfaces — the same BYOM models show up in both the App and the IDE pickers; IDE settings are merged safely with backup, secrets preserved |
| **Thinking effort control** | Low / High / Extra effort levels mapped to Anthropic adaptive thinking or OpenAI reasoning |
| **All-in-one Studio UI** | Configure providers, fetch models, test, save & apply — inside the IDE sidecar, no browser needed |

---

## Screenshots

### BYOM models in the Antigravity model picker — App 2.0 **and** IDE

The same custom models appear in **both** products: the **Antigravity App 2.0** and the **Antigravity IDE**, right next to native Gemini, Claude, and GPT entries, with full thinking-effort submenus:

**Antigravity App 2.0:**

![Antigravity App 2.0 model picker showing MiniMax M3.1 Flash and Qwen 4 Max alongside native Gemini and Claude models with Low/High/Extra thinking effort](docs/images/model-picker.png)

**Antigravity IDE** — identical picker, same models, same effort levels:

![Antigravity IDE model picker showing MiniMax M3.1 Flash and Qwen 4 Max with Low/Medium/High thinking effort alongside native Gemini 3.8 Flash, Claude Sonnet 4.6, Claude Opus 4.6, and GPT-OSS 120B](docs/images/ide-model-picker.png)

### Custom model as Executor in Orchestrator Settings

Pick any BYOK model as the **Executor Model** while keeping a native model as Orchestrator — or mix and match freely:

![Antigravity Orchestrator Settings with Qwen 4 Max selected as Executor Model alongside native Gemini and Claude options](docs/images/executor-model.png)

### BYOM Studio — configure everything inside the IDE

Live telemetry, provider management, model discovery, routing, guardrails, and Antigravity sync in one sidecar panel:

![BYOM Studio sidecar panel showing requests, cache hit rate, estimated API value, context window, and traffic chart](docs/images/byom-studio.png)

---

## Quick Start

### One-liner (no Go, no clone — prebuilt binary)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Downloads the latest [release binary](https://github.com/minhdevtry/agy-byom/releases/latest) (checksum-verified), installs the background service + Antigravity integration (App 2.0 / IDE / CLI), and the **BYOM Studio** plugin — all embedded in a single binary.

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

This builds the binary, creates a `0600` config vault, installs the background service + Antigravity desktop hook, and installs the **BYOM Studio** plugin.

</details>

### Then: add a model in 3 clicks

1. Open **Antigravity IDE** → right pane → **BYOM Studio** (or `http://127.0.0.1:24180/ui/`).
2. **Providers & APIs** → pick a preset (OpenAI-Compatible, Anthropic, OpenRouter, DeepSeek, Ollama/vLLM) → paste **Base URL** + **API key** → **Fetch models** → **Test**.
3. **Save & Apply** → restart Antigravity (App 2.0 and/or IDE) once → your models appear in the **model picker** and **Executor Model** dropdown, ready to use alongside native models.

> **Antigravity IDE support:** if the IDE (the VS Code-based editor) is installed, `Save & Apply` also merges two settings into its `settings.json` (`jetski.cloudCodeUrl` + language-server env) so the **same BYOM models appear in the IDE model picker too** — App 2.0 and IDE work side by side. All your existing IDE settings and secrets are preserved, with a one-time `.agy-byom.bak` backup. `agy-byom doctor` reports IDE sync status.

<details>
<summary>Manual install &amp; optional OMP import</summary>

```bash
# Linux / macOS
make install-local
agy-byom install
agy-byom install-plugin
agy-byom doctor

# Windows
go build -trimpath -ldflags="-s -w" -o agy-byom.exe .\cmd\agy-byom
.\agy-byom.exe install
.\agy-byom.exe install-plugin
.\agy-byom.exe doctor
```

Optional legacy migration: `agy-byom sync-omp` imports `~/.omp/agent/models.yml` if present.

</details>

See [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for details.

---

## Key Features

- **Protocol translation:** Gemini wire ↔ Anthropic Messages / OpenAI-compatible, with streaming SSE, tool calling, multimodal (image/video), adaptive thinking budgets, and prompt cache control.
- **Smart routing:** tier mapping (flash/pro), background-request guard, multimodal auto-reroute, circuit breaker, rate limiting, and automatic fallback on 429/5xx.
- **BYOM Studio plugin:** all-in-one sidecar UI + MCP observability tools (`byom_status`, `byom_stats`, `byom_routes`). No lifecycle hooks (safe for both App 2.0 and IDE).
- **Embedded Web UI:** full control plane at `http://127.0.0.1:24180/ui/` for headless/CLI use.
- **Local-first security:** loopback-only binding, DNS-rebinding protection, SSRF guards on upstream URLs and redirects, `0600` vault, masked secrets in all API responses, prompt-free telemetry.

---

## CLI Reference

| Command | Description |
|---|---|
| `agy-byom serve` | Start loopback gateway + Web UI |
| `agy-byom agy [--model ...]` | Launch isolated `agy` CLI session via gateway (OAuth untouched) |
| `agy-byom install` | Install OS background service + Antigravity hook |
| `agy-byom install-plugin` | Install BYOM Studio plugin (embedded in the binary; `--source` for a repo copy) |
| `agy-byom sync-antigravity [--remove]` | Sync/remove custom models in `settings.json` |
| `agy-byom sync-omp` | Optional: import from OMP `models.yml` |
| `agy-byom status` / `doctor` | Live status / diagnostics & upstream probes |
| `agy-byom uninstall [--purge]` | Remove service, hooks, and optionally vault & plugin |
| `agy-byom mcp` | Run stdio MCP telemetry server |

---

## Architecture

```mermaid
flowchart LR
    A["Antigravity App 2.0 / IDE / CLI"] -->|"Gemini wire"| B["agy-byom (127.0.0.1:24180)"]
    A -->|"CloudCode catalog"| C["Placeholder slot injector"]
    B --> D["Guard + Smart Router"]
    D --> E["Protocol Translator"]
    E -->|"HTTPS + SSRF guard"| F["Your BYOK providers"]
    C -.->|"OAuth passthrough"| G["Native Google / Claude / GPT"]
    B --> H["BYOM Studio sidecar + Web UI"]
```

Native model requests never touch the translator — they pass straight through with your existing OAuth session. BYOM models occupy only unused placeholder enum slots and executor roles.

---

## Cross-Platform Builds

```bash
make cross
# dist/agy-byom-{linux-amd64,linux-arm64,darwin-amd64,darwin-arm64,windows-amd64.exe}
```

## License

[MIT](LICENSE)
