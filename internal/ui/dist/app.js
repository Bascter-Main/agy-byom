const state = {
  tab: "overview",
  chartRange: "hourly",
  overview: null,
  config: null,
  dirty: false,
  filter: "",
  quickFilter: "",
  osTab: "unix",
  sse: null,
};

const TAB_META = {
  overview: ["Overview & Telemetry", "Real-time throughput, prompt cache hit rate, latency, and circuit-breaker health."],
  providers: ["Providers & Models", "Manage upstream endpoints, 0600-vaulted credentials, thinking modes, and media support."],
  routing: ["Routing & Guardrails", "Configure tier routing, background guard, multimodal rerouting, and loop protection."],
  requests: ["Live Request Feed", "Real-time request metadata stream over SSE — zero prompts or code logged."],
  antigravity: ["Antigravity Sync", "Safely inject customModelsConfig into settings.json and Desktop hooks alongside native OAuth."],
};

const CLI_SNIPPETS = {
  unix: `# 1. Verify config vault, Antigravity sync & live upstream probes
agy-byom doctor

# 2. Install OS background service (systemd --user / LaunchAgent)
agy-byom install

# 3. Inspect live gateway JSON status
agy-byom status`,
  win: `# 1. Verify config vault, Antigravity sync & live upstream probes
agy-byom.exe doctor

# 2. Install Windows Startup launcher & start gateway immediately
agy-byom.exe install

# 3. Launch Antigravity Desktop pre-routed to the gateway
%APPDATA%\\agy-byom\\launch-antigravity.cmd`,
};

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

