// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* Help and policy pages: follow the theme chosen in the app (no inline script, for the CSP). */
try { var t = JSON.parse(localStorage.getItem("evtx.theme")); if (t === "light" || t === "dark") document.documentElement.dataset.theme = t; } catch (e) {}

/* Contact address: shown as "name [at] host [dot] com"; the first click turns it into a mailto link. */
document.addEventListener("click", function (e) {
  var b = e.target.closest && e.target.closest("button.email"); if (!b) return;
  var addr = b.textContent.replace(" [at] ", "@").replace(" [dot] ", ".");
  var a = document.createElement("a"); a.className = "email"; a.href = "mailto:" + addr; a.textContent = addr;
  b.replaceWith(a); a.focus();
});
