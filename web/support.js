// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

/* Support page: reads support.json, draws the UPI QR code locally (vendor/qrcode.js),
   and shows only the payment options that are configured. No third-party scripts. */
(function () {
  "use strict";
  var $ = function (id) { return document.getElementById(id); };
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
    if (!cfg || !VPA.test(cfg.id || "")) return false;
    var payee = encodeURIComponent((cfg.payee || "").slice(0, 60));
    var note = encodeURIComponent((cfg.note || "").slice(0, 60));
    var draw = function (amount) {
      var link = "upi://pay?pa=" + cfg.id + (payee ? "&pn=" + payee : "") + "&cu=INR" + (note ? "&tn=" + note : "") + (amount ? "&am=" + amount.toFixed(2) : "");
      var q = qrcode(0, "M"); q.addData(link); q.make();
      $("qr").innerHTML = q.createSvgTag({ cellSize: 4, margin: 2, scalable: true, alt: "UPI QR code" + (amount ? " for ₹" + amount : "") });
      $("upiOpen").href = link;
    };
    $("upiId").textContent = cfg.id;
    $("upiCopy").onclick = function () {
      var done = function () { $("upiCopy").textContent = "Copied"; setTimeout(function () { $("upiCopy").textContent = "Copy"; }, 1500); };
      if (navigator.clipboard) navigator.clipboard.writeText(cfg.id).then(done, function () {}); 
    };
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

  fetch("support.json", { cache: "no-cache" }).then(function (r) { return r.json(); }).then(function (c) {
    var any = upi(c.upi, c.amountsINR);
    any = razorpay(c.razorpay) || any;
    any = paypal(c.paypal, c.amountsUSD) || any;
    if (!any) $("noPay").classList.remove("hidden");
  }).catch(function () { $("noPay").classList.remove("hidden"); });
})();