function esc(str) {
  return String(str ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function fmtNum(n) {
  n = Number(n || 0);
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(2) + "M";
  if (n >= 1_000) return (n / 1_000).toFixed(1) + "K";
  return String(n);
}

function fmtUptime(sec) {
  sec = Number(sec || 0);
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

function toast(msg, kind = "ok") {
  const el = document.createElement("div");
  el.className = `toast ${kind}`;
  el.textContent = msg;
  $("#toast-container").appendChild(el);
  setTimeout(() => el.remove(), 4200);
}

function markDirty(val = true) {
  state.dirty = val;
  $("#btn-save-global").classList.toggle("hidden", !val);
}

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

// --- Data Loading ---
async function loadAll(preserveDraft = false) {
  try {
    const [ov, cfgRes] = await Promise.all([
      api("/api/v1/overview"),
      preserveDraft && state.dirty ? Promise.resolve(null) : api("/api/v1/config"),
    ]);
    state.overview = ov;
    if (cfgRes) {
      state.config = cfgRes.config;
      markDirty(false);
    }
    renderAll();
    setOnline(true);
  } catch (err) {
    setOnline(false);
    toast("Gateway unreachable: " + err.message, "err");
  }
}

function setOnline(ok) {
  const pill = $("#live-pill");
  pill.classList.toggle("offline", !ok);
  $("#live-status-text").textContent = ok ? "Online • Live SSE" : "Disconnected";
}

function connectSSE() {
  if (state.sse) state.sse.close();
  const es = new EventSource("/api/v1/events");
  es.addEventListener("open", () => setOnline(true));
  es.addEventListener("error", () => setOnline(false));
  es.addEventListener("request", () => {
    loadAll(true);
  });
  state.sse = es;
}

// --- Rendering ---
function renderAll() {
  if (!state.overview) return;
  const ov = state.overview;
  $("#sidebar-endpoint").textContent = ov.endpoint.replace(/^https?:\/\//, "");
  $("#top-inflight").textContent = ov.inFlight ?? 0;
  $("#top-uptime").textContent = fmtUptime(ov.uptimeSec);
  $("#nav-req-count").textContent = ov.summary?.totalRequests ?? 0;

  renderOverview();
  renderRequests();
  renderAntigravity();
  renderOnboardingAndStatus();
  renderChatGPTAccounts();
  if (!state.dirty && state.config) {
    renderProviders();
    renderRoutingForm();
  }
}

function renderOverview() {
  const sum = state.overview.summary || {};
  const total = sum.totalRequests || 0;
  const errs = sum.totalErrors || 0;
  const errPct = total > 0 ? ((errs * 100) / total).toFixed(1) : "0.0";

  $("#kpi-requests").textContent = fmtNum(total);
  $("#kpi-errors").textContent = `${errs} errors (${errPct}%)`;
  $("#kpi-cache").textContent = `${Number(sum.overallCacheHitPct || 0).toFixed(1)}%`;
  $("#kpi-cache-tokens").textContent = `${fmtNum(sum.totalCacheReadTokens)} tokens read from cache`;
  $("#kpi-latency").textContent = `${sum.avgLatencyMs || 0} ms`;

  const models = sum.byModel || [];
  let ttftSum = 0, ttftCnt = 0;
  models.forEach((m) => { if (m.avgTtftMs > 0) { ttftSum += m.avgTtftMs; ttftCnt++; } });
  $("#kpi-ttft").textContent = ttftCnt ? `Avg TTFT: ${Math.round(ttftSum / ttftCnt)} ms` : "Avg TTFT: —";

  const totTok = (sum.totalInputTokens || 0) + (sum.totalOutputTokens || 0) + (sum.totalCacheReadTokens || 0);
  const saved = sum.savings || {};
  $("#kpi-saved").textContent = `$${Number(saved.totalEquivUsd || 0).toFixed(2)}`;
  $("#kpi-tokens-split").textContent = `${fmtNum(totTok)} tok (Cache saved ~$${Number(saved.cacheSavedUsd || 0).toFixed(2)})`;

  const ctx = sum.latestContext;
  const bar = $("#ctx-bar");
  const adv = $("#ctx-advice");
  const mod = $("#ctx-model-label");
  if (ctx) {
    const pct = Math.min(100, Number(ctx.fillPct || 0));
    mod.textContent = ctx.modelRef;
    mod.className = "badge badge-blue";
    $("#ctx-numbers").textContent = `${fmtNum(ctx.promptTokens)} / ${fmtNum(ctx.contextWindow)} (${pct.toFixed(1)}%)`;
    bar.style.width = `${Math.max(1.5, pct)}%`;
    bar.className = "progress-fill" + (ctx.advice === "compact" ? " danger" : ctx.advice === "watch" ? " warn" : "");
    adv.className = "badge " + (ctx.advice === "compact" ? "badge-red" : ctx.advice === "watch" ? "badge-amber" : "badge-green");
    adv.textContent = ctx.advice === "compact" ? "Compact Advised" : ctx.advice === "watch" ? "Growing" : "Healthy";
  } else {
    mod.textContent = "No active session";
    mod.className = "badge badge-gray";
    $("#ctx-numbers").textContent = "0 / 1.0M (0.0%)";
    bar.style.width = "0%";
    bar.className = "progress-fill";
    adv.className = "badge badge-gray";
    adv.textContent = "Idle";
  }

  renderChart(state.chartRange === "hourly" ? (sum.hourly || []) : (sum.daily || []));
  renderHealth();
  renderModelStats(models);
}

function renderChart(buckets) {
  const wrap = $("#activity-chart");
  if (!buckets.length) {
    wrap.innerHTML = `<div class="chart-empty">No traffic data yet. Send a request through Antigravity or click <strong>Probe</strong> to see live metrics.</div>`;
    return;
  }
  const w = 640, h = 210, padL = 36, padR = 14, padT = 16, padB = 30;
  const maxReq = Math.max(1, ...buckets.map((b) => b.requests));
  const step = (w - padL - padR) / buckets.length;
  const bw = Math.max(8, Math.min(34, step - 6));

  let bars = "";
  let labels = "";
  buckets.forEach((b, i) => {
    const x = padL + i * step + (step - bw) / 2;
    const bh = (b.requests / maxReq) * (h - padT - padB);
    const y = h - padB - bh;
    const totalTok = (b.inputTokens || 0) + (b.cacheReadTokens || 0);
    const cacheShare = totalTok > 0 ? (b.cacheReadTokens / totalTok) : 0;
    const cacheH = bh * cacheShare;
    const cacheY = h - padB - cacheH;
    const hasErr = b.errors > 0;
    const fill = hasErr ? "url(#grad-err)" : "url(#grad-req)";
    const shortKey = b.key.length > 10 ? b.key.slice(11) + "h" : b.key.slice(5);
    const cachePct = (cacheShare * 100).toFixed(0);

    bars += `<g class="chart-bar-hit" opacity="0.92"
      data-key="${esc(b.key)}" data-req="${b.requests}" data-err="${b.errors}"
      data-cache="${fmtNum(b.cacheReadTokens)}" data-pct="${cachePct}">
      <rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${bw.toFixed(1)}" height="${Math.max(2, bh).toFixed(1)}" rx="3" fill="${fill}" />
      ${cacheH > 2 ? `<rect x="${x.toFixed(1)}" y="${cacheY.toFixed(1)}" width="${bw.toFixed(1)}" height="${cacheH.toFixed(1)}" rx="2" fill="#22c55e" opacity="0.82" />` : ""}
    </g>`;
    if (buckets.length <= 12 || i % Math.ceil(buckets.length / 8) === 0) {
      labels += `<text x="${(x + bw / 2).toFixed(1)}" y="${h - 8}" text-anchor="middle" fill="#8e96a8" font-size="10">${esc(shortKey)}</text>`;
    }
  });

  const gridLines = [0, 0.5, 1].map((r) => {
    const y = h - padB - r * (h - padT - padB);
    const val = Math.round(maxReq * r);
    return `<line x1="${padL}" y1="${y}" x2="${w - padR}" y2="${y}" stroke="rgba(142,150,168,0.18)" stroke-dasharray="3,3" />
      <text x="${padL - 8}" y="${y + 3}" text-anchor="end" fill="#8e96a8" font-size="10">${val}</text>`;
  }).join("");

  wrap.innerHTML = `
    <svg class="chart-svg" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none">
      <defs>
        <linearGradient id="grad-req" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#e5a93c" />
          <stop offset="100%" stop-color="#c27d14" stop-opacity="0.72" />
        </linearGradient>
        <linearGradient id="grad-err" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#f87171" />
          <stop offset="100%" stop-color="#ef4444" stop-opacity="0.78" />
        </linearGradient>
      </defs>
      ${gridLines}${bars}${labels}
    </svg>
    <div class="chart-tooltip" id="chart-tip"></div>`;

  const tip = $("#chart-tip");
  wrap.querySelectorAll(".chart-bar-hit").forEach((g) => {
    g.addEventListener("mousemove", (e) => {
      const rect = wrap.getBoundingClientRect();
      tip.innerHTML = `<strong>${esc(g.dataset.key)}</strong><br/>${g.dataset.req} reqs · ${g.dataset.err} errs<br/>Cache: ${g.dataset.cache} (${g.dataset.pct}%)`;
      tip.style.left = Math.min(rect.width - 150, Math.max(8, e.clientX - rect.left + 12)) + "px";
      tip.style.top = Math.max(6, e.clientY - rect.top - 48) + "px";
      tip.classList.add("visible");
    });
    g.addEventListener("mouseleave", () => tip.classList.remove("visible"));
  });
}

function renderHealth() {
  const list = $("#health-list");
  const health = state.overview.health || [];
  const providers = (state.config && state.config.providers) || [];
  if (!health.length) {
    list.innerHTML = `<div class="muted">No providers configured. Add a provider in the <strong>Providers &amp; Models</strong> tab.</div>`;
    return;
  }
  list.innerHTML = health.map((h) => {
    const prov = providers.find((p) => p.id === h.providerId);
    const badgeCls = h.state === "closed" ? "badge-green" : h.state === "half-open" ? "badge-amber" : "badge-red";
    const stateLabel = h.state === "closed" ? "Healthy" : h.state === "half-open" ? "Probing" : "Breaker Open";
    return `<div class="health-item">
      <div class="health-left">
        <div class="health-title">
          <span>${esc(prov ? prov.name : h.providerId)}</span>
          <span class="badge ${badgeCls}">${stateLabel}</span>
        </div>
        <div class="health-sub">${esc(prov ? prov.baseUrl : "")}${h.lastError ? " • " + esc(h.lastError) : ""}</div>
      </div>
      <button class="btn btn-secondary btn-sm btn-test-prov" data-provider="${esc(h.providerId)}">Probe</button>
    </div>`;
  }).join("");

  $$(".btn-test-prov").forEach((btn) => {
    btn.addEventListener("click", () => runLiveTest(btn.dataset.provider, "", btn));
  });
}

function renderModelStats(models) {
  const tbody = $("#model-stats-body");
  if (!models.length) {
    tbody.innerHTML = `<tr><td colspan="7" class="empty-cell">No requests recorded yet.</td></tr>`;
    return;
  }
  tbody.innerHTML = models.map((m) => `<tr>
    <td><strong>${esc(m.modelId)}</strong><div class="muted">${esc(m.providerId)}</div></td>
    <td class="num">${fmtNum(m.requests)}</td>
    <td class="num">${m.errors > 0 ? `<span class="badge badge-red">${m.errors}</span>` : "0"}</td>
    <td class="num"><span class="badge ${m.cacheHitRatePct >= 50 ? "badge-green" : "badge-gray"}">${m.cacheHitRatePct.toFixed(1)}%</span></td>
    <td class="num">${m.avgLatencyMs} ms</td>
    <td class="num">${m.avgTtftMs ? m.avgTtftMs + " ms" : "—"}</td>
    <td class="num">${fmtNum(m.inputTokens)} / ${fmtNum(m.cacheReadTokens)} / ${fmtNum(m.outputTokens)}</td>
  </tr>`).join("");
}

function renderRequests() {
  const tbody = $("#requests-body");
  const list = (state.overview.summary?.recentRequests || []).filter((r) => {
    if (state.quickFilter === "err" && !(r.statusCode >= 400 || r.error)) return false;
    if (state.quickFilter === "cached" && !(r.cacheReadTokens > 0)) return false;
    if (state.quickFilter === "reroute" && r.routeReason === "direct") return false;
    if (!state.filter) return true;
    const hay = `${r.requestedModel} ${r.modelRef} ${r.routeReason} ${r.statusCode} ${r.error || ""}`.toLowerCase();
    return hay.includes(state.filter.toLowerCase());
  });
  if (!list.length) {
    tbody.innerHTML = `<tr><td colspan="7" class="empty-cell">No matching requests.</td></tr>`;
    return;
  }
  tbody.innerHTML = list.map((r) => {
    const t = new Date(r.timestamp).toLocaleTimeString([], { hour12: false });
    const statusCls = r.statusCode < 300 ? "badge-green" : r.statusCode < 500 ? "badge-amber" : "badge-red";
    const routeCls = r.routeReason === "multimodal-reroute" ? "badge-cyan"
      : r.routeReason === "background-guard" ? "badge-amber"
      : r.fallbackUsed ? "badge-red" : "badge-blue";
    return `<tr>
      <td class="num" style="text-align:left">${esc(t)}</td>
      <td><code>${esc(r.requestedModel)}</code> → <strong>${esc(r.modelRef)}</strong>${r.error ? `<div class="muted" style="color:var(--red)">${esc(r.error)}</div>` : ""}</td>
      <td><span class="badge ${routeCls}">${esc(r.routeReason)}</span> ${r.stream ? `<span class="badge badge-gray">SSE</span>` : ""}</td>
      <td>${r.effort ? `<code>${esc(r.effort)}</code>` : "—"}</td>
      <td><span class="badge ${statusCls}">${r.statusCode}</span></td>
      <td class="num">${r.latencyMs}ms ${r.ttftMs ? `/ ${r.ttftMs}ms` : ""}</td>
      <td class="num">${fmtNum(r.inputTokens)} / ${fmtNum(r.cacheReadTokens)} / ${fmtNum(r.outputTokens)}</td>
    </tr>`;
  }).join("");
}

// --- Providers & Models Editor ---
function renderProviders() {
  const container = $("#providers-list");
  const providers = state.config?.providers || [];
  if (!providers.length) {
    container.innerHTML = `<div class="card"><div class="empty-cell">No providers configured yet. Select a preset above and click <strong>+ Add Provider</strong>.</div></div>`;
    return;
  }

  container.innerHTML = providers.map((p, pi) => {
    const hdrCount = Object.keys(p.customHeaders || {}).length;
    return `
    <div class="provider-card" data-pi="${pi}">
      <div class="provider-head">
        <div class="provider-title-wrap">
          <label class="switch"><input type="checkbox" class="p-enabled" ${p.enabled ? "checked" : ""} /><span></span></label>
          <strong>${esc(p.name || p.id)}</strong>
          <span class="badge badge-blue">${esc(p.api || "anthropic-messages")}</span>
          ${p.auth === "chatgpt-oauth" ? `<span class="badge badge-green">ChatGPT OAuth</span>` : ""}
          ${p.source === "local" ? `<span class="badge badge-cyan">Local</span>` : ""}
          ${hdrCount > 0 ? `<span class="badge badge-gray">${hdrCount} masked headers</span>` : ""}
        </div>
        <div class="btn-row">
          <button class="btn btn-secondary btn-sm btn-test-editor" data-pi="${pi}">Probe</button>
          <button class="btn btn-secondary btn-sm btn-test-tools" data-pi="${pi}">Test Tools</button>
          <button class="btn btn-ghost btn-sm btn-add-model" data-pi="${pi}">+ Add Model</button>
          <button class="btn btn-danger-outline btn-sm btn-del-prov" data-pi="${pi}">Delete</button>
        </div>
      </div>

      <div class="form-grid-3">
        <div class="field"><label>Provider ID</label><input type="text" class="p-id" value="${esc(p.id)}" /></div>
        <div class="field"><label>Display Name</label><input type="text" class="p-name" value="${esc(p.name)}" /></div>
        <div class="field"><label>Base URL (HTTPS / Localhost)</label><input type="text" class="p-url" value="${esc(p.baseUrl)}" /></div>
        <div class="field">
          <label>API Dialect</label>
          <select class="p-api">
            <option value="anthropic-messages" ${p.api === "anthropic-messages" ? "selected" : ""}>anthropic-messages</option>
            <option value="openai-compatible" ${p.api === "openai-compatible" ? "selected" : ""}>openai-compatible</option>
            <option value="openai-responses" ${p.api === "openai-responses" ? "selected" : ""}>openai-responses</option>
          </select>
        </div>
        <div class="field">
          <label>Authentication Mode</label>
          <select class="p-auth">
            <option value="apiKey" ${p.auth === "apiKey" ? "selected" : ""}>x-api-key (Anthropic)</option>
            <option value="bearer" ${p.auth === "bearer" ? "selected" : ""}>Authorization: Bearer</option>
            <option value="none" ${p.auth === "none" ? "selected" : ""}>None (Local)</option>
            <option value="chatgpt-oauth" ${p.auth === "chatgpt-oauth" ? "selected" : ""}>ChatGPT Subscription (OAuth)</option>
          </select>
        </div>
        <div class="field">
          <label>API Key (leave masked value unchanged)</label>
          <input type="password" class="p-key" value="${esc(p.apiKey || "")}" placeholder="${p.auth === "chatgpt-oauth" ? "Managed by ChatGPT OAuth" : "Enter API key..."}" autocomplete="off" />
        </div>
      </div>

      <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:12px;padding:8px 12px;background:var(--bg-elev-2);border:1px solid var(--border);border-radius:6px;">
        <span class="muted">Discover available models from upstream <code>/v1/models</code> or add manually below.</span>
        <button class="btn btn-secondary btn-sm btn-fetch-models" data-pi="${pi}">Fetch models</button>
      </div>

      <div style="margin-top:12px;">
        <div style="display:flex;justify-content:space-between;align-items:center;">
          <label class="muted">Custom Headers (values automatically masked when saved)</label>
          <button class="btn btn-ghost btn-sm btn-add-hdr" data-pi="${pi}">+ Add Header</button>
        </div>
        <div class="hdr-list">
          ${Object.entries(p.customHeaders || {}).map(([hk, hv]) => `
            <div class="hdr-row">
              <input type="text" class="h-k" placeholder="Header-Name" value="${esc(hk)}" />
              <input type="text" class="h-v" placeholder="Header value" value="${esc(hv)}" />
              <button class="btn btn-danger-outline btn-sm btn-del-hdr">Remove</button>
            </div>
          `).join("")}
        </div>
      </div>

      ${(p.models || []).map((m, mi) => `
        <div class="model-box" data-mi="${mi}">
          <div class="model-head">
            <div class="provider-title-wrap">
              <label class="switch"><input type="checkbox" class="m-enabled" ${m.enabled ? "checked" : ""} /><span></span></label>
              <strong>${esc(m.name || m.id)}</strong>
              <code>${esc(p.id)}/${esc(m.id)}</code>
            </div>
            <button class="btn btn-ghost btn-sm btn-del-model" data-pi="${pi}" data-mi="${mi}">Remove</button>
          </div>
          <div class="form-grid-3">
            <div class="field"><label>Upstream Model ID</label><input type="text" class="m-id" value="${esc(m.id)}" /></div>
            <div class="field"><label>Alias</label><input type="text" class="m-alias" value="${esc(m.alias || "")}" /></div>
            <div class="field"><label>Display Name</label><input type="text" class="m-name" value="${esc(m.name || "")}" /></div>
            <div class="field"><label>Context Window</label><input type="number" class="m-ctx" value="${m.contextWindow || 200000}" /></div>
            <div class="field"><label>Max Output Tokens</label><input type="number" class="m-max" value="${m.maxTokens || 32768}" /></div>
            <div class="field">
              <label>Thinking Mode</label>
              <select class="m-think-mode">
                <option value="anthropic-adaptive" ${m.thinking?.mode === "anthropic-adaptive" ? "selected" : ""}>anthropic-adaptive</option>
                <option value="enabled" ${m.thinking?.mode === "enabled" ? "selected" : ""}>enabled (budget)</option>
                <option value="off" ${m.thinking?.mode === "off" || !m.reasoning ? "selected" : ""}>off</option>
              </select>
            </div>
            <div class="field"><label>Default Effort</label><input type="text" class="m-effort" value="${esc(m.thinking?.defaultLevel || "high")}" /></div>
            <div class="field"><label>Budget Tokens (if enabled)</label><input type="number" class="m-budget" value="${m.thinking?.budgetTokens || 0}" /></div>
            <div class="field"><label>Supported Efforts (comma-separated)</label><input type="text" class="m-efforts" value="${esc((m.thinking?.efforts || []).join(", "))}" /></div>
            <div class="field" style="grid-column:span 2;">
              <label>Inputs &amp; Capabilities</label>
              <div class="checks-row">
                <label class="check-pill"><input type="checkbox" class="m-in-text" ${(m.inputs || ["text"]).includes("text") ? "checked" : ""} /> Text</label>
                <label class="check-pill"><input type="checkbox" class="m-in-image" ${(m.inputs || []).includes("image") ? "checked" : ""} /> Image</label>
                <label class="check-pill"><input type="checkbox" class="m-in-video" ${(m.inputs || []).includes("video") ? "checked" : ""} /> Video</label>
                <label class="check-pill"><input type="checkbox" class="m-tools" ${m.supportsTools !== false ? "checked" : ""} /> Tools</label>
                <label class="check-pill"><input type="checkbox" class="m-role-orch" ${!m.roles?.length || m.roles.includes("orchestrator") ? "checked" : ""} /> Orchestrator</label>
                <label class="check-pill"><input type="checkbox" class="m-role-exec" ${!m.roles?.length || m.roles.includes("executor") ? "checked" : ""} /> Executor</label>
              </div>
            </div>
          </div>
        </div>
      `).join("")}
    </div>
  `;
  }).join("");

  bindProviderEvents();
}

function uniqueAlias(base, excludeProviderId = "", extraUsed = null) {
  const clean = String(base || "model").toLowerCase().replace(/[^a-z0-9._:-]/g, "-");
  const used = new Set(extraUsed || []);
  for (const p of state.config?.providers || []) {
    if (excludeProviderId && p.id === excludeProviderId) continue;
    for (const m of p.models || []) {
      used.add((m.alias || m.id || "").toLowerCase());
    }
  }
  let out = clean;
  if (used.has(out)) {
    let n = 2;
    while (used.has(`${clean}-${n}`)) n++;
    out = `${clean}-${n}`;
  }
  if (extraUsed) extraUsed.add(out);
  return out;
}

function bindProviderEvents() {
  $$(".provider-card").forEach((card) => {
    const pi = Number(card.dataset.pi);
    const syncProv = () => {
      const p = state.config.providers[pi];
      p.enabled = card.querySelector(".p-enabled").checked;
      p.id = card.querySelector(".p-id").value.trim();
      p.name = card.querySelector(".p-name").value.trim();
      p.baseUrl = card.querySelector(".p-url").value.trim();
      p.api = card.querySelector(".p-api").value;
      p.auth = card.querySelector(".p-auth").value;
      p.apiKey = card.querySelector(".p-key").value.trim();

      const hdrs = {};
      card.querySelectorAll(".hdr-row").forEach((hr) => {
        const k = hr.querySelector(".h-k").value.trim();
        const v = hr.querySelector(".h-v").value;
        if (k) hdrs[k] = v;
      });
      p.customHeaders = hdrs;

      card.querySelectorAll(".model-box").forEach((box) => {
        const mi = Number(box.dataset.mi);
        const m = p.models[mi];
        m.enabled = box.querySelector(".m-enabled").checked;
        m.id = box.querySelector(".m-id").value.trim();
        m.alias = box.querySelector(".m-alias").value.trim();
        m.name = box.querySelector(".m-name").value.trim();
        m.contextWindow = Number(box.querySelector(".m-ctx").value) || 200000;
        m.maxTokens = Number(box.querySelector(".m-max").value) || 32768;
        const mode = box.querySelector(".m-think-mode").value;
        m.reasoning = mode !== "off";
        m.thinking = {
          ...(m.thinking || {}),
          mode,
          defaultLevel: box.querySelector(".m-effort").value.trim() || "high",
          budgetTokens: Number(box.querySelector(".m-budget")?.value) || 0,
          efforts: box.querySelector(".m-efforts").value.split(",").map((s) => s.trim()).filter(Boolean),
        };
        const inputs = [];
        if (box.querySelector(".m-in-text").checked) inputs.push("text");
        if (box.querySelector(".m-in-image").checked) inputs.push("image");
        if (box.querySelector(".m-in-video").checked) inputs.push("video");
        m.inputs = inputs.length ? inputs : ["text"];
        m.supportsTools = box.querySelector(".m-tools").checked;
        const rOrch = box.querySelector(".m-role-orch")?.checked ?? true;
        const rExec = box.querySelector(".m-role-exec")?.checked ?? true;
        if (rOrch && rExec) m.roles = [];
        else if (rOrch) m.roles = ["orchestrator"];
        else if (rExec) m.roles = ["executor"];
        else m.roles = ["none"];
      });
      markDirty(true);
    };

    card.querySelectorAll("input, select").forEach((el) => el.addEventListener("change", syncProv));
    card.querySelectorAll("input[type='text'], input[type='password'], input[type='number']").forEach((el) => el.addEventListener("input", syncProv));

    card.querySelector(".btn-add-model").addEventListener("click", () => {
      const alias = uniqueAlias("new-model");
      state.config.providers[pi].models.push({
        id: alias,
        alias,
        name: "New Model",
        enabled: true,
        inputs: ["text"],
        reasoning: true,
        thinking: { mode: "anthropic-adaptive", efforts: ["low", "high"], defaultLevel: "high" },
        contextWindow: 200000,
        maxTokens: 32768,
        defaultMaxOut: 16384,
        supportsTools: true,
      });
      markDirty(true);
      renderProviders();
      renderRoutingForm();
    });

    card.querySelector(".btn-del-prov").addEventListener("click", () => {
      state.config.providers.splice(pi, 1);
      markDirty(true);
      renderProviders();
      renderRoutingForm();
    });

    card.querySelector(".btn-test-editor").addEventListener("click", (e) => {
      syncProv();
      const p = state.config.providers[pi];
      runLiveTest(p, p.models[0]?.id || "", e.currentTarget);
    });

    card.querySelector(".btn-test-tools").addEventListener("click", (e) => {
      syncProv();
      const p = state.config.providers[pi];
      runToolTest(p, p.models[0]?.id || "", e.currentTarget);
    });

    card.querySelector(".btn-fetch-models").addEventListener("click", (e) => {
      syncProv();
      fetchModelsForProvider(pi, e.currentTarget);
    });

    card.querySelectorAll(".btn-del-model").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.config.providers[pi].models.splice(Number(btn.dataset.mi), 1);
        markDirty(true);
        renderProviders();
        renderRoutingForm();
      });
    });

    const addHdrBtn = card.querySelector(".btn-add-hdr");
    if (addHdrBtn) {
      addHdrBtn.addEventListener("click", () => {
        const p = state.config.providers[pi];
        p.customHeaders = p.customHeaders || {};
        p.customHeaders["X-Custom-Header-" + (Object.keys(p.customHeaders).length + 1)] = "";
        markDirty(true);
        renderProviders();
      });
    }
    card.querySelectorAll(".btn-del-hdr").forEach((btn) => {
      btn.addEventListener("click", () => {
        const row = btn.closest(".hdr-row");
        row.remove();
        syncProv();
      });
    });
  });
}

