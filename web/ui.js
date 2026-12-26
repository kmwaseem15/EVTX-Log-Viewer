// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* =========================================================================
   EVTX Log Viewer — shared UI module
   One implementation of: preferences, theme switching (live across tabs),
   toasts, modal / confirm dialogs (focus trap, Esc, focus return),
   clipboard, and the keyboard-shortcut registry.
   Loaded before app.js; exposes plain globals so pages stay framework-free.
   ========================================================================= */
"use strict";

/* ---- HTML escaping (all event text is escaped before display) ---------- */
function esc(v) { return String(v ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])); }

/* ---- preferences (localStorage; every access guarded) -------------------
   Existing keys are kept as they are (evtx.theme, evtx.tz, evtx.cols, …).
   New UI preferences live under one separate key: evtx.ui.v1               */
const pref = {
  onChange: null, // set by app.js: pushes all preferences to the EXE (prefs.json)
  get(k, d) { try { const v = localStorage.getItem("evtx." + k); return v === null ? d : JSON.parse(v); } catch { return d; } },
  set(k, v) { try { localStorage.setItem("evtx." + k, JSON.stringify(v)); } catch {} this.onChange && this.onChange(); },
  remove(k) { try { localStorage.removeItem("evtx." + k); } catch {} this.onChange && this.onChange(); },
  dump() {
    const o = {};
    try {
      for (let i = 0; i < localStorage.length; i++) {
        const k = localStorage.key(i);
        if (!k || !k.startsWith("evtx.") || k.startsWith("evtx._")) continue;
        try { o[k.slice(5)] = JSON.parse(localStorage.getItem(k)); } catch {}
      }
    } catch {}
    return o;
  }
};
const uiPref = {
  KEY: "ui.v1",
  all() { const v = pref.get(this.KEY, {}); return v && typeof v === "object" ? v : {}; },
  get(k, d) { const v = this.all()[k]; return v === undefined ? d : v; },
  set(k, v) { const a = this.all(); a[k] = v; pref.set(this.KEY, a); }
};

/* ---- theme ---------------------------------------------------------------
   No saved choice = follow the OS (no data-theme attribute). A saved choice
   sets data-theme. Changes made in one tab apply live in every other tab.  */
const Theme = {
  listeners: [],
  saved() { const t = pref.get("theme", null); return t === "light" || t === "dark" ? t : null; },
  effective() {
    const t = document.documentElement.dataset.theme;
    if (t === "light" || t === "dark") return t;
    return window.matchMedia && matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  },
  apply(t) {
    if (t === "light" || t === "dark") document.documentElement.dataset.theme = t;
    else delete document.documentElement.dataset.theme;
    this.listeners.forEach(fn => { try { fn(this.effective()); } catch {} });
  },
  set(t) { if (t) pref.set("theme", t); else pref.remove("theme"); this.apply(t); },
  toggle() { this.set(this.effective() === "dark" ? "light" : "dark"); },
  onChange(fn) { this.listeners.push(fn); },
  init() {
    this.apply(this.saved());
    window.addEventListener("storage", e => { if (e.key === "evtx.theme") this.apply(this.saved()); });
    if (window.matchMedia) matchMedia("(prefers-color-scheme: dark)").addEventListener?.("change", () => { if (!this.saved()) this.apply(null); });
  }
};
Theme.init();

/* ---- toasts (announced to assistive tech) ------------------------------- */
function toast(msg, kind = "", ms = 3800) {
  const host = document.getElementById("toasts"); if (!host) return;
  const t = document.createElement("div");
  t.className = "toast " + kind;
  t.setAttribute("role", kind === "err" ? "alert" : "status");
  t.textContent = msg;
  host.appendChild(t);
  setTimeout(() => { t.style.opacity = "0"; t.style.transition = "opacity var(--duration-normal)"; setTimeout(() => t.remove(), 260); }, ms);
}

/* ---- clipboard ------------------------------------------------------------ */
async function copyText(text, msg) {
  try { await navigator.clipboard.writeText(text); }
  catch { const ta = document.createElement("textarea"); ta.value = text; document.body.appendChild(ta); ta.select(); document.execCommand("copy"); ta.remove(); }
  toast(msg || "Copied", "ok", 1800);
}

