// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* EVTX Log Viewer v4 — client
   Talks only to the local EXE (127.0.0.1, random port). The session lives in an
   HttpOnly cookie set by the EXE's launch URL; state-changing requests also
   carry a per-launch token (X-Session-Key) fetched from /api/session. */
"use strict";

const $ = id => document.getElementById(id);
let TOKEN = ""; // per-launch CSRF token, fetched at boot (never in a URL)
// Browser edition: the same app compiled to WebAssembly and run inside this page (see site/web-shim.js).
const WEB = !!window.__EVTX_WEB;
// "Support the project" destination (meta tag, so the site build can change it).
const SUPPORT_URL = document.querySelector('meta[name="support-url"]')?.content || "";
// One quiet thank-you after the first successful export in the browser
// edition; never shown again in this browser. No ads, trackers or pop-ups.
function supportNudge() {
  if (!WEB || !SUPPORT_URL) return;
  try { if (localStorage.getItem("evtx._thanked")) return; localStorage.setItem("evtx._thanked", "1"); } catch { return; }
  const host = document.getElementById("toasts"); if (!host) return;
  const t = document.createElement("div");
  t.className = "toast support"; t.setAttribute("role", "status");
  t.append("Glad it helped. EVTX Log Viewer is free and ad-free — if it saved you time, ");
  const a = document.createElement("a"); a.href = SUPPORT_URL; a.target = "_blank"; a.rel = "noopener"; a.textContent = "you can support it";
  t.append(a, ".");
  host.appendChild(t);
  setTimeout(() => { t.style.opacity = "0"; t.style.transition = "opacity var(--duration-normal)"; setTimeout(() => t.remove(), 260); }, 9000);
}
try { sessionStorage.removeItem("evtx.k"); } catch {} // pre-4.1 storage of the key

const PAGE = 200, ROW_H = 28;
const LEVELS = [null,
  { n: "Critical", v: "--color-sev-critical" }, { n: "Error", v: "--color-sev-error" }, { n: "Warning", v: "--color-sev-warning" },
  { n: "Information", v: "--color-sev-info" }, { n: "Verbose", v: "--color-sev-verbose" }];
const bucket = lv => (lv === 0 || lv === 4) ? 4 : (lv >= 1 && lv <= 5 ? lv : 5);

const COLS = [
  { id: "pin", label: "Bookmark", head: `<svg class="ic" aria-hidden="true"><use href="#i-star"/></svg>`, w: 34, cls: "pinc" },
  { id: "src", label: "Source", w: 150, sort: "source", mergedOnly: true },
  { id: "time", label: "Time", w: 184, sort: "time", cls: "mono" },
  { id: "level", label: "Level", w: 118, sort: "level" },
  { id: "id", label: "Event ID", w: 76, sort: "eventId", cls: "mono num", num: true },
  { id: "prov", label: "Provider", w: 194, sort: "provider" },
  { id: "task", label: "Task", w: 70, sort: "task", cls: "mono dim" },
  { id: "msg", label: "Message / EventData", w: 0, cls: "msg", flex: true }, // before the columns that rarely change, so it is on screen in every view
  { id: "comp", label: "Computer", w: 146, sort: "computer", cls: "dim" },
  { id: "chan", label: "Channel", w: 150, cls: "dim" },
  { id: "user", label: "User", w: 160, sort: "user", cls: "mono dim" },
  { id: "rec", label: "Record ID", w: 88, sort: "record", cls: "mono dim num", num: true }
];
const DEFAULT_COLS = { pin: true, src: true, time: true, level: true, id: true, prov: true, task: false, comp: true, chan: false, user: false, rec: true, msg: true };

const S = {
  info: null,
  logs: new Map(),      // id -> log json
  colorOf: new Map(),   // id -> palette index
  nextColor: 0,
  tabs: [],
  active: null,
  pending: [],          // client-side uploads in flight
  tz: pref.get("tz", "local"),
  cols: Object.assign({}, DEFAULT_COLS, pref.get("cols", {})),
  widths: pref.get("widths", {}),
  pages: new Map(), inflight: new Set(),
  qid: "", matched: 0, qseq: 0,
  sel: -1, selKey: "",
  drawer: { open: false, tab: uiPref.get("drawerTab", "general"), ev: null },
  polling: false,
  template: "", rowWidth: 0,
  pins: new Set()       // bookmarked events, "log:seq" (this session only)
};

/* ------------------------------------------------------------------ utils */
const nf = n => (n ?? 0).toLocaleString();
function fmtBytes(b) { if (!b) return "—"; const u = ["B", "KB", "MB", "GB"]; let i = 0; while (b >= 1024 && i < 3) { b /= 1024; i++; } return (i ? b.toFixed(b >= 10 ? 1 : 2) : b) + " " + u[i]; }
const pad = (n, w = 2) => String(n).padStart(w, "0");
function fmtTime(ms, tstr, full) {
  if (!ms && !tstr) return "";
  if (S.tz === "utc") {
    if (!tstr) tstr = new Date(ms).toISOString();
    const s = tstr.replace("T", " ").replace("Z", "");
    return full ? s + " UTC" : s.slice(0, 23);
  }
  const d = new Date(ms);
  const base = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  let frac = pad(d.getMilliseconds(), 3);
  if (full && tstr) { const m = tstr.match(/\.(\d+)/); if (m) frac = m[1]; }
  return base + "." + frac;
}
function fmtShort(ms, span) {
  const d = new Date(ms);
  const utc = S.tz === "utc";
  const Y = utc ? d.getUTCFullYear() : d.getFullYear(), M = (utc ? d.getUTCMonth() : d.getMonth()) + 1, D = utc ? d.getUTCDate() : d.getDate();
  const h = utc ? d.getUTCHours() : d.getHours(), m = utc ? d.getUTCMinutes() : d.getMinutes(), s = utc ? d.getUTCSeconds() : d.getSeconds();
  if (span < 36e5 * 6) return `${pad(h)}:${pad(m)}:${pad(s)}`;
  if (span < 864e5 * 3) return `${pad(M)}-${pad(D)} ${pad(h)}:${pad(m)}`;
  if (span < 864e5 * 400) return `${Y}-${pad(M)}-${pad(D)}`;
  return `${Y}-${pad(M)}`;
}
function fmtDur(ms) {
  if (ms < 1000) return Math.round(ms) + " ms";
  const s = ms / 1000; if (s < 90) return s.toFixed(1) + " s";
  const m = s / 60; if (m < 90) return m.toFixed(1) + " min";
  const h = m / 60; if (h < 48) return h.toFixed(1) + " h";
  return (h / 24).toFixed(1) + " days";
}
function toInput(ms) { // datetime-local value in the current tz
  if (!ms) return "";
  const d = new Date(ms);
  if (S.tz === "utc") return d.toISOString().slice(0, 19);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}
function fromInput(v) {
  if (!v) return 0;
  const t = S.tz === "utc" ? Date.parse(v + (v.length === 16 ? ":00" : "") + "Z") : new Date(v).getTime();
  return isNaN(t) ? 0 : t;
}
function debounce(fn, ms) { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; }
const colorVar = id => `var(--color-source-${((S.colorOf.get(id) ?? 0) % 8) + 1})`;
function logName(id) { const l = S.logs.get(id); return l ? l.name : "Log " + id; }
function baseName(n) { return String(n).replace(/\.(evtx|zip)$/i, ""); }

async function api(path, opts = {}) {
  const headers = Object.assign({ "X-Session-Key": TOKEN }, opts.headers || {});
  let body = opts.body;
  if (body !== undefined && !(body instanceof Blob) && typeof body === "object") { body = JSON.stringify(body); headers["Content-Type"] = "application/json"; }
  let r;
  try { r = await fetch(path, { method: opts.method || (body !== undefined ? "POST" : "GET"), headers, body }); }
  catch (e) { serverGone(); throw new Error("The local server is not reachable."); }
  const ct = r.headers.get("content-type") || "";
  const data = ct.includes("json") ? await r.json() : await r.text();
  if (!r.ok) throw new Error((data && data.error) || data || r.statusText);
  return data;
}
// The EXE streams downloads straight to disk; the browser edition builds the
// file in memory and saves it through a blob: link.
async function download(url) {
  const a = document.createElement("a");
  let blobUrl = "";
  if (WEB) {
    const r = await fetch(url, { headers: { "X-Session-Key": TOKEN } });
    if (!r.ok) { let m = r.statusText; try { m = (await r.json()).error || m; } catch {} throw new Error(m); }
    const m = /filename="?([^";]+)"?/i.exec(r.headers.get("content-disposition") || "");
    blobUrl = URL.createObjectURL(await r.blob());
    a.href = blobUrl; a.download = m ? m[1] : "export";
  } else { a.href = url; a.download = ""; }
  document.body.appendChild(a); a.click(); a.remove();
  if (blobUrl) setTimeout(() => URL.revokeObjectURL(blobUrl), 60000);
}
let goneShown = false;
function serverGone() {
  if (goneShown) return; goneShown = true;
  closeModal(); hidePopover();
  const d = document.createElement("div"); d.className = "fatal";
  d.innerHTML = WEB
    ? stateHTML({ icon: "stopped", title: "EVTX Log Viewer has stopped",
        text: "The viewer stopped unexpectedly, possibly because the browser ran out of memory. Reload this page to start again, then add your logs again." })
    : stateHTML({ icon: "stopped", title: "EVTX Log Viewer has stopped",
    text: "It was shut down, or this tab was closed long enough for it to exit. Reloading this page cannot bring it back: double-click <b>EVTX_Log_Viewer.exe</b> to start a new session — it opens in a new tab — and close this one.", textHTML: true,
    actions: [{ label: "Close this tab", act: "close-window", kind: "primary" }] });
  document.body.appendChild(d);
}