// --- Routing & Guardrails Form ---
function allModelOptions() {
  const opts = [];
  for (const p of state.config?.providers || []) {
    for (const m of p.models || []) {
      opts.push({ ref: `${p.id}/${m.id}`, label: `${m.name || m.id} (${p.id})` });
    }
  }
  return opts;
}

function populateSelect(sel, value) {
  const opts = allModelOptions();
  sel.innerHTML = `<option value="">— Unset —</option>` +
    opts.map((o) => `<option value="${esc(o.ref)}" ${o.ref === value ? "selected" : ""}>${esc(o.label)}</option>`).join("");
}

function renderRoutingForm() {
  if (!state.config) return;
  const rt = state.config.routing || {};
  const gd = state.config.guardrails || {};
  const srv = state.config.server || {};
  const agy = state.config.antigravity || {};

  populateSelect($("#rt-default"), rt.defaultModel || "");
  populateSelect($("#rt-flash"), rt.tierMap?.flash || "");
  populateSelect($("#rt-flash-lite"), rt.tierMap?.flash_lite || "");
  populateSelect($("#rt-pro"), rt.tierMap?.pro || "");
  populateSelect($("#rt-bg-model"), rt.backgroundModel || "");
  populateSelect($("#rt-mm-model"), rt.multimodalModel || "");

  $("#rt-bg-guard").checked = !!rt.backgroundGuard;
  $("#rt-bg-effort").value = rt.backgroundEffort || "minimal";
  $("#rt-mm-route").checked = !!rt.multimodalAutoRoute;
  $("#rt-fallback-enabled").checked = !!rt.fallbackEnabled;
  $("#rt-fallback-order").value = (rt.fallbackOrder || []).join("\n");
  $("#rt-prompt-cache").checked = !!rt.promptCacheControl;

  $("#gd-rpm").value = gd.maxRequestsPerMinute ?? 120;
  $("#gd-concurrent").value = gd.maxConcurrent ?? 12;
  $("#gd-breaker-limit").value = gd.breakerFailureLimit ?? 5;
  $("#gd-breaker-cooldown").value = gd.breakerCooldownSec ?? 30;
  $("#gd-retries").value = gd.maxRetries ?? 1;

  $("#srv-port").value = srv.port ?? 24180;
  $("#srv-allow-lan").checked = !!srv.allowInsecureLan;

  $("#agy-settings-path").value = agy.settingsPath || "";
  $("#agy-prefix").value = agy.modelPrefix || "";
  $("#agy-ide-settings-path").value = agy.ideSettingsPath || "";
}

