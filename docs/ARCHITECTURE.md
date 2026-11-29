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
     - Normalizes JSON Schema from either `parameters` or `parametersJsonSchema`, strips `$schema`, and enforces top-level `type: "object"`.
     - Merges adjacent same-role turns, routes `FunctionResponse` to `role: "user"`, orders `thinking` blocks before `tool_use`, clamps `temperature` to `[0, 1]`, and ensures `budget_tokens < max_tokens`.
     - Runs `sanitizeToolPairs` and `neutralizeDegradedToolCalls` to strip/repair orphaned tool history caused by context compaction.
     - Places sliding `ephemeral` cache breakpoints within Anthropic's 4-breakpoint limit.
   - **OpenAI-compatible** (`openai.go`):
     - Translates unary and streaming `/v1/chat/completions`, `reasoning_effort`, enforces tool-call/result pairing (`sanitizeOpenAIMessages`), preserves explicit notices for non-image media/files, and emits streamed tool calls sorted by index.

### B. CloudCode & AICode Interception (`internal/server/cloudcode.go`)

- Only three metadata endpoints are augmented so Antigravity Desktop displays BYOM models alongside native models:
  - `POST /v1internal:fetchAvailableModels` → `InjectBYOMModelsIntoCatalog`
  - `POST /v1internal:listExperiments` → `InjectOrchestratorRolesIntoExperiments`
  - `GET /v1alpha:fetchConfig` (AICode Mendel) → `InjectOrchestratorRolesIntoAICodeConfig`
- All other CloudCode/AICode traffic—including every prompt sent to native Google/Claude/GPT models—is forwarded unmodified via `handleUpstreamPassthrough` with the session's own OAuth headers.

---

## 2. Antigravity Plugin & BYOM Studio (`plugin/`)

The bundled Antigravity plugin gives you an all-in-one **BYOM Studio** control plane directly inside Antigravity IDE alongside agent observability tools:
- **BYOM Studio Sidecar (`plugin/sidecars/byom_studio/`)**: full 5-tab UI tailored for the IDE side pane (`Overview`, `Providers & APIs`, `Routing & Safety`, `Feed`, `Antigravity Sync`) — configure any custom provider and API dialect (`anthropic-messages` or `openai-compatible`), manage custom headers & thinking parameters, tune guardrails, sync `settings.json`, and monitor live telemetry without opening an external browser.
- **MCP Server (`plugin/mcp_config.json`)**: exposes read-only tools `byom_status`, `byom_stats`, and `byom_routes` for agents.
- **SessionStart Hook (`plugin/hooks.json`)**: shows a non-blocking status banner when the gateway is reachable; no `PreToolUse` shell interception is registered by default.

---

## 3. Security Model

| Layer | Control | Implementation |
|---|---|---|
| Network Bind | Loopback-only (`127.0.0.1`, `localhost`, `::1`); `0.0.0.0` rejected on both `Save()` and `Load()` | `internal/config/validate.go`, `store.go` |
| Admin API (`/api/v1/*`) | Loopback `Host` validation (DNS rebinding defense), `Sec-Fetch-Site: cross-site` block, `Origin` allowlist, JSON `Content-Type` check on mutations, `POST` required on state-changing routes | `internal/server/api.go`, `server.go` |
| Outbound SSRF | Remote URLs require `https://`; cloud metadata / link-local hosts blocked; `CheckRedirect` re-validates every hop, blocks pivots to loopback/private IPs, and strips credentials cross-host | `internal/config/validate.go`, `server.go` |
| Secret Hygiene | `SecretString` masks API keys; `ProviderConfig.MarshalJSON` masks all `CustomHeaders`; `0600` vault in `0700` dir with atomic writes and symlink rejection | `internal/config/secret.go`, `types.go`, `store.go` |
| Telemetry Privacy | Prompts are never persisted; `sanitizeTelemetryError` redacts/strips upstream HTTP 4xx/5xx body echoes before saving `metrics.json` | `internal/server/proxy.go`, `internal/telemetry/store.go` |
