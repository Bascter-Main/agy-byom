import { SidecarApp, Response } from 'sidecar_sdk';

const GATEWAY = (process.env.AGY_BYOM_URL || 'http://127.0.0.1:24180').replace(/\/+$/, '');

async function proxyGateway(path, opts = {}, timeoutMs = 20000) {
  try {
    const res = await fetch(`${GATEWAY}${path}`, {
      ...opts,
      headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
      signal: AbortSignal.timeout(timeoutMs),
    });
    const text = await res.text();
    let data;
    try {
      data = JSON.parse(text);
    } catch {
      data = { raw: text };
    }
    return new Response(JSON.stringify(data), {
      status: res.status,
      contentType: 'application/json; charset=utf-8',
    });
  } catch (err) {
    return new Response(JSON.stringify({ offline: true, error: String(err?.message || err) }), {
      status: 503,
      contentType: 'application/json; charset=utf-8',
    });
  }
}

const HTML = `<!DOCTYPE html>
<html lang="en" data-theme="dark">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>BYOM Studio</title>
<script src="/preload.js"></script>
<style>
  :root {
    --bg: #0c0d10;
    --surface: #13151a;
    --inset: #191c24;
    --inset-focus: #202430;
    --bd: #242834;
    --bd-strong: #353b4d;
    --tx: #eceef2;
    --mut: #8e96a8;
    --amber: #e5a93c;
    --amber-hover: #f0b850;
    --amber-soft: rgba(229, 169, 60, 0.14);
    --amber-ink: #110e06;
    --ok: #22c55e;
    --ok-soft: rgba(34, 197, 94, 0.14);
    --warn: #f59e0b;
    --warn-soft: rgba(245, 158, 11, 0.14);
    --err: #ef4444;
    --err-soft: rgba(239, 68, 68, 0.14);
    --mono: ui-monospace, "JetBrains Mono", "Cascadia Code", Menlo, Consolas, monospace;
    --sans: -apple-system, BlinkMacSystemFont, "Inter", "Segoe UI", Roboto, sans-serif;
  }
  [data-theme="light"] {
    --bg: #f5f5f3;
    --surface: #ffffff;
    --inset: #efeff2;
    --inset-focus: #e6e7ec;
    --bd: #e1e3e8;
    --bd-strong: #c8ccd6;
    --tx: #111318;
    --mut: #5c6475;
    --amber: #c27d14;
    --amber-hover: #d38b1a;
    --amber-soft: rgba(194, 125, 20, 0.12);
    --amber-ink: #ffffff;
    --ok: #15803d;
    --ok-soft: rgba(21, 128, 61, 0.12);
    --warn: #b45309;
    --warn-soft: rgba(180, 83, 9, 0.12);
    --err: #dc2626;
    --err-soft: rgba(220, 38, 38, 0.12);
  }

  * { box-sizing: border-box; }
  html, body {
    margin: 0 !important;
    padding: 0 !important;
    background: var(--bg) !important;
    color: var(--tx) !important;
    font-family: var(--sans) !important;
    font-size: 13px;
    line-height: 1.5;
    -webkit-font-smoothing: antialiased;
  }
  code, pre { font-family: var(--mono); }
  code {
    background: var(--inset);
    border: 1px solid var(--bd);
    padding: 1px 5px;
    border-radius: 4px;
    font-size: 11.5px;
  }

  .studio { display: flex; flex-direction: column; min-height: 100vh; }

  /* Sticky Top Header + Underline Tabs */
  .topbar {
    position: sticky;
    top: 0;
    z-index: 30;
    background: var(--bg);
    border-bottom: 1px solid var(--bd);
    padding: 10px 14px 0;
  }
  .top-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    margin-bottom: 8px;
  }
  .brand { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .dot {
    width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0;
    background: var(--ok);
    box-shadow: 0 0 0 3px var(--ok-soft);
  }
  .dot.off { background: var(--err); box-shadow: 0 0 0 3px var(--err-soft); }
  .brand-name { font-weight: 600; font-size: 13.5px; letter-spacing: -0.01em; }
  .ep-pill {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--mut);
    background: var(--surface);
    border: 1px solid var(--bd);
    padding: 1px 7px;
    border-radius: 5px;
  }
  .top-controls { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .meta-readout {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--mut);
    font-variant-numeric: tabular-nums;
    padding-right: 2px;
  }
  .meta-readout strong { color: var(--tx); font-weight: 600; }

  .tabs {
    display: flex;
    gap: 2px;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .tabs::-webkit-scrollbar { display: none; }
  .tab-btn {
    border: none;
    border-bottom: 2px solid transparent;
    background: transparent;
    color: var(--mut);
    padding: 6px 10px 8px;
    font-size: 12.5px;
    font-weight: 500;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
    font-family: inherit;
    transition: color 0.14s, border-color 0.14s;
  }
  .tab-btn:hover { color: var(--tx); }
  .tab-btn.active {
    color: var(--tx);
    font-weight: 600;
    border-bottom-color: var(--amber);
  }
  .tab-count {
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--mut);
    background: var(--inset);
    border: 1px solid var(--bd);
    padding: 0 5px;
    border-radius: 4px;
  }

  .main { padding: 14px; flex: 1; }
  .panel { display: none; }
  .panel.active { display: block; animation: fadeIn 0.14s ease; }
  @keyframes fadeIn { from { opacity: 0; transform: translateY(2px); } to { opacity: 1; transform: none; } }

  /* Controls & Buttons */
  .btn {
    border: 1px solid var(--bd-strong);
    background: var(--inset);
    color: var(--tx);
    border-radius: 6px;
    padding: 5px 10px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    font-family: inherit;
    transition: border-color 0.14s, background 0.14s, color 0.14s;
  }
  .btn:hover:not(:disabled) { border-color: var(--amber); background: var(--inset-focus); }
  .btn:disabled { opacity: 0.5; cursor: not-allowed; }
  .btn:focus-visible, input:focus-visible, select:focus-visible, textarea:focus-visible, button:focus-visible {
    outline: 2px solid var(--amber);
    outline-offset: 2px;
  }
  .btn-primary {
    background: var(--amber);
    border-color: var(--amber);
    color: var(--amber-ink);
    font-weight: 600;
  }
  .btn-primary:hover:not(:disabled) { background: var(--amber-hover); border-color: var(--amber-hover); }
  .btn-ghost { background: transparent; border-color: transparent; color: var(--mut); }
  .btn-ghost:hover:not(:disabled) { color: var(--tx); background: var(--inset); border-color: var(--bd); }
  .btn-danger { background: transparent; color: var(--err); border-color: rgba(239, 68, 68, 0.36); }
  .btn-danger:hover:not(:disabled) { background: var(--err-soft); border-color: var(--err); }
  .btn-sm { padding: 3px 8px; font-size: 11.5px; }
  .hidden { display: none !important; }
  .dirty-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--amber-ink); opacity: 0.85; }

  /* Unified Telemetry Strip (4-cell hairline grid — no 4 separate boxes) */
  .kpi-strip {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    background: var(--surface);
    border: 1px solid var(--bd);
    border-radius: 10px;
    overflow: hidden;
    margin-bottom: 12px;
  }
  .kpi-cell {
    padding: 11px 13px;
    border-bottom: 1px solid var(--bd);
    border-right: 1px solid var(--bd);
  }
  .kpi-cell:nth-child(2n) { border-right: none; }
  .kpi-cell:nth-last-child(-n+2) { border-bottom: none; }
  .kl { font-size: 11.5px; color: var(--mut); font-weight: 500; }
  .kv {
    font-family: var(--mono);
    font-size: 20px;
    font-weight: 600;
    margin: 2px 0 1px;
    font-variant-numeric: tabular-nums;
    letter-spacing: -0.02em;
  }
  .kv.ok { color: var(--ok); }
  .kv.amber { color: var(--amber); }
  .ks { font-size: 11px; color: var(--mut); font-variant-numeric: tabular-nums; }

  /* Sections / Cards */
  .card {
    background: var(--surface);
    border: 1px solid var(--bd);
    border-radius: 10px;
    padding: 12px 14px;
    margin-bottom: 12px;
    min-width: 0;
  }
  .ch {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    margin-bottom: 10px;
    flex-wrap: wrap;
  }
  .ch-title { font-weight: 600; font-size: 13px; display: flex; align-items: center; gap: 7px; }
  .mut { color: var(--mut); font-size: 11.5px; }
  .mono { font-family: var(--mono); font-size: 11.5px; }

  /* Context Bar */
  .track {
    position: relative;
    height: 6px;
    background: var(--inset);
    border-radius: 99px;
    overflow: hidden;
  }
  .fill { height: 100%; background: var(--ok); transition: width 0.25s ease; }
  .fill.warn { background: var(--warn); }
  .fill.danger { background: var(--err); }
  .tick { position: absolute; top: 0; bottom: 0; width: 1px; background: var(--bd-strong); }

  /* Chart */
  .chart-wrap { position: relative; min-height: 150px; }
  .chart-svg { width: 100%; height: 150px; display: block; overflow: visible; }
  .chart-hit { cursor: crosshair; transition: opacity 0.12s; }
  .chart-hit:hover { opacity: 1 !important; }
  .chart-tip {
    position: absolute; pointer-events: none; z-index: 20;
    background: var(--inset-focus); border: 1px solid var(--bd-strong);
    border-radius: 6px; padding: 5px 8px; font-size: 11px;
    opacity: 0; transition: opacity 0.1s; white-space: nowrap;
  }
  .chart-tip.visible { opacity: 1; }
  .legend { display: flex; align-items: center; gap: 10px; font-size: 11px; color: var(--mut); }
  .legend span { display: inline-flex; align-items: center; gap: 4px; }
  .lg-dot { width: 7px; height: 7px; border-radius: 2px; display: inline-block; }

  .segmented {
    display: inline-flex; background: var(--inset); border: 1px solid var(--bd);
    border-radius: 6px; padding: 2px;
  }
  .seg-btn {
    border: none; background: transparent; color: var(--mut);
    padding: 2px 8px; font-size: 11px; border-radius: 4px;
    cursor: pointer; font-weight: 500; font-family: inherit;
  }
  .seg-btn.active { background: var(--surface); color: var(--tx); font-weight: 600; border: 1px solid var(--bd); }

  /* Clean Hairline List Rows */
  .list-rows { display: flex; flex-direction: column; }
  .list-row {
    display: flex; justify-content: space-between; align-items: center; gap: 10px;
    padding: 9px 0;
    border-bottom: 1px solid var(--bd);
  }
  .list-row:first-child { padding-top: 2px; }
  .list-row:last-child { border-bottom: none; padding-bottom: 2px; }

  .badge {
    display: inline-flex; align-items: center; gap: 4px;
    font-size: 11px; font-weight: 500; padding: 1px 7px;
    border-radius: 5px; white-space: nowrap; border: 1px solid transparent;
  }
  .b-ok { background: var(--ok-soft); color: var(--ok); }
  .b-warn { background: var(--warn-soft); color: var(--warn); }
  .b-err { background: var(--err-soft); color: var(--err); }
  .b-amber { background: var(--amber-soft); color: var(--amber); }
  .b-gray { background: var(--inset); color: var(--mut); border-color: var(--bd); }

  /* Tables */
  .table-wrap { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th {
    text-align: left; color: var(--mut); font-weight: 500; font-size: 11px;
    padding: 6px 6px 8px; border-bottom: 1px solid var(--bd);
  }
  td { padding: 8px 6px; border-bottom: 1px solid var(--bd); vertical-align: middle; }
  tr:last-child td { border-bottom: none; }
  .num { text-align: right; font-variant-numeric: tabular-nums; font-family: var(--mono); }

  /* Forms & Editors */
  .toolbar {
    display: flex; justify-content: space-between; align-items: center; gap: 8px;
    flex-wrap: wrap; margin-bottom: 10px;
  }
  .grid-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 9px; }
  .grid-1 { display: grid; grid-template-columns: 1fr; gap: 9px; }
  .field { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .field label { font-size: 11.5px; color: var(--mut); font-weight: 500; }
  input[type="text"], input[type="number"], input[type="password"], select, textarea {
    width: 100%; background: var(--inset); border: 1px solid var(--bd); color: var(--tx);
    border-radius: 6px; padding: 6px 9px; font-size: 12.5px; font-family: inherit; outline: none;
    transition: border-color 0.14s, background 0.14s;
  }
  input:focus, select:focus, textarea:focus { border-color: var(--amber); background: var(--inset-focus); }
  textarea { font-family: var(--mono); font-size: 11.5px; resize: vertical; }
  .divider { height: 1px; background: var(--bd); margin: 12px 0; }

  .toggle-row { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 5px 0; }
  .switch { position: relative; display: inline-block; width: 34px; height: 19px; flex-shrink: 0; }
  .switch input { opacity: 0; width: 0; height: 0; }
  .switch span {
    position: absolute; cursor: pointer; inset: 0;
    background: var(--bd-strong); border-radius: 99px; transition: 0.16s;
  }
  .switch span::before {
    content: ""; position: absolute; width: 13px; height: 13px; left: 3px; bottom: 3px;
    background: #fff; border-radius: 50%; transition: 0.16s;
  }
  .switch input:checked + span { background: var(--amber); }
  .switch input:checked + span::before { transform: translateX(15px); }

  /* Provider Cards */
  .prov-card { background: var(--surface); border: 1px solid var(--bd); border-radius: 10px; padding: 11px 13px; margin-bottom: 10px; }
  .prov-head { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
  .prov-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; min-width: 0; cursor: pointer; }
  .prov-body { margin-top: 11px; padding-top: 11px; border-top: 1px solid var(--bd); }
  .model-box {
    background: var(--inset);
    border: 1px solid var(--bd);
    border-radius: 8px;
    padding: 10px;
    margin-top: 9px;
  }
  .model-head { display: flex; justify-content: space-between; align-items: center; gap: 6px; margin-bottom: 8px; flex-wrap: wrap; }
  .pills { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 6px; }
  .pill-chk {
    display: inline-flex; align-items: center; gap: 5px;
    padding: 3px 9px; border-radius: 6px; border: 1px solid var(--bd);
    background: var(--surface); font-size: 11.5px; cursor: pointer;
  }
  .hdr-row { display: grid; grid-template-columns: 1fr 1.2fr auto; gap: 6px; margin-top: 5px; align-items: center; }

  .pipe-strip { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; font-size: 11.5px; color: var(--mut); margin-bottom: 10px; }
  .pipe-node { padding: 2px 8px; border-radius: 5px; background: var(--surface); border: 1px solid var(--bd); color: var(--tx); font-weight: 500; }

  /* Onboarding & Status Banner */
  .onboard-banner {
    background: var(--surface); border: 1px solid var(--bd); border-left: 3px solid var(--amber);
    border-radius: 8px; padding: 12px 14px; margin-bottom: 14px;
    display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap;
  }
  .onboard-banner.ok { border-left-color: var(--ok); }
  .onboard-title { font-weight: 600; font-size: 13px; margin-bottom: 2px; }
  .onboard-sub { font-size: 12px; color: var(--mut); }
  .status-banner {
    background: var(--surface); border: 1px solid var(--bd); border-left: 3px solid var(--ok);
    border-radius: 8px; padding: 10px 14px; margin-bottom: 14px;
    display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap;
    font-size: 12.5px;
  }
  .status-banner.warn { border-left-color: var(--warn); }
  .status-banner.err { border-left-color: var(--err); }
  .fetch-models-bar {
    display: flex; align-items: center; justify-content: space-between; gap: 8px;
    margin-top: 10px; padding: 8px 10px; background: var(--inset); border: 1px solid var(--bd); border-radius: 6px;
  }

  .code-block {
    background: var(--inset); color: var(--tx); border: 1px solid var(--bd);
    border-radius: 7px; padding: 10px; font-size: 11.5px; overflow-x: auto; margin: 0; line-height: 1.5;
  }

  /* Toasts */
  .toasts { position: fixed; bottom: 14px; right: 14px; z-index: 90; display: flex; flex-direction: column; gap: 6px; max-width: 340px; }
  .toast {
    background: var(--surface); border: 1px solid var(--bd-strong);
    border-left: 3px solid var(--amber); color: var(--tx);
    padding: 8px 12px; border-radius: 7px; font-size: 12px;
  }
  .toast.ok { border-left-color: var(--ok); }
  .toast.err { border-left-color: var(--err); }

  @media (prefers-reduced-motion: reduce) {
    * { transition: none !important; animation: none !important; }
  }
  @media (max-width: 440px) {
    .grid-2, .kpi-strip { grid-template-columns: 1fr; }
    .kpi-cell { border-right: none; }
    .kpi-cell:nth-last-child(-n+2) { border-bottom: 1px solid var(--bd); }
    .kpi-cell:last-child { border-bottom: none; }
  }
</style>
</head>
<body>
<div class="studio">
  <header class="topbar">
    <div class="top-row">
      <div class="brand">
        <span class="dot" id="dot"></span>
        <span class="brand-name">BYOM Studio</span>
        <span class="ep-pill" id="ep-pill">127.0.0.1:24180</span>
      </div>
      <div class="top-controls">
        <span class="meta-readout"><strong id="top-inflight">0</strong> active · <strong id="top-uptime">0s</strong></span>
        <button class="btn btn-primary btn-sm hidden" id="btn-save">
          <span class="dirty-dot"></span><span>Save changes</span>
        </button>
        <button class="btn btn-ghost btn-sm" id="btn-theme" title="Toggle theme">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>
        </button>
        <button class="btn btn-ghost btn-sm" id="btn-refresh" title="Refresh">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>
        </button>
      </div>
    </div>
    <nav class="tabs" id="tabs">
      <button class="tab-btn active" data-tab="overview">Overview</button>
      <button class="tab-btn" data-tab="providers">Providers &amp; APIs <span class="tab-count" id="cnt-prov">0</span></button>
      <button class="tab-btn" data-tab="routing">Routing &amp; Safety</button>
      <button class="tab-btn" data-tab="feed">Feed <span class="tab-count" id="cnt-reqs">0</span></button>
      <button class="tab-btn" data-tab="sync">Antigravity Sync</button>
    </nav>
  </header>

  <main class="main">
    <div id="onboard-banner" class="onboard-banner hidden">
      <div>
        <div class="onboard-title" id="onboard-title">Welcome to BYOM Studio</div>
        <div class="onboard-sub" id="onboard-sub">Add your first provider, paste your API key, fetch models, and save to start using custom models in Antigravity.</div>
      </div>
      <button class="btn btn-primary btn-sm" id="btn-onboard-action">Add provider</button>
    </div>
    <div id="status-banner" class="status-banner hidden">
      <span id="status-banner-text"></span>
      <button class="btn btn-sm" id="btn-status-sync">Apply now</button>
    </div>

    <!-- TAB 1: OVERVIEW -->
    <section class="panel active" id="panel-overview">
      <div class="kpi-strip">
        <div class="kpi-cell">
          <div class="kl">Requests</div>
          <div class="kv" id="k-req">—</div>
          <div class="ks" id="k-err">—</div>
        </div>
        <div class="kpi-cell">
          <div class="kl">Cache hit rate</div>
          <div class="kv ok" id="k-cache">—</div>
          <div class="ks" id="k-ctok">—</div>
        </div>
        <div class="kpi-cell">
          <div class="kl">Average latency</div>
          <div class="kv" id="k-lat">—</div>
          <div class="ks" id="k-ttft">TTFT: —</div>
        </div>
        <div class="kpi-cell">
          <div class="kl">Estimated API value</div>
          <div class="kv amber" id="k-save">$0.00</div>
          <div class="ks" id="k-csave">Cache saved $0.00</div>
        </div>
      </div>

      <div class="card">
        <div class="ch">
          <span class="ch-title">Context window <span class="badge b-gray" id="ctx-mod">Idle</span></span>
          <span class="mono" id="ctx-txt">0 / 1.0M (0%)</span>
        </div>
        <div class="track">
          <div class="fill" id="ctx-bar" style="width:0%"></div>
          <span class="tick" style="left:50%"></span>
          <span class="tick" style="left:80%"></span>
        </div>
      </div>

      <div class="card">
        <div class="ch">
          <span class="ch-title">Traffic &amp; cache share</span>
          <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap;">
            <div class="legend">
              <span><i class="lg-dot" style="background:var(--amber)"></i>Requests</span>
              <span><i class="lg-dot" style="background:var(--ok)"></i>Cached</span>
              <span><i class="lg-dot" style="background:var(--err)"></i>Errors</span>
            </div>
            <div class="segmented" id="chart-range">
              <button class="seg-btn active" data-range="hourly">24h</button>
              <button class="seg-btn" data-range="daily">14d</button>
            </div>
          </div>
        </div>
        <div class="chart-wrap" id="chart-wrap"></div>
      </div>

      <div class="card">
        <div class="ch">
          <span class="ch-title">Providers &amp; circuit breakers</span>
          <button class="btn btn-ghost btn-sm" id="btn-reset-breakers">Reset breakers</button>
        </div>
        <div class="list-rows" id="health-list"></div>
      </div>

      <div class="card">
        <div class="ch">
          <span class="ch-title">Model breakdown</span>
          <button class="btn btn-ghost btn-sm" id="btn-reset-metrics">Clear metrics</button>
        </div>
        <div class="table-wrap">
          <table>
            <thead><tr><th>Model</th><th class="num">Req / Err</th><th class="num">Cache</th><th class="num">Latency</th><th class="num">Tokens (In / Cache / Out)</th></tr></thead>
            <tbody id="model-stats"></tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- TAB 2: PROVIDERS & API MODES -->
    <section class="panel" id="panel-providers">
      <div class="toolbar">
        <div style="display:flex;gap:6px;flex-wrap:wrap;align-items:center;width:100%;">
          <select id="preset-select" style="flex:1;min-width:170px;">
            <option value="openai">OpenAI (Chat Completions)</option>
            <option value="openai-responses">OpenAI (Responses API / GPT-5+)</option>
            <option value="anthropic">Anthropic Messages API (/v1/messages)</option>
            <option value="openrouter">OpenRouter (openrouter.ai/api/v1)</option>
            <option value="deepseek">DeepSeek (api.deepseek.com/v1)</option>
            <option value="groq">Groq (api.groq.com/openai/v1)</option>
            <option value="together">Together AI</option>
            <option value="fireworks">Fireworks AI</option>
            <option value="gemini">Google AI Studio</option>
            <option value="qwen">Qwen / DashScope</option>
            <option value="zai">Z.ai / GLM</option>
            <option value="kimi">Moonshot / Kimi</option>
            <option value="ollama">Ollama (Local :11434)</option>
            <option value="lmstudio">LM Studio (Local :1234)</option>
          </select>
          <button class="btn btn-sm" id="btn-detect-local">Detect local</button>
          <button class="btn btn-primary btn-sm" id="btn-add-provider">Add provider</button>
        </div>
      </div>
      <div class="card" style="margin-bottom:10px;">
        <div class="ch">
          <span class="ch-title">ChatGPT Subscription (OAuth)</span>
          <div style="display:flex;gap:5px;flex-wrap:wrap;">
            <button class="btn btn-sm" id="btn-chatgpt-signin">Sign in</button>
            <button class="btn btn-primary btn-sm" id="btn-chatgpt-models">Add models</button>
          </div>
        </div>
        <div id="chatgpt-accounts" class="mut">Checking ChatGPT accounts...</div>
      </div>
      <div class="mut" style="margin-bottom:10px;">Configure any upstream endpoint, choose its API dialect, auth mode, custom headers, and Orchestrator/Executor roles in your 0600 vault.</div>
      <div id="providers-list"></div>
    </section>

    <!-- TAB 3: ROUTING & GUARDRAILS -->
    <section class="panel" id="panel-routing">
      <div class="pipe-strip">
        <span class="pipe-node">Background guard</span><span>›</span>
        <span class="pipe-node">Direct lookup</span><span>›</span>
        <span class="pipe-node">Tier map</span><span>›</span>
        <span class="pipe-node">Multimodal reroute</span><span>›</span>
        <span class="pipe-node">Fallback</span>
      </div>

      <div class="card">
        <div class="ch"><span class="ch-title">Smart routing</span></div>
        <div class="grid-2">
          <div class="field"><label>Default model</label><select id="rt-default"></select></div>
          <div class="field"><label>Flash tier (fast)</label><select id="rt-flash"></select></div>
          <div class="field"><label>Flash Lite tier</label><select id="rt-flash-lite"></select></div>
          <div class="field"><label>Pro tier (deep reasoning)</label><select id="rt-pro"></select></div>
        </div>
        <div class="divider"></div>
        <div class="toggle-row">
          <div><strong>Background request guard</strong><div class="mut">Route title and summary utility calls to fast model</div></div>
          <label class="switch"><input type="checkbox" id="rt-bg-guard" /><span></span></label>
        </div>
        <div class="grid-2" style="margin-top:6px;">
          <div class="field"><label>Background model</label><select id="rt-bg-model"></select></div>
          <div class="field"><label>Background effort</label>
            <select id="rt-bg-effort"><option value="minimal">minimal</option><option value="low">low</option><option value="medium">medium</option></select>
          </div>
        </div>
        <div class="divider"></div>
        <div class="toggle-row">
          <div><strong>Multimodal auto-route</strong><div class="mut">Promote image or video requests to a capable model</div></div>
          <label class="switch"><input type="checkbox" id="rt-mm-route" /><span></span></label>
        </div>
        <div class="grid-1" style="margin-top:6px;">
          <div class="field"><label>Multimodal target model</label><select id="rt-mm-model"></select></div>
          <div class="field"><label>Fallback order (one <code>provider/model</code> per line)</label><textarea id="rt-fallback-order" rows="3"></textarea></div>
        </div>
        <div class="divider"></div>
        <div class="toggle-row">
          <div><strong>Automatic fallback on 429 / 5xx</strong></div>
          <label class="switch"><input type="checkbox" id="rt-fallback-enabled" /><span></span></label>
        </div>
        <div class="toggle-row">
          <div><strong>Anthropic prompt cache control</strong><div class="mut">Sliding ephemeral breakpoints for BYOM models only. Native Google/Claude/GPT caching is never touched.</div></div>
          <label class="switch"><input type="checkbox" id="rt-prompt-cache" /><span></span></label>
        </div>
      </div>

      <div class="card">
        <div class="ch"><span class="ch-title">Guardrails &amp; network</span></div>
        <div class="grid-2">
          <div class="field"><label>Max requests / min</label><input type="number" id="gd-rpm" min="0" max="10000" /></div>
          <div class="field"><label>Max concurrent requests</label><input type="number" id="gd-concurrent" min="1" max="128" /></div>
          <div class="field"><label>Breaker failure limit</label><input type="number" id="gd-breaker-limit" min="1" max="50" /></div>
          <div class="field"><label>Cooldown (seconds)</label><input type="number" id="gd-breaker-cooldown" min="5" max="600" /></div>
          <div class="field"><label>Retries (0–5)</label><input type="number" id="gd-retries" min="0" max="5" /></div>
          <div class="field"><label>Listen port (restart required)</label><input type="number" id="srv-port" min="1024" max="65535" /></div>
        </div>
        <div class="divider"></div>
        <div class="toggle-row">
          <div><strong>Allow private LAN HTTP upstreams</strong><div class="mut">Enable for self-hosted Ollama / vLLM on local LAN IPs</div></div>
          <label class="switch"><input type="checkbox" id="srv-allow-lan" /><span></span></label>
        </div>
      </div>
    </section>

    <!-- TAB 4: LIVE FEED -->
    <section class="panel" id="panel-feed">
      <div class="toolbar">
        <div class="segmented" id="feed-qf">
          <button class="seg-btn active" data-q="">All</button>
          <button class="seg-btn" data-q="err">Errors</button>
          <button class="seg-btn" data-q="cached">Cached</button>
          <button class="seg-btn" data-q="reroute">Rerouted</button>
        </div>
        <input type="text" id="feed-search" placeholder="Filter model, route, status..." style="max-width:210px;" />
      </div>
      <div class="card" style="padding:4px 14px;">
        <div class="list-rows" id="feed-list"></div>
      </div>
    </section>

    <!-- TAB 5: ANTIGRAVITY SYNC -->
    <section class="panel" id="panel-sync">
      <div class="card">
        <div class="ch"><span class="ch-title">Antigravity integration</span></div>
        <div id="sync-status-box" style="margin-bottom:10px;">Checking...</div>
        <div class="grid-1">
          <div class="field"><label>CLI settings.json path</label><input type="text" id="agy-settings-path" placeholder="~/.gemini/antigravity-cli/settings.json" /></div>
          <div class="field"><label>IDE settings.json path (auto-detected)</label><input type="text" id="agy-ide-settings-path" placeholder="~/.config/Antigravity IDE/User/settings.json" /></div>
          <div class="field"><label>Display label prefix (optional)</label><input type="text" id="agy-prefix" placeholder="Leave blank for clean names" /></div>
        </div>
        <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:12px;">
          <button class="btn btn-primary" id="btn-agy-apply">Enable integration</button>
          <button class="btn btn-danger" id="btn-agy-remove">Remove integration</button>
        </div>
      </div>

      <div class="card">
        <div class="ch">
          <span class="ch-title">Generated settings.json snippet</span>
          <button class="btn btn-sm" id="btn-copy-snippet">Copy JSON</button>
        </div>
        <pre class="code-block" id="agy-snippet">{}</pre>
      </div>
    </section>
  </main>
</div>

<div class="toasts" id="toasts"></div>

<script>
const state = {
  tab: 'overview',
  chartRange: 'hourly',
  overview: null,
  config: null,
  dirty: false,
  expanded: {},
  feedQF: '',
  feedSearch: '',
};

const $ = (s) => document.querySelector(s);
const $$ = (s) => Array.from(document.querySelectorAll(s));
const fmt = (n) => {
  n = Number(n || 0);
  if (n >= 1e6) return (n / 1e6).toFixed(2) + 'M';
  if (n >= 1e3) return (n / 1e3).toFixed(1) + 'K';
  return String(n);
};
const esc = (s) => String(s ?? '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const fmtUp = (s) => { s = Number(s || 0); const h = Math.floor(s/3600), m = Math.floor((s%3600)/60); return h ? h+'h '+m+'m' : m ? m+'m '+(s%60)+'s' : s+'s'; };

function toast(msg, kind = 'ok') {
  const el = document.createElement('div');
  el.className = 'toast ' + kind;
  el.textContent = msg;
  $('#toasts').appendChild(el);
  setTimeout(() => el.remove(), 4200);
}

function markDirty(v = true) {
  state.dirty = v;
  $('#btn-save').classList.toggle('hidden', !v);
}

async function api(path, method = 'GET', body) {
  const opts = {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  };
  let res;
  if (window.sidecar && typeof window.sidecar.fetch === 'function') {
    res = await window.sidecar.fetch(path, opts);
  } else {
    const tok = new URLSearchParams(location.search).get('token');
    const sep = path.includes('?') ? '&' : '?';
    res = await fetch(path + (tok ? sep + 'token=' + encodeURIComponent(tok) : ''), opts);
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok || data.offline) {
    throw new Error(data.error || ('HTTP ' + res.status));
  }
  return data;
}

async function loadAll(preserveDraft = false) {
  try {
    const [ov, cfgRes] = await Promise.all([
      api('/api/overview', 'GET'),
      preserveDraft && state.dirty ? Promise.resolve(null) : api('/api/config', 'GET'),
    ]);
    state.overview = ov;
    if (cfgRes && cfgRes.config) {
      state.config = cfgRes.config;
      markDirty(false);
    }
    $('#dot').className = 'dot';
    renderAll();
  } catch (err) {
    $('#dot').className = 'dot off';
    if (!preserveDraft) toast(err.message, 'err');
  }
}

function renderAll() {
  if (!state.overview) return;
  const ov = state.overview;
  $('#ep-pill').textContent = (ov.endpoint || '').replace(/^https?:\\/\\//, '') || '127.0.0.1:24180';
  $('#top-inflight').textContent = ov.inFlight ?? 0;
  $('#top-uptime').textContent = fmtUp(ov.uptimeSec);
  $('#cnt-reqs').textContent = ov.summary?.totalRequests ?? 0;
  $('#cnt-prov').textContent = (state.config?.providers || ov.health || []).length;

  renderOverview();
  renderFeed();
  renderSync();
  renderOnboardingAndStatus();
  renderChatGPTAccounts();
  if (!state.dirty && state.config) {
    renderProviders();
    renderRoutingForm();
  }
}

function renderOverview() {
  const sum = state.overview.summary || {};
  const tot = sum.totalRequests || 0;
  const errs = sum.totalErrors || 0;
  const pctErr = tot > 0 ? ((errs * 100) / tot).toFixed(1) : '0.0';
  $('#k-req').textContent = fmt(tot);
  $('#k-err').textContent = errs + ' errors (' + pctErr + '%)';
  $('#k-cache').textContent = Number(sum.overallCacheHitPct || 0).toFixed(1) + '%';
  $('#k-ctok').textContent = fmt(sum.totalCacheReadTokens) + ' tokens cached';
  $('#k-lat').textContent = (sum.avgLatencyMs || 0) + ' ms';

  const models = sum.byModel || [];
  let ttftSum = 0, ttftCnt = 0;
  models.forEach((m) => { if (m.avgTtftMs > 0) { ttftSum += m.avgTtftMs; ttftCnt++; } });
  $('#k-ttft').textContent = 'TTFT: ' + (ttftCnt ? Math.round(ttftSum / ttftCnt) + ' ms' : '—');

  const sav = sum.savings || {};
  $('#k-save').textContent = '$' + Number(sav.totalEquivUsd || 0).toFixed(2);
  $('#k-csave').textContent = 'Cache saved $' + Number(sav.cacheSavedUsd || 0).toFixed(2);

  const ctx = sum.latestContext;
  if (ctx) {
    const pct = Math.min(100, Number(ctx.fillPct || 0));
    $('#ctx-mod').textContent = ctx.modelRef;
    $('#ctx-mod').className = 'badge b-amber';
    $('#ctx-txt').textContent = fmt(ctx.promptTokens) + ' / ' + fmt(ctx.contextWindow) + ' (' + pct.toFixed(1) + '%)';
    const bar = $('#ctx-bar');
    bar.style.width = Math.max(1.5, pct) + '%';
    bar.className = 'fill' + (ctx.advice === 'compact' ? ' danger' : ctx.advice === 'watch' ? ' warn' : '');
  } else {
    $('#ctx-mod').textContent = 'Idle';
    $('#ctx-mod').className = 'badge b-gray';
    $('#ctx-txt').textContent = '0 / 1.0M (0%)';
    $('#ctx-bar').style.width = '0%';
  }

  renderChart(state.chartRange === 'hourly' ? (sum.hourly || []) : (sum.daily || []));
  renderHealth();
  renderModelStats(models);
}

function renderChart(buckets) {
  const wrap = $('#chart-wrap');
  if (!buckets.length) {
    wrap.innerHTML = '<div class="mut" style="text-align:center;padding:42px 8px;">No traffic recorded yet. Probe a provider or send a request.</div>';
    return;
  }
  const w = 480, h = 150, padL = 28, padR = 8, padT = 10, padB = 22;
  const maxReq = Math.max(1, ...buckets.map((b) => b.requests));
  const step = (w - padL - padR) / buckets.length;
  const bw = Math.max(6, Math.min(26, step - 4));
  let bars = '', labels = '';
  buckets.forEach((b, i) => {
    const x = padL + i * step + (step - bw) / 2;
    const bh = (b.requests / maxReq) * (h - padT - padB);
    const y = h - padB - bh;
    const totTok = (b.inputTokens || 0) + (b.cacheReadTokens || 0);
    const share = totTok > 0 ? b.cacheReadTokens / totTok : 0;
    const ch = bh * share;
    const cy = h - padB - ch;
    const shortKey = b.key.length > 10 ? b.key.slice(11) + 'h' : b.key.slice(5);
    bars += '<g class="chart-hit" opacity="0.92" data-key="' + esc(b.key) + '" data-req="' + b.requests + '" data-err="' + b.errors + '" data-cache="' + fmt(b.cacheReadTokens) + '" data-pct="' + Math.round(share * 100) + '">' +
      '<rect x="' + x.toFixed(1) + '" y="' + y.toFixed(1) + '" width="' + bw.toFixed(1) + '" height="' + Math.max(2, bh).toFixed(1) + '" rx="2.5" fill="' + (b.errors > 0 ? '#ef4444' : '#e5a93c') + '" />' +
      (ch > 2 ? '<rect x="' + x.toFixed(1) + '" y="' + cy.toFixed(1) + '" width="' + bw.toFixed(1) + '" height="' + ch.toFixed(1) + '" rx="2" fill="#22c55e" opacity="0.88" />' : '') +
      '</g>';
    if (buckets.length <= 10 || i % Math.ceil(buckets.length / 6) === 0) {
      labels += '<text x="' + (x + bw / 2).toFixed(1) + '" y="' + (h - 5) + '" text-anchor="middle" fill="#8e96a8" font-size="9.5">' + esc(shortKey) + '</text>';
    }
  });
  const grid = [0, 0.5, 1].map((r) => {
    const y = h - padB - r * (h - padT - padB);
    return '<line x1="' + padL + '" y1="' + y + '" x2="' + (w - padR) + '" y2="' + y + '" stroke="rgba(148,163,184,0.14)" stroke-dasharray="2,2" />' +
      '<text x="' + (padL - 5) + '" y="' + (y + 3) + '" text-anchor="end" fill="#8e96a8" font-size="9.5">' + Math.round(maxReq * r) + '</text>';
  }).join('');
  wrap.innerHTML = '<svg class="chart-svg" viewBox="0 0 ' + w + ' ' + h + '" preserveAspectRatio="none">' + grid + bars + labels + '</svg><div class="chart-tip" id="chart-tip"></div>';
  const tip = $('#chart-tip');
  wrap.querySelectorAll('.chart-hit').forEach((g) => {
    g.onmousemove = (e) => {
      const r = wrap.getBoundingClientRect();
      tip.innerHTML = '<strong>' + esc(g.dataset.key) + '</strong><br/>' + g.dataset.req + ' reqs · ' + g.dataset.err + ' errs<br/>Cache: ' + g.dataset.cache + ' (' + g.dataset.pct + '%)';
      tip.style.left = Math.min(r.width - 130, Math.max(4, e.clientX - r.left + 10)) + 'px';
      tip.style.top = Math.max(4, e.clientY - r.top - 44) + 'px';
      tip.classList.add('visible');
    };
    g.onmouseleave = () => tip.classList.remove('visible');
  });
}

function renderHealth() {
  const health = state.overview.health || [];
  const provs = state.config?.providers || [];
  $('#health-list').innerHTML = health.map((h) => {
    const p = provs.find((x) => x.id === h.providerId);
    const cls = h.state === 'closed' ? 'b-ok' : h.state === 'half-open' ? 'b-warn' : 'b-err';
    const label = h.state === 'closed' ? 'healthy' : h.state === 'half-open' ? 'probing' : 'open';
    const dialect = p ? '<span class="badge b-gray">' + esc(p.api || 'anthropic-messages') + '</span>' : '';
    return '<div class="list-row"><div style="min-width:0;"><div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;"><strong>' + esc(p ? (p.name || p.id) : h.providerId) + '</strong><span class="badge ' + cls + '">' + label + '</span>' + dialect + '</div>' +
      '<div class="mut mono" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">' + esc(p ? p.baseUrl : '') + (h.lastError ? ' • ' + esc(h.lastError) : '') + '</div></div>' +
      '<button class="btn btn-sm btn-probe-ov" data-p="' + esc(h.providerId) + '">Probe</button></div>';
  }).join('') || '<div class="mut" style="padding:8px 0;">No providers configured. Switch to <strong>Providers &amp; APIs</strong> to add one.</div>';

  $$('.btn-probe-ov').forEach((b) => {
    b.onclick = () => runProbe(b.dataset.p, '', b);
  });
}

function renderModelStats(models) {
  $('#model-stats').innerHTML = models.map((m) => '<tr>' +
    '<td><strong>' + esc(m.modelId) + '</strong><div class="mut">' + esc(m.providerId) + '</div></td>' +
    '<td class="num">' + fmt(m.requests) + (m.errors > 0 ? ' / <span style="color:var(--err)">' + m.errors + '</span>' : '') + '</td>' +
    '<td class="num"><span class="badge ' + (m.cacheHitRatePct >= 50 ? 'b-ok' : 'b-gray') + '">' + m.cacheHitRatePct.toFixed(1) + '%</span></td>' +
    '<td class="num">' + m.avgLatencyMs + 'ms</td>' +
    '<td class="num">' + fmt(m.inputTokens) + '/' + fmt(m.cacheReadTokens) + '/' + fmt(m.outputTokens) + '</td>' +
    '</tr>').join('') || '<tr><td colspan="5" class="mut" style="text-align:center;padding:16px;">No model telemetry yet.</td></tr>';
}

function renderProviders() {
  const list = state.config?.providers || [];
  if (!list.length) {
    $('#providers-list').innerHTML = '<div class="card"><div class="mut" style="text-align:center;padding:22px;">No providers configured. Choose an API preset above and click <strong>Add provider</strong>.</div></div>';
    return;
  }
  $('#providers-list').innerHTML = list.map((p, pi) => {
    const open = state.expanded[pi] !== undefined ? state.expanded[pi] : (list.length <= 2);
    const hdrEntries = Object.entries(p.customHeaders || {});
    return '<div class="prov-card" data-pi="' + pi + '">' +
      '<div class="prov-head">' +
        '<div class="prov-title" data-toggle="' + pi + '">' +
          '<label class="switch" onclick="event.stopPropagation()"><input type="checkbox" class="p-en" ' + (p.enabled ? 'checked' : '') + ' /><span></span></label>' +
          '<strong>' + esc(p.name || p.id) + '</strong>' +
          '<span class="badge b-amber">' + esc(p.api || 'anthropic-messages') + '</span>' +
          '<span class="badge b-gray">' + (p.models || []).length + ' models</span>' +
        '</div>' +
        '<div style="display:flex;gap:5px;">' +
          '<button class="btn btn-sm p-probe">Probe</button>' +
          '<button class="btn btn-sm p-test-tools">Test tools</button>' +
          '<button class="btn btn-sm p-add-m">Add model</button>' +
          '<button class="btn btn-sm p-toggle">' + (open ? 'Collapse' : 'Edit') + '</button>' +
          '<button class="btn btn-sm btn-danger p-del">Delete</button>' +
        '</div>' +
      '</div>' +
      (open ? (
        '<div class="prov-body">' +
          '<div class="grid-2">' +
            '<div class="field"><label>Provider ID</label><input type="text" class="p-id" value="' + esc(p.id) + '" /></div>' +
            '<div class="field"><label>Display name</label><input type="text" class="p-name" value="' + esc(p.name) + '" /></div>' +
            '<div class="field"><label>Base URL</label><input type="text" class="p-url" value="' + esc(p.baseUrl) + '" /></div>' +
            '<div class="field"><label>API dialect</label>' +
              '<select class="p-api">' +
                '<option value="anthropic-messages" ' + (p.api === 'anthropic-messages' ? 'selected' : '') + '>anthropic-messages (/v1/messages)</option>' +
                '<option value="openai-compatible" ' + (p.api === 'openai-compatible' ? 'selected' : '') + '>openai-compatible (/v1/chat/completions)</option>' +
                '<option value="openai-responses" ' + (p.api === 'openai-responses' ? 'selected' : '') + '>openai-responses (/v1/responses)</option>' +
              '</select>' +
            '</div>' +
            '<div class="field"><label>Auth header mode</label>' +
              '<select class="p-auth">' +
                '<option value="apiKey" ' + (p.auth === 'apiKey' ? 'selected' : '') + '>x-api-key</option>' +
                '<option value="bearer" ' + (p.auth === 'bearer' ? 'selected' : '') + '>Authorization: Bearer</option>' +
                '<option value="none" ' + (p.auth === 'none' ? 'selected' : '') + '>None (local)</option>' +
                '<option value="chatgpt-oauth" ' + (p.auth === 'chatgpt-oauth' ? 'selected' : '') + '>ChatGPT Subscription (OAuth)</option>' +
              '</select>' +
            '</div>' +
            '<div class="field"><label>API key (leave masked value to keep)</label><input type="password" class="p-key" value="' + esc(p.apiKey || '') + '" placeholder="' + (p.auth === 'chatgpt-oauth' ? 'Managed by ChatGPT OAuth' : 'Enter key...') + '" autocomplete="off" /></div>' +
          '</div>' +
          '<div class="fetch-models-bar">' +
            '<span class="mut">Discover available models from upstream <code>/v1/models</code> or add manually below.</span>' +
            '<button class="btn btn-sm p-fetch-models">Fetch models</button>' +
          '</div>' +
          '<div style="margin-top:10px;">' +
            '<div style="display:flex;justify-content:space-between;align-items:center;"><label class="mut">Custom headers (automatically masked on save)</label><button class="btn btn-sm p-add-hdr">Add header</button></div>' +
            '<div class="hdr-list">' +
              hdrEntries.map(([hk, hv], hi) => '<div class="hdr-row" data-hi="' + hi + '"><input type="text" class="h-k" placeholder="Header-Name" value="' + esc(hk) + '" /><input type="text" class="h-v" placeholder="Value" value="' + esc(hv) + '" /><button class="btn btn-sm btn-danger h-del">Remove</button></div>').join('') +
            '</div>' +
          '</div>' +
          (p.models || []).map((m, mi) => {
            const mode = m.thinking?.mode || (m.reasoning ? 'anthropic-adaptive' : 'off');
            return '<div class="model-box" data-mi="' + mi + '">' +
              '<div class="model-head">' +
                '<div style="display:flex;align-items:center;gap:7px;"><label class="switch"><input type="checkbox" class="m-en" ' + (m.enabled ? 'checked' : '') + ' /><span></span></label><strong>' + esc(m.name || m.id) + '</strong><code>' + esc(m.id) + '</code></div>' +
                '<button class="btn btn-sm btn-danger m-del">Remove</button>' +
              '</div>' +
              '<div class="grid-2">' +
                '<div class="field"><label>Upstream model ID</label><input type="text" class="m-id" value="' + esc(m.id) + '" /></div>' +
                '<div class="field"><label>Alias</label><input type="text" class="m-alias" value="' + esc(m.alias || '') + '" /></div>' +
                '<div class="field"><label>Display name</label><input type="text" class="m-name" value="' + esc(m.name || '') + '" /></div>' +
                '<div class="field"><label>Context window</label><input type="number" class="m-ctx" value="' + (m.contextWindow || 200000) + '" /></div>' +
                '<div class="field"><label>Max output tokens</label><input type="number" class="m-max" value="' + (m.maxTokens || 32768) + '" /></div>' +
                '<div class="field"><label>Thinking mode</label>' +
                  '<select class="m-think-mode">' +
                    '<option value="anthropic-adaptive" ' + (mode === 'anthropic-adaptive' ? 'selected' : '') + '>anthropic-adaptive</option>' +
                    '<option value="enabled" ' + (mode === 'enabled' ? 'selected' : '') + '>enabled (budgetTokens)</option>' +
                    '<option value="off" ' + (mode === 'off' ? 'selected' : '') + '>off</option>' +
                  '</select>' +
                '</div>' +
                '<div class="field"><label>Default effort</label><input type="text" class="m-effort" value="' + esc(m.thinking?.defaultLevel || 'high') + '" /></div>' +
                '<div class="field"><label>Budget tokens (if enabled)</label><input type="number" class="m-budget" value="' + (m.thinking?.budgetTokens || 0) + '" /></div>' +
              '</div>' +
              '<div class="field" style="margin-top:8px;"><label>Supported efforts (comma-separated)</label><input type="text" class="m-efforts" value="' + esc((m.thinking?.efforts || []).join(', ')) + '" /></div>' +
              '<div class="pills">' +
                '<label class="pill-chk"><input type="checkbox" class="m-in-text" ' + ((m.inputs || ['text']).includes('text') ? 'checked' : '') + ' /> Text</label>' +
                '<label class="pill-chk"><input type="checkbox" class="m-in-img" ' + ((m.inputs || []).includes('image') ? 'checked' : '') + ' /> Image</label>' +
                '<label class="pill-chk"><input type="checkbox" class="m-in-vid" ' + ((m.inputs || []).includes('video') ? 'checked' : '') + ' /> Video</label>' +
                '<label class="pill-chk"><input type="checkbox" class="m-tools" ' + (m.supportsTools !== false ? 'checked' : '') + ' /> Tools</label>' +
                '<label class="pill-chk"><input type="checkbox" class="m-role-orch" ' + (!m.roles?.length || m.roles.includes('orchestrator') ? 'checked' : '') + ' /> Orchestrator</label>' +
                '<label class="pill-chk"><input type="checkbox" class="m-role-exec" ' + (!m.roles?.length || m.roles.includes('executor') ? 'checked' : '') + ' /> Executor</label>' +
              '</div>' +
            '</div>';
          }).join('') +
        '</div>'
      ) : '') +
    '</div>';
  }).join('');

  bindProviderEvents();
}

function uniqueAlias(base, excludeProviderId = '', extraUsed = null) {
  const clean = String(base || 'model').toLowerCase().replace(/[^a-z0-9._:-]/g, '-');
  const used = new Set(extraUsed || []);
  for (const p of state.config?.providers || []) {
    if (excludeProviderId && p.id === excludeProviderId) continue;
    for (const m of p.models || []) {
      used.add((m.alias || m.id || '').toLowerCase());
    }
  }
  let out = clean;
  if (used.has(out)) {
    let n = 2;
    while (used.has(clean + '-' + n)) n++;
    out = clean + '-' + n;
  }
  if (extraUsed) extraUsed.add(out);
  return out;
}

function bindProviderEvents() {
  $$('.prov-card').forEach((card) => {
    const pi = Number(card.dataset.pi);
    const syncProv = () => {
      const p = state.config.providers[pi];
      p.enabled = card.querySelector('.p-en').checked;
      if (!card.querySelector('.p-id')) { markDirty(true); return; }
      p.id = card.querySelector('.p-id').value.trim();
      p.name = card.querySelector('.p-name').value.trim();
      p.baseUrl = card.querySelector('.p-url').value.trim();
      p.api = card.querySelector('.p-api').value;
      p.auth = card.querySelector('.p-auth').value;
      p.apiKey = card.querySelector('.p-key').value.trim();

      const hdrs = {};
      card.querySelectorAll('.hdr-row').forEach((hr) => {
        const k = hr.querySelector('.h-k').value.trim();
        const v = hr.querySelector('.h-v').value;
        if (k) hdrs[k] = v;
      });
      p.customHeaders = hdrs;

      card.querySelectorAll('.model-box').forEach((box) => {
        const mi = Number(box.dataset.mi);
        const m = p.models[mi];
        m.enabled = box.querySelector('.m-en').checked;
        m.id = box.querySelector('.m-id').value.trim();
        m.alias = box.querySelector('.m-alias').value.trim();
        m.name = box.querySelector('.m-name').value.trim();
        m.contextWindow = Number(box.querySelector('.m-ctx').value) || 200000;
        m.maxTokens = Number(box.querySelector('.m-max').value) || 32768;
        const mode = box.querySelector('.m-think-mode').value;
        m.reasoning = mode !== 'off';
        m.thinking = {
          mode,
          defaultLevel: box.querySelector('.m-effort').value.trim() || 'high',
          budgetTokens: Number(box.querySelector('.m-budget').value) || 0,
          efforts: box.querySelector('.m-efforts').value.split(',').map((s) => s.trim()).filter(Boolean),
        };
        const ins = [];
        if (box.querySelector('.m-in-text').checked) ins.push('text');
        if (box.querySelector('.m-in-img').checked) ins.push('image');
        if (box.querySelector('.m-in-vid').checked) ins.push('video');
        m.inputs = ins.length ? ins : ['text'];
        m.supportsTools = box.querySelector('.m-tools').checked;
        const rOrch = box.querySelector('.m-role-orch')?.checked ?? true;
        const rExec = box.querySelector('.m-role-exec')?.checked ?? true;
        if (rOrch && rExec) m.roles = [];
        else if (rOrch) m.roles = ['orchestrator'];
        else if (rExec) m.roles = ['executor'];
        else m.roles = ['none'];
      });
      markDirty(true);
    };

    card.querySelectorAll('input, select').forEach((el) => el.addEventListener('change', syncProv));
    card.querySelectorAll('input[type="text"], input[type="password"], input[type="number"]').forEach((el) => el.addEventListener('input', syncProv));

    const toggle = () => {
      const listLen = (state.config?.providers || []).length;
      const cur = state.expanded[pi] !== undefined ? state.expanded[pi] : (listLen <= 2);
      state.expanded[pi] = !cur;
      renderProviders();
    };
    card.querySelector('.p-toggle').onclick = toggle;
    card.querySelector('.prov-title').onclick = toggle;
    card.querySelector('.p-probe').onclick = (e) => {
      syncProv();
      const p = state.config.providers[pi];
      runProbe(p, p.models[0]?.id || '', e.currentTarget);
    };
    card.querySelector('.p-test-tools').onclick = (e) => {
      syncProv();
      const p = state.config.providers[pi];
      runToolTest(p, p.models[0]?.id || '', e.currentTarget);
    };
    const fetchBtn = card.querySelector('.p-fetch-models');
    if (fetchBtn) {
      fetchBtn.onclick = (e) => {
        syncProv();
        fetchModelsForProvider(pi, e.currentTarget);
      };
    }
    card.querySelector('.p-del').onclick = () => {
      state.config.providers.splice(pi, 1);
      markDirty(true);
      renderProviders();
      renderRoutingForm();
    };
    card.querySelector('.p-add-m').onclick = () => {
      state.expanded[pi] = true;
      const alias = uniqueAlias('new-model');
      state.config.providers[pi].models.push({
        id: alias, alias, name: 'New Model', enabled: true,
        inputs: ['text'], reasoning: true,
        thinking: { mode: 'anthropic-adaptive', efforts: ['low', 'medium', 'high'], defaultLevel: 'high' },
        contextWindow: 200000, maxTokens: 32768, defaultMaxOut: 16384, supportsTools: true,
      });
      markDirty(true);
      renderProviders();
      renderRoutingForm();
    };
    const addHdrBtn = card.querySelector('.p-add-hdr');
    if (addHdrBtn) {
      addHdrBtn.onclick = () => {
        const p = state.config.providers[pi];
        p.customHeaders = p.customHeaders || {};
        p.customHeaders['X-Custom-Header-' + (Object.keys(p.customHeaders).length + 1)] = '';
        markDirty(true);
        renderProviders();
      };
    }
    card.querySelectorAll('.h-del').forEach((b) => {
      b.onclick = () => {
        b.closest('.hdr-row').remove();
        syncProv();
      };
    });
    card.querySelectorAll('.m-del').forEach((b) => {
      b.onclick = () => {
        const mi = Number(b.closest('.model-box').dataset.mi);
        state.config.providers[pi].models.splice(mi, 1);
        markDirty(true);
        renderProviders();
        renderRoutingForm();
      };
    });
  });
}

function modelOptions() {
  const opts = [];
  for (const p of state.config?.providers || []) {
    for (const m of p.models || []) {
      opts.push({ ref: p.id + '/' + m.id, label: (m.name || m.id) + ' (' + p.id + ')' });
    }
  }
  return opts;
}

function fillSelect(sel, val) {
  sel.innerHTML = '<option value="">Unset</option>' +
    modelOptions().map((o) => '<option value="' + esc(o.ref) + '" ' + (o.ref === val ? 'selected' : '') + '>' + esc(o.label) + '</option>').join('');
}

function renderRoutingForm() {
  if (!state.config) return;
  const rt = state.config.routing || {};
  const gd = state.config.guardrails || {};
  const srv = state.config.server || {};
  const agy = state.config.antigravity || {};
  fillSelect($('#rt-default'), rt.defaultModel || '');
  fillSelect($('#rt-flash'), rt.tierMap?.flash || '');
  fillSelect($('#rt-flash-lite'), rt.tierMap?.flash_lite || '');
  fillSelect($('#rt-pro'), rt.tierMap?.pro || '');
  fillSelect($('#rt-bg-model'), rt.backgroundModel || '');
  fillSelect($('#rt-mm-model'), rt.multimodalModel || '');

  $('#rt-bg-guard').checked = !!rt.backgroundGuard;
  $('#rt-bg-effort').value = rt.backgroundEffort || 'minimal';
  $('#rt-mm-route').checked = !!rt.multimodalAutoRoute;
  $('#rt-fallback-enabled').checked = !!rt.fallbackEnabled;
  $('#rt-fallback-order').value = (rt.fallbackOrder || []).join('\\n');
  $('#rt-prompt-cache').checked = !!rt.promptCacheControl;

  $('#gd-rpm').value = gd.maxRequestsPerMinute ?? 120;
  $('#gd-concurrent').value = gd.maxConcurrent ?? 12;
  $('#gd-breaker-limit').value = gd.breakerFailureLimit ?? 5;
  $('#gd-breaker-cooldown').value = gd.breakerCooldownSec ?? 30;
  $('#gd-retries').value = gd.maxRetries ?? 1;
  $('#srv-port').value = srv.port ?? 24180;
  $('#srv-allow-lan').checked = !!srv.allowInsecureLan;

  $('#agy-settings-path').value = agy.settingsPath || '';
  $('#agy-prefix').value = agy.modelPrefix || '';
  $('#agy-ide-settings-path').value = agy.ideSettingsPath || '';
}

function collectRoutingAndSync() {
  if (!state.config) return;
  const rt = state.config.routing;
  rt.defaultModel = $('#rt-default').value;
  rt.tierMap = { flash: $('#rt-flash').value, flash_lite: $('#rt-flash-lite').value, pro: $('#rt-pro').value };
  rt.backgroundGuard = $('#rt-bg-guard').checked;
  rt.backgroundModel = $('#rt-bg-model').value;
  rt.backgroundEffort = $('#rt-bg-effort').value;
  rt.multimodalAutoRoute = $('#rt-mm-route').checked;
  rt.multimodalModel = $('#rt-mm-model').value;
  rt.fallbackEnabled = $('#rt-fallback-enabled').checked;
  rt.fallbackOrder = $('#rt-fallback-order').value.split('\\n').map((s) => s.trim()).filter(Boolean);
  rt.promptCacheControl = $('#rt-prompt-cache').checked;

  const gd = state.config.guardrails;
  gd.maxRequestsPerMinute = Number($('#gd-rpm').value) || 0;
  gd.maxConcurrent = Number($('#gd-concurrent').value) || 8;
  gd.breakerFailureLimit = Number($('#gd-breaker-limit').value) || 5;
  gd.breakerCooldownSec = Number($('#gd-breaker-cooldown').value) || 30;
  gd.maxRetries = Number($('#gd-retries').value) || 0;

  state.config.server.port = Number($('#srv-port').value) || 24180;
  state.config.server.allowInsecureLan = $('#srv-allow-lan').checked;
  state.config.antigravity.settingsPath = $('#agy-settings-path').value.trim();
  state.config.antigravity.modelPrefix = $('#agy-prefix').value.trim();
  state.config.antigravity.ideSettingsPath = $('#agy-ide-settings-path').value.trim();
}

function renderFeed() {
  const list = (state.overview.summary?.recentRequests || []).filter((r) => {
    if (state.feedQF === 'err' && !(r.statusCode >= 400 || r.error)) return false;
    if (state.feedQF === 'cached' && !(r.cacheReadTokens > 0)) return false;
    if (state.feedQF === 'reroute' && r.routeReason === 'direct') return false;
    if (!state.feedSearch) return true;
    const hay = (r.requestedModel + ' ' + r.modelRef + ' ' + r.routeReason + ' ' + r.statusCode + ' ' + (r.error || '')).toLowerCase();
    return hay.includes(state.feedSearch.toLowerCase());
  });
  $('#feed-list').innerHTML = list.map((r) => {
    const t = new Date(r.timestamp).toLocaleTimeString([], { hour12: false });
    const sc = r.statusCode < 300 ? 'b-ok' : r.statusCode < 500 ? 'b-warn' : 'b-err';
    const rc = r.routeReason === 'multimodal-reroute' ? 'b-amber' : r.routeReason === 'background-guard' ? 'b-warn' : r.fallbackUsed ? 'b-err' : 'b-gray';
    return '<div class="list-row" style="flex-direction:column;align-items:stretch;gap:4px;">' +
      '<div style="display:flex;justify-content:space-between;align-items:center;gap:6px;flex-wrap:wrap;">' +
        '<div style="min-width:0;"><code>' + esc(r.requestedModel) + '</code> › <strong>' + esc(r.modelRef) + '</strong></div>' +
        '<div style="display:flex;align-items:center;gap:5px;"><span class="badge ' + rc + '">' + esc(r.routeReason) + '</span>' +
        (r.effort ? '<span class="badge b-gray">' + esc(r.effort) + '</span>' : '') +
        '<span class="badge ' + sc + '">' + r.statusCode + '</span></div>' +
      '</div>' +
      '<div style="display:flex;justify-content:space-between;" class="mut mono">' +
        '<span>' + esc(t) + (r.stream ? ' • SSE' : '') + ' • ' + r.latencyMs + 'ms' + (r.ttftMs ? ' (TTFT ' + r.ttftMs + 'ms)' : '') + '</span>' +
        '<span>In ' + fmt(r.inputTokens) + ' · Cache ' + fmt(r.cacheReadTokens) + ' · Out ' + fmt(r.outputTokens) + '</span>' +
      '</div>' +
      (r.error ? '<div class="mut" style="color:var(--err);">' + esc(r.error) + '</div>' : '') +
    '</div>';
  }).join('') || '<div class="mut" style="text-align:center;padding:20px;">No matching requests yet.</div>';
}

function renderSync() {
  const agy = state.overview.antigravity;
  if (!agy) return;
  const dh = agy.desktopHook || {};
  const ide = agy.ide || {};
  const dBadge = dh.installed ? '<span class="badge b-ok">Desktop hook active</span>' : '<span class="badge b-warn">Desktop hook inactive</span>';
  const cBadge = (agy.pendingKeys || []).length === 0 && (agy.syncedKeys || []).length > 0
    ? '<span class="badge b-ok">CLI: ' + (agy.syncedKeys || []).length + ' synced</span>'
    : '<span class="badge b-warn">CLI: ' + (agy.pendingKeys || []).length + ' pending</span>';
  const iBadge = !ide.installed
    ? '<span class="badge b-gray">IDE not detected</span>'
    : ide.inSync ? '<span class="badge b-ok">IDE synced</span>' : '<span class="badge b-warn">IDE pending</span>';
  $('#sync-status-box').innerHTML = '<div style="display:flex;gap:6px;flex-wrap:wrap;margin-bottom:8px;">' + dBadge + cBadge + iBadge + '</div>' +
    '<div class="mut">Hook: <code>' + esc(dh.rcFile || dh.envFile || '—') + '</code></div>' +
    '<div class="mut">Settings: <code>' + esc(agy.settingsPath || '—') + '</code>' + (agy.backupExists ? ' • .agy-byom.bak present' : '') + '</div>' +
    (ide.installed ? '<div class="mut">IDE: <code>' + esc(ide.settingsPath || '—') + '</code>' + (ide.backupExists ? ' • .agy-byom.bak present' : '') + (ide.note ? ' • ' + esc(ide.note) : '') + '</div>' : '') +
    '<div class="mut" style="margin-top:6px;">Native Google, Claude, and GPT models stay untouched; only BYOM entries are appended. Restart the Desktop App / IDE once after applying.</div>';
  $('#agy-snippet').textContent = JSON.stringify({ modelProvider: 'gemini', customModelsConfig: { customModels: agy.snippet || [] } }, null, 2);
}

async function saveConfig() {
  if (!state.config) return false;
  collectRoutingAndSync();
  const btn = $('#btn-save');
  btn.disabled = true;
  try {
    const res = await api('/api/config', 'PUT', state.config);
    state.config = res.config;
    markDirty(false);
    if (res.synced) {
      toast('Saved & applied to Antigravity.');
    } else if (res.syncError) {
      toast('Saved vault. Antigravity sync note: ' + res.syncError, 'err');
    } else {
      toast('Saved configuration.');
    }
    await loadAll(false);
    return true;
  } catch (err) {
    toast('Save failed: ' + err.message, 'err');
    return false;
  } finally {
    btn.disabled = false;
  }
}

async function runProbe(providerOrId, modelId, btn) {
  const payload = typeof providerOrId === 'object' && providerOrId !== null
    ? {
        providerId: providerOrId.id,
        modelId: modelId || providerOrId.models?.[0]?.id || '',
        baseUrl: providerOrId.baseUrl,
        api: providerOrId.api,
        auth: providerOrId.auth,
        apiKey: providerOrId.apiKey,
        accountId: providerOrId.accountId || '',
        customHeaders: providerOrId.customHeaders || {},
      }
    : { providerId: providerOrId, modelId: modelId || '' };
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = '...';
  try {
    const res = await api('/api/test', 'POST', payload);
    if (res.ok) toast(res.providerId + '/' + res.modelId + ' OK (' + res.latencyMs + 'ms)');
    else toast(res.providerId + ' failed: ' + res.error, 'err');
    await loadAll(true);
  } catch (err) {
    toast('Probe error: ' + err.message, 'err');
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}

async function runToolTest(providerOrId, modelId, btn) {
  const payload = typeof providerOrId === 'object' && providerOrId !== null
    ? {
        providerId: providerOrId.id,
        modelId: modelId || providerOrId.models?.[0]?.id || '',
        baseUrl: providerOrId.baseUrl,
        api: providerOrId.api,
        auth: providerOrId.auth,
        apiKey: providerOrId.apiKey,
        accountId: providerOrId.accountId || '',
        customHeaders: providerOrId.customHeaders || {},
      }
    : { providerId: providerOrId, modelId: modelId || '' };
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = '...';
  try {
    const res = await api('/api/test-tools', 'POST', payload);
    if (res.ok) toast(res.providerId + '/' + res.modelId + ' tools OK (' + res.latencyMs + 'ms)');
    else toast('Tool test failed: ' + res.error, 'err');
  } catch (err) {
    toast('Tool test error: ' + err.message, 'err');
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}

function renderChatGPTAccounts() {
  const el = $('#chatgpt-accounts');
  if (!el) return;
  const list = state.overview?.chatgptAccounts || [];
  if (!list.length) {
    el.innerHTML = 'No ChatGPT account signed in. Click <strong>Sign in</strong> to authorize in browser.';
    return;
  }
  el.innerHTML = list.map((a) => '<div style="display:flex;align-items:center;justify-content:space-between;gap:6px;padding:5px 0;border-top:1px solid var(--bd);">' +
    '<div><strong>' + esc(a.email || a.name || a.id) + '</strong> ' +
    (a.active ? '<span class="badge b-ok">Active</span>' : '<span class="badge b-gray">Saved</span>') + ' ' +
    '<span class="badge ' + (a.sharingEnabled ? 'b-amber' : 'b-warn') + '">' + (a.sharingEnabled ? 'Subscription ready' : esc(a.status)) + '</span></div>' +
    '<div style="display:flex;gap:4px;">' +
      (!a.active ? '<button class="btn btn-sm cgpt-use" data-id="' + esc(a.id) + '">Use</button>' : '') +
      '<button class="btn btn-sm btn-danger cgpt-del" data-id="' + esc(a.id) + '">Sign out</button>' +
    '</div></div>').join('');
  el.querySelectorAll('.cgpt-use').forEach((b) => {
    b.onclick = async () => {
      try {
        await api('/api/chatgpt/activate', 'POST', { accountId: b.dataset.id });
        toast('Switched ChatGPT account.');
        loadAll(true);
      } catch (err) { toast('Switch failed: ' + err.message, 'err'); }
    };
  });
  el.querySelectorAll('.cgpt-del').forEach((b) => {
    b.onclick = async () => {
      try {
        await api('/api/chatgpt/remove', 'POST', { accountId: b.dataset.id });
        toast('Removed ChatGPT account.');
        loadAll(true);
      } catch (err) { toast('Sign out failed: ' + err.message, 'err'); }
    };
  });
}

async function detectLocalRuntimes(btn) {
  if (!state.config) { toast('Gateway offline — cannot scan yet.', 'err'); return; }
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = 'Scanning...';
  try {
    const res = await api('/api/detect-local', 'GET');
    const rts = res.runtimes || [];
    if (!rts.length) { toast('No local runtimes found (Ollama/LM Studio/vLLM/llama.cpp).', 'err'); return; }
    for (const rt of rts) {
      if (!rt.models?.length) continue;
      const batchUsed = new Set();
      const models = rt.models.map((mid) => ({
        id: mid, alias: uniqueAlias(mid, rt.id, batchUsed), name: mid, enabled: true,
        inputs: ['text'], reasoning: false, thinking: { mode: 'off', efforts: ['low', 'medium', 'high'], defaultLevel: 'high' },
        contextWindow: 128000, maxTokens: 16384, defaultMaxOut: 8192, supportsTools: true,
      }));
      const existing = state.config.providers.find((p) => p.id === rt.id);
      if (existing) {
        const have = new Set((existing.models || []).map((m) => m.id));
        for (const m of models) if (!have.has(m.id)) existing.models.push(m);
      } else {
        state.config.providers.push({
          id: rt.id, name: rt.name, enabled: true, api: rt.api, baseUrl: rt.baseUrl, auth: 'none', apiKey: '', source: 'local', models,
        });
      }
    }
    markDirty(true);
    renderProviders();
    renderRoutingForm();
    toast('Detected ' + rts.length + ' local runtime(s). Click Save & Apply.');
  } catch (err) {
    toast('Detect failed: ' + err.message, 'err');
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}

async function fetchModelsForProvider(pi, btn) {
  const p = state.config.providers[pi];
  if (!p || !p.baseUrl) { toast('Enter a Base URL first.', 'err'); return; }
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = 'Fetching...';
  try {
    const res = await api('/api/models', 'POST', {
      providerId: p.id,
      baseUrl: p.baseUrl,
      api: p.api,
      auth: p.auth,
      apiKey: p.apiKey,
      accountId: p.accountId || '',
      customHeaders: p.customHeaders || {},
    });
    if (!res.ok) throw new Error(res.error || 'discovery failed');
    const discovered = res.models || [];
    if (!discovered.length) { toast('Upstream returned no models.', 'err'); return; }
    const existing = new Set((p.models || []).map((m) => m.id));
    const isReasoning = p.api === 'anthropic-messages' || p.api === 'openai-responses';
    let added = 0;
    for (const dm of discovered) {
      if (existing.has(dm.id)) continue;
      existing.add(dm.id);
      p.models.push({
        id: dm.id, alias: uniqueAlias(dm.id), name: dm.name || dm.id, enabled: true,
        inputs: ['text'], reasoning: isReasoning,
        thinking: { mode: isReasoning ? 'anthropic-adaptive' : 'off', efforts: ['low', 'medium', 'high'], defaultLevel: 'high' },
        contextWindow: 200000, maxTokens: 32768, defaultMaxOut: 16384, supportsTools: true,
      });
      added++;
    }
    state.expanded[pi] = true;
    markDirty(true);
    renderProviders();
    renderChatGPTAccounts();
    renderRoutingForm();
    toast('Fetched ' + discovered.length + ' models (' + added + ' added). Click Save & Apply to persist.');
  } catch (err) {
    toast('Fetch models failed: ' + err.message, 'err');
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}

function renderOnboardingAndStatus() {
  const provs = state.config?.providers || [];
  const agy = state.overview?.antigravity || {};
  const banner = $('#onboard-banner');
  const status = $('#status-banner');
  const statusText = $('#status-banner-text');
  const statusBtn = $('#btn-status-sync');

  if (!provs.length) {
    banner.classList.remove('hidden', 'ok');
    $('#onboard-title').textContent = 'Welcome to BYOM Studio';
    $('#onboard-sub').textContent = 'Add your first provider, paste your API key, fetch models, and save to start using custom models in Antigravity.';
    $('#btn-onboard-action').textContent = 'Add provider';
    status.classList.add('hidden');
    return;
  }

  const pending = (agy.pendingKeys || []).length;
  const synced = (agy.syncedKeys || []).length;
  const hookOk = agy.desktopHook?.installed;
  const idePending = agy.ide?.installed && !agy.ide?.inSync;
  if (pending > 0 || !hookOk || idePending) {
    banner.classList.remove('hidden', 'ok');
    $('#onboard-title').textContent = 'Almost ready';
    $('#onboard-sub').textContent = pending > 0
      ? pending + ' model(s) pending Antigravity sync. Click Save & Apply or Apply now.'
      : idePending
        ? 'Antigravity IDE settings pending sync. Click Apply now to enable IDE integration.'
        : 'Desktop hook inactive. Click Apply now to enable Antigravity integration.';
    $('#btn-onboard-action').textContent = 'Apply now';
    status.classList.remove('hidden');
    status.className = 'status-banner warn';
    statusText.textContent = 'Antigravity integration pending (' + pending + ' models' + (idePending ? ', IDE' : '') + ').';
    statusBtn.classList.remove('hidden');
  } else {
    banner.classList.add('hidden');
    status.classList.remove('hidden');
    status.className = 'status-banner';
    statusText.textContent = 'Ready — ' + synced + ' BYOM model(s) synced to Antigravity' + (agy.ide?.installed ? ' + IDE' : '') + '. Native Google models untouched.';
    statusBtn.classList.add('hidden');
  }
}

function addProviderPreset(kind) {
  if (!state.config) return;
  const n = state.config.providers.length + 1;
  const presets = {
    anthropic: { id: 'anthropic-' + n, name: 'Anthropic ' + n, api: 'anthropic-messages', auth: 'apiKey', baseUrl: 'https://api.anthropic.com', model: 'claude-sonnet-4-5' },
    openai: { id: 'openai-' + n, name: 'OpenAI ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4.1' },
    'openai-responses': { id: 'openai-resp-' + n, name: 'OpenAI Responses ' + n, api: 'openai-responses', auth: 'bearer', baseUrl: 'https://api.openai.com/v1', model: 'gpt-5.4' },
    openrouter: { id: 'openrouter-' + n, name: 'OpenRouter ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://openrouter.ai/api/v1', model: 'anthropic/claude-sonnet-4.5' },
    deepseek: { id: 'deepseek-' + n, name: 'DeepSeek ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
    groq: { id: 'groq-' + n, name: 'Groq ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.groq.com/openai/v1', model: 'llama-3.3-70b-versatile' },
    together: { id: 'together-' + n, name: 'Together AI ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.together.xyz/v1', model: 'meta-llama/Llama-3.3-70B-Instruct-Turbo' },
    fireworks: { id: 'fireworks-' + n, name: 'Fireworks AI ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.fireworks.ai/inference/v1', model: 'accounts/fireworks/models/deepseek-v3' },
    gemini: { id: 'gemini-api-' + n, name: 'Google AI Studio ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://generativelanguage.googleapis.com/v1beta/openai', model: 'gemini-2.5-pro' },
    qwen: { id: 'qwen-' + n, name: 'Qwen / DashScope ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://dashscope-intl.aliyuncs.com/compatible-mode/v1', model: 'qwen-max' },
    zai: { id: 'zai-' + n, name: 'Z.ai / GLM ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.z.ai/api/paas/v4', model: 'glm-5.3' },
    kimi: { id: 'kimi-' + n, name: 'Moonshot / Kimi ' + n, api: 'openai-compatible', auth: 'bearer', baseUrl: 'https://api.moonshot.ai/v1', model: 'kimi-k2.5' },
    ollama: { id: 'ollama-' + n, name: 'Ollama (Local) ' + n, api: 'openai-compatible', auth: 'none', baseUrl: 'http://127.0.0.1:11434/v1', model: 'llama3.3' },
    lmstudio: { id: 'lmstudio-' + n, name: 'LM Studio (Local) ' + n, api: 'openai-compatible', auth: 'none', baseUrl: 'http://127.0.0.1:1234/v1', model: 'local-model' },
  };
  const p = presets[kind] || presets.openai;
  const idx = state.config.providers.length;
  const isReasoning = p.api === 'anthropic-messages' || p.api === 'openai-responses';
  state.config.providers.push({
    id: p.id, name: p.name, enabled: true, api: p.api, baseUrl: p.baseUrl, auth: p.auth, apiKey: '', source: p.auth === 'none' ? 'local' : 'manual',
    models: [{
      id: p.model, alias: uniqueAlias(p.model), name: p.model, enabled: true, inputs: ['text'],
      reasoning: isReasoning, thinking: { mode: isReasoning ? 'anthropic-adaptive' : 'off', efforts: ['low', 'medium', 'high'], defaultLevel: 'high' },
      contextWindow: 200000, maxTokens: 32768, defaultMaxOut: 16384, supportsTools: true,
    }],
  });
  state.expanded[idx] = true;
  markDirty(true);
  renderProviders();
  renderRoutingForm();
}

function init() {
  const savedTheme = localStorage.getItem('agy-byom-sidecar-theme') || 'dark';
  document.documentElement.dataset.theme = savedTheme;

  $$('.tab-btn').forEach((b) => {
    b.onclick = () => {
      state.tab = b.dataset.tab;
      $$('.tab-btn').forEach((x) => x.classList.toggle('active', x === b));
      $$('.panel').forEach((p) => p.classList.toggle('active', p.id === 'panel-' + state.tab));
    };
  });
  $$('#chart-range .seg-btn').forEach((b) => {
    b.onclick = () => {
      state.chartRange = b.dataset.range;
      $$('#chart-range .seg-btn').forEach((x) => x.classList.toggle('active', x === b));
      renderOverview();
    };
  });
  $$('#feed-qf .seg-btn').forEach((b) => {
    b.onclick = () => {
      state.feedQF = b.dataset.q;
      $$('#feed-qf .seg-btn').forEach((x) => x.classList.toggle('active', x === b));
      renderFeed();
    };
  });
  $('#feed-search').oninput = (e) => { state.feedSearch = e.target.value; renderFeed(); };
  $('#btn-theme').onclick = () => {
    const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = next;
    localStorage.setItem('agy-byom-sidecar-theme', next);
  };
  $('#btn-refresh').onclick = () => loadAll(true);
  $('#btn-save').onclick = saveConfig;
  $('#btn-add-provider').onclick = () => addProviderPreset($('#preset-select').value);
  $('#btn-detect-local').onclick = (e) => detectLocalRuntimes(e.currentTarget);
  $('#btn-chatgpt-signin').onclick = async (e) => {
    const btn = e.currentTarget;
    btn.disabled = true;
    btn.textContent = 'Browser...';
    try {
      // Async flow: gateway returns immediately; poll status until the browser
      // callback completes (up to the gateway's 10-minute sign-in window).
      // The sidecar api() helper throws on non-2xx, so an "already in progress"
      // conflict surfaces as an exception — fall through to polling either way.
      try {
        await api('/api/chatgpt/signin', 'POST', {});
      } catch (startErr) {
        if (!/already in progress/i.test(String(startErr.message || startErr))) throw startErr;
        toast('ChatGPT sign-in already in progress — waiting for browser...');
      }
      const deadline = Date.now() + 610000;
      for (;;) {
        await new Promise((r) => setTimeout(r, 1500));
        const st = (await api('/api/chatgpt/signin/status', 'GET')).status || {};
        if (st.status === 'success') {
          toast('Signed in: ' + (st.account?.email || st.account?.id));
          loadAll(true);
          break;
        }
        if (st.status === 'error' || st.status === 'cancelled') throw new Error(st.error || 'Sign-in ' + st.status);
        if (st.status === 'idle') throw new Error('Sign-in flow is no longer running');
        if (Date.now() > deadline) throw new Error('Sign-in timed out — please try again');
      }
    } catch (err) { toast('ChatGPT sign-in failed: ' + err.message, 'err'); }
    finally { btn.disabled = false; btn.textContent = 'Sign in'; }
  };
  $('#btn-chatgpt-models').onclick = async (e) => {
    if (!state.config) { toast('Gateway offline — cannot add models yet.', 'err'); return; }
    const btn = e.currentTarget;
    btn.disabled = true;
    btn.textContent = 'Fetching...';
    try {
      const res = await api('/api/chatgpt/models', 'POST', {});
      if (!res.ok) throw new Error(res.error || 'Failed to fetch models');
      const list = res.models || [];
      if (!list.length) { toast('No subscription models returned.', 'err'); return; }
      const batchUsed = new Set();
      const models = list.map((m) => ({
        id: m.id, alias: uniqueAlias(m.id, 'chatgpt-sub', batchUsed), name: m.name || m.id, enabled: true,
        inputs: ['text', 'image'], reasoning: true,
        thinking: { mode: 'anthropic-adaptive', efforts: ['low', 'medium', 'high', 'xhigh'], defaultLevel: 'high' },
        contextWindow: 400000, maxTokens: 128000, defaultMaxOut: 16384, supportsTools: true,
      }));
      const idx = state.config.providers.findIndex((p) => p.id === 'chatgpt-sub');
      const prov = {
        id: 'chatgpt-sub', name: 'ChatGPT Subscription', enabled: true, api: 'openai-responses',
        baseUrl: 'https://api.openai.com/v1', auth: 'chatgpt-oauth', accountId: res.account?.id || '', source: 'chatgpt', models,
      };
      if (idx >= 0) state.config.providers[idx] = prov;
      else state.config.providers.push(prov);
      markDirty(true);
      renderProviders();
      renderRoutingForm();
      toast('Added ' + models.length + ' ChatGPT subscription model(s). Click Save & Apply.');
    } catch (err) { toast('ChatGPT models failed: ' + err.message, 'err'); }
    finally { btn.disabled = false; btn.textContent = 'Add models'; }
  };
  $('#btn-onboard-action').onclick = async () => {
    const provs = state.config?.providers || [];
    if (!provs.length) {
      state.tab = 'providers';
      $$('.tab-btn').forEach((x) => x.classList.toggle('active', x.dataset.tab === 'providers'));
      $$('.panel').forEach((p) => p.classList.toggle('active', p.id === 'panel-providers'));
      addProviderPreset($('#preset-select').value);
    } else {
      await saveConfig();
    }
  };
  $('#btn-status-sync').onclick = async () => {
    try {
      if (state.dirty && !(await saveConfig())) return;
      await api('/api/antigravity/sync', 'POST', { action: 'apply' });
      toast('Applied Antigravity integration.');
      loadAll(true);
    } catch (err) { toast('Apply failed: ' + err.message, 'err'); }
  };
  $('#btn-reset-metrics').onclick = async () => {
    try { await api('/api/metrics/reset', 'POST', {}); toast('Cleared metrics.'); loadAll(true); }
    catch (err) { toast(err.message, 'err'); }
  };
  $('#btn-reset-breakers').onclick = async () => {
    try { await api('/api/breaker/reset', 'POST', {}); toast('Reset breakers.'); loadAll(true); }
    catch (err) { toast(err.message, 'err'); }
  };
  $('#btn-agy-apply').onclick = async () => {
    try {
      if (state.dirty && !(await saveConfig())) return;
      await api('/api/antigravity/sync', 'POST', { action: 'apply' });
      toast('Enabled Antigravity integration.');
      loadAll(true);
    } catch (err) { toast('Enable failed: ' + err.message, 'err'); }
  };
  $('#btn-agy-remove').onclick = async () => {
    try {
      await api('/api/antigravity/sync', 'POST', { action: 'remove' });
      toast('Removed Antigravity integration.');
      loadAll(true);
    } catch (err) { toast('Remove failed: ' + err.message, 'err'); }
  };
  $('#btn-copy-snippet').onclick = async () => {
    try { await navigator.clipboard.writeText($('#agy-snippet').textContent); toast('Copied JSON.'); }
    catch { toast('Clipboard unavailable.', 'err'); }
  };
  ['#panel-routing', '#panel-sync'].forEach((s) => {
    $(s).addEventListener('change', () => markDirty(true));
    $(s).addEventListener('input', () => markDirty(true));
  });

  loadAll(false);
  setInterval(() => loadAll(true), 3500);
}
init();
</script>
</body>
</html>`;

