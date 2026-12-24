// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* Support page: reads support.json, draws the UPI QR code locally (vendor/qrcode.js),
   and shows only the payment options that are configured. No third-party scripts. */
(function () {
  "use strict";
  var $ = function (id) { return document.getElementById(id); };
  // SHA-256 of the official payment details, written by docs/build_support.py.
  // If support.json is changed without it, no payment option is shown at all.
  var PIN = "2cd60aa7b6029d52482efcc1c7c11d1a1e73b52fb676434243fbba5287c15faa";
  var VPA = /^[A-Za-z0-9._-]{2,256}@[A-Za-z][A-Za-z0-9.-]{1,64}$/;
  var https = function (u) { return typeof u === "string" && /^https:\/\/[^\s"'<>]+$/.test(u); };

  function chips(host, amounts, fmt, onPick) {
    var all = [null].concat(amounts || []);
    all.forEach(function (a, i) {
      var b = document.createElement("button");
      b.type = "button"; b.className = "chip" + (i === 0 ? " on" : "");
      b.textContent = a === null ? "Any amount" : fmt(a);
      b.setAttribute("aria-pressed", i === 0 ? "true" : "false");
      b.onclick = function () {
        host.querySelectorAll(".chip").forEach(function (c) { c.classList.remove("on"); c.setAttribute("aria-pressed", "false"); });
        b.classList.add("on"); b.setAttribute("aria-pressed", "true");
        onPick(a);
      };
      host.appendChild(b);
    });
  }

  function upi(cfg, amountsINR) {
    var id = cfg ? (cfg.user || "") + "@" + (cfg.handle || "") : "";
    if (!VPA.test(id)) return false;
    var payee = encodeURIComponent((cfg.payee || "").slice(0, 60));
    var note = encodeURIComponent((cfg.note || "").slice(0, 60));
    var draw = function (amount) {
      var link = "upi://pay?pa=" + id + (payee ? "&pn=" + payee : "") + "&cu=INR" + (note ? "&tn=" + note : "") + (amount ? "&am=" + amount.toFixed(2) : "");
      var q = qrcode(0, "M"); q.addData(link); q.make();
      $("qr").innerHTML = q.createSvgTag({ cellSize: 4, margin: 2, scalable: true, alt: "UPI QR code" + (amount ? " for ₹" + amount : "") });
      $("upiOpen").href = link;
    };
    // The ID stays hidden until asked for; most people scan the code instead.
    $("upiShow").onclick = function () {
      $("upiId").textContent = id;
      $("upiShow").classList.add("hidden"); $("upiCopy").classList.remove("hidden"); $("upiCopy").focus();
    };
    $("upiCopy").onclick = function () {
      if (!navigator.clipboard) return;
      navigator.clipboard.writeText(id).then(function () {
        $("upiCopy").classList.add("done"); $("upiCopied").textContent = "Copied";
        setTimeout(function () { $("upiCopy").classList.remove("done"); $("upiCopied").textContent = ""; }, 1600);
      }, function () {});
    };
    $("upiPayee").textContent = cfg.payee || "";
    chips($("chipsINR"), amountsINR, function (a) { return "₹" + a.toLocaleString("en-IN"); }, draw);
    draw(null);
    // The deep link only works on phones with a UPI app.
    if (window.matchMedia && matchMedia("(pointer: coarse)").matches) $("upiOpen").classList.remove("hidden");
    $("cardUPI").classList.remove("hidden");
    return true;
  }

  function razorpay(url) {
    if (!https(url)) return false;
    $("rzpLink").href = url;
    $("cardRzp").classList.remove("hidden");
    return true;
  }

  function paypal(url, amountsUSD) {
    if (!https(url)) return false;
    var base = url.replace(/\/+$/, "");
    var set = function (a) { $("ppLink").href = /paypal\.me\//i.test(base) && a ? base + "/" + a + "USD" : base; };
    chips($("chipsUSD"), amountsUSD, function (a) { return "$" + a; }, set);
    set(null);
    $("cardPayPal").classList.remove("hidden");
    return true;
  }

  function digest(c) {
    var u = c.upi || {};
    var text = [u.user, u.handle, u.payee, c.razorpay, c.paypal].map(function (v) { return v || ""; }).join("\n");
    return crypto.subtle.digest("SHA-256", new TextEncoder().encode(text)).then(function (h) {
      return Array.from(new Uint8Array(h), function (b) { return b.toString(16).padStart(2, "0"); }).join("");
    });
  }

  fetch("support.json", { cache: "no-cache" }).then(function (r) { return r.json(); }).then(function (c) {
    return digest(c).then(function (h) {
      if (h !== PIN) { $("tampered").classList.remove("hidden"); $("payNote").classList.add("hidden"); return; }
      var any = upi(c.upi, c.amountsINR);
      any = razorpay(c.razorpay) || any;
      any = paypal(c.paypal, c.amountsUSD) || any;
      if (!any) $("noPay").classList.remove("hidden");
    });
  }).catch(function () { $("noPay").classList.remove("hidden"); });
})();