/* ---- modal / confirm (WAI-ARIA dialog pattern) ---------------------------- */
const Modal = { returnFocus: null, onClose: null };
const FOCUSABLE = 'a[href],button:not([disabled]),input:not([disabled]):not([type=hidden]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])';
function modal(html, wide, opts = {}) {
  const back = document.getElementById("modalBack"), box = document.getElementById("modal");
  if (back.classList.contains("hidden")) Modal.returnFocus = document.activeElement;
  box.className = "modal" + (wide ? " wide" : "");
  box.innerHTML = html;
  const h = box.querySelector("h2");
  if (h) { h.id = "modalTitle"; box.setAttribute("aria-labelledby", "modalTitle"); } else box.removeAttribute("aria-labelledby");
  back.classList.remove("hidden");
  box.querySelectorAll("[data-close]").forEach(b => b.onclick = () => closeModal());
  Modal.onClose = opts.onClose || null;
  const first = box.querySelector("[autofocus]") || box.querySelector("input:not([type=checkbox]),select,button.primary") || box.querySelector(FOCUSABLE);
  box.scrollTop = 0; // long dialogs open at their title, even when the main button is at the end
  setTimeout(() => (first || box).focus({ preventScroll: true }), 30);
}
function closeModal() {
  const back = document.getElementById("modalBack"); if (back.classList.contains("hidden")) return;
  back.classList.add("hidden");
  document.getElementById("modal").innerHTML = "";
  const cb = Modal.onClose; Modal.onClose = null; if (cb) cb();
  const rf = Modal.returnFocus; Modal.returnFocus = null;
  if (rf && document.contains(rf)) try { rf.focus(); } catch {}
}
function modalOpen() { const b = document.getElementById("modalBack"); return b && !b.classList.contains("hidden"); }
function confirmModal(title, text, ok = "OK", danger) {
  return new Promise(res => {
    const done = v => { Modal.onClose = null; closeModal(); res(v); };
    modal(`<h2>${esc(title)}</h2><p class="sub">${esc(text)}</p><div class="foot"><button class="btn ghost" id="cNo">Cancel</button><button class="btn ${danger ? "danger" : "primary"}" id="cYes">${esc(ok)}</button></div>`,
      false, { onClose: () => res(false) });
    document.getElementById("cNo").onclick = () => done(false);
    document.getElementById("cYes").onclick = () => done(true);
  });
}
document.addEventListener("DOMContentLoaded", () => {
  const back = document.getElementById("modalBack"); if (!back) return;
  back.addEventListener("mousedown", e => { if (e.target === back) closeModal(); });
  // focus trap
  back.addEventListener("keydown", e => {
    if (e.key !== "Tab") return;
    const items = [...document.getElementById("modal").querySelectorAll(FOCUSABLE)].filter(el => el.offsetParent !== null);
    if (!items.length) { e.preventDefault(); return; }
    const first = items[0], last = items[items.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  });
});

/* ---- keyboard shortcuts --------------------------------------------------
   Shortcuts.add({ keys:"ctrl+k", when:"always"|"noField", run(e) }).
   Esc is handled in one place: dialog → popover → app-specific handlers.   */
const Shortcuts = {
  list: [],
  add(def) { this.list.push(def); },
  match(def, e) {
    const parts = def.keys.toLowerCase().split("+");
    const key = parts.pop();
    const want = { ctrl: parts.includes("ctrl"), alt: parts.includes("alt"), shift: parts.includes("shift") };
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key.toLowerCase();
    if ((e.ctrlKey || e.metaKey) !== want.ctrl || e.altKey !== want.alt) return false;
    if (want.shift && !e.shiftKey) return false;
    if (key === "digit") return /^[1-9]$/.test(e.key);
    return k === key;
  }
};
document.addEventListener("keydown", e => {
  if (e.isComposing) return;
  const inField = /INPUT|TEXTAREA|SELECT/.test(document.activeElement?.tagName || "") || document.activeElement?.isContentEditable;
  if (e.key === "Escape" && modalOpen()) { e.preventDefault(); closeModal(); return; }
  for (const d of Shortcuts.list) {
    if (!Shortcuts.match(d, e)) continue;
    if (d.when === "noField" && inField) continue;
    if (d.when !== "inModal" && modalOpen() && e.key !== "Escape") continue;
    if (d.run(e) !== false) { if (!d.passive) e.preventDefault(); return; }
  }
});
