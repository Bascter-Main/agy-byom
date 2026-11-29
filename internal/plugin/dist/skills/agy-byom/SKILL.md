---
name: agy-byom
description: Monitor and diagnose the local agy-byom gateway for custom/OMP models on Antigravity.
---

# agy-byom Observability & Diagnostics Skill

Use this skill when the user asks to inspect gateway health, cache hit rate, latency, routing behavior, or troubleshoot `agy-byom`.

## Read-Only Telemetry (Preferred)
When the `agy-byom-telemetry` MCP server is enabled, prefer its read-only tools first:
- `byom_status` — gateway uptime, endpoint, provider & circuit-breaker health, Antigravity sync state
- `byom_stats` — request totals, cache hit rate, TTFT/latency, per-model breakdown, recent request metadata
- `byom_routes` — active tier mappings (`flash`, `flash_lite`, `pro`), background guard, multimodal auto-route, fallback order

You can also inspect the **BYOM Studio** sidecar panel or open the full Web UI dashboard at `http://127.0.0.1:24180/ui/`.

## CLI Diagnostics (When Shell Access Is Needed)
- Check live status: `agy-byom status`
- Run full diagnostics & upstream probes: `agy-byom doctor`
- Refresh OMP models (`~/.omp/agent/models.yml`): `agy-byom sync-omp`
- Sync into Antigravity `settings.json`: `agy-byom sync-antigravity`
