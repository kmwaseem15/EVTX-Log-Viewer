// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* Help and policy pages: follow the theme chosen in the app (no inline script, for the CSP). */
try { var t = JSON.parse(localStorage.getItem("evtx.theme")); if (t === "light" || t === "dark") document.documentElement.dataset.theme = t; } catch (e) {}

/* Contact address: shown as "name [at] host [dot] com"; the first click turns it into a mailto link. */
document.addEventListener("click", function (e) {
  var b = e.target.closest && e.target.closest("button.email"); if (!b) return;
  var m = /^([\w.+-]+) \[at\] ([\w-]+) \[dot\] (\w+)$/.exec(b.textContent); if (!m) return;
  var a = document.createElement("a"); a.className = "email";
  a.href = "mailto:" + encodeURIComponent(m[1]) + "@" + encodeURIComponent(m[2]) + "." + encodeURIComponent(m[3]);
  a.textContent = m[1] + "@" + m[2] + "." + m[3];
  b.replaceWith(a); a.focus();
});
