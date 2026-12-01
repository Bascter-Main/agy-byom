# Architecture & Security Design

## 1. Request Pipeline

### A. Gemini Wire Proxy (`/v1beta/*`, `/v1/*`, `/models/*`)

1. **Ingress (`internal/server/proxy.go`)**: reads bounded request bodies (up to 32 MB for multimodal payloads). `:countTokens` is estimated locally without hitting upstream providers.
2. **Guardrails (`internal/router/breaker.go`)**:
   - Enforces a sliding 60-second rate limit (`MaxRequestsPerMinute`) and concurrency cap (`MaxConcurrent`).
3. **Smart Router (`internal/router/router.go`)**:
   - **Background Guard**: detects non-interactive utility requests (no tools/media, small prompt size, e.g., title generation or `/compact` summaries) and routes them to `BackgroundModel` at `minimal` effort.
   - **Direct Lookup**: resolves `provider/model`, `alias`, or `id` (including optional `@effort` suffix).
   - **Tier Routing**: maps explicit tier aliases (`flash`, `flash_lite`, `pro`, `byom-fast`, `byom-pro`) and `gemini-*` prefixes.
   - **Multimodal Reroute**: automatically upgrades text-only targets to `MultimodalModel` when images or video parts are present.
   - **Fallback & Half-Open Breaker**: orders fallback targets preferring closed breakers or a single half-open probe slot.
4. **Protocol Translation (`internal/protocol/`)**:
   - **Anthropic Messages** (`translate_req.go`, `translate_resp.go`, `sanitize.go`):
     - Normalizes JSON Schema from either `parameters` or `parametersJsonSchema` (including Gemini string-encoded integer keywords such as `minItems`/`maxLength`), strips `$schema`, and enforces top-level `type: "object"`.
     - Merges adjacent same-role turns, routes `FunctionResponse` to `role: "user"`, orders `thinking` blocks before `tool_use`, clamps `temperature` to `[0, 1]`, and ensures `budget_tokens < max_tokens`.
     - Runs `sanitizeToolPairs` and `neutralizeDegradedToolCalls` to strip/repair orphaned tool history caused by context compaction.
     - Places sliding `ephemeral` cache breakpoints within Anthropic's 4-breakpoint limit.
   - **OpenAI Chat Completions** (`openai.go`):
     - Translates unary and streaming `/v1/chat/completions`, `reasoning_effort`, enforces tool-call/result pairing (`sanitizeOpenAIMessages`), preserves explicit notices for non-image media/files, reads both `prompt_tokens_details.cached_tokens` and DeepSeek `prompt_cache_hit_tokens`, and emits streamed tool calls sorted by index.
   - **OpenAI Responses API & ChatGPT Subscription OAuth** (`responses.go`, `internal/auth/siwc.go`):
     - Translates unary and streaming `/v1/responses` with `instructions`, `input` items, `reasoning.effort`, `prompt_cache_key`, and encrypted reasoning replay (`agy-openai-reasoning-v1:` in `thoughtSignature`).
     - For `chatgpt-oauth` (`auth.openai.com` PKCE + OIDC/JWKS verification), routes system prompts into a leading `developer` message, omits unsupported `max_output_tokens`, and refreshes tokens automatically with `0600` persistence.

### B. CloudCode & AICode Interception (`internal/server/cloudcode.go`)