function collectRoutingAndSettings() {
  const rt = state.config.routing;
  rt.defaultModel = $("#rt-default").value;
  rt.tierMap = {
    flash: $("#rt-flash").value,
    flash_lite: $("#rt-flash-lite").value,
    pro: $("#rt-pro").value,
  };
  rt.backgroundGuard = $("#rt-bg-guard").checked;
  rt.backgroundModel = $("#rt-bg-model").value;
  rt.backgroundEffort = $("#rt-bg-effort").value;
  rt.multimodalAutoRoute = $("#rt-mm-route").checked;
  rt.multimodalModel = $("#rt-mm-model").value;
  rt.fallbackEnabled = $("#rt-fallback-enabled").checked;
  rt.fallbackOrder = $("#rt-fallback-order").value.split("\n").map((s) => s.trim()).filter(Boolean);
  rt.promptCacheControl = $("#rt-prompt-cache").checked;

  const gd = state.config.guardrails;
  gd.maxRequestsPerMinute = Number($("#gd-rpm").value) || 0;
  gd.maxConcurrent = Number($("#gd-concurrent").value) || 8;
  gd.breakerFailureLimit = Number($("#gd-breaker-limit").value) || 5;
  gd.breakerCooldownSec = Number($("#gd-breaker-cooldown").value) || 30;
  gd.maxRetries = Number($("#gd-retries").value) || 0;

  state.config.server.port = Number($("#srv-port").value) || 24180;
  state.config.server.allowInsecureLan = $("#srv-allow-lan").checked;

  state.config.antigravity.settingsPath = $("#agy-settings-path").value.trim();
  state.config.antigravity.modelPrefix = $("#agy-prefix").value.trim();
  state.config.antigravity.ideSettingsPath = $("#agy-ide-settings-path").value.trim();
  state.config.antigravity.exposeTierAliases = false;
}