/* ------------------------------------------------------------------ text search terms (for highlight) */
function searchTerms(text) {
  const out = []; let cur = "", q = false;
  const flush = () => {
    let t = cur; cur = ""; if (!t) return;
    if (t.startsWith("-") && t.length > 1) return;
    const i = t.indexOf(":");
    if (i > 0) { const f = t.slice(0, i).toLowerCase(); if (["id", "provider", "computer", "channel", "user", "data", "msg", "message", "level", "task", "record"].includes(f)) { if (!["data", "msg", "message"].includes(f)) return; t = t.slice(i + 1); } }
    t = t.replace(/"/g, "").toLowerCase(); if (t) out.push(t);
  };
  for (const ch of text) { if (ch === '"') q = !q; else if (/\s/.test(ch) && !q) flush(); else cur += ch; }
  flush();
  return out.sort((a, b) => b.length - a.length);
}
// multi-line EventData values (privilege lists, access masks) arrive indented with tabs
function tidy(v) { v = String(v ?? ""); return v.includes("\n") ? v.split(/\r?\n/).map(l => l.trim()).filter(Boolean).join("\n") : v; }
function hl(raw, terms) {
  raw = String(raw ?? "");
  if (!terms.length || !raw) return esc(raw);
  const low = raw.toLowerCase(), marks = [];
  for (const t of terms) { let i = 0; while ((i = low.indexOf(t, i)) !== -1) { marks.push([i, i + t.length]); i += t.length; } }
  if (!marks.length) return esc(raw);
  marks.sort((a, b) => a[0] - b[0]);
  let out = "", pos = 0;
  for (const [a, b] of marks) { if (a < pos) continue; out += esc(raw.slice(pos, a)) + "<mark>" + esc(raw.slice(a, b)) + "</mark>"; pos = b; }
  return out + esc(raw.slice(pos));
}

/* ------------------------------------------------------------------ tabs */
const emptyFilters = () => ({ text: "", ids: "", prov: "", comp: "", chan: "", user: "", levels: [], audit: "", from: 0, to: 0, pinned: false });
function tabFor(key) { return S.tabs.find(t => t.key === key); }
function cur() { return tabFor(S.active); }
function ensureLogTab(id) {
  const key = "L" + id;
  let t = tabFor(key);
  if (!t) {
    t = { key, type: "log", logId: id, f: emptyFilters(), sort: uiPref.get("sort", "time"), desc: uiPref.get("desc", false), scroll: 0, res: null };
    // insert log tabs before the merged tab
    const mi = S.tabs.findIndex(x => x.type === "merged");
    if (mi >= 0) S.tabs.splice(mi, 0, t); else S.tabs.push(t);
  }
  if (!S.colorOf.has(id)) S.colorOf.set(id, S.nextColor++);
  return t;
}
function tabLogs(t) { return t.type === "log" ? [t.logId] : t.logs.filter(id => S.logs.has(id)); }
function tabTitle(t) {
  if (t.type === "merged") { const n = tabLogs(t).length; return t.name || `Merged · ${n} log${n === 1 ? "" : "s"}`; }
  return logName(t.logId);
}

function renderTabs() {
  const el = $("tabs");
  const html = [];
  for (const p of S.pending) {
    html.push(`<div class="tab" style="--c:var(--color-text-tertiary)" aria-busy="true" title="Uploading ${esc(p.name)}"><span class="dot"></span><span class="name">${esc(p.name)}</span><span class="count">${Math.round(p.pct * 100)}%</span><div class="bar"><i style="width:${p.pct * 100}%"></i></div></div>`);
  }
  S.tabs.forEach((t, i) => {
    const on = t.key === S.active ? " on" : "";
    if (t.type === "merged") {
      const ids = tabLogs(t);
      const total = ids.reduce((a, id) => a + (S.logs.get(id)?.count || 0), 0);
      html.push(`<div class="tab merged${on}" id="tab-${t.key}" data-key="${t.key}" role="tab" aria-selected="${!!on}" aria-controls="work" tabindex="${on ? 0 : -1}" title="${esc(ids.map(logName).join("\n"))}"><span class="dot"></span><span class="name">${esc(tabTitle(t))}</span><span class="count">${nf(total)}</span><button class="x" data-close="${t.key}" tabindex="-1" aria-label="Close merged view" title="Close merged view"><svg class="ic" aria-hidden="true"><use href="#i-x"/></svg></button></div>`);
      return;
    }
    const l = S.logs.get(t.logId) || {};
    const busy = l.status === "parsing" || l.status === "queued";
    const err = l.status === "error";
    const cnt = busy ? Math.round((l.progress || 0) * 100) + "%" : err ? "error" : nf(l.count);
    html.push(`<div class="tab${on}${err ? " err" : ""}" id="tab-${t.key}" data-key="${t.key}" role="tab" aria-selected="${!!on}" aria-controls="work" tabindex="${on ? 0 : -1}" style="--c:${colorVar(t.logId)}" title="${esc(l.source || "")}${i < 9 ? "  (Alt+" + (i + 1) + ")" : ""}">
      <span class="dot"></span><span class="name" data-rename="${t.logId}">${esc(l.name || "…")}</span><span class="count">${cnt}</span>
      <button class="x" data-close="${t.key}" tabindex="-1" aria-label="Close ${esc(l.name || "log")}" title="Close this log (frees memory) · Delete"><svg class="ic" aria-hidden="true"><use href="#i-x"/></svg></button>
      ${busy ? `<div class="bar"><i style="width:${(l.progress || 0) * 100}%"></i></div>` : ""}</div>`);
  });
  el.innerHTML = html.join("");
  if (S.active) $("work").setAttribute("aria-labelledby", "tab-" + S.active); else $("work").removeAttribute("aria-labelledby");
  const hasLogs = S.tabs.length > 0 || S.pending.length > 0;
  $("empty").classList.toggle("hidden", hasLogs);
  $("btnAdd").classList.toggle("hidden", !hasLogs);
  $("btnReset").classList.toggle("hidden", !hasLogs);
  $("tabbar").classList.toggle("hidden", !hasLogs);
  $("work").classList.toggle("hidden", !hasLogs);
  $("btnMerge").disabled = [...S.logs.values()].length < 1;
  const on = el.querySelector(".tab.on");
  if (on && !renderTabs.noScroll) { // keep the active tab visible without scrolling the page itself
    const l = on.offsetLeft - el.offsetLeft, r = l + on.offsetWidth;
    if (l < el.scrollLeft) el.scrollLeft = l - 8; else if (r > el.scrollLeft + el.clientWidth) el.scrollLeft = r - el.clientWidth + 8;
  }
}

$("tabs").addEventListener("click", e => {
  const x = e.target.closest("[data-close]");
  if (x) { e.stopPropagation(); closeTab(x.dataset.close); return; }
  const t = e.target.closest(".tab[data-key]"); if (t) activate(t.dataset.key);
});
$("tabs").addEventListener("dblclick", e => {
  const n = e.target.closest("[data-rename]"); if (!n) return;
  const id = +n.dataset.rename, l = S.logs.get(id); if (!l) return;
  n.innerHTML = `<input value="${esc(l.name)}">`;
  const inp = n.querySelector("input"); inp.focus(); inp.select();
  const done = async ok => {
    const v = inp.value.trim();
    if (ok && v && v !== l.name) { l.name = v; try { await api(`/api/rename?id=${id}&name=${encodeURIComponent(v)}`, { method: "POST" }); } catch {} }
    renderTabs(); renderSide();
  };
  inp.addEventListener("keydown", ev => { if (ev.key === "Enter") done(true); if (ev.key === "Escape") done(false); ev.stopPropagation(); });
  inp.addEventListener("blur", () => done(true));
});
$("tabs").addEventListener("keydown", e => {
  const tab = e.target.closest(".tab[data-key]"); if (!tab) return;
  const all = [...$("tabs").querySelectorAll(".tab[data-key]")];
  const i = all.indexOf(tab);
  const go = j => { const t = all[(j + all.length) % all.length]; if (t) { activate(t.dataset.key); $("tab-" + t.dataset.key)?.focus(); } };
  if (e.key === "ArrowRight") { e.preventDefault(); go(i + 1); }
  else if (e.key === "ArrowLeft") { e.preventDefault(); go(i - 1); }
  else if (e.key === "Home") { e.preventDefault(); go(0); }
  else if (e.key === "End") { e.preventDefault(); go(all.length - 1); }
  else if (e.key === "Enter" || e.key === " ") { e.preventDefault(); activate(tab.dataset.key); }
  else if (e.key === "Delete") { e.preventDefault(); closeTab(tab.dataset.key); }
});

function saveTabState() {
  const t = cur(); if (!t) return;
  t.scroll = $("gridBody").scrollTop;
  t.sel = S.sel; t.selKey = S.selKey;
}
function activate(key, opts = {}) {
  if (S.active === key && !opts.force) return;
  saveTabState();
  S.active = key;
  const t = cur();
  closeDrawer(true);
  writeFilterInputs(t.f);
  S.sel = t.sel ?? -1; S.selKey = t.selKey || "";
  renderTabs(); renderSide(); buildHeader();
  runQuery({ restoreScroll: t.scroll || 0, focus: opts.focus });
}
async function closeTab(key) {
  const t = tabFor(key); if (!t) return;
  const idx = S.tabs.indexOf(t);
  S.tabs.splice(idx, 1);
  if (t.type === "log") {
    const name = logName(t.logId);
    S.logs.delete(t.logId); dropPinsOf(t.logId);
    for (const m of S.tabs) if (m.type === "merged") m.logs = m.logs.filter(id => id !== t.logId);
    const m = S.tabs.find(x => x.type === "merged"); if (m && m.logs.length === 0) S.tabs.splice(S.tabs.indexOf(m), 1);
    api(`/api/remove?id=${t.logId}`, { method: "POST" }).catch(() => {});
    toast(`Closed ${name}`, "", 2200);
  }
  if (S.active === key) {
    const next = S.tabs[Math.min(idx, S.tabs.length - 1)];
    S.active = null;
    if (next) activate(next.key, { force: true }); else { closeDrawer(true); renderTabs(); }
  } else { renderTabs(); if (cur()?.type === "merged") { renderSide(); runQuery(); } }
}

/* ------------------------------------------------------------------ logs polling */
async function refreshLogs() {
  let list;
  try { list = await api("/api/logs"); } catch { return; }
  const seen = new Set();
  let becameReady = [];
  for (const l of list) {
    seen.add(l.id);
    const prev = S.logs.get(l.id);
    if (prev && prev.status !== "ready" && l.status === "ready") becameReady.push(l.id);
    if (prev && prev.status !== "error" && l.status === "error") toast(`${l.name}: ${l.error}`, "err", 7000);
    if (!prev && l.status === "ready") becameReady.push(l.id);
    // keep client-side rename
    S.logs.set(l.id, l);
    ensureLogTab(l.id);
  }
  for (const id of [...S.logs.keys()]) if (!seen.has(id)) S.logs.delete(id);
  S.tabs = S.tabs.filter(t => t.type === "merged" || S.logs.has(t.logId));
  if (!S.active && S.tabs.length) { S.active = S.tabs[0].key; writeFilterInputs(cur().f); buildHeader(); }
  renderTabs.noScroll = true; renderTabs(); renderTabs.noScroll = false;
  const t = cur();
  if (t) {
    const ids = tabLogs(t);
    if (becameReady.some(id => ids.includes(id))) { renderSide(); buildHeader(); runQuery({ keepScroll: true }); }
    else if (ids.some(id => { const s = S.logs.get(id)?.status; return s === "parsing" || s === "queued"; })) renderParsing();
  }
  const busy = list.some(l => l.status === "parsing" || l.status === "queued");
  if (busy) setTimeout(refreshLogs, 450); else S.polling = false;
  if (becameReady.length) {
    const r = becameReady.map(id => S.logs.get(id)).filter(Boolean);
    r.forEach(l => setStatus(`Loaded ${l.name} · ${nf(l.count)} events in ${fmtDur(l.parseMs)} · ${l.parser}`));
  }
}
function startPolling() { if (!S.polling) { S.polling = true; refreshLogs(); } }

function renderParsing() {
  const t = cur(); const el = $("parsing");
  if (!t) { el.classList.add("hidden"); return; }
  const ids = tabLogs(t);
  const busy = ids.map(id => S.logs.get(id)).filter(l => l && (l.status === "parsing" || l.status === "queued"));
  const errs = ids.map(id => S.logs.get(id)).filter(l => l && l.status === "error");
  if (t.type === "log" && errs.length) {
    const l = errs[0];
    el.innerHTML = stateHTML({ error: true, title: `Couldn't read ${l.name}`,
      text: l.error === "cancelled" ? "Loading was cancelled." : "The file could not be parsed. It may be damaged, still locked by Windows, or not a Windows event log (.evtx).",
      details: l.error, actions: [{ label: "Close tab", act: "close-tab:" + t.key, kind: "primary" }] });
    el.classList.remove("hidden"); return;
  }
  if (t.type === "log" && busy.length) {
    const l = busy[0];
    const p = l.progress || 0;
    el.innerHTML = stateHTML({ icon: "log", title: `${l.status === "queued" ? "Waiting to load" : "Loading"} ${l.name}`,
      text: (l.kind === "channel" ? "Reading the live channel through the Windows Event Log API" : fmtBytes(l.size) + " · decoding records") + (l.messages ? " and resolving messages" : "") + "…",
      progress: p, actions: [{ label: "Cancel", act: "close-tab:" + t.key }] });
    el.classList.remove("hidden"); return;
  }
  el.classList.add("hidden");
}

/* ------------------------------------------------------------------ start-page figure
   figure.js calls this with its drawing. It is decoration: the page works the same without it. */
window.hairline = fig => {
  const stage = $("emptyFig"); if (!stage || !window.HL) return;
  HL.inject(document);
  stage.setAttribute("data-hairline", fig.name);
  fig.mount({ stage, svg: HL.mk("svg", { viewBox: "0 0 400 320" }, stage), read: {} }, fig.range[1]);
};

/* ------------------------------------------------------------------ state component
   One pattern for empty / error / progress states. Buttons carry data-sact;
   a single delegated listener runs them (no inline handlers). */
const STATE_ICONS = {
  empty: '<svg viewBox="0 0 48 48" aria-hidden="true"><circle cx="21" cy="21" r="12" fill="none" stroke="currentColor" stroke-width="2.5"/><path d="M30 30l9 9" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"/></svg>',
  error: '<svg viewBox="0 0 48 48" aria-hidden="true"><circle cx="24" cy="24" r="17" fill="none" stroke="currentColor" stroke-width="2.5"/><path d="M24 15v11" stroke="currentColor" stroke-width="2.8" stroke-linecap="round"/><circle cx="24" cy="32.5" r="1.8" fill="currentColor"/></svg>',
  log: '<svg viewBox="0 0 48 48" aria-hidden="true"><rect x="8" y="10" width="32" height="28" rx="6" fill="none" stroke="currentColor" stroke-width="2.5"/><path d="M15 19h12M15 25h18M15 31h9" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"/></svg>',
  stopped: '<svg viewBox="0 0 48 48" aria-hidden="true"><path d="M24 8v14M15.5 13.5a15 15 0 1 0 17 0" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"/></svg>'
};
function stateHTML(o) {
  const acts = (o.actions || []).map(a => `<button class="btn ${a.kind || "secondary"}" data-sact="${esc(a.act)}">${esc(a.label)}</button>`).join("");
  return `<div class="state${o.error ? " is-error" : ""}" role="${o.error ? "alert" : "status"}">
    ${o.icon === false ? "" : `<div class="state-icon">${STATE_ICONS[o.icon || (o.error ? "error" : "empty")]}</div>`}
    ${o.extra || ""}<h2>${esc(o.title)}</h2>${o.text ? `<p>${o.textHTML ? o.text : esc(o.text)}</p>` : ""}
    ${o.progress !== undefined ? `<div class="ptrack${o.progress > 0 ? "" : " indet"}" role="progressbar" aria-valuemin="0" aria-valuemax="100" ${o.progress > 0 ? `aria-valuenow="${Math.round(o.progress * 100)}"` : ""} aria-label="${esc(o.title)}"><i style="width:${o.progress * 100}%"></i></div><p class="hint mt-2">${o.progress > 0 ? Math.round(o.progress * 100) + "%" : "Starting…"}</p>` : ""}
    ${acts ? `<div class="actions">${acts}</div>` : ""}
    ${o.details ? `<details><summary>Technical details</summary><pre>${esc(o.details)}</pre></details>` : ""}</div>`;
}
document.addEventListener("click", e => {
  const b = e.target.closest("[data-sact]"); if (!b) return;
  const [act, arg] = b.dataset.sact.split(":");
  if (act === "close-tab") closeTab(arg);
  else if (act === "reset-filters") clearFilters();
  else if (act === "retry-query") runQuery({ keepScroll: true });
  else if (act === "reload") location.reload();
  else if (act === "close-window") {
    window.close(); // allowed only for tabs a script opened; otherwise explain
    setTimeout(() => { if (!window.closed) toast("Your browser doesn't let pages close their own tab — press Ctrl+W to close it.", "", 6000); }, 300);
  }
  else if (act === "open-merge") openMerge();
  else if (act === "reset-level") { setFilter({ levels: [], audit: "" }); renderSide(); }
  else if (act === "add-files") pickFiles();
});

/* ------------------------------------------------------------------ adding logs */
function openOpts() { return { parser: $("optParser").value, messages: $("optMessages").checked ? "1" : "0" }; }
function pickFiles() { $("filePick").value = ""; $("filePick").click(); }
$("filePick").addEventListener("change", e => addFiles([...e.target.files]));

async function addFiles(files) {
  files = files.filter(f => /\.(evtx|zip)$/i.test(f.name) || f.type === "");
  if (!files.length) { toast("Only .evtx files or .zip archives can be added", "err"); return; }
  const items = files.map(f => ({ file: f, name: f.name, pct: 0 }));
  S.pending.push(...items); renderTabs();
  let firstNew = null;
  for (const it of items) {
    try {
      const ids = await upload(it);
      ids.forEach(id => { ensureLogTab(id); if (!firstNew) firstNew = "L" + id; });
    } catch (e) { toast(`${it.name}: ${e.message}`, "err", 7000); }
    S.pending.splice(S.pending.indexOf(it), 1);
    await refreshLogsOnce();
    if (firstNew && (!S.active || items.indexOf(it) === 0)) { activate(firstNew, { force: true }); }
  }
  startPolling();
}
async function refreshLogsOnce() { S.polling = true; await refreshLogs(); }
function upload(it) {
  return new Promise((resolve, reject) => {
    const o = openOpts();
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/upload?name=${encodeURIComponent(it.name)}&parser=${o.parser}&messages=${o.messages}`);
    xhr.setRequestHeader("X-Session-Key", TOKEN);
    xhr.upload.onprogress = e => { if (e.lengthComputable) { it.pct = e.loaded / e.total; renderTabs.noScroll = true; renderTabs(); renderTabs.noScroll = false; } };
    xhr.onload = () => {
      let d = {}; try { d = JSON.parse(xhr.responseText); } catch {}
      if (xhr.status >= 200 && xhr.status < 300) resolve(d.ids || []); else reject(new Error(d.error || xhr.statusText || "upload failed"));
    };
    xhr.onerror = () => reject(new Error("upload interrupted — is the EXE still running?"));
    xhr.send(it.file);
  });
}

// window-wide drag & drop
let dragDepth = 0;
window.addEventListener("dragenter", e => { if ([...e.dataTransfer.types].includes("Files")) { dragDepth++; $("dropzone").classList.remove("hidden"); } });
window.addEventListener("dragleave", () => { dragDepth = Math.max(0, dragDepth - 1); if (!dragDepth) $("dropzone").classList.add("hidden"); });
window.addEventListener("dragover", e => e.preventDefault());
window.addEventListener("drop", e => {
  e.preventDefault(); dragDepth = 0; $("dropzone").classList.add("hidden");
  const files = [...(e.dataTransfer?.files || [])]; if (files.length) addFiles(files);
});

/* ------------------------------------------------------------------ filters */
const FIELDS = [["fText", "text"], ["fIds", "ids"], ["fProv", "prov"], ["fComp", "comp"], ["fChan", "chan"], ["fUser", "user"]];
function writeFilterInputs(f) {
  for (const [id, k] of FIELDS) $(id).value = f[k] || "";
  updateFilterChrome();
}
function updateFilterChrome() {
  const t = cur(); if (!t) return;
  const f = t.f;
  for (const [id, k] of FIELDS) if (id !== "fText") $(id).classList.toggle("active", !!f[k]);
  const active = !!(f.text || f.ids || f.prov || f.comp || f.chan || f.user || f.levels.length || f.audit || f.from || f.to || f.pinned);
  // compact filter bar: count the active filters hidden behind "More filters"
  const hidden = ["prov", "comp", "chan", "user"].filter(k => f[k]).length;
  $("fMoreBadge").textContent = hidden || ""; $("fMoreBadge").classList.toggle("hidden", !hidden);
  $("fMore").classList.toggle("active", !!hidden);
  renderPinChip();
  $("fClear").classList.toggle("on", active); $("fClear").disabled = !active;
  $("fTextClear").classList.toggle("hidden", !f.text);
  const tl = $("fTime");
  tl.classList.toggle("active", !!(f.from || f.to));
  tl.setAttribute("aria-label", f.from || f.to ? "Time range (set)" : "Time range");
  $("fTimeLbl").textContent = (f.from || f.to) ? `${f.from ? fmtTime(f.from).slice(0, 19) : "…"} → ${f.to ? fmtTime(f.to).slice(0, 19) : "…"}` : "Any time";
}
const onFilterInput = debounce(() => { const t = cur(); if (!t) return; for (const [id, k] of FIELDS) t.f[k] = $(id).value; updateFilterChrome(); runQuery(); }, 200);
for (const [id] of FIELDS) {
  $(id).addEventListener("input", onFilterInput);
  $(id).addEventListener("keydown", e => {
    if (e.key === "Enter") { const t = cur(); for (const [i, k] of FIELDS) t.f[k] = $(i).value; runQuery(); }
    if (e.key === "Escape") { e.target.blur(); }
  });
}
function clearFilters() {
  const t = cur(); if (!t) return;
  t.f = emptyFilters(); writeFilterInputs(t.f); renderSide(); runQuery();
}
$("fClear").onclick = clearFilters;
$("fTextClear").onclick = () => { const t = cur(); if (!t) return; $("fText").value = ""; t.f.text = ""; updateFilterChrome(); runQuery(); $("fText").focus(); };
/* ---- compact filter bar: when the filters would wrap onto a second row,
   Provider / Computer / Channel / User fold behind "More filters" (with an
   active-filter badge) so the grid keeps its height. Measured on the bar
   itself, so the side pane and the drawer are taken into account. */
let advOpen = uiPref.get("advOpen", false);
function layoutFilters() {
  const bar = $("filters"); if (!bar.clientWidth) return;
  // measure the full single-row layout; fold only if it would wrap
  bar.classList.remove("compact", "tight", "adv-open");
  const first = $("btnSide"), last = $("fClear");
  const wraps = () => last.offsetTop > first.offsetTop + 4;
  const compact = wraps();
  bar.classList.toggle("compact", compact);
  bar.classList.toggle("tight", compact && wraps()); // still too narrow (details open): buttons keep their icon only
  bar.classList.toggle("adv-open", compact && advOpen);
  $("fMore").setAttribute("aria-expanded", String(compact && advOpen));
  if (cur()) requestAnimationFrame(() => renderRows()); // grid height may have changed
}
$("fMore").onclick = () => { advOpen = !advOpen; uiPref.set("advOpen", advOpen); layoutFilters(); if (advOpen) $("fProv").focus(); requestAnimationFrame(() => { buildHeader(); renderRows(); }); };
let filtersW = 0; // react to width changes only (folding changes the height)
if (window.ResizeObserver) new ResizeObserver(() => { const w = $("filters").clientWidth; if (w !== filtersW) { filtersW = w; layoutFilters(); } }).observe($("filters"));

/* ---- filter presets: built-in investigations + the user's own (saved in prefs) */
const BUILTIN_PRESETS = [
  { name: "Logon failures", note: "Security 4625", f: { ids: "4625" } },
  { name: "Successful logons", note: "Security 4624", f: { ids: "4624" } },
  { name: "Special-privilege logons", note: "Security 4672", f: { ids: "4672" } },
  { name: "Account lockouts", note: "Security 4740", f: { ids: "4740" } },
  { name: "Audit log cleared", note: "1102, 104", f: { ids: "1102, 104" } },
  { name: "New service installed", note: "7045, 4697", f: { ids: "7045, 4697" } },
  { name: "Service crashes", note: "7031, 7034", f: { ids: "7031, 7034" } },
  { name: "Scheduled task created", note: "4698, 106", f: { ids: "4698, 106" } },
  { name: "Unexpected shutdowns", note: "41, 6008", f: { ids: "41, 6008" } },
  { name: "PowerShell script block", note: "4104", f: { ids: "4104" } },
  { name: "Sysmon process create", note: "Sysmon 1", f: { ids: "1", prov: "Sysmon" } },
  { name: "Errors & critical", note: "levels", f: { levels: [1, 2] } }
];
const userPresets = () => { const v = pref.get("presets", []); return Array.isArray(v) ? v : []; };
// A preset replaces the filters but keeps the current time range and bookmark filter.
function applyPreset(pf, name) {
  const t = cur(); if (!t) return;
  t.f = Object.assign(emptyFilters(), pf, { from: t.f.from, to: t.f.to, pinned: t.f.pinned });
  writeFilterInputs(t.f); renderSide(); runQuery();
  toast(`Preset applied: ${name}`, "ok", 2200);
}
function presetLabel(pf) {
  const parts = [];
  if (pf.ids) parts.push("ID " + pf.ids); if (pf.text) parts.push(`"${pf.text}"`);
  if (pf.prov) parts.push(pf.prov); if (pf.comp) parts.push(pf.comp); if (pf.chan) parts.push(pf.chan); if (pf.user) parts.push(pf.user);
  if (pf.levels?.length) parts.push(pf.levels.map(l => LEVELS[l]?.n).join("/")); if (pf.audit) parts.push("audit " + pf.audit);
  return parts.join(" · ") || "no filters";
}
$("btnPresets").onclick = () => {
  const t = cur(); if (!t) return;
  const mine = userPresets();
  const p = showPopover($("btnPresets"), `<div class="mhead">Investigations</div>` +
    BUILTIN_PRESETS.map((x, i) => `<button class="mi" data-bp="${i}">${esc(x.name)}<small>${esc(x.note)}</small></button>`).join("") +
    `<div class="msep"></div><div class="mhead">Your presets</div>` +
    (mine.length ? mine.map((x, i) => `<div class="mi-row"><button class="mi" data-up="${i}" title="${esc(presetLabel(x.f))}">${esc(x.name)}<small>${esc(presetLabel(x.f).slice(0, 40))}</small></button><button class="mini" data-del="${i}" aria-label="Delete preset ${esc(x.name)}" title="Delete"><svg class="ic" aria-hidden="true"><use href="#i-x"/></svg></button></div>`).join("")
      : `<div class="mi-empty">None yet — set up filters, then save them here.</div>`) +
    `<div class="msep"></div><button class="mi" id="presetSave"><svg class="ic" aria-hidden="true"><use href="#i-plus"/></svg>Save current filters as preset…</button>
    <div class="mi-empty">Presets keep the current time range.</div>`, "menu presets");
  p.querySelectorAll("[data-bp]").forEach(b => b.onclick = () => { hidePopover(); const x = BUILTIN_PRESETS[+b.dataset.bp]; applyPreset(x.f, x.name); });
  p.querySelectorAll("[data-up]").forEach(b => b.onclick = () => { hidePopover(); const x = mine[+b.dataset.up]; applyPreset(x.f, x.name); });
  p.querySelectorAll("[data-del]").forEach(b => b.onclick = () => { const x = mine[+b.dataset.del]; pref.set("presets", mine.filter((_, i) => i !== +b.dataset.del)); hidePopover(); toast(`Deleted preset ${x.name}`); });
  $("presetSave").onclick = () => {
    hidePopover();
    const { text, ids, prov, comp, chan, user, levels, audit } = t.f;
    const pf = { text, ids, prov, comp, chan, user, levels: [...levels], audit };
    if (presetLabel(pf) === "no filters") { toast("Set at least one filter first (time range and bookmarks are not saved in presets)"); return; }
    modal(`<h2>Save filters as a preset</h2><p class="sub">${esc(presetLabel(pf))}</p>
      <div class="frm"><label for="presetName">Name</label><input class="input" id="presetName" maxlength="40" autocomplete="off" value=""></div>
      <div class="foot"><button class="btn ghost" data-close>Cancel</button><button class="btn primary" id="presetOk">Save preset</button></div>`);
    const go = () => {
      const name = $("presetName").value.trim(); if (!name) { $("presetName").focus(); return; }
      const list = userPresets().filter(x => x.name !== name); list.unshift({ name, f: pf });
      pref.set("presets", list.slice(0, 30)); closeModal(); toast(`Saved preset ${name}`, "ok");
    };
    $("presetOk").onclick = go; $("presetName").addEventListener("keydown", e => { if (e.key === "Enter") go(); });
    setTimeout(() => $("presetName").focus(), 30);
  };
};

/* ---- bookmarks: star events in any tab, then show "Bookmarked only" to
   assemble an incident timeline (works in the merged view across logs). */
const pinKey = r => r.l + ":" + r.s;
function togglePin(key, label) {
  const on = !S.pins.has(key);
  if (on) S.pins.add(key); else S.pins.delete(key);
  renderRows(); renderPinChip();
  if (S.drawer.open && S.drawer.ev && S.drawer.ev.log + ":" + S.drawer.ev.seq === key) renderDrawer();
  const t = cur(); if (t?.f.pinned) runQuery({ keepScroll: true });
  toast(on ? `Bookmarked ${label || "event"} · ${S.pins.size} bookmarked` : `Removed bookmark · ${S.pins.size} left`, on ? "ok" : "", 1800);
}
function tabPins(t) { const ids = new Set(tabLogs(t).map(String)); return [...S.pins].filter(k => ids.has(k.split(":")[0])); }
function renderPinChip() {
  const t = cur(), b = $("btnPinned"); if (!t || !b) return;
  const n = tabPins(t).length;
  b.classList.toggle("hidden", !n && !t.f.pinned);
  b.classList.toggle("active", !!t.f.pinned);
  b.setAttribute("aria-pressed", String(!!t.f.pinned));
  $("pinCount").textContent = n;
  b.title = t.f.pinned ? "Showing bookmarked events only — click to show all (B bookmarks the selected event)" : "Show only bookmarked events in this view (B bookmarks the selected event)";
}
$("btnPinned").onclick = () => { const t = cur(); if (!t) return; t.f.pinned = !t.f.pinned; updateFilterChrome(); runQuery(); };
function dropPinsOf(logId) { for (const k of [...S.pins]) if (k.split(":")[0] === String(logId)) S.pins.delete(k); }

function setFilter(patch) {
  const t = cur(); if (!t) return;
  Object.assign(t.f, patch); writeFilterInputs(t.f); runQuery();
}
function toggleId(id, exclude) {
  const t = cur(); const parts = t.f.ids.split(/[,;\s]+/).filter(Boolean);
  const tok = (exclude ? "!" : "") + id;
  const i = parts.indexOf(tok);
  if (i >= 0) parts.splice(i, 1); else {
    const j = parts.indexOf(exclude ? String(id) : "!" + id); if (j >= 0) parts.splice(j, 1);
    parts.push(tok);
  }
  setFilter({ ids: parts.join(", ") });
}

/* ------------------------------------------------------------------ query */
function buildQuery(t) {
  const f = t.f;
  return {
    logs: tabLogs(t), text: f.text, eventIds: f.ids, levels: f.levels, audit: f.audit,
    provider: f.prov, computer: f.comp, channel: f.chan, user: f.user,
    from: f.from || 0, to: f.to || 0, sort: t.sort, desc: t.desc,
    ...(f.pinned ? { pins: tabPins(t), pinsOnly: true } : {})
  };
}
async function runQuery(opts = {}) {
  const t = cur(); if (!t) return;
  renderParsing();
  const seq = ++S.qseq;
  const q = buildQuery(t);
  let res;
  const fq = opts.focus ? `&focusLog=${opts.focus.log}&focusSeq=${opts.focus.seq}` : "";
  try { res = await api(`/api/query?limit=${PAGE * 2}${fq}`, { body: q }); }
  catch (e) {
    if (seq !== S.qseq) return;
    if (/Event ID/i.test(e.message)) { // inline validation for the field the user is typing in
      $("filterErr").textContent = e.message; $("filterErr").classList.remove("hidden");
      $("fIds").classList.add("bad"); $("fIds").setAttribute("aria-invalid", "true");
      return;
    }
    const empty = $("gridEmpty");
    empty.innerHTML = stateHTML({ error: true, title: "Couldn't load events", text: "The local viewer didn't answer the request. Try again; if this keeps happening, restart EVTX_Log_Viewer.exe.",
      details: e.message, actions: [{ label: "Retry", act: "retry-query", kind: "primary" }] });
    empty.classList.remove("hidden");
    return;
  }
  if (seq !== S.qseq || cur() !== t) return;
  $("filterErr").classList.add("hidden"); $("fIds").classList.remove("bad"); $("fIds").removeAttribute("aria-invalid");
  t.res = res;
  S.qid = res.qid; S.matched = res.matched;
  S.pages = new Map(); S.inflight = new Set();
  const off = res.offset || 0;
  for (let i = 0; i < res.rows.length; i += PAGE) S.pages.set((off + i) / PAGE, res.rows.slice(i, i + PAGE));
  const body = $("gridBody");
  computeTemplate();
  $("gridSpacer").style.height = S.matched * ROW_H + "px";
  if (opts.focus && res.focus >= 0) {
    S.sel = res.focus; S.selKey = opts.focus.log + ":" + opts.focus.seq;
    body.scrollTop = Math.max(0, res.focus * ROW_H - body.clientHeight / 2);
    renderRows(); openDrawer(res.focus);
  } else if (opts.restoreScroll !== undefined) {
    body.scrollTop = opts.restoreScroll;
  } else if (!opts.keepScroll) { body.scrollTop = 0; S.sel = -1; S.selKey = ""; }
  renderRows();
  renderCounts(); renderSide(); drawHist(); updateFilterChrome();
  const empty = $("gridEmpty");
  if (!res.matched && !(res.pending || []).length && res.total) {
    empty.innerHTML = stateHTML({ title: "No events match these filters", text: `Filtering by ${t.f.pinned ? "bookmarks" + (filterSummary(t.f) === "none" ? "" : " · ") : ""}${filterSummary(t.f) === "none" ? "" : filterSummary(t.f)}. ${tabLogs(t).length > 1 ? "These logs hold" : "This log holds"} ${nf(res.total)} events.`,
      actions: [{ label: "Reset filters", act: "reset-filters", kind: "primary" }] });
    empty.classList.remove("hidden");
  } else if (!res.total && !(res.pending || []).length && tabLogs(t).every(id => S.logs.get(id)?.status === "ready")) {
    empty.innerHTML = stateHTML({ icon: "log", title: "This log contains no events", text: "The file is a valid event log but has no records. Add another log to continue.", actions: [{ label: "Add files…", act: "add-files", kind: "primary" }] }); empty.classList.remove("hidden");
  } else empty.classList.add("hidden");
}

function renderCounts() {
  const t = cur(), r = t?.res;
  const cnt = $("fTextCount");
  if (r && t.f.text) { cnt.textContent = `${nf(r.matched)} match${r.matched === 1 ? "" : "es"}`; cnt.classList.remove("hidden"); } else cnt.classList.add("hidden");
  if (!r) { $("counts").innerHTML = ""; return; }
  const st = r.stats || { mlevels: [0, 0, 0, 0, 0, 0] };
  const e = (st.mlevels?.[1] || 0) + (st.mlevels?.[2] || 0), w = st.mlevels?.[3] || 0;
  const filtered = r.matched !== r.total;
  const pend = (r.pending || []).length;
  $("counts").innerHTML = `<span><b>${nf(r.matched)}</b> ${filtered ? "of " + nf(r.total) + " " : ""}events</span>
    ${e ? `<span class="pill text-error">${nf(e)} errors</span>` : ""}${w ? `<span class="pill text-warning">${nf(w)} warnings</span>` : ""}
    ${st.auditFail ? `<span class="pill text-audit-failure">${nf(st.auditFail)} audit failures</span>` : ""}
    ${t.type === "merged" ? `<span class="pill">${tabLogs(t).length} sources · ordered by timestamp</span>` : ""}
    ${pend ? `<span class="pill text-warning">${pend} still parsing</span>` : ""}`;
  $("sbRight").textContent = r.ms !== undefined ? `query ${r.ms.toFixed(1)} ms · ${WEB ? "in browser" : "127.0.0.1:" + (S.info?.port || "")}` : "";
}

/* ------------------------------------------------------------------ grid */
function visibleCols() {
  const t = cur();
  return COLS.filter(c => (c.mergedOnly ? t?.type === "merged" && S.cols.src !== false : S.cols[c.id] !== false) || c.flex);
}
function computeTemplate() {
  const cols = visibleCols();
  const body = $("gridBody");
  const avail = body.clientWidth || 1000;
  let fixed = 0;
  for (const c of cols) if (!c.flex) fixed += S.widths[c.id] || c.w;
  const flexW = Math.max(320, avail - fixed);
  S.template = cols.map(c => (c.flex ? flexW : (S.widths[c.id] || c.w)) + "px").join(" ");
  S.rowWidth = fixed + flexW;
  $("gridRows").style.width = S.rowWidth + "px";
}
function buildHeader() {
  computeTemplate();
  const t = cur(); const cols = visibleCols();
  const h = $("gridHead");
  h.innerHTML = `<div style="display:grid;grid-template-columns:${S.template};width:${S.rowWidth}px" id="hrow">` + cols.map(c => {
    const sorted = t && t.sort === c.sort;
    const arrow = sorted ? `<svg class="ic" aria-hidden="true"><use href="#i-${t.desc ? "down" : "up"}"/></svg>` : "";
    return `<div class="hc${c.sort ? " sortable" : ""}${sorted ? " sorted" : ""}${c.num ? " num" : ""}" role="columnheader" aria-sort="${sorted ? (t.desc ? "descending" : "ascending") : "none"}" data-sort="${c.sort || ""}" data-col="${c.id}" title="${c.sort ? "Sort by " + c.label : c.label}">${c.head || c.label}${arrow}${c.flex ? "" : `<span class="rz" data-rz="${c.id}"></span>`}</div>`;
  }).join("") + `</div>`;
  syncHeadScroll();
}
function syncHeadScroll() { const r = $("hrow"); if (r) r.style.transform = `translateX(${-$("gridBody").scrollLeft}px)`; }
$("gridHead").addEventListener("click", e => {
  if (e.target.closest(".rz")) return;
  const hc = e.target.closest(".hc.sortable"); if (!hc) return;
  const t = cur(); const s = hc.dataset.sort;
  if (t.sort === s) t.desc = !t.desc; else { t.sort = s; t.desc = false; }
  uiPref.set("sort", t.sort); uiPref.set("desc", t.desc);
  buildHeader(); runQuery();
});
$("gridHead").addEventListener("mousedown", e => {
  const rz = e.target.closest(".rz"); if (!rz) return;
  e.preventDefault();
  const id = rz.dataset.rz, col = COLS.find(c => c.id === id);
  const x0 = e.clientX, w0 = S.widths[id] || col.w;
  const mv = ev => { S.widths[id] = Math.max(50, w0 + ev.clientX - x0); buildHeader(); renderRows(); };
  const up = () => { window.removeEventListener("mousemove", mv); window.removeEventListener("mouseup", up); pref.set("widths", S.widths); };
  window.addEventListener("mousemove", mv); window.addEventListener("mouseup", up);
});

function getRow(i) { const p = S.pages.get(Math.floor(i / PAGE)); return p ? p[i % PAGE] : undefined; }
function ensurePages(first, last) {
  const p0 = Math.floor(first / PAGE), p1 = Math.floor(Math.max(first, last - 1) / PAGE);
  for (let p = p0; p <= p1 + 1; p++) {
    if (p * PAGE >= S.matched || S.pages.has(p) || S.inflight.has(p)) continue;
    S.inflight.add(p);
    const qid = S.qid;
    api(`/api/rows?qid=${qid}&offset=${p * PAGE}&limit=${PAGE}`).then(d => {
      if (qid !== S.qid) return;
      S.pages.set(p, d.rows); S.inflight.delete(p);
      if (S.pages.size > 120) { // evict far pages
        const center = Math.floor($("gridBody").scrollTop / ROW_H / PAGE);
        for (const k of [...S.pages.keys()]) if (Math.abs(k - center) > 40) S.pages.delete(k);
      }
      renderRows();
    }).catch(err => {
      S.inflight.delete(p);
      if (/expired/.test(err.message)) runQuery({ keepScroll: true });
    });
  }
}

function levelCell(r) {
  if (r.a === 1) return `<span class="lv audit-ok"><i></i>Audit Success</span>`;
  if (r.a === 2) return `<span class="lv audit-fail"><i></i>Audit Failure</span>`;
  const b = bucket(r.lv);
  return `<span class="lv l${b}"><i></i>${r.lv === 0 || r.lv === 4 ? "Information" : (LEVELS[b]?.n || "Level " + r.lv)}</span>`;
}
function cellHTML(c, r, terms, merged) {
  switch (c.id) {
    case "pin": { const on = S.pins.has(r.l + ":" + r.s); return `<button class="pin${on ? " on" : ""}" data-pin aria-pressed="${on}" aria-label="${on ? "Remove bookmark" : "Bookmark this event"}" title="${on ? "Remove bookmark" : "Bookmark (B)"}"><svg class="ic" aria-hidden="true"><use href="#i-star"/></svg></button>`; }
    case "src": return `<span class="srcchip"><span>${esc(logName(r.l))}</span></span>`;
    case "time": return fmtTime(r.ms, r.t);
    case "level": return levelCell(r);
    case "id": return `<button class="copy" data-copy="${r.id}" data-copy-label="Event ID" title="Copy Event ID ${r.id}">${r.id}</button>`;
    case "prov": return esc(r.p);
    case "task": return esc(r.tk || "");
    case "comp": return esc(r.c);
    case "chan": return esc(r.ch);
    case "user": return esc(r.u || "");
    case "rec": return `<button class="copy" data-copy="${r.r}" data-copy-label="Record ID" title="Copy Record ID ${r.r}">${r.r}</button>`;
    case "msg": return hl(r.m, terms);
  }
  return "";
}
// full text on hover for every truncatable cell
function cellTip(c, r, tip) {
  const v = { msg: tip, time: esc(fmtTime(r.ms, r.t, true)), prov: esc(r.p), comp: esc(r.c), chan: esc(r.ch), user: esc(r.u || ""), task: esc(r.tk || ""), src: esc(logName(r.l)) }[c.id];
  return v ? ` title="${v}"` : "";
}
let rafPending = false;
function renderRows() {
  const body = $("gridBody"), n = S.matched;
  $("gridSpacer").style.height = n * ROW_H + "px";
  const top = body.scrollTop, vh = body.clientHeight || 600;
  const first = Math.max(0, Math.floor(top / ROW_H) - 8);
  const last = Math.min(n, Math.ceil((top + vh) / ROW_H) + 8);
  ensurePages(first, last);
  const cols = visibleCols(), t = cur(), merged = t?.type === "merged";
  const terms = searchTerms(t?.f.text || "");
  const out = [];
  for (let i = first; i < last; i++) {
    const r = getRow(i);
    const cls = "row" + (i === S.sel ? " sel" : "") + (r ? "" : " ph");
    if (!r) { out.push(`<div class="${cls}" style="grid-template-columns:${S.template}">${cols.map(() => `<div class="c">.</div>`).join("")}</div>`); continue; }
    const stripe = merged ? `<span class="stripe" style="--c:${colorVar(r.l)}"></span>` : "";
    const tip = esc(r.m.length > 120 ? r.m.slice(0, 600) : "");
    out.push(`<div class="${cls}" data-i="${i}" style="grid-template-columns:${S.template}">${stripe}` +
      cols.map(c => `<div class="c ${c.cls || ""}"${cellTip(c, r, tip)}>${cellHTML(c, r, terms, merged)}</div>`).join("") + `</div>`);
  }
  const rows = $("gridRows");
  rows.style.transform = `translateY(${first * ROW_H}px)`;
  rows.innerHTML = out.join("");
}
$("gridBody").addEventListener("scroll", () => {
  syncHeadScroll();
  if (!rafPending) { rafPending = true; requestAnimationFrame(() => { rafPending = false; renderRows(); }); }
});
$("gridRows").addEventListener("click", e => {
  const pn = e.target.closest("[data-pin]");
  if (pn) { e.stopPropagation(); const row = pn.closest(".row[data-i]"); const r = row && getRow(+row.dataset.i); if (r) togglePin(pinKey(r), "event " + r.id); return; }
  const cp = e.target.closest("[data-copy]");
  if (cp) { e.stopPropagation(); copyText(cp.dataset.copy, `${cp.dataset.copyLabel} ${cp.dataset.copy} copied`); return; }
  const row = e.target.closest(".row[data-i]"); if (!row) return;
  select(+row.dataset.i, true);
});
/* ---- row context menu (right-click, Shift+F10 or the Menu key) */
function rowText(r) {
  return [fmtTime(r.ms, r.t), logName(r.l), r.id, levelName(r), r.p, r.c, (r.m || "").replace(/\s+/g, " ")].join("\t");
}
function levelName(r) { return r.a === 1 ? "Audit Success" : r.a === 2 ? "Audit Failure" : (r.lv === 0 || r.lv === 4) ? "Information" : (LEVELS[bucket(r.lv)]?.n || "Level " + r.lv); }
function openRowMenu(i, x, y) {
  const r = getRow(i); if (!r) return;
  if (S.sel !== i) { S.sel = i; S.selKey = pinKey(r); renderRows(); drawHist(); if (S.drawer.open) openDrawerDebounced(i); }
  const pinned = S.pins.has(pinKey(r));
  const p = showPopoverAt(x, y, `<div class="mhead">Event ${r.id} · ${esc(fmtTime(r.ms, r.t).slice(0, 19))}</div>
    <button class="mi" data-ra="open"><svg class="ic" aria-hidden="true"><use href="#i-panel"/></svg>Open details<small>Enter</small></button>
    <button class="mi" data-ra="pin"><svg class="ic" aria-hidden="true"><use href="#i-star"/></svg>${pinned ? "Remove bookmark" : "Bookmark"}<small>B</small></button>
    <div class="msep"></div>
    <button class="mi" data-ra="fid"><svg class="ic" aria-hidden="true"><use href="#i-filter"/></svg>Only Event ID ${r.id}</button>
    <button class="mi" data-ra="xid"><svg class="ic" aria-hidden="true"><use href="#i-ban"/></svg>Hide Event ID ${r.id}</button>
    <button class="mi" data-ra="prov"><svg class="ic" aria-hidden="true"><use href="#i-filter"/></svg>Filter by provider<small>${esc((r.p || "").replace(/^Microsoft-Windows-/, "").slice(0, 28))}</small></button>
    ${r.c ? `<button class="mi" data-ra="comp"><svg class="ic" aria-hidden="true"><use href="#i-filter"/></svg>Filter by computer<small>${esc(r.c.slice(0, 28))}</small></button>` : ""}
    <div class="msep"></div>
    <button class="mi" data-ra="p5"><svg class="ic" aria-hidden="true"><use href="#i-target"/></svg>±5 min in all logs</button>
    <button class="mi" data-ra="p1"><svg class="ic" aria-hidden="true"><use href="#i-target"/></svg>±1 min in all logs</button>
    <div class="msep"></div>
    <button class="mi" data-ra="copy"><svg class="ic" aria-hidden="true"><use href="#i-copy"/></svg>Copy row as text</button>
    <button class="mi" data-ra="md"><svg class="ic" aria-hidden="true"><use href="#i-copy"/></svg>Copy row as Markdown</button>`, "menu rowmenu");
  p.setAttribute("role", "menu"); p.setAttribute("aria-label", `Actions for event ${r.id}`);
  p.querySelectorAll(".mi").forEach(b => b.setAttribute("role", "menuitem"));
  p.addEventListener("click", e => {
    const b = e.target.closest("[data-ra]"); if (!b) return;
    hidePopover();
    const ev = { log: r.l, seq: r.s, ms: r.ms, eventId: r.id };
    switch (b.dataset.ra) {
      case "open": openDrawer(i); break;
      case "pin": togglePin(pinKey(r), "event " + r.id); break;
      case "fid": toggleId(String(r.id), false); break;
      case "xid": toggleId(String(r.id), true); break;
      case "prov": setFilter({ prov: r.p }); break;
      case "comp": setFilter({ comp: r.c }); break;
      case "p5": pivot(ev, 5 * 60000); break;
      case "p1": pivot(ev, 60000); break;
      case "copy": copyText(rowText(r), "Row copied"); break;
      case "md": copyText(mdTable([r]), "Row copied as Markdown"); break;
    }
  });
  p.querySelector(".mi")?.focus();
}
$("gridRows").addEventListener("contextmenu", e => {
  const row = e.target.closest(".row[data-i]"); if (!row) return;
  e.preventDefault(); openRowMenu(+row.dataset.i, e.clientX, e.clientY);
});
function openRowMenuForSelection() {
  if (!cur() || S.sel < 0) return false;
  const el = document.querySelector(`#gridRows .row[data-i="${S.sel}"]`); if (!el) return false;
  const rc = el.getBoundingClientRect(); openRowMenu(S.sel, rc.left + 40, rc.bottom);
}

function select(i, open) {
  if (i < 0 || i >= S.matched) return;
  S.sel = i;
  const r = getRow(i); if (r) S.selKey = r.l + ":" + r.s;
  const body = $("gridBody");
  const y = i * ROW_H;
  if (y < body.scrollTop) body.scrollTop = y;
  else if (y + ROW_H > body.scrollTop + body.clientHeight) body.scrollTop = y + ROW_H - body.clientHeight;
  renderRows(); drawHist();
  if (open || S.drawer.open) openDrawerDebounced(i);
}
window.addEventListener("resize", debounce(() => { buildHeader(); renderRows(); drawHist(); }, 80));

/* ------------------------------------------------------------------ sidebar */
function renderSide() {
  const t = cur(), el = $("side");
  if (!t) { el.innerHTML = ""; return; }
  const st = t.res?.stats;
  const f = t.f;
  const parts = [];
  if (t.type === "log") {
    const l = S.logs.get(t.logId) || {};
    parts.push(`<div class="sec"><h3><svg class="ic ic-sm" aria-hidden="true"><use href="#i-file"/></svg>Log</h3><div class="card">
      <div class="side-title"><span class="dot" style="--c:${colorVar(t.logId)}"></span>${esc(l.name)}</div>
      <dl class="kv">
        <dt>Events</dt><dd>${nf(l.count)}</dd>
        ${l.size ? `<dt>Size</dt><dd>${fmtBytes(l.size)}</dd>` : ""}
        ${l.first ? `<dt>First</dt><dd class="mono" title="${esc(fmtTime(l.first))}">${esc(fmtTime(l.first).slice(0, 19))}</dd><dt>Last</dt><dd class="mono" title="${esc(fmtTime(l.last))}">${esc(fmtTime(l.last).slice(0, 19))}</dd><dt>Span</dt><dd>${fmtDur(l.last - l.first)}</dd>` : ""}
        ${(l.channels || []).length ? `<dt>Channel</dt><dd title="${esc(l.channels.join(", "))}">${esc(l.channels[0])}</dd>` : ""}
        ${(l.computers || []).length ? `<dt>Computer</dt><dd title="${esc(l.computers.join(", "))}">${esc(l.computers[0])}${l.computers.length > 1 ? " +" + (l.computers.length - 1) : ""}</dd>` : ""}
        <dt>Providers</dt><dd>${nf(l.providers)}</dd>
        <dt>Parser</dt><dd title="${esc(l.parser || "")}">${esc((l.parser || "").replace(/ \(.*\)/, ""))}</dd>
        ${l.parseMs ? `<dt>Parsed in</dt><dd>${fmtDur(l.parseMs)}</dd>` : ""}
        <dt>Messages</dt><dd>${l.messages && /API/.test(l.parser || "") ? "rendered" : "EventData only"}</dd>
      </dl>
      ${l.note ? `<div class="note">${esc(l.note)}</div>` : ""}
      ${l.bad ? `<div class="note err">${nf(l.bad)} damaged record(s) were skipped.</div>` : ""}
      </div></div>`);
  } else {
    const per = new Map((st?.perLog || []).map(c => [+c.k, c.n]));
    parts.push(`<div class="sec"><h3><svg class="ic ic-sm" aria-hidden="true"><use href="#i-layers"/></svg>Sources<button class="act linkish" data-sact="open-merge">Edit</button></h3><div class="facet">` +
      [...S.logs.values()].map(l => {
        const on = t.logs.includes(l.id);
        return `<label class="src${on ? "" : " off"}" style="--c:${colorVar(l.id)}"><input type="checkbox" ${on ? "checked" : ""} data-src="${l.id}"><span class="dot"></span><span class="nm" title="${esc(l.name)}">${esc(l.name)}</span><span class="n">${on ? nf(per.get(l.id) ?? 0) : ""}</span></label>`;
      }).join("") + `</div></div>`);
  }
  // levels
  const lv = st?.levels || [0, 0, 0, 0, 0, 0];
  const maxLv = Math.max(1, ...lv.slice(1));
  parts.push(`<div class="sec"><h3>Level${f.levels.length || f.audit ? `<button class="act linkish" data-sact="reset-level">Reset</button>` : ""}</h3><div class="lvls">` +
    [1, 2, 3, 4, 5].map(b => `<div class="lvl l${b}${f.levels.includes(b) ? " on" : ""}${lv[b] ? "" : " zero"}" data-lvl="${b}" title="Click to filter · Ctrl+click to add to selection">
      <span class="sw"></span><span class="nm">${LEVELS[b].n}</span><span class="n">${nf(lv[b])}</span></div>`).join("") +
    ((st?.auditOk || st?.auditFail || f.audit) ? `<div class="msep"></div>` +
      `<div class="lvl audit-ok${f.audit === "success" ? " on" : ""}" data-audit="success"><span class="sw"></span><span class="nm">Audit Success</span><span class="n">${nf(st?.auditOk)}</span></div>` +
      `<div class="lvl audit-fail${f.audit === "failure" ? " on" : ""}" data-audit="failure"><span class="sw"></span><span class="nm">Audit Failure</span><span class="n">${nf(st?.auditFail)}</span></div>` : "") +
    `</div></div>`);
  void maxLv;
  const facet = (title, items, kind, mono) => {
    if (!items || !items.length) return "";
    const max = Math.max(...items.map(i => i.n));
    return `<div class="sec"><h3>${title}</h3><div class="facet">` + items.map(i => {
      let on = false, ex = false;
      if (kind === "id") { const parts = f.ids.split(/[,;\s]+/); on = parts.includes(i.k); ex = parts.includes("!" + i.k); }
      if (kind === "prov") on = f.prov.toLowerCase() === i.k.toLowerCase();
      if (kind === "comp") on = f.comp.toLowerCase() === i.k.toLowerCase();
      return `<div class="fi${on ? " on" : ""}${ex ? " ex" : ""}" data-facet="${kind}" data-k="${esc(i.k)}" title="${esc(i.k || "(empty)")}${kind === "id" ? " — click to filter, Alt+click to exclude" : " — click to filter"}">
        <span class="bg" style="width:${(i.n / max * 100).toFixed(1)}%"></span><span class="k${mono ? " mono" : ""}">${esc(i.k || "(empty)")}</span><span class="n">${nf(i.n)}</span></div>`;
    }).join("") + `</div></div>`;
  };
  parts.push(facet("Top event IDs", st?.topIds, "id", true));
  parts.push(facet("Top providers", st?.topProviders, "prov"));
  if ((st?.topComputers || []).length > 1) parts.push(facet("Computers", st.topComputers, "comp"));
  el.innerHTML = parts.join("");
}
$("side").addEventListener("click", e => {
  const t = cur(); if (!t) return;
  const lv = e.target.closest("[data-lvl]");
  if (lv) {
    const b = +lv.dataset.lvl; let L = [...t.f.levels];
    if (e.ctrlKey || e.metaKey || e.shiftKey) { L = L.includes(b) ? L.filter(x => x !== b) : [...L, b]; }
    else L = (L.length === 1 && L[0] === b) ? [] : [b];
    t.f.levels = L; renderSide(); runQuery(); return;
  }
  const au = e.target.closest("[data-audit]");
  if (au) { t.f.audit = t.f.audit === au.dataset.audit ? "" : au.dataset.audit; renderSide(); runQuery(); return; }
  const fi = e.target.closest("[data-facet]");
  if (fi) {
    const k = fi.dataset.k;
    if (fi.dataset.facet === "id") toggleId(k, e.altKey);
    if (fi.dataset.facet === "prov") setFilter({ prov: t.f.prov.toLowerCase() === k.toLowerCase() ? "" : k });
    if (fi.dataset.facet === "comp") setFilter({ comp: t.f.comp.toLowerCase() === k.toLowerCase() ? "" : k });
  }
});
$("side").addEventListener("change", e => {
  const s = e.target.closest("[data-src]"); if (!s) return;
  const t = cur(); const id = +s.dataset.src;
  if (s.checked) { if (!t.logs.includes(id)) t.logs.push(id); }
  else { if (t.logs.length <= 1) { s.checked = true; toast("A merged view needs at least one source"); return; } t.logs = t.logs.filter(x => x !== id); }
  renderTabs(); renderSide(); runQuery({ keepScroll: false });
});

/* ------------------------------------------------------------------ histogram */
const H = { brush: null, hover: -1 };
function cssVar(n) { return getComputedStyle(document.documentElement).getPropertyValue(n).trim(); }
function drawHist() {
  const t = cur(), cv = $("hist");
  const hist = t?.res?.stats?.hist;
  const dpr = window.devicePixelRatio || 1;
  // merged view: one thin lane per log, in the log's own colour, shows when each one was active
  const lanes = (hist?.lanes || []).slice(0, 8), laneH = lanes.length ? lanes.length * 6 + 4 : 0;
  $("timeline").style.setProperty("--lanes", laneH + "px");
  const W = cv.clientWidth, Hh = cv.clientHeight;
  cv.width = W * dpr; cv.height = Hh * dpr;
  const g = cv.getContext("2d"); g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, W, Hh);
  const axis = $("tlAxis");
  const empty = t?.res && t.res.qid !== undefined && !t.res.matched;
  if (!hist || !hist.series || !hist.series[0] || empty) {
    axis.innerHTML = "";
    if (empty) {
      g.fillStyle = cssVar("--color-text-tertiary");
      g.font = `12px ${cssVar("--font-sans") || "sans-serif"}`; g.textAlign = "center"; g.textBaseline = "middle";
      g.fillText(t.res.total ? "" : "No events", W / 2, Hh / 2);
    }
    cv.setAttribute("aria-label", empty ? "Timeline: no matching events" : "Timeline");
    return;
  }
  const n = hist.series[0].length, padX = 8, top = 8, bot = Hh - 2 - laneH;
  const bw = (W - padX * 2) / n;
  const tot = i => hist.series[0][i] + hist.series[1][i] + hist.series[2][i] + hist.series[3][i];
  let max = 1; for (let i = 0; i < n; i++) max = Math.max(max, tot(i));
  const colors = [cssVar("--color-chart-error"), cssVar("--color-chart-warning"), cssVar("--color-chart-info"), cssVar("--color-chart-verbose")];
  const scale = v => v <= 0 ? 0 : Math.max(1.5, Math.pow(v / max, 0.55) * (bot - top));
  for (let i = 0; i < n; i++) {
    const T = tot(i); if (!T) continue;
    const h = scale(T); let y = bot;
    const x = padX + i * bw;
    for (const s of [0, 1, 2, 3]) {
      const v = hist.series[s][i]; if (!v) continue;
      const sh = Math.max(s === 0 ? 1.5 : 0, h * v / T);
      g.fillStyle = colors[s]; g.fillRect(x + 0.5, y - sh, Math.max(1, bw - 1), sh); y -= sh;
    }
    if (i === H.hover) { g.fillStyle = cssVar("--color-accent-soft"); g.fillRect(x, top - 6, bw, bot - top + 6); }
  }
  lanes.forEach((ln, k) => {
    const y = bot + 5 + k * 6, peak = Math.max(1, ...ln.n);
    g.fillStyle = cssVar("--color-surface-3"); g.fillRect(padX, y, W - padX * 2, 4);
    g.fillStyle = cssVar(colorVar(ln.log).slice(4, -1));
    ln.n.forEach((v, i) => { if (v) { g.globalAlpha = 0.45 + 0.55 * Math.pow(v / peak, 0.4); g.fillRect(padX + i * bw, y, Math.max(2, bw), 4); } });
    g.globalAlpha = 1;
  });
  const toX = ms => padX + (ms - hist.start) / (hist.end - hist.start) * (W - padX * 2);
  const f = t.f;
  const sel = H.brush ? [Math.min(H.brush.a, H.brush.b), Math.max(H.brush.a, H.brush.b)] : (f.from || f.to) ? [f.from ? toX(f.from) : padX, f.to ? toX(f.to) : W - padX] : null;
  if (sel) {
    g.fillStyle = cssVar("--color-bg"); g.globalAlpha = 0.62;
    g.fillRect(0, 0, Math.max(0, sel[0]), Hh); g.fillRect(sel[1], 0, W - sel[1], Hh);
    g.globalAlpha = 1; g.strokeStyle = cssVar("--color-accent"); g.lineWidth = 1.5;
    g.beginPath(); g.moveTo(sel[0], 2); g.lineTo(sel[0], Hh); g.moveTo(sel[1], 2); g.lineTo(sel[1], Hh); g.stroke();
  }
  // playhead: where the selected event sits in time
  const sr = S.sel >= 0 ? getRow(S.sel) : null;
  if (sr && sr.ms >= hist.start && sr.ms <= hist.end) {
    const x = Math.round(toX(sr.ms)) + 0.5;
    g.strokeStyle = cssVar("--color-accent"); g.lineWidth = 1.5;
    g.beginPath(); g.moveTo(x, 4); g.lineTo(x, Hh); g.stroke();
    g.fillStyle = cssVar("--color-accent");
    g.beginPath(); g.moveTo(x - 4, 0); g.lineTo(x + 4, 0); g.lineTo(x, 5); g.closePath(); g.fill();
  }
  const span = hist.end - hist.start;
  const lbl = [0, .25, .5, .75, 1].map(p => `<span>${esc(fmtShort(hist.start + span * p, span))}</span>`);
  axis.innerHTML = lbl.join("");
}
function histAt(clientX) {
  const t = cur(), hist = t?.res?.stats?.hist; if (!hist?.series?.[0]) return null;
  const cv = $("hist"), rect = cv.getBoundingClientRect(), padX = 8;
  const x = Math.min(Math.max(clientX - rect.left, padX), rect.width - padX);
  const p = (x - padX) / (rect.width - padX * 2);
  const n = hist.series[0].length;
  return { x, ms: hist.start + p * (hist.end - hist.start), i: Math.min(n - 1, Math.floor(p * n)), hist };
}
$("timeline").addEventListener("mousemove", e => {
  const a = histAt(e.clientX); if (!a) return;
  if (H.brush) { H.brush.b = a.x; H.brush.mb = a.ms; drawHist(); return; }
  H.hover = a.i; drawHist();
  const h = a.hist, i = a.i, b0 = h.start + i * h.bucket, b1 = b0 + h.bucket;
  const tip = $("tlTip");
  const c = [cssVar("--color-chart-error"), cssVar("--color-chart-warning"), cssVar("--color-chart-info"), cssVar("--color-chart-verbose")];
  const names = ["Critical/Error", "Warning", "Information", "Verbose"];
  tip.innerHTML = `<b>${esc(fmtTime(b0).slice(0, 19))}</b> → ${esc(fmtTime(b1).slice(11, 19))}<br>` +
    [0, 1, 2, 3].filter(s => h.series[s][i]).map(s => `<div class="r"><i class="swatch" style="--c:${c[s]}"></i>${names[s]} ${nf(h.series[s][i])}</div>`).join("") +
    (h.lanes || []).filter(ln => ln.n[i]).map(ln => `<div class="r"><i class="swatch" style="--c:${colorVar(ln.log)}"></i>${esc(logName(ln.log))} ${nf(ln.n[i])}</div>`).join("") +
    `<div class="hint mt-1">Drag to select a range · double-click to clear</div>`;
  tip.style.left = Math.min(Math.max(a.x, 140), $("timeline").clientWidth - 140) + "px";
  tip.classList.remove("hidden");
});
$("timeline").addEventListener("mouseleave", () => { H.hover = -1; $("tlTip").classList.add("hidden"); drawHist(); });
$("timeline").addEventListener("mousedown", e => {
  const a = histAt(e.clientX); if (!a) return;
  e.preventDefault();
  H.brush = { a: a.x, b: a.x, ma: a.ms, mb: a.ms };
  $("tlTip").classList.add("hidden");
  const up = () => {
    window.removeEventListener("mouseup", up);
    const b = H.brush; H.brush = null;
    if (!b) return;
    if (Math.abs(b.b - b.a) < 4) { // click: zoom to that bucket
      const h = a.hist, i = a.i; const from = Math.floor(h.start + i * h.bucket), to = Math.ceil(h.start + (i + 1) * h.bucket);
      setFilter({ from, to }); return;
    }
    setFilter({ from: Math.floor(Math.min(b.ma, b.mb)), to: Math.ceil(Math.max(b.ma, b.mb)) });
  };
  window.addEventListener("mouseup", up);
});
$("timeline").addEventListener("dblclick", () => setFilter({ from: 0, to: 0 }));

/* ------------------------------------------------------------------ popovers */
function showPopover(anchor, html, cls = "") {
  const p = $("popover");
  p.className = "popover " + cls; p.innerHTML = html; p.classList.remove("hidden");
  const r = anchor.getBoundingClientRect();
  const pw = p.offsetWidth, ph = p.offsetHeight;
  let x = Math.min(r.left, window.innerWidth - pw - 8), y = r.bottom + 6;
  if (y + ph > window.innerHeight - 8) y = Math.max(8, r.top - ph - 6);
  p.style.left = Math.max(8, x) + "px"; p.style.top = y + "px";
  setTimeout(() => document.addEventListener("mousedown", closePopoverOutside), 0);
  return p;
}
function showPopoverAt(x, y, html, cls = "") {
  const p = $("popover");
  p.className = "popover " + cls; p.innerHTML = html; p.classList.remove("hidden");
  const pw = p.offsetWidth, ph = p.offsetHeight;
  p.style.left = Math.max(8, Math.min(x, window.innerWidth - pw - 8)) + "px";
  p.style.top = Math.max(8, y + ph > window.innerHeight - 8 ? y - ph : y) + "px";
  setTimeout(() => document.addEventListener("mousedown", closePopoverOutside), 0);
  return p;
}
// arrow-key navigation inside any menu popover
$("popover").addEventListener("keydown", e => {
  if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) return;
  const items = [...$("popover").querySelectorAll("button.mi:not([disabled])")]; if (!items.length) return;
  e.preventDefault();
  let i = items.indexOf(document.activeElement);
  i = e.key === "Home" ? 0 : e.key === "End" ? items.length - 1 : e.key === "ArrowDown" ? (i + 1) % items.length : (i - 1 + items.length) % items.length;
  items[i].focus();
});
function closePopoverOutside(e) { if (!$("popover").contains(e.target)) hidePopover(); }
function hidePopover() { $("popover").classList.add("hidden"); document.removeEventListener("mousedown", closePopoverOutside); }

$("fTime").onclick = () => {
  const t = cur(); if (!t) return;
  const ids = tabLogs(t).map(id => S.logs.get(id)).filter(Boolean);
  const last = Math.max(0, ...ids.map(l => l.last || 0));
  const selRow = S.sel >= 0 ? getRow(S.sel) : null;
  const p = showPopover($("fTime"), `<div class="tpop">
    <label>From (${S.tz === "utc" ? "UTC" : "local time"})</label><input type="datetime-local" step="1" class="input" id="tpFrom" value="${toInput(t.f.from)}">
    <label>To</label><input type="datetime-local" step="1" class="input" id="tpTo" value="${toInput(t.f.to)}">
    <div class="row2">
      <button class="btn sm" data-q="3600000">Last hour</button><button class="btn sm" data-q="86400000">Last 24 h</button><button class="btn sm" data-q="604800000">Last 7 days</button>
      ${selRow ? `<button class="btn sm tonal" data-around="300000">Selected ±5 min</button><button class="btn sm tonal" data-around="60000">±1 min</button>` : ""}
    </div>
    <div class="hint tpop-hint">"Last …" is relative to the newest event in this view.</div>
    <div class="actions-end"><button class="btn ghost sm" id="tpClear">Any time</button><button class="btn primary sm" id="tpApply">Apply</button></div></div>`);
  p.querySelectorAll("[data-q]").forEach(b => b.onclick = () => { hidePopover(); setFilter({ from: last - +b.dataset.q, to: 0 }); });
  p.querySelectorAll("[data-around]").forEach(b => b.onclick = () => { hidePopover(); const d = +b.dataset.around; setFilter({ from: Math.floor(selRow.ms - d), to: Math.ceil(selRow.ms + d) }); });
  $("tpClear").onclick = () => { hidePopover(); setFilter({ from: 0, to: 0 }); };
  $("tpApply").onclick = () => { const from = fromInput($("tpFrom").value), to = fromInput($("tpTo").value); hidePopover(); setFilter({ from, to: to ? to + 999 : 0 }); };
};

$("btnCols").onclick = () => {
  const t = cur();
  const p = showPopover($("btnCols"), `<div class="mhead">Columns</div>` + COLS.filter(c => !c.flex).map(c =>
    `<label class="mi"><input type="checkbox" data-col="${c.id}" ${S.cols[c.id] !== false ? "checked" : ""}>${c.label}${c.mergedOnly ? "<small>merged view</small>" : ""}</label>`).join("") +
    `<div class="msep"></div><button class="mi" id="colReset">Reset widths & columns</button>`);
  p.addEventListener("change", e => { const c = e.target.dataset.col; if (!c) return; S.cols[c] = e.target.checked; pref.set("cols", S.cols); buildHeader(); renderRows(); });
  $("colReset").onclick = () => { S.cols = Object.assign({}, DEFAULT_COLS); S.widths = {}; pref.set("cols", S.cols); pref.set("widths", {}); hidePopover(); buildHeader(); renderRows(); };
  void t;
};

function exportName() {
  const t = cur(); const f = t.f;
  const filtered = f.text || f.ids || f.prov || f.comp || f.chan || f.user || f.levels.length || f.audit || f.from || f.to;
  const base = t.type === "merged" ? "Merged_" + tabLogs(t).map(id => baseName(logName(id))).join("+") : baseName(logName(t.logId));
  return (base + (filtered ? "_filtered" : "")).slice(0, 120);
}
$("btnExport").onclick = () => {
  const t = cur(); if (!t?.res?.qid) return;
  const n = t.res.matched;
  const p = showPopover($("btnExport"), `<div class="mhead">Export ${nf(n)} events (current view)</div>
    <button class="mi" data-fmt="csv">CSV<small>Excel-friendly</small></button>
    <button class="mi" data-fmt="json">JSON<small>with EventData & XML</small></button>
    <button class="mi" data-fmt="xml">XML<small>Event Viewer style</small></button>
    <div class="msep"></div>
    <button class="mi" id="copyXml">Copy filtered XML<small>${n > 20000 ? "large!" : "clipboard"}</small></button>
    <div class="msep"></div><div class="mhead">For tickets & reports</div>
    <button class="mi" id="copyMd">Copy as Markdown summary<small>${n > MD_MAX ? "first " + nf(MD_MAX) : nf(n) + " rows"}</small></button>
    ${tabPins(t).length ? `<button class="mi" id="copyMdPins">Copy bookmarked as Markdown<small>${tabPins(t).length} events</small></button>` : ""}`);
  p.querySelectorAll("[data-fmt]").forEach(b => b.onclick = async () => {
    hidePopover();
    let qid; try { qid = await freshQid(t); } catch (e) { toast("Export failed: " + e.message, "err"); return; }
    // q lets the server recompute the result if it was evicted meanwhile, so a download is never an error page
    try { await download(`/api/export?qid=${qid}&format=${b.dataset.fmt}&name=${encodeURIComponent(exportName())}&q=${encodeURIComponent(JSON.stringify(buildQuery(t)))}`); }
    catch (e) { toast("Export failed: " + e.message, "err"); return; }
    toast(`Exporting ${nf(n)} events as ${b.dataset.fmt.toUpperCase()} — check your browser downloads`, "ok");
    setTimeout(supportNudge, 2500);
  });
  $("copyXml").onclick = async () => {
    hidePopover();
    if (n > 50000 && !await confirmModal("Copy a lot of XML?", `This copies ${nf(n)} events to the clipboard, which can be very large. Exporting to a file is usually better.`, "Copy anyway")) return;
    let txt;
    try { txt = await api(`/api/export?qid=${await freshQid(t)}&format=xml&inline=1&q=${encodeURIComponent(JSON.stringify(buildQuery(t)))}`); }
    catch (e) { toast("Copy failed: " + e.message, "err"); return; }
    copyText(txt, `Copied XML of ${nf(n)} events`);
  };
  $("copyMd").onclick = () => { hidePopover(); copyMarkdown(t, false); };
  $("copyMdPins") && ($("copyMdPins").onclick = () => { hidePopover(); copyMarkdown(t, true); });
};

/* ---- ticket-ready Markdown: a short header (scope, filters, span, counts)
   and a table of Time · Source · Event ID · Level · Provider · Message. */
const MD_MAX = 500;
// Markdown drops a backslash that stands before punctuation, so \\server would lose one: those are doubled.
const mdCell = v => String(v ?? "").replace(/\s+/g, " ").replace(/\\(?=[!-/:-@[-`{-~])/g, "\\\\").replace(/\|/g, "\\|").trim();
function mdTable(rows) {
  const tz = S.tz === "utc" ? "UTC" : "local";
  const head = `| Time (${tz}) | Source | Event ID | Level | Provider | Message |\n|---|---|---:|---|---|---|`;
  return head + "\n" + rows.map(r => {
    const msg = String(r.m ?? "").replace(/\s+/g, " ").trim();
    return `| ${fmtTime(r.ms, r.t)} | ${mdCell(logName(r.l))} | ${r.id} | ${levelName(r)} | ${mdCell(r.p)} | ${mdCell(msg.length > 160 ? msg.slice(0, 157) + "…" : msg)} |`;
  }).join("\n");
}
function filterSummary(f) {
  const p = presetLabel(f);
  return [p !== "no filters" ? p : "", f.from || f.to ? `time ${f.from ? fmtTime(f.from).slice(0, 19) : "…"} → ${f.to ? fmtTime(f.to).slice(0, 19) : "…"}` : ""].filter(Boolean).join(" · ") || "none";
}
async function copyMarkdown(t, pinnedOnly) {
  try {
    const q = pinnedOnly ? { logs: tabLogs(t), pins: tabPins(t), pinsOnly: true, sort: "time", desc: false } : buildQuery(t);
    const r = await api("/api/query?limit=0", { body: q });
    if (!r.qid || !r.matched) { toast("Nothing to copy — the view is empty"); return; }
    const take = Math.min(r.matched, MD_MAX);
    const d = await api(`/api/rows?qid=${r.qid}&offset=0&limit=${take}`);
    const rows = d.rows;
    const times = rows.map(x => x.ms).filter(Boolean);
    const scope = t.type === "merged" ? "Merged: " + tabLogs(t).map(id => logName(id)).join(", ") : logName(t.logId);
    const lines = [
      `**EVTX Log Viewer — ${pinnedOnly ? "bookmarked events" : "event summary"}**`, "",
      `- **Logs:** ${mdCell(scope)}`,
      pinnedOnly ? `- **Selection:** ${nf(r.matched)} bookmarked events` : `- **Filters:** ${mdCell(filterSummary(t.f))}`,
      `- **Events:** ${nf(r.matched)}${pinnedOnly ? "" : " of " + nf(r.total)}${take < r.matched ? ` (first ${nf(take)} shown)` : ""}`,
      times.length ? `- **Span:** ${fmtTime(Math.min(...times)).slice(0, 19)} → ${fmtTime(Math.max(...times)).slice(0, 19)} (${S.tz === "utc" ? "UTC" : "local time"})` : "",
      "", mdTable(rows)
    ].filter((l, i, a) => l !== "" || a[i - 1] !== "");
    copyText(lines.join("\n"), `Copied ${nf(take)} event${take === 1 ? "" : "s"} as Markdown — paste into Jira, ServiceNow or an email`);
  } catch (e) { toast("Copy failed: " + e.message, "err"); }
}

/* Result ids live in a small server-side cache (24 entries). Before an export
   or copy, re-run the tab's query with limit=0: it returns the cached id when
   the result is still there, or recomputes it, so exports never fail with
   "result expired" after the user worked in other tabs. */
async function freshQid(t) {
  const r = await api("/api/query?limit=0", { body: buildQuery(t) });
  if (!r.qid) throw new Error("the logs in this view are still loading");
  if (t.res) t.res.qid = r.qid;
  if (cur() === t) S.qid = r.qid;
  return r.qid;
}

/* ------------------------------------------------------------------ drawer */
const openDrawerDebounced = debounce(i => openDrawer(i), 60);
async function openDrawer(i) {
  let r = getRow(i);
  if (!r) { await new Promise(res => setTimeout(res, 120)); r = getRow(i); if (!r) return; }
  let ev;
  try { ev = await api(`/api/event?log=${r.l}&seq=${r.s}`); } catch (e) { toast(e.message, "err"); return; }
  if (S.sel !== i) return;
  S.drawer.ev = ev; S.drawer.open = true;
  $("drawer").classList.remove("hidden");
  renderDrawer();
  if (!renderDrawer.sized) { renderDrawer.sized = true; buildHeader(); renderRows(); }
}
function closeDrawer(silent) {
  S.drawer.open = false; S.drawer.ev = null;
  $("drawer").classList.add("hidden");
  renderDrawer.sized = false;
  if (!silent) { buildHeader(); renderRows(); $("gridBody").focus(); }
}
function prettyXml(xml, message) {
  if (!xml) return { text: "", html: "" };
  let doc;
  try { doc = new DOMParser().parseFromString(xml, "application/xml"); if (doc.querySelector("parsererror")) throw 0; }
  catch { return { text: xml, html: esc(xml) }; }
  const ns = "http://schemas.microsoft.com/win/2004/08/events/event";
  if (message) {
    // The rendered message is not part of EvtRender XML; add it (as Event Viewer's
    // "Save as XML" does) so it is never lost from the analyst's copy.
    let ri = doc.getElementsByTagNameNS(ns, "RenderingInfo")[0];
    if (!ri) { ri = doc.createElementNS(ns, "RenderingInfo"); ri.setAttribute("Culture", "en-US"); doc.documentElement.appendChild(ri); }
    let m = ri.getElementsByTagNameNS(ns, "Message")[0];
    if (!m) { m = doc.createElementNS(ns, "Message"); ri.appendChild(m); }
    m.textContent = message;
  }
  const T = [], Hs = [];
  // XML 1.0 forbids most C0 controls, U+FFFE/U+FFFF and lone surrogates; drop them so copied XML always parses
  const xc = v => String(v).replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F\uFFFE\uFFFF]|[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/g, "");
  const ea = v => xc(v).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/"/g, "&quot;");
  const et = v => xc(v).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  function walk(n, d) {
    const p = "  ".repeat(d);
    if (n.nodeType === 3) { const t = n.nodeValue.trim(); if (t) { T.push(p + et(t)); Hs.push(p + `<span class="x-v">${esc(et(t))}</span>`); } return; }
    if (n.nodeType === 4) { T.push(p + "<![CDATA[" + n.nodeValue + "]]>"); Hs.push(p + esc("<![CDATA[" + n.nodeValue + "]]>")); return; }
    if (n.nodeType !== 1) return;
    const at = [...n.attributes].map(a => ` ${a.name}="${ea(a.value)}"`).join("");
    const ah = [...n.attributes].map(a => ` <span class="x-a">${esc(a.name)}</span><span class="x-p">=</span><span class="x-v">"${esc(ea(a.value))}"</span>`).join("");
    const kids = [...n.childNodes].filter(c => !(c.nodeType === 3 && !c.nodeValue.trim()));
    const open = `<span class="x-p">&lt;</span><span class="x-t">${esc(n.tagName)}</span>${ah}`;
    if (!kids.length) { T.push(`${p}<${n.tagName}${at}/>`); Hs.push(`${p}${open}<span class="x-p">/&gt;</span>`); return; }
    if (kids.every(c => c.nodeType !== 1)) {
      const txt = kids.map(c => c.nodeValue || "").join("").trim();
      T.push(`${p}<${n.tagName}${at}>${et(txt)}</${n.tagName}>`);
      Hs.push(`${p}${open}<span class="x-p">&gt;</span><span class="x-v">${esc(et(txt))}</span><span class="x-p">&lt;/</span><span class="x-t">${esc(n.tagName)}</span><span class="x-p">&gt;</span>`);
      return;
    }
    T.push(`${p}<${n.tagName}${at}>`); Hs.push(`${p}${open}<span class="x-p">&gt;</span>`);
    kids.forEach(c => walk(c, d + 1));
    T.push(`${p}</${n.tagName}>`); Hs.push(`${p}<span class="x-p">&lt;/</span><span class="x-t">${esc(n.tagName)}</span><span class="x-p">&gt;</span>`);
  }
  walk(doc.documentElement, 0);
  return { text: T.join("\n"), html: Hs.join("\n") };
}
function renderDrawer() {
  const ev = S.drawer.ev; if (!ev) return;
  const t = cur(); const terms = searchTerms(t?.f.text || "");
  const b = bucket(ev.level);
  const lvlHtml = ev.audit ? `<span class="lv ${ev.audit === "Audit Failure" ? "audit-fail" : "audit-ok"}"><i></i>${ev.audit}</span>` : `<span class="lv l${b}"><i></i>${esc(ev.levelName)}</span>`;
  const tab = S.drawer.tab;
  let body = "";
  if (tab === "general") {
    const fld = (k, v, mono, qf) => `<div class="fg"><small>${k}</small><div class="${mono ? "mono" : ""}" title="${esc(v)}">${esc(v || "—")}</div>${qf ? `<button class="mini qf" title="Filter by this value" data-qf="${qf}"><svg class="ic" aria-hidden="true"><use href="#i-filter"/></svg></button>` : ""}</div>`;
    body = `<div class="dacts">
        <button class="btn sm tonal" data-act="pivot5"><svg class="ic" aria-hidden="true"><use href="#i-target"/></svg>±5 min in all logs</button>
        <button class="btn sm ghost" data-act="pivot1">±1 min</button>
        <button class="btn sm ghost" data-act="fid"><svg class="ic" aria-hidden="true"><use href="#i-filter"/></svg>Only ID ${ev.eventId}</button>
        <button class="btn sm ghost" data-act="xid"><svg class="ic" aria-hidden="true"><use href="#i-ban"/></svg>Hide ID ${ev.eventId}</button>
        <button class="btn sm ghost${S.pins.has(ev.log + ":" + ev.seq) ? " on" : ""}" data-act="pin" aria-pressed="${S.pins.has(ev.log + ":" + ev.seq)}"><svg class="ic" aria-hidden="true"><use href="#i-star"/></svg>${S.pins.has(ev.log + ":" + ev.seq) ? "Bookmarked" : "Bookmark"}</button>
      </div>
      ${ev.message ? `<div class="msgbox">${hl(ev.message, terms)}</div>`
        : ev.data.length ? `<table class="dtable flat">${ev.data.slice(0, 40).map(kv => `<tr><td>${esc(kv.k)}</td><td class="v">${hl(tidy(kv.v), terms) || '<span class="text-tertiary">—</span>'}</td></tr>`).join("")}</table>${ev.data.length > 40 ? `<button class="linkbtn mt-2" data-goto="details">Show all ${ev.data.length} fields in Details<svg class="ic" aria-hidden="true"><use href="#i-right"/></svg></button>` : ""}`
        : `<div class="msgbox none">This event has no message and no EventData.</div>`}
      ${!ev.message ? `<div class="hint mt-2">${S.info?.apiAvailable ? "No rendered message — the event's provider is not installed on this PC, or messages were turned off for this log." : "Rendered messages need the Windows Event Log API (Windows only). Showing EventData."}</div>` : ""}
      <div class="fgrid">
        ${fld("Log name", ev.channel, false, "chan")}${fld("Source / Provider", ev.provider, false, "prov")}
        ${fld("Event ID", ev.eventId, true, "id")}${fld("Level", ev.audit ? ev.levelName + " · " + ev.audit : ev.levelName)}
        ${fld("Logged (" + (S.tz === "utc" ? "UTC" : "local") + ")", fmtTime(ev.ms, ev.time, true), true)}${fld("Task category", ev.task, true)}
        ${fld("User", ev.userId, true, "user")}${fld("Computer", ev.computer, false, "comp")}
        ${fld("Keywords", ev.keywords, true)}${fld("Opcode", ev.opcode, true)}
        ${fld("Process ID", ev.processId, true)}${fld("Thread ID", ev.threadId, true)}
        ${fld("Record ID", ev.recordId, true)}${fld("Version", ev.version, true)}
        ${ev.activityId ? fld("Activity ID", ev.activityId, true) : ""}${fld("File", ev.logName)}
      </div>`;
  } else if (tab === "details") {
    body = `<div class="dacts"><button class="btn sm ghost" data-act="copyED"><svg class="ic" aria-hidden="true"><use href="#i-copy"/></svg>Copy EventData</button><button class="btn sm ghost" data-act="copyJSON"><svg class="ic" aria-hidden="true"><use href="#i-copy"/></svg>Copy as JSON</button></div>` +
      (ev.data.length ? `<table class="dtable">${ev.data.map((kv, i) => `<tr><td>${esc(kv.k)}</td><td class="v">${hl(tidy(kv.v), terms) || '<span class="text-tertiary">—</span>'}</td><td class="acts"><button class="mini" title="Search for this value" data-dv="${i}"><svg class="ic" aria-hidden="true"><use href="#i-search"/></svg></button><button class="mini" title="Copy value" data-dc="${i}"><svg class="ic" aria-hidden="true"><use href="#i-copy"/></svg></button></td></tr>`).join("")}</table>`
        : `<div class="msgbox none">This event has no EventData / UserData fields.</div>`);
  } else {
    const px = prettyXml(ev.xml, ev.message);
    S.drawer.xmlText = px.text;
    body = `<div class="dacts"><button class="btn sm tonal" data-act="copyXML"><svg class="ic" aria-hidden="true"><use href="#i-copy"/></svg>Copy XML + Message</button><button class="btn sm ghost" data-act="copyOrig">Copy original XML</button></div><pre class="xml">${px.html}</pre>`;
  }
  const src = t?.type === "merged" || S.logs.size > 1 ? `<span class="srcchip" style="--c:${colorVar(ev.log)}"><i></i><span>${esc(ev.logName)}</span></span><span class="sep">·</span>` : "";
  $("drawerInner").innerHTML = `
    <div class="dh"><div class="dh-top">
      <div class="dh-title">${lvlHtml}<span class="id">${ev.eventId}</span></div>
      <div class="dh-nav">
        <button class="icon-btn sm" data-act="prev" aria-label="Previous event" title="Previous event (↑ / k)"><svg class="ic" aria-hidden="true"><use href="#i-up"/></svg></button>
        <button class="icon-btn sm" data-act="next" aria-label="Next event" title="Next event (↓ / j)"><svg class="ic" aria-hidden="true"><use href="#i-down"/></svg></button>
        <button class="icon-btn sm" data-act="close" aria-label="Close details" title="Close details (Esc)"><svg class="ic" aria-hidden="true"><use href="#i-x"/></svg></button>
      </div></div>
      <div class="dh-sub">${src}<span>${esc(ev.provider)}</span></div>
      <div class="dh-sub"><span class="mono">${esc(fmtTime(ev.ms, ev.time, true))}</span><span class="sep">·</span><span>#${S.sel + 1} of ${nf(S.matched)}</span></div>
    </div>
    <div class="dtabs" role="tablist" aria-label="Event details">${[["general", "General"], ["details", "Details · " + ev.data.length], ["xml", "XML"]].map(([k, l]) => `<button class="dtab${k === tab ? " on" : ""}" role="tab" id="dtab-${k}" aria-selected="${k === tab}" aria-controls="dpanel" tabindex="${k === tab ? 0 : -1}" data-dtab="${k}">${l}</button>`).join("")}</div>
    <div class="dbody" id="dpanel" role="tabpanel" aria-labelledby="dtab-${tab}" tabindex="0">${body}</div>`;
}
function setDrawerTab(k, focus) {
  S.drawer.tab = k; uiPref.set("drawerTab", k); renderDrawer();
  if (focus) $("dtab-" + k)?.focus();
}
$("drawerInner").addEventListener("keydown", e => {
  const t = e.target.closest("[data-dtab]"); if (!t) return;
  const keys = ["general", "details", "xml"], i = keys.indexOf(t.dataset.dtab);
  if (e.key === "ArrowRight") { e.preventDefault(); setDrawerTab(keys[(i + 1) % 3], true); }
  else if (e.key === "ArrowLeft") { e.preventDefault(); setDrawerTab(keys[(i + 2) % 3], true); }
});
$("drawerInner").addEventListener("click", e => {
  const ev = S.drawer.ev; if (!ev) return;
  const dt = e.target.closest("[data-dtab]"); if (dt) { setDrawerTab(dt.dataset.dtab); return; }
  const gt = e.target.closest("[data-goto]"); if (gt) { setDrawerTab(gt.dataset.goto, true); return; }
  const qf = e.target.closest("[data-qf]");
  if (qf) {
    const k = qf.dataset.qf;
    if (k === "id") toggleId(String(ev.eventId), false);
    else { const map = { chan: ev.channel, prov: ev.provider, user: ev.userId, comp: ev.computer }; setFilter({ [k]: map[k] || "" }); }
    return;
  }
  const dv = e.target.closest("[data-dv]"); if (dv) { const v = ev.data[+dv.dataset.dv].v; setFilter({ text: /\s/.test(v) ? `"${v}"` : v }); return; }
  const dc = e.target.closest("[data-dc]"); if (dc) { copyText(ev.data[+dc.dataset.dc].v, "Value copied"); return; }
  const a = e.target.closest("[data-act]"); if (!a) return;
  switch (a.dataset.act) {
    case "close": closeDrawer(); break;
    case "prev": select(S.sel - 1, true); break;
    case "next": select(S.sel + 1, true); break;
    case "pivot5": pivot(ev, 5 * 60000); break;
    case "pivot1": pivot(ev, 60000); break;
    case "fid": toggleId(String(ev.eventId), false); break;
    case "xid": toggleId(String(ev.eventId), true); break;
    case "pin": togglePin(ev.log + ":" + ev.seq, "event " + ev.eventId); break;
    case "copyED": copyText(ev.eventData || ev.message || "", "EventData copied"); break;
    case "copyJSON": { const o = {}; ev.data.forEach(kv => o[kv.k] = kv.v); copyText(JSON.stringify({ eventId: ev.eventId, time: ev.time, provider: ev.provider, computer: ev.computer, channel: ev.channel, level: ev.levelName, recordId: ev.recordId, eventData: o, message: ev.message }, null, 2), "JSON copied"); break; }
    case "copyXML": copyText(S.drawer.xmlText || "", "Formatted XML + Message copied"); break;
    case "copyOrig": copyText(prettyXml(ev.xml, "").text, "Original XML copied"); break;
  }
});
// drawer resize
$("drawerResize").addEventListener("mousedown", e => {
  e.preventDefault();
  const x0 = e.clientX, w0 = $("drawer").offsetWidth;
  const mv = ev => { const w = Math.min(window.innerWidth * 0.72, Math.max(360, w0 - (ev.clientX - x0))); document.documentElement.style.setProperty("--dw", w + "px"); };
  const up = () => { window.removeEventListener("mousemove", mv); window.removeEventListener("mouseup", up); pref.set("dw", $("drawer").offsetWidth); buildHeader(); renderRows(); drawHist(); };
  window.addEventListener("mousemove", mv); window.addEventListener("mouseup", up);
});
{ const dw = pref.get("dw", 0); if (dw) document.documentElement.style.setProperty("--dw", dw + "px"); }

/* ------------------------------------------------------------------ merge */
function mergedTab() { return S.tabs.find(t => t.type === "merged"); }
function openMerge() {
  const logs = [...S.logs.values()];
  if (!logs.length) { toast("Add at least one log first"); return; }
  const m = mergedTab();
  const sel = new Set(m ? m.logs : logs.map(l => l.id));
  modal(`<h2>Merge logs into one timeline</h2>
    <p class="sub">Selected logs are combined and ordered by <b>TimeCreated</b> (ties broken by source and record ID). Every row keeps a colour-coded <b>Source</b> column, and filters, search and exports work across all of them.</p>
    <div class="mlist" id="mList">${logs.map(l => `<label class="mopt${sel.has(l.id) ? " on" : ""}" style="--c:${colorVar(l.id)}"><input type="checkbox" value="${l.id}" ${sel.has(l.id) ? "checked" : ""}><span class="dot"></span><span class="nm">${esc(l.name)}</span>
      <span class="meta">${l.status === "ready" ? nf(l.count) + " events" : l.status}<br>${l.first ? esc(fmtTime(l.first).slice(0, 10)) + " → " + esc(fmtTime(l.last).slice(0, 10)) : ""}</span></label>`).join("")}</div>
    <div class="foot"><span class="lft" id="mInfo"></span><button class="btn ghost" id="mAll">Select all</button><button class="btn ghost" data-close>Cancel</button><button class="btn primary" id="mGo">Merge</button></div>`);
  const upd = () => {
    const ids = [...document.querySelectorAll("#mList input:checked")].map(i => +i.value);
    document.querySelectorAll("#mList .mopt").forEach(o => o.classList.toggle("on", o.querySelector("input").checked));
    const n = ids.reduce((a, id) => a + (S.logs.get(id)?.count || 0), 0);
    $("mInfo").textContent = ids.length ? `${ids.length} log${ids.length > 1 ? "s" : ""} · ${nf(n)} events` : "Select at least one log";
    $("mGo").disabled = !ids.length;
    $("mGo").textContent = ids.length === 1 ? "Open as merged view" : `Merge ${ids.length} logs`;
    return ids;
  };
  $("mList").addEventListener("change", upd); upd();
  $("mAll").onclick = () => { document.querySelectorAll("#mList input").forEach(i => i.checked = true); upd(); };
  $("mGo").onclick = () => { const ids = upd(); if (!ids.length) return; closeModal(); createMerged(ids); };
}
function createMerged(ids, focus, filters) {
  let m = mergedTab();
  if (!m) { m = { key: "M", type: "merged", logs: ids, f: emptyFilters(), sort: uiPref.get("sort", "time"), desc: uiPref.get("desc", false), scroll: 0 }; S.tabs.push(m); }
  else m.logs = ids;
  if (filters) m.f = Object.assign(emptyFilters(), filters);
  activate("M", { force: true, focus });
}
function pivot(ev, d) {
  const ids = [...S.logs.values()].filter(l => l.status === "ready").map(l => l.id);
  const m = mergedTab();
  const set = m ? [...new Set([...m.logs, ...ids])] : ids;
  createMerged(set, { log: ev.log, seq: ev.seq }, { from: Math.floor(ev.ms - d), to: Math.ceil(ev.ms + d) });
  toast(`Showing all logs ±${d / 60000} min around event ${ev.eventId}`, "ok");
}
$("btnMerge").onclick = openMerge;

/* ------------------------------------------------------------------ modals */
async function openPC() {
  let ch = { channels: [], available: false, admin: false };
  modal(`<h2>Read from this PC</h2><p class="sub">Loading channel list…</p>`);
  try { ch = await api("/api/channels"); } catch {}
  if (!ch.available) {
    modal(`<h2>Read from this PC</h2><p class="sub">Reading live channels needs the Windows Event Log API, which is not available here. Export the log with Event Viewer (<i>Save All Events As… .evtx</i>) and add the file instead.</p><div class="foot"><button class="btn primary" data-close>OK</button></div>`);
    return;
  }
  const quick = ["System", "Application", "Security", "Setup", "Windows PowerShell", "Microsoft-Windows-PowerShell/Operational", "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-TaskScheduler/Operational", "Microsoft-Windows-Windows Defender/Operational", "Microsoft-Windows-TerminalServices-LocalSessionManager/Operational"]
    .filter(c => !ch.channels?.length || ch.channels.includes(c));
  modal(`<h2>Read from this PC</h2>
    <p class="sub">Takes a snapshot of a live event log channel through the Windows Event Log API, with rendered messages. ${ch.admin ? "Running as <b>Administrator</b> — the Security log is readable." : "Running as a <b>standard user</b> — the <b>Security</b> log needs the EXE to be run as Administrator."}</p>
    <button class="btn primary block" id="pcTrio"><svg class="ic" aria-hidden="true"><use href="#i-layers"/></svg>Load System, Application${ch.admin ? " & Security" : ""}</button>
    ${ch.admin ? "" : `<div class="hint mt-2">To include <b>Security</b>: close the viewer, right-click <b>EVTX_Log_Viewer.exe</b> → <i>Run as administrator</i>.</div>`}
    <div class="frm">
      <label>Or pick a channel</label>
      <div class="qbtns">${quick.map(c => `<button class="btn sm" data-ch="${esc(c)}">${esc(c.replace("Microsoft-Windows-", "").replace("/Operational", ""))}</button>`).join("")}</div>
      <input class="input" id="pcCh" list="pcList" placeholder="Channel name, e.g. Microsoft-Windows-Bits-Client/Operational">
      <datalist id="pcList">${(ch.channels || []).map(c => `<option value="${esc(c)}">`).join("")}</datalist>
      <div class="hint">${nf(ch.channels?.length || 0)} channels registered on this computer.</div>
      <label>How many events</label>
      <select class="input" id="pcMax"><option value="5000">Newest 5,000</option><option value="20000">Newest 20,000</option><option value="50000" selected>Newest 50,000</option><option value="200000">Newest 200,000</option><option value="0">All events</option></select>
      <label class="switch mt-3"><input type="checkbox" role="switch" id="pcMsg" checked><span>Resolve rendered messages</span></label>
    </div>
    <div class="foot"><button class="btn ghost" data-close>Cancel</button><button class="btn primary" id="pcGo">Load channel</button></div>`);
  $("modal").querySelectorAll("[data-ch]").forEach(b => b.onclick = () => { $("pcCh").value = b.dataset.ch; });
  const go = async names => {
    const max = +$("pcMax").value, messages = $("pcMsg").checked;
    closeModal();
    let first = null;
    for (const c of names) {
      try { const d = await api("/api/channel", { body: { channel: c, max, messages } }); if (!first) first = "L" + d.ids[0]; d.ids.forEach(ensureLogTab); }
      catch (e) { toast(`${c}: ${e.message}`, "err", 7000); }
    }
    await refreshLogsOnce();
    if (first) activate(first, { force: true });
    startPolling();
  };
  $("pcGo").onclick = () => { const c = $("pcCh").value.trim(); if (c) go([c]); else $("pcCh").focus(); };
  $("pcTrio").onclick = () => go(ch.admin ? ["System", "Application", "Security"] : ["System", "Application"]);
}

function openByPath() {
  modal(`<h2>Open path</h2><p class="sub">Reads a file directly from disk — no upload copy, ideal for very large logs. A folder path adds every <code>.evtx</code> inside it.</p>
    <div class="frm"><label>File or folder path</label><input class="input mono" id="opPath" placeholder="C:\\Logs\\Security.evtx   or   C:\\Logs\\Collected">
    <div class="hint">Tip: in Explorer, Shift+right-click a file → <i>Copy as path</i>, then paste here (quotes are fine).</div></div>
    <div class="foot"><button class="btn ghost" data-close>Cancel</button><button class="btn primary" id="opGo">Open</button></div>`);
  const go = async () => {
    const p = $("opPath").value.trim(); if (!p) return;
    const o = openOpts();
    try {
      const d = await api(`/api/open?parser=${o.parser}&messages=${o.messages}`, { body: { path: p } });
      closeModal();
      d.ids.forEach(ensureLogTab);
      (d.errors || []).forEach(e => toast(e, "err", 6000));
      await refreshLogsOnce(); activate("L" + d.ids[0], { force: true }); startPolling();
    } catch (e) { toast(e.message, "err", 6000); }
  };
  $("opGo").onclick = go;
  $("opPath").addEventListener("keydown", e => { if (e.key === "Enter") go(); });
}

function openHelp() {
  const i = S.info || {};
  modal(`<div class="help"><h2>EVTX Log Viewer ${esc(i.version || "")}</h2>
    ${WEB ? `<p>Windows event log analyser running entirely in this browser tab. Files you add are read on this device and never uploaded; reloading or closing the tab clears them.</p>`
    : `<p>Portable Windows event log analyser. Parsing runs inside the EXE on <code>127.0.0.1:${i.port}</code>; nothing leaves this computer. The EXE has no window: stop it with the power button, or close this tab and it exits on its own about a minute later.</p>`}
    <h4>Search syntax</h4>
    <div class="help-grid">
      <code>logon failure</code><span>all words must appear (any field, case-insensitive)</span>
      <code>"exact phrase"</code><span>phrase match</span>
      <code>-svchost</code><span>exclude events containing the word</span>
      <code>id:4625</code> <span>field search; also <code>provider:</code> <code>user:</code> <code>computer:</code> <code>channel:</code> <code>data:</code> <code>msg:</code> <code>task:</code> <code>record:</code></span>
      <code>4624, 4600-4700, !4688</code><span>Event ID box: exact IDs, ranges, ! excludes</span>
      <code>Microsoft, !Kernel</code><span>Provider / Computer / Channel / User boxes: comma = OR, ! excludes</span>
    </div>
    <h4>Keyboard</h4>
    <div class="help-grid">
      <kbd>/</kbd><span>focus search</span><kbd>↑ ↓</kbd> <span>move selection (also <kbd>j</kbd> <kbd>k</kbd>)</span>
      <kbd>Enter</kbd><span>open event details</span><kbd>Esc</kbd><span>close details / dialogs</span>
      <span><kbd>Alt+1…9</kbd> <kbd>← →</kbd></span><span>switch log tab (arrows when a tab is focused · Delete closes it)</span><kbd>M</kbd><span>merge logs</span>
      <kbd>Ctrl+O</kbd><span>add log files</span><kbd>Ctrl+Backspace</kbd><span>reset filters</span>
      <span><kbd>S</kbd> <kbd>Ctrl+K</kbd></span><span>hide / show the left pane (Ctrl+B also works)</span>
      <kbd>B</kbd><span>bookmark the selected event</span><span><kbd>Shift+F10</kbd> <kbd>Menu</kbd></span><span>actions for the selected event (same as right-click)</span>
    </div>
    <h4>Tips</h4>
    <p><b>Right-click</b> an event for quick filters, ±5 min in all logs, bookmarking and copying. <b>Presets</b> (next to Reset filters) apply common investigations such as logon failures, new services and cleared logs, and you can save your own. Star events with <kbd>B</kbd>, then use <b>Bookmarked</b> above the grid to see only them and <b>Export → Copy bookmarked as Markdown</b> for a ticket-ready timeline. The marker on the timeline shows where the selected event sits. In a merged view, the coloured lanes under it show when each log was active.</p>
    <p>Drag across the timeline to zoom into a time range; double-click it to reset. In event details, <b>±5 min in all logs</b> opens a merged timeline around that event, so you can compare System, Application and Security side by side. Double-click a tab name to rename it.</p>
    <h4>Session</h4>
    <div class="help-grid"><span>Parser</span><span>${i.apiAvailable ? esc(i.apiName) + " with built-in BinXML fallback" : "Built-in BinXML parser"}</span>
      <span>Privileges</span><span>${i.admin ? "Administrator" : "Standard user"}</span><span>Host</span><span>${esc(i.host || "")} · ${esc(i.os || "")} · ${i.cpus || "?"} CPUs</span></div>
    </div>
    <p class="help-legal">© 2026 Khan Waseem · Apache-2.0 · <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer" target="_blank" rel="noopener noreferrer">github.com/kmwaseem15/EVTX-Log-Viewer</a></p>
    <nav class="help-links" aria-label="More help and policies"><a href="help.html" target="_blank" rel="noopener">Help Center</a><a href="privacy.html" target="_blank" rel="noopener">Privacy</a><a href="terms.html" target="_blank" rel="noopener">Terms</a><a href="acceptable-use.html" target="_blank" rel="noopener">Acceptable use</a><a href="security.html" target="_blank" rel="noopener">Security</a><a href="notices.html" target="_blank" rel="noopener">Notices</a>${SUPPORT_URL ? `<a href="${esc(SUPPORT_URL)}" target="_blank" rel="noopener">Support the project</a>` : ""}</nav>
    <div class="foot"><a class="btn ghost" href="/guide.html" target="_blank" rel="noopener">Technical white paper</a><a class="btn primary" href="help.html" target="_blank" rel="noopener">Open Help Center</a><button class="btn ghost" data-close>Close</button></div>`, true);
}

async function resetSession() {
  const n = S.logs.size;
  if (!n && !S.pending.length) return;
  if (!await confirmModal("Reset the session?", `This closes all ${n} log${n === 1 ? "" : "s"}, the merged view and every filter, frees the memory and deletes temporary copies. The server keeps running so you can start again.`, "Reset session", true)) return;
  try { await api("/api/reset", { method: "POST" }); } catch (e) { toast(e.message, "err"); return; }
  closeDrawer(true); hidePopover();
  S.tabs = []; S.logs.clear(); S.pins.clear(); S.active = null; S.qid = ""; S.matched = 0; S.pages = new Map(); S.sel = -1; S.selKey = "";
  $("gridRows").innerHTML = ""; $("side").innerHTML = ""; $("counts").innerHTML = "";
  writeFilterInputs(emptyFilters());
  renderTabs();
  setStatus(WEB ? "Session reset" : `Session reset · local server 127.0.0.1:${S.info?.port || ""}`);
  toast("Session reset — add logs to start again", "ok");
}

async function quit() {
  if (!await confirmModal("Shut down EVTX Log Viewer?", "This stops EVTX Log Viewer (it runs in the background without a window), frees memory and deletes the temporary copies of uploaded logs. Exports you saved are kept. Closing this browser tab also stops it automatically after about a minute.", "Shut down", true)) return;
  try { await api("/api/shutdown", { method: "POST" }); } catch {}
  goneShown = false; serverGone();
}

/* ------------------------------------------------------------------ left pane toggle */
function sideVisible() {
  const w = $("work");
  return window.innerWidth <= 1100 ? w.classList.contains("showside") : !w.classList.contains("noside");
}
function setSide(show, remember = true) {
  const w = $("work");
  if (window.innerWidth <= 1100) { w.classList.toggle("showside", show); }
  else { w.classList.toggle("noside", !show); w.classList.remove("showside"); if (remember) pref.set("side", show); }
  const b = $("btnSide");
  b.classList.toggle("off", !show);
  b.setAttribute("aria-pressed", String(show));
  b.title = (show ? "Hide" : "Show") + " the left pane (S or Ctrl+K)";
  buildHeader(); renderRows(); drawHist();
}
$("btnSide").onclick = () => setSide(!sideVisible());

/* ------------------------------------------------------------------ chrome */
// theme lives in ui.js (saved choice, OS default, live sync across tabs)
$("btnTheme").onclick = () => Theme.toggle();
Theme.onChange(() => drawHist());
function applyTz(tz) {
  S.tz = tz; pref.set("tz", tz);
  document.querySelectorAll("#tzSeg button").forEach(b => b.classList.toggle("on", b.dataset.tz === tz));
  renderRows(); renderSide(); drawHist(); updateFilterChrome(); if (S.drawer.open) renderDrawer();
}
document.querySelectorAll("#tzSeg button").forEach(b => b.onclick = () => applyTz(b.dataset.tz));
$("emptyBrowse").onclick = pickFiles; $("emptyPath").onclick = () => openByPath();
$("btnReset").onclick = resetSession;
$("emptyPC").onclick = openPC;
// Header "+" (shown once logs are open): the same three ways to add logs as the start page
$("btnAdd").onclick = () => {
  if (WEB) { pickFiles(); return; } // files are the only source in the browser
  const api = !!S.info?.apiAvailable;
  const p = showPopover($("btnAdd"), `
    <button class="mi" role="menuitem" data-add="files"><svg class="ic" aria-hidden="true"><use href="#i-plus"/></svg>Add files…<small>Ctrl+O</small></button>
    <button class="mi" role="menuitem" data-add="pc"${api ? "" : " disabled title=\"Requires Windows\""}><svg class="ic" aria-hidden="true"><use href="#i-pc"/></svg>Read from this PC…</button>
    <button class="mi" role="menuitem" data-add="path"><svg class="ic" aria-hidden="true"><use href="#i-folder"/></svg>Open path…</button>`, "menu addmenu");
  p.setAttribute("role", "menu"); p.setAttribute("aria-label", "Add logs");
  p.querySelectorAll("[data-add]").forEach(b => b.onclick = () => {
    hidePopover();
    ({ files: pickFiles, pc: openPC, path: () => openByPath() })[b.dataset.add]();
  });
  p.querySelector(".mi")?.focus();
};
$("btnHelp").onclick = openHelp; $("btnQuit").onclick = quit;
function setStatus(s) { $("sbLeft").textContent = s; }

// keyboard shortcuts (registry in ui.js); the help dialog lists the same set
const gridStep = () => Math.floor($("gridBody").clientHeight / ROW_H);
[
  { keys: "escape", run: () => {
      if (!$("popover").classList.contains("hidden")) { hidePopover(); return; }
      if (S.drawer.open) { closeDrawer(); return; }
      if ($("work").classList.contains("showside")) { setSide(false); return; }
      return false; } },
  { keys: "ctrl+o", run: () => pickFiles() },
  { keys: "ctrl+k", run: () => { if (!cur()) return false; setSide(!sideVisible()); } },
  { keys: "ctrl+b", run: () => { if (!cur()) return false; setSide(!sideVisible()); } },
  { keys: "s", when: "noField", run: () => { if (!cur()) return false; setSide(!sideVisible()); } },
  { keys: "ctrl+backspace", run: () => { if (!cur()) return false; clearFilters(); } },
  { keys: "alt+digit", run: e => { const t = S.tabs[+e.key - 1]; if (!t) return false; activate(t.key); } },
  { keys: "/", when: "noField", run: () => { if (!cur()) return false; $("fText").focus(); $("fText").select(); } },
  { keys: "?", when: "noField", run: () => openHelp() },
  { keys: "m", when: "noField", run: () => openMerge() },
  { keys: "b", when: "noField", run: () => { const r = cur() && S.sel >= 0 ? getRow(S.sel) : null; if (!r) return false; togglePin(pinKey(r), "event " + r.id); } },
  { keys: "shift+f10", when: "noField", run: () => openRowMenuForSelection() },
  { keys: "contextmenu", when: "noField", run: () => openRowMenuForSelection() },
  { keys: "arrowdown", when: "noField", run: () => { if (!cur()) return false; select(S.sel < 0 ? Math.floor($("gridBody").scrollTop / ROW_H) : S.sel + 1, false); } },
  { keys: "j", when: "noField", run: () => { if (!cur()) return false; select(S.sel < 0 ? Math.floor($("gridBody").scrollTop / ROW_H) : S.sel + 1, false); } },
  { keys: "arrowup", when: "noField", run: () => { if (!cur()) return false; select(Math.max(0, S.sel - 1), false); } },
  { keys: "k", when: "noField", run: () => { if (!cur()) return false; select(Math.max(0, S.sel - 1), false); } },
  { keys: "pagedown", when: "noField", run: () => { if (!cur()) return false; select(Math.min(S.matched - 1, (S.sel < 0 ? 0 : S.sel) + gridStep()), false); } },
  { keys: "pageup", when: "noField", run: () => { if (!cur()) return false; select(Math.max(0, S.sel - gridStep()), false); } },
  { keys: "ctrl+home", when: "noField", run: () => { if (!cur()) return false; select(0, false); } },
  { keys: "ctrl+end", when: "noField", run: () => { if (!cur()) return false; select(S.matched - 1, false); } },
  { keys: "enter", when: "noField", run: () => { if (!cur() || S.sel < 0 || document.activeElement?.closest("button,a,[role=tab]")) return false; openDrawer(S.sel); } },
].forEach(d => Shortcuts.add(d));

/* ------------------------------------------------------------------ presence
   The EXE has no window. This stream tells it a tab is open; when the last tab
   closes, the server stops by itself shortly afterwards. */
function startPresence() {
  let fails = 0;
  try {
    const es = new EventSource("/api/events"); // authenticated by the session cookie
    es.onopen = () => { fails = 0; };
    es.onerror = async () => {
      if (++fails < 3) return;
      try { const r = await fetch("/api/info"); if (r.status === 401) throw 0; fails = 0; }
      catch { es.close(); serverGone(); }
    };
  } catch {}
}

/* ------------------------------------------------------------------ boot */
(async function boot() {
  applyTz(S.tz);
  if (pref.get("side", true) === false) { $("work").classList.add("noside"); $("btnSide").classList.add("off"); $("btnSide").title = "Show the left pane (S or Ctrl+K)"; }
  $("optParser").value = pref.get("parser", "auto");
  $("optMessages").checked = pref.get("messages", true);
  $("optParser").onchange = () => pref.set("parser", $("optParser").value);
  $("optMessages").onchange = () => pref.set("messages", $("optMessages").checked);
  try {
    const r = await fetch("/api/session");
    if (r.ok) TOKEN = (await r.json()).token || "";
  } catch {}
  if (WEB && !TOKEN) {
    document.body.innerHTML = `<div class="fatal">${stateHTML({ icon: "error", error: true, title: "The viewer could not start",
      text: "This browser could not run the viewer. Use a current version of Chrome, Edge, Firefox or Safari, or use the desktop edition." })}</div>`;
    return;
  }
  if (!TOKEN) {
    document.body.innerHTML = `<div class="fatal">${stateHTML({ icon: "error", error: true, title: "This page needs a session key",
      text: "Open the viewer by double-clicking <b>EVTX_Log_Viewer.exe</b>; it opens your browser with a private, one-time address.", textHTML: true })}</div>`;
    return;
  }
  try { S.info = await api("/api/info"); } catch (e) { return; }
  // Persist preferences in the EXE's prefs.json (the random port makes every
  // launch a new browser origin, so localStorage alone would start empty).
  const pushPrefs = debounce(() => api("/api/prefs", { method: "PUT", body: pref.dump() }).catch(() => {}), 600);
  pref.onChange = pushPrefs;
  addEventListener("storage", e => { if (!e.key || e.key.startsWith("evtx.")) pushPrefs(); }); // changes made in the white paper tab
  if (!window.__EVTX_PREFS_LOADED) pushPrefs(); // first run, or prefs.js unavailable: write what we have
  if (!WEB) startPresence();
  $("ver").textContent = "v" + S.info.version;
  document.querySelectorAll("a.support-link").forEach(a => { if (SUPPORT_URL) a.href = SUPPORT_URL; else a.remove(); });
  if (WEB) {
    for (const id of ["emptyPC", "emptyPath", "btnQuit"]) $(id).classList.add("hidden");
    document.querySelector(".empty-more")?.classList.add("hidden");
    $("envNote").innerHTML = `<span class="sdot ok" aria-hidden="true"></span>Runs in your browser · files stay on this device and are never uploaded · <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer#desktop-edition" target="_blank" rel="noopener">Desktop edition</a> for live logs and rendered messages`;
    setStatus("Ready · running in your browser — nothing is uploaded");
  } else $("envNote").innerHTML = S.info.apiAvailable
    ? `<span class="sdot ok" aria-hidden="true"></span>Windows Event Log API ready on <b>${esc(S.info.host)}</b>`
    : `<span class="sdot warn" aria-hidden="true"></span>Built-in parser on ${esc(S.info.os)} · rendered messages need the Windows Event Log API`;
  if (!S.info.apiAvailable) for (const id of ["emptyPC"]) { $(id).disabled = true; $(id).title = "Requires Windows"; }
  if (!WEB) setStatus(`Ready · local server 127.0.0.1:${S.info.port}`);
  await refreshLogsOnce();
  if (S.tabs.length) activate(S.tabs[0].key, { force: true });
  startPolling();
  renderTabs();
})();