- Only three metadata endpoints are augmented so Antigravity displays BYOM models alongside native models without binary patching:
  - `POST /v1internal:fetchAvailableModels` → `InjectBYOMModelsIntoCatalog` (sets `recommended: true` and pads catalog `maxTokens` with Antigravity's 40K host output reserve)
  - `POST /v1internal:listExperiments` → `InjectOrchestratorRolesIntoExperiments` (injects BYOM models into both `orchestrators` and `executors`, respecting per-model `roles` filters)
  - `GET /v1alpha:fetchConfig` (AICode Mendel) → `InjectOrchestratorRolesIntoAICodeConfig`
- All other CloudCode/AICode traffic—including every prompt sent to native Google/Claude/GPT models—is forwarded unmodified via `handleUpstreamPassthrough` with the session's own OAuth headers.

### B2. Three Integration Surfaces (`internal/antigravity/`)

Antigravity ships as three separate products; `ApplySync` enables all detected ones, and `RemoveSync` reverses only what agy-byom owns:

| Surface | Mechanism | Files touched |
|---|---|---|
| **Desktop App 2.0** | Fail-safe shell env hook injects `CLOUD_CODE_URL` / `GOOGLE_GEMINI_BASE_URL` / `AICODE_ENDPOINT_URL` only when `ANTIGRAVITY_RESOLVING_ENVIRONMENT=1` and `/healthz` responds; scrubs them in child terminals | `env.sh` + login/interactive RC marker block (`envhook.go`) |
| **CLI (`agy`)** | `customModelsConfig.customModels` entries with `gemini-api://http://127.0.0.1:<port>/models/<id>` names | `~/.gemini/antigravity-cli/settings.json` (`settings.go`) |
| **Antigravity IDE** (VS Code-based editor) | Two documented user settings merged into the IDE `settings.json`: `jetski.cloudCodeUrl` → gateway (catalog + executor roles flow through the same CloudCode injection as App 2.0), and `codeiumDev.languageServerEnv` → `GEMINI_API_KEY=agy-byom-local` + `GOOGLE_GEMINI_BASE_URL` so the IDE language server's `gemini-api://` client reaches the gateway | `~/.config/Antigravity IDE/User/settings.json` (Linux), `%APPDATA%\Antigravity IDE\User\settings.json` (Windows), `~/Library/Application Support/Antigravity IDE/User/settings.json` (macOS) (`idesettings.go`) |

IDE sync safety rules: every unrelated settings key is preserved (JSONC comments/trailing commas are parsed, values round-tripped); a one-time `0600` `.agy-byom.bak` backup is kept; a real user-provided `GEMINI_API_KEY` or non-loopback `GOOGLE_GEMINI_BASE_URL` is never overwritten or removed; an unparseable file is left byte-identical and reported. OAuth tokens live in the IDE's state database and are never read or written. Restart the IDE once after applying so the language server picks up the new endpoint and env.

### C. Prompt Cache Behavior (what is and is not touched)

There are three distinct "cache" concepts; agy-byom only manages the third:

1. **Native model prompt cache (Google/Claude/GPT via OAuth):** never touched. Native requests bypass the translator entirely (`handleUpstreamPassthrough`), so Google's server-side implicit caching and any client cache hints pass through byte-for-byte. agy-byom writes no cache-disabling flags into `settings.json` or the desktop env hook.
2. **HTTP `Cache-Control: no-cache` on SSE responses:** this is an HTTP transport header on streaming responses (`text/event-stream`) so intermediaries never buffer or replay a live stream. It has no effect on LLM prompt caching.
3. **BYOM upstream prompt cache (`cache_control: ephemeral`):** for Anthropic Messages providers, the translator injects up to 4 sliding breakpoints (system, last tool, last two user turns) so multi-turn agent loops get prefix cache hits. Controlled by `routing.promptCacheControl` (default **on**). OpenAI-compatible providers use server-side automatic prefix caching; the gateway only reads `usage.prompt_tokens_details.cached_tokens` for telemetry.

**Background guard and cache:** when a request is classified as a background utility call (title generation, `/compact` summary), it is routed to `BackgroundModel` at `minimal` effort and translated with `SkipCache: true` — no `cache_control` breakpoints are emitted for that one request. Rationale: utility prompts are one-shot and share no prefix with the main conversation; writing an ephemeral cache entry for them would cost a cache-write premium (Anthropic charges ~1.25× for cache creation) with zero chance of a later hit, and would occupy one of the 4 breakpoint slots. This never applies to interactive turns: the guard requires no tools/media, ≤4000 approx input tokens, and an explicit utility hint (or the `flash_lite` tier). The main conversation's cache breakpoints are unaffected.

---

## 2. Antigravity Plugin & BYOM Studio (`plugin/`)

The bundled Antigravity plugin gives you an all-in-one **BYOM Studio** control plane directly inside Antigravity IDE alongside agent observability tools:
- **BYOM Studio Sidecar (`plugin/sidecars/byom_studio/`)**: full 5-tab UI tailored for the IDE side pane (`Overview`, `Providers & APIs`, `Routing & Safety`, `Feed`, `Antigravity Sync`) — configure any custom provider and API dialect (`anthropic-messages` or `openai-compatible`), manage custom headers & thinking parameters, tune guardrails, sync `settings.json`, and monitor live telemetry without opening an external browser.
- **MCP Server (`plugin/mcp_config.json`)**: exposes read-only tools `byom_status`, `byom_stats`, and `byom_routes` for agents.
- **No lifecycle hooks**: plugin versions ≤ 1.0.0 shipped a `SessionStart` status-banner hook, but the Antigravity IDE language server (2.5.x) panics (`type mismatch: cannot convert string to message` in its proto scrubber) when a hook returns an `injectSteps` payload — killing the chat session ("Failed to fetch"). The plugin no longer registers any hooks; `install-plugin` removes stale `hooks.json` from older installs, and `agy-byom hook session-start` is a `{}` no-op for backward compatibility. Status lives in the Studio UI and MCP tools.

---

## 3. Security Model

| Layer | Control | Implementation |
|---|---|---|
| Network Bind | Loopback-only (`127.0.0.1`, `localhost`, `::1`); `0.0.0.0` rejected on both `Save()` and `Load()` | `internal/config/validate.go`, `store.go` |
| Admin API (`/api/v1/*`) | Loopback `Host` validation (DNS rebinding defense), `Sec-Fetch-Site: cross-site` block, `Origin` allowlist, JSON `Content-Type` check on mutations, `POST` required on state-changing routes | `internal/server/api.go`, `server.go` |
| Outbound SSRF | Remote URLs require `https://`; cloud metadata / link-local hosts blocked; `CheckRedirect` re-validates every hop, blocks pivots to loopback/private IPs, and strips credentials cross-host | `internal/config/validate.go`, `server.go` |
| Secret Hygiene | `SecretString` masks API keys; `ProviderConfig.MarshalJSON` masks all `CustomHeaders`; `0600` vault in `0700` dir with atomic writes and symlink rejection | `internal/config/secret.go`, `types.go`, `store.go` |
| Telemetry Privacy | Prompts are never persisted; `sanitizeTelemetryError` redacts/strips upstream HTTP 4xx/5xx body echoes before saving `metrics.json` | `internal/server/proxy.go`, `internal/telemetry/store.go` |