function renderAntigravity() {
  const agy = state.overview.antigravity;
  if (!agy) return;
  const dh = agy.desktopHook || {};
  const ide = agy.ide || {};
  const deskBadge = dh.installed
    ? `<span class="badge badge-green">Desktop Hook: Active</span>`
    : `<span class="badge badge-amber">Desktop Hook: Inactive</span>`;
  const cliBadge = (agy.pendingKeys || []).length === 0 && (agy.syncedKeys || []).length > 0
    ? `<span class="badge badge-green">CLI: ${(agy.syncedKeys || []).length} models synced</span>`
    : `<span class="badge badge-amber">CLI: ${(agy.pendingKeys || []).length} pending</span>`;
  const ideBadge = !ide.installed
    ? `<span class="badge">IDE: Not detected</span>`
    : ide.inSync
      ? `<span class="badge badge-green">IDE: Synced</span>`
      : `<span class="badge badge-amber">IDE: Pending</span>`;
  $("#agy-sync-box").innerHTML = `
    <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:8px;">
      <strong>Integration Status</strong>
      <div style="display:flex;gap:6px;flex-wrap:wrap;">${deskBadge} ${cliBadge} ${ideBadge}</div>
    </div>
    <div class="muted">Desktop Hook / Launcher: <code>${esc(dh.rcFile || dh.envFile || "—")}</code> (fail-safe when gateway is offline)</div>
    <div class="muted">CLI Settings: <code>${esc(agy.settingsPath)}</code> ${agy.backupExists ? "• backup (.agy-byom.bak) present" : ""}</div>
    ${ide.installed ? `<div class="muted">IDE Settings: <code>${esc(ide.settingsPath)}</code> ${ide.backupExists ? "• backup (.agy-byom.bak) present" : ""}${ide.note ? ` • <span style="color:var(--amber,#f59e0b);">${esc(ide.note)}</span>` : ""}</div>` : ""}
    <div class="muted" style="margin-top:8px;color:var(--cyan);">Restart Antigravity Desktop / IDE once after enabling integration so BYOM models appear alongside native models.</div>
  `;
  const snippetObj = {
    modelProvider: "gemini",
    customModelsConfig: { customModels: agy.snippet || [] },
  };
  $("#agy-snippet").textContent = JSON.stringify(snippetObj, null, 2);
  $("#cli-os-snippet").textContent = CLI_SNIPPETS[state.osTab] || CLI_SNIPPETS.unix;
}

