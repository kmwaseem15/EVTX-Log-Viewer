// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* Help and policy pages: follow the theme chosen in the app (no inline script, for the CSP). */
try { var t = JSON.parse(localStorage.getItem("evtx.theme")); if (t === "light" || t === "dark") document.documentElement.dataset.theme = t; } catch (e) {}