const app = new SidecarApp();

app.page('/', () => new Response(HTML, { contentType: 'text/html; charset=utf-8' }));

app.api('/api/overview', () => proxyGateway('/api/v1/overview'), 'GET');
app.api('/api/config', () => proxyGateway('/api/v1/config'), 'GET');
app.api('/api/config', (data) => proxyGateway('/api/v1/config?sync=1', { method: 'PUT', body: JSON.stringify(data || {}) }), 'PUT');
app.api('/api/test', (data) => proxyGateway('/api/v1/providers/test', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}, 25000), 'POST');
app.api('/api/test-tools', (data) => proxyGateway('/api/v1/providers/test-tools', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}, 30000), 'POST');
app.api('/api/models', (data) => proxyGateway('/api/v1/providers/models', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}), 'POST');
app.api('/api/detect-local', () => proxyGateway('/api/v1/providers/detect-local'), 'GET');
app.api('/api/chatgpt/accounts', () => proxyGateway('/api/v1/chatgpt/accounts'), 'GET');
app.api('/api/chatgpt/signin', (data) => proxyGateway('/api/v1/chatgpt/signin', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}, 30000), 'POST');
app.api('/api/chatgpt/signin/status', () => proxyGateway('/api/v1/chatgpt/signin/status'), 'GET');
app.api('/api/chatgpt/activate', (data) => proxyGateway('/api/v1/chatgpt/activate', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}), 'POST');
app.api('/api/chatgpt/remove', (data) => proxyGateway('/api/v1/chatgpt/remove', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}), 'POST');
app.api('/api/chatgpt/models', (data) => proxyGateway('/api/v1/chatgpt/models', {
  method: 'POST',
  body: JSON.stringify(data || {}),
}), 'POST');
app.api('/api/antigravity/sync', (data) => proxyGateway('/api/v1/antigravity/sync', { method: 'POST', body: JSON.stringify(data || {}) }), 'POST');
app.api('/api/metrics/reset', () => proxyGateway('/api/v1/metrics/reset', { method: 'POST', body: '{}' }), 'POST');
app.api('/api/breaker/reset', () => proxyGateway('/api/v1/breaker/reset', { method: 'POST', body: '{}' }), 'POST');

app.run();