// --- Actions ---
async function saveConfig() {
  if (!state.config) return false;
  collectRoutingAndSettings();
  const btn = $("#btn-save-global");
  btn.disabled = true;
  try {
    const res = await api("/api/v1/config?sync=1", {
      method: "PUT",
      body: JSON.stringify(state.config),
    });
    state.config = res.config;
    markDirty(false);
    if (res.synced) {
      toast("Saved & applied to Antigravity.");
    } else if (res.syncError) {
      toast("Saved vault. Antigravity sync note: " + res.syncError, "err");
    } else {
      toast("Saved configuration safely to 0600 vault.");
    }
    await loadAll(false);
    return true;
  } catch (err) {
    toast("Failed to save configuration: " + err.message, "err");
    return false;
  } finally {
    btn.disabled = false;
  }
}

async function runLiveTest(providerOrId, modelId, btn) {
  const payload = typeof providerOrId === "object" && providerOrId !== null
    ? {
        providerId: providerOrId.id,
        modelId: modelId || providerOrId.models?.[0]?.id || "",
        baseUrl: providerOrId.baseUrl,
        api: providerOrId.api,
        auth: providerOrId.auth,
        apiKey: providerOrId.apiKey,
        accountId: providerOrId.accountId || "",
        customHeaders: providerOrId.customHeaders || {},
      }
    : { providerId: providerOrId, modelId: modelId || "" };
  const oldText = btn.textContent;
  btn.disabled = true;
  btn.textContent = "Probing...";
  try {
    const res = await api("/api/v1/providers/test", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    if (res.ok) {
      toast(`${res.providerId}/${res.modelId} OK — ${res.latencyMs}ms (${res.inputTokens} in / ${res.outputTokens} out)`);
    } else {
      toast(`${res.providerId} failed (${res.latencyMs}ms): ${res.error}`, "err");
    }
    await loadAll(true);
  } catch (err) {
    toast("Probe error: " + err.message, "err");
  } finally {
    btn.disabled = false;
    btn.textContent = oldText;
  }
}

async function runToolTest(providerOrId, modelId, btn) {
  const payload = typeof providerOrId === "object" && providerOrId !== null
    ? {
        providerId: providerOrId.id,
        modelId: modelId || providerOrId.models?.[0]?.id || "",
        baseUrl: providerOrId.baseUrl,
        api: providerOrId.api,
        auth: providerOrId.auth,
        apiKey: providerOrId.apiKey,
        accountId: providerOrId.accountId || "",
        customHeaders: providerOrId.customHeaders || {},
      }
    : { providerId: providerOrId, modelId: modelId || "" };
  const oldText = btn.textContent;
  btn.disabled = true;
  btn.textContent = "Testing...";
  try {
    const res = await api("/api/v1/providers/test-tools", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    if (res.ok) {
      toast(`${res.providerId}/${res.modelId} tool-calling OK — ${res.latencyMs}ms (${res.toolName})`);
    } else {
      toast(`Tool test failed (${res.latencyMs || 0}ms): ${res.error}`, "err");
    }
  } catch (err) {
    toast("Tool test error: " + err.message, "err");
  } finally {
    btn.disabled = false;
    btn.textContent = oldText;
  }
}

function renderChatGPTAccounts() {
  const el = $("#chatgpt-accounts-list");
  if (!el) return;
  const list = state.overview?.chatgptAccounts || [];
  if (!list.length) {
    el.innerHTML = `<span class="muted">No ChatGPT account connected. Click <strong>Sign in with ChatGPT</strong> to authorize via browser.</span>`;
    return;
  }
  el.innerHTML = list.map((a) => `
    <div style="display:flex;align-items:center;justify-content:space-between;gap:10px;padding:8px 0;border-top:1px solid var(--border);">
      <div>
        <strong>${esc(a.email || a.name || a.id)}</strong>
        ${a.active ? `<span class="badge badge-green">Active</span>` : `<span class="badge badge-gray">Saved</span>`}
        <span class="badge ${a.sharingEnabled ? "badge-blue" : "badge-amber"}">${a.sharingEnabled ? "Subscription Sharing Ready" : esc(a.status)}</span>
      </div>
      <div class="btn-row">
        ${!a.active ? `<button class="btn btn-secondary btn-sm btn-cgpt-use" data-id="${esc(a.id)}">Use</button>` : ""}
        <button class="btn btn-danger-outline btn-sm btn-cgpt-del" data-id="${esc(a.id)}">Sign Out</button>
      </div>
    </div>
  `).join("");
  el.querySelectorAll(".btn-cgpt-use").forEach((b) => b.addEventListener("click", async () => {
    try {
      await api("/api/v1/chatgpt/activate", { method: "POST", body: JSON.stringify({ accountId: b.dataset.id }) });
      toast("Switched active ChatGPT account.");
      await loadAll(true);
    } catch (err) {
      toast("Switch account failed: " + err.message, "err");
    }
  }));
  el.querySelectorAll(".btn-cgpt-del").forEach((b) => b.addEventListener("click", async () => {
    try {
      await api("/api/v1/chatgpt/remove", { method: "POST", body: JSON.stringify({ accountId: b.dataset.id }) });
      toast("Removed ChatGPT account.");
      await loadAll(true);
    } catch (err) {
      toast("Remove account failed: " + err.message, "err");
    }
  }));
}

async function detectLocalRuntimes(btn) {
  if (!state.config) { toast("Gateway offline — cannot scan yet.", "err"); return; }
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = "Scanning...";
  try {
    const res = await api("/api/v1/providers/detect-local");
    const rts = res.runtimes || [];
    if (!rts.length) {
      toast("No local runtimes found on Ollama (:11434), LM Studio (:1234), vLLM (:8000), or llama.cpp (:8080).", "err");
      return;
    }
    for (const rt of rts) {
      if (!rt.models?.length) continue;
      const existing = state.config.providers.find((p) => p.id === rt.id);
      const batchUsed = new Set();
      const models = rt.models.map((mid) => ({
        id: mid, alias: uniqueAlias(mid, rt.id, batchUsed), name: mid, enabled: true,
        inputs: ["text"], reasoning: false, thinking: { mode: "off", efforts: ["low", "medium", "high"], defaultLevel: "high" },
        contextWindow: 128000, maxTokens: 16384, defaultMaxOut: 8192, supportsTools: true,
      }));
      if (existing) {
        const have = new Set((existing.models || []).map((m) => m.id));
        for (const m of models) if (!have.has(m.id)) existing.models.push(m);
      } else {
        state.config.providers.push({
          id: rt.id, name: rt.name, enabled: true, api: rt.api, baseUrl: rt.baseUrl, auth: "none", apiKey: "", source: "local", models,
        });
      }
    }
    markDirty(true);
    renderProviders();
    renderRoutingForm();
    toast(`Detected ${rts.length} local runtime(s). Click Save & Apply to sync.`);
  } catch (err) {
    toast("Local scan failed: " + err.message, "err");
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}

async function fetchModelsForProvider(pi, btn) {
  const p = state.config.providers[pi];
  if (!p || !p.baseUrl) { toast("Enter a Base URL first.", "err"); return; }
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = "Fetching...";
  try {
    const res = await api("/api/v1/providers/models", {
      method: "POST",
      body: JSON.stringify({
        providerId: p.id,
        baseUrl: p.baseUrl,
        api: p.api,
        auth: p.auth,
        apiKey: p.apiKey,
        accountId: p.accountId || "",
        customHeaders: p.customHeaders || {},
      }),
    });
    if (!res.ok) throw new Error(res.error || "discovery failed");
    const discovered = res.models || [];
    if (!discovered.length) { toast("Upstream returned no models.", "err"); return; }
    const existing = new Set((p.models || []).map((m) => m.id));
    const isReasoning = p.api === "anthropic-messages" || p.api === "openai-responses";
    let added = 0;
    for (const dm of discovered) {
      if (existing.has(dm.id)) continue;
      existing.add(dm.id);
      p.models.push({
        id: dm.id, alias: uniqueAlias(dm.id), name: dm.name || dm.id, enabled: true,
        inputs: ["text"], reasoning: isReasoning,
        thinking: { mode: isReasoning ? "anthropic-adaptive" : "off", efforts: ["low", "medium", "high"], defaultLevel: "high" },
        contextWindow: 200000, maxTokens: 32768, defaultMaxOut: 16384, supportsTools: true,
      });
      added++;
    }
    markDirty(true);
    renderProviders();
    renderRoutingForm();
    toast(`Fetched ${discovered.length} models (${added} added). Click Save & Apply to persist.`);
  } catch (err) {
    toast("Fetch models failed: " + err.message, "err");
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}

function renderOnboardingAndStatus() {
  const provs = state.config?.providers || [];
  const agy = state.overview?.antigravity || {};
  const banner = $("#onboard-banner");
  const status = $("#status-banner");
  const statusText = $("#status-banner-text");
  const statusBtn = $("#btn-status-sync");
  if (!banner || !status) return;

  if (!provs.length) {
    banner.classList.remove("hidden");
    $("#onboard-title").textContent = "Welcome to BYOM Studio";
    $("#onboard-sub").textContent = "Add your first provider, paste your API key, fetch models, and save to start using custom models in Antigravity.";
    $("#btn-onboard-action").textContent = "Add provider";
    status.classList.add("hidden");
    return;
  }

  const pending = (agy.pendingKeys || []).length;
  const synced = (agy.syncedKeys || []).length;
  const hookOk = agy.desktopHook?.installed;
  const idePending = agy.ide?.installed && !agy.ide?.inSync;
  if (pending > 0 || !hookOk || idePending) {
    banner.classList.remove("hidden");
    $("#onboard-title").textContent = "Almost ready";
    $("#onboard-sub").textContent = pending > 0
      ? `${pending} model(s) pending Antigravity sync. Click Save & Apply or Apply now.`
      : idePending
        ? "Antigravity IDE settings pending sync. Click Apply now to enable IDE integration."
        : "Desktop hook inactive. Click Apply now to enable Antigravity integration.";
    $("#btn-onboard-action").textContent = "Apply now";
    status.classList.remove("hidden");
    statusText.textContent = `Antigravity integration pending (${pending} models${idePending ? ", IDE" : ""}).`;
    statusBtn.classList.remove("hidden");
  } else {
    banner.classList.add("hidden");
    status.classList.remove("hidden");
    const ideNote = agy.ide?.installed ? " + IDE" : "";
    statusText.textContent = `Ready — ${synced} BYOM model(s) synced to Antigravity${ideNote}. Native Google models untouched.`;
    statusBtn.classList.add("hidden");
  }
}

// --- Init Event Listeners ---
function init() {
  const savedTheme = localStorage.getItem("agy-byom-theme") || "dark";
  document.documentElement.dataset.theme = savedTheme;

  $$(".nav-item").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.tab = btn.dataset.tab;
      $$(".nav-item").forEach((b) => b.classList.toggle("active", b === btn));
      $$(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === "tab-" + state.tab));
      const [title, sub] = TAB_META[state.tab];
      $("#page-title").textContent = title;
      $("#page-subtitle").textContent = sub;
    });
  });

  $$("#chart-range .seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.chartRange = btn.dataset.range;
      $$("#chart-range .seg-btn").forEach((b) => b.classList.toggle("active", b === btn));
      renderOverview();
    });
  });

  $$("#req-quick-filter .seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.quickFilter = btn.dataset.q;
      $$("#req-quick-filter .seg-btn").forEach((b) => b.classList.toggle("active", b === btn));
      renderRequests();
    });
  });

  $$("#os-cmd-tabs .seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.osTab = btn.dataset.os;
      $$("#os-cmd-tabs .seg-btn").forEach((b) => b.classList.toggle("active", b === btn));
      $("#cli-os-snippet").textContent = CLI_SNIPPETS[state.osTab] || CLI_SNIPPETS.unix;
    });
  });

  $("#btn-theme").addEventListener("click", () => {
    const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    localStorage.setItem("agy-byom-theme", next);
  });

  $("#btn-refresh").addEventListener("click", () => loadAll(true));
  $("#btn-save-global").addEventListener("click", saveConfig);

  $("#btn-add-provider").addEventListener("click", () => {
    if (!state.config) { toast("Gateway offline — cannot add provider yet.", "err"); return; }
    const kind = $("#web-preset-select")?.value || "openai";
    const n = state.config.providers.length + 1;
    const presets = {
      anthropic: { id: "anthropic-" + n, name: "Anthropic " + n, api: "anthropic-messages", auth: "apiKey", baseUrl: "https://api.anthropic.com", model: "claude-sonnet-4-5" },
      openai: { id: "openai-" + n, name: "OpenAI " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.openai.com/v1", model: "gpt-4.1" },
      "openai-responses": { id: "openai-resp-" + n, name: "OpenAI Responses " + n, api: "openai-responses", auth: "bearer", baseUrl: "https://api.openai.com/v1", model: "gpt-5.4" },
      openrouter: { id: "openrouter-" + n, name: "OpenRouter " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://openrouter.ai/api/v1", model: "anthropic/claude-sonnet-4.5" },
      deepseek: { id: "deepseek-" + n, name: "DeepSeek " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.deepseek.com/v1", model: "deepseek-chat" },
      groq: { id: "groq-" + n, name: "Groq " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.groq.com/openai/v1", model: "llama-3.3-70b-versatile" },
      together: { id: "together-" + n, name: "Together AI " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.together.xyz/v1", model: "meta-llama/Llama-3.3-70B-Instruct-Turbo" },
      fireworks: { id: "fireworks-" + n, name: "Fireworks AI " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.fireworks.ai/inference/v1", model: "accounts/fireworks/models/deepseek-v3" },
      gemini: { id: "gemini-api-" + n, name: "Google AI Studio " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://generativelanguage.googleapis.com/v1beta/openai", model: "gemini-2.5-pro" },
      qwen: { id: "qwen-" + n, name: "Qwen / DashScope " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1", model: "qwen-max" },
      zai: { id: "zai-" + n, name: "Z.ai / GLM " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.z.ai/api/paas/v4", model: "glm-5.3" },
      kimi: { id: "kimi-" + n, name: "Moonshot / Kimi " + n, api: "openai-compatible", auth: "bearer", baseUrl: "https://api.moonshot.ai/v1", model: "kimi-k2.5" },
      ollama: { id: "ollama-" + n, name: "Ollama (Local) " + n, api: "openai-compatible", auth: "none", baseUrl: "http://127.0.0.1:11434/v1", model: "llama3.3" },
      lmstudio: { id: "lmstudio-" + n, name: "LM Studio (Local) " + n, api: "openai-compatible", auth: "none", baseUrl: "http://127.0.0.1:1234/v1", model: "local-model" },
    };
    const p = presets[kind] || presets.openai;
    const isReasoning = p.api === "anthropic-messages" || p.api === "openai-responses";
    state.config.providers.push({
      id: p.id,
      name: p.name,
      enabled: true,
      api: p.api,
      baseUrl: p.baseUrl,
      auth: p.auth,
      apiKey: "",
      source: p.auth === "none" ? "local" : "manual",
      models: [{
        id: p.model,
        alias: uniqueAlias(p.model),
        name: p.model,
        enabled: true,
        inputs: ["text"],
        reasoning: isReasoning,
        thinking: { mode: isReasoning ? "anthropic-adaptive" : "off", efforts: ["low", "medium", "high"], defaultLevel: "high" },
        contextWindow: 200000,
        maxTokens: 32768,
        defaultMaxOut: 16384,
        supportsTools: true,
      }],
    });
    markDirty(true);
    renderProviders();
    renderRoutingForm();
  });

  $("#btn-detect-local")?.addEventListener("click", (e) => detectLocalRuntimes(e.currentTarget));
  $("#btn-chatgpt-signin")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    btn.disabled = true;
    btn.textContent = "Waiting for browser...";
    try {
      // Async flow: gateway returns immediately; poll status until the browser
      // callback completes (up to the gateway's 10-minute sign-in window).
      // api() throws on non-2xx, so an "already in progress" conflict surfaces
      // as an exception — fall through to polling either way.
      try {
        await api("/api/v1/chatgpt/signin", { method: "POST", body: "{}" });
      } catch (startErr) {
        if (!/already in progress/i.test(String(startErr.message || startErr))) throw startErr;
        toast("ChatGPT sign-in already in progress — waiting for browser...");
      }
      const deadline = Date.now() + 610000;
      for (;;) {
        await new Promise((r) => setTimeout(r, 1500));
        const st = (await api("/api/v1/chatgpt/signin/status")).status || {};
        if (st.status === "success") {
          toast(`Signed in to ChatGPT: ${st.account?.email || st.account?.id}`);
          await loadAll(true);
          break;
        }
        if (st.status === "error" || st.status === "cancelled") throw new Error(st.error || `Sign-in ${st.status}`);
        if (st.status === "idle") throw new Error("Sign-in flow is no longer running");
        if (Date.now() > deadline) throw new Error("Sign-in timed out — please try again");
      }
    } catch (err) {
      toast("ChatGPT sign-in failed: " + err.message, "err");
    } finally {
      btn.disabled = false;
      btn.textContent = "Sign in with ChatGPT";
    }
  });
  $("#btn-chatgpt-models")?.addEventListener("click", async (e) => {
    if (!state.config) { toast("Gateway offline — cannot add models yet.", "err"); return; }
    const btn = e.currentTarget;
    btn.disabled = true;
    btn.textContent = "Fetching...";
    try {
      const res = await api("/api/v1/chatgpt/models", { method: "POST", body: "{}" });
      if (!res.ok) throw new Error(res.error || "Failed to fetch ChatGPT models");
      const list = res.models || [];
      if (!list.length) { toast("No subscription models returned.", "err"); return; }
      const batchUsed = new Set();
      const models = list.map((m) => ({
        id: m.id, alias: uniqueAlias(m.id, "chatgpt-sub", batchUsed), name: m.name || m.id, enabled: true,
        inputs: ["text", "image"], reasoning: true,
        thinking: { mode: "anthropic-adaptive", efforts: ["low", "medium", "high", "xhigh"], defaultLevel: "high" },
        contextWindow: 400000, maxTokens: 128000, defaultMaxOut: 16384, supportsTools: true,
      }));
      const idx = state.config.providers.findIndex((p) => p.id === "chatgpt-sub");
      const prov = {
        id: "chatgpt-sub", name: "ChatGPT Subscription", enabled: true, api: "openai-responses",
        baseUrl: "https://api.openai.com/v1", auth: "chatgpt-oauth", accountId: res.account?.id || "", source: "chatgpt", models,
      };
      if (idx >= 0) state.config.providers[idx] = prov;
      else state.config.providers.push(prov);
      markDirty(true);
      renderProviders();
      renderRoutingForm();
      toast(`Added ${models.length} ChatGPT subscription model(s). Click Save & Apply.`);
    } catch (err) {
      toast("ChatGPT models failed: " + err.message, "err");
    } finally {
      btn.disabled = false;
      btn.textContent = "Add Subscription Models";
    }
  });

  $("#btn-onboard-action").addEventListener("click", async () => {
    const provs = state.config?.providers || [];
    if (!provs.length) {
      state.tab = "providers";
      $$(".nav-item").forEach((b) => b.classList.toggle("active", b.dataset.tab === "providers"));
      $$(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === "tab-providers"));
      const [title, sub] = TAB_META.providers;
      $("#page-title").textContent = title;
      $("#page-subtitle").textContent = sub;
      $("#btn-add-provider").click();
    } else {
      await saveConfig();
    }
  });

  $("#btn-status-sync").addEventListener("click", async () => {
    try {
      if (state.dirty && !(await saveConfig())) return;
      await api("/api/v1/antigravity/sync", { method: "POST", body: JSON.stringify({ action: "apply" }) });
      toast("Applied Antigravity integration.");
      loadAll(true);
    } catch (err) { toast("Apply failed: " + err.message, "err"); }
  });

  ["#tab-routing", "#tab-antigravity"].forEach((sel) => {
    $(sel).addEventListener("change", () => markDirty(true));
    $(sel).addEventListener("input", () => markDirty(true));
  });

  $("#req-filter").addEventListener("input", (e) => {
    state.filter = e.target.value;
    renderRequests();
  });

  $("#btn-reset-metrics").addEventListener("click", async () => {
    try {
      await api("/api/v1/metrics/reset", { method: "POST" });
      toast("Cleared telemetry metrics.");
      loadAll(true);
    } catch (err) { toast("Clear metrics failed: " + err.message, "err"); }
  });

  $("#btn-reset-breakers").addEventListener("click", async () => {
    try {
      await api("/api/v1/breaker/reset", { method: "POST" });
      toast("Reset all circuit breakers.");
      loadAll(true);
    } catch (err) { toast("Reset breakers failed: " + err.message, "err"); }
  });

  $("#btn-agy-apply").addEventListener("click", async () => {
    if (state.dirty && !(await saveConfig())) return;
    try {
      await api("/api/v1/antigravity/sync", { method: "POST", body: JSON.stringify({ action: "apply" }) });
      toast("Synced BYOM models to Antigravity (native OAuth untouched).");
      loadAll(true);
    } catch (err) {
      toast("Sync failed: " + err.message, "err");
    }
  });

  $("#btn-agy-remove").addEventListener("click", async () => {
    try {
      await api("/api/v1/antigravity/sync", { method: "POST", body: JSON.stringify({ action: "remove" }) });
      toast("Removed BYOM models & hooks from Antigravity.");
      loadAll(true);
    } catch (err) {
      toast("Remove failed: " + err.message, "err");
    }
  });

  $("#btn-copy-snippet").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText($("#agy-snippet").textContent);
      toast("Copied JSON snippet to clipboard.");
    } catch {
      toast("Clipboard unavailable — copy manually from code block.", "err");
    }
  });

  loadAll(false);
  connectSSE();
}

init();
