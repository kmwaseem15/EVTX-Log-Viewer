<!-- Images use pinned jsDelivr links, not relative paths: some networks block raw.githubusercontent.com. See docs/PUBLISHING.md, section 5. -->
<p align="center">
  <img src="https://cdn.jsdelivr.net/gh/kmwaseem15/EVTX-Log-Viewer@3b1d979f45289a69ea12cdaab531207584ede9b2/build/app.png" alt="EVTX Log Viewer icon" width="96" height="96">
</p>

<h1 align="center">EVTX Log Viewer</h1>

<p align="center">
  A fast Windows Event Log (<code>.evtx</code>) viewer for your browser or desktop. Nothing to install, and your logs never leave your computer.
</p>

<p align="center">
  <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/kmwaseem15/EVTX-Log-Viewer?label=release"></a>
  <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/kmwaseem15/EVTX-Log-Viewer/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
  <img alt="Platform: Windows" src="https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-0078D6">
</p>

<p align="center">
  <img src="https://cdn.jsdelivr.net/gh/kmwaseem15/EVTX-Log-Viewer@3b1d979f45289a69ea12cdaab531207584ede9b2/docs/images/workspace-dark.png" alt="EVTX Log Viewer workspace with a log open, filters, timeline and event grid" width="900">
</p>

## Why

Event Viewer is slow with big logs, and it can't put System, Application and Security side by side. EVTX Log Viewer opens many logs at once, searches hundreds of thousands of events as you type, and **merges logs into one timeline**. It all runs in a private web page served by a single, windowless EXE on `127.0.0.1`.

## Features

- **Open anything:** `.evtx` files, `.zip` archives of them, whole folders, or this PC's live logs (System, Application, Security, Sysmon, PowerShell…).
- **One tab per log,** plus **Merge logs** to correlate several logs on one timeline, and **±5 min in all logs** around any event.
- **Fast search:** words, `"phrases"`, `-exclusions`, field search (`id:4625`, `provider:`, `data:`), Event ID ranges, level and audit filters, and a zoomable timeline.
- **Investigation tools:**
  - built-in **presets** (logon failures, cleared logs, new services, PowerShell 4104, Sysmon 1…) and your own saved filters;
  - **bookmarks** and a right-click menu;
  - Event Viewer–style details and XML.
- **Export:** CSV, JSON, XML, or a **ticket-ready Markdown summary** for Jira, ServiceNow or e-mail.
- **Two parsers:** the Windows Event Log API (rendered messages, like Event Viewer), with a built-in pure-Go BinXML parser as a fallback.
- **Private by design:** no internet connections, no telemetry, no accounts. Original logs are only read, never changed. Temporary copies are deleted automatically.
- Light and dark themes, keyboard shortcuts, and accessible (WCAG 2.2 AA) contrast and focus.

## Get it

EVTX Log Viewer comes in two editions built from the same code.

### Web edition

Runs entirely in your browser, with nothing to install. Your logs are read on your own device and never uploaded: the site is static files with no server behind it, and closing or reloading the tab clears everything. Use a current Edge, Chrome, Firefox or Safari.

The web edition opens `.evtx` and `.zip` files. It can't read this PC's live event logs, and events show their EventData fields but not the formatted message text, which only Windows can supply. Very large logs (more than a few hundred MB) work better in the desktop edition.

The web address will be added here once the site is live. To run it yourself, see [Build the web edition](#build-the-web-edition).

### Desktop edition

A single portable EXE for Windows. It adds reading this PC's live event logs, formatted message text, and opening files of any size in place.

**Option A — build it yourself (recommended, no SmartScreen warning).** Windows doesn't flag a program built on the same PC.

1. Download **Source code (zip)** from the [latest release](https://github.com/kmwaseem15/EVTX-Log-Viewer/releases/latest), or `git clone` the repository.
2. Right-click the zip → **Properties** → tick **Unblock** → **OK**. In PowerShell: `Unblock-File .\EVTX-Log-Viewer-*.zip`. This clears the "downloaded from the internet" mark so Windows doesn't block `Build.bat`.
3. Extract the zip and double-click **`Build.bat`**. The first run downloads portable Go (about 75 MB, checksum-verified) into `.toolchain\`; later builds take seconds.
4. Double-click the new **`EVTX_Log_Viewer.exe`**, or drop `.evtx` files, zips or a folder onto it. Your browser opens the viewer. Close the tab when you're done, and the app stops by itself about a minute later.

**Option B — prebuilt.**

1. Download `EVTX_Log_Viewer-<version>-windows-x64.zip` and `SHA256SUMS.txt` from the [latest release](https://github.com/kmwaseem15/EVTX-Log-Viewer/releases/latest).
2. Check the zip in PowerShell: `Get-FileHash .\EVTX_Log_Viewer-*-windows-x64.zip`. The hash must match `SHA256SUMS.txt`. You can also check the signed build-provenance attestation: `gh attestation verify EVTX_Log_Viewer-<version>-windows-x64.zip -R kmwaseem15/EVTX-Log-Viewer`.
3. Extract it and double-click `EVTX_Log_Viewer.exe`. The EXE isn't code-signed yet, so Windows may show *"Windows protected your PC"*: choose *More info → Run anyway*.

**Requirements:** Windows 10 (1803+), Windows 11 or Windows Server 2016+, 64-bit, and a current Edge, Chrome or Firefox. Administrator rights are only needed to read this PC's live Security log.

## Build from source

The build is **reproducible**: the same source and Go version always produce a byte-identical EXE, so your build's SHA-256 matches the official release. (`-buildvcs=false` keeps Git metadata out of the binary, so a Git clone and the source zip build identically.)

- **Windows, no setup:** run `Build.bat` (`Build.bat /?` lists the options: `/run`, `/test`, `/clean`). It downloads portable Go 1.27.5 from Google (checksum-verified) into `.toolchain\` and builds `EVTX_Log_Viewer.exe`.
- **Any OS with Go 1.27.5:**
  ```sh
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o EVTX_Log_Viewer.exe .
  ```
- **Tests:** `go test -race ./...`

### Build the web edition

```sh
python3 site/build_site.py            # writes dist/site/
python3 -m http.server -d dist/site   # then open http://localhost:8000
```

`main_wasm.go` runs the same Go server code inside the browser (WebAssembly), and `site/web-shim.js` answers the app's `/api` calls in the page with an in-memory file system. Deployment to Cloudflare Pages is in [docs/WEBSITE_SETUP.md](docs/WEBSITE_SETUP.md).

The code uses the Go standard library only: no third-party Go modules and no JavaScript frameworks.

## Documentation

| | |
|---|---|
| [Help Center](HELP.md) | Using the app: adding logs, search syntax, merge, bookmarks, exports, shortcuts, troubleshooting, FAQ |
| [Architecture](docs/ARCHITECTURE.md) | How it works inside: components, parsers, query engine, security model, build |
| [Privacy Policy](PRIVACY.md) · [Terms of Use](TERMS.md) · [Acceptable Use](ACCEPTABLE_USE.md) | What the app does with data (nothing leaves your PC) and the rules for using it |
| [Security Policy](SECURITY.md) | Reporting vulnerabilities privately and verifying downloads |
| [Changelog](CHANGELOG.md) | What changed in each release |
| [Publishing guide](docs/PUBLISHING.md) | For the maintainer: releases, website, payment details, security |
| [Code Signing Policy](CODE_SIGNING_POLICY.md) | Current signing status, and how builds are verified |
| [Donation & Refund Policy](DONATIONS.md) | How voluntary support payments and refunds work |

The same Help and policy pages are built into the app and work offline.

## Contributing

Contributions are welcome: bug reports, ideas and pull requests. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md). **Never attach real event logs or personal data to issues.** Report security problems privately (see [SECURITY.md](SECURITY.md)).

## Support the project

EVTX Log Viewer is free and open source, with no ads, no tracking and no paid tier. If it saves you time, you can help keep it going.

<table>
<tr>
<td width="210" align="center"><img src="https://cdn.jsdelivr.net/gh/kmwaseem15/EVTX-Log-Viewer@3b1d979f45289a69ea12cdaab531207584ede9b2/docs/images/support-upi.png" alt="UPI QR code to support EVTX Log Viewer" width="190"></td>
<td>

**UPI (India):** scan with Google Pay, PhonePe, Paytm, BHIM or your bank's app. Before you pay, check that the app names **Khan Waseem** as the receiver.

**Card or PayPal:** these appear on the app's **Support** page (the heart button) once they're set up.

**Free ways to help:** star the repository, share it with your team, and report bugs or ideas in [Issues](https://github.com/kmwaseem15/EVTX-Log-Viewer/issues) and [Discussions](https://github.com/kmwaseem15/EVTX-Log-Viewer/discussions).

</td>
</tr>
</table>

> **Official payment details appear only here and on the app's Support page.** The project never sends UPI collect requests and never asks for a PIN, OTP or card number. Support is a voluntary gift; see the [Donation & Refund Policy](DONATIONS.md).

## License and attribution

Copyright 2026 [Khan Waseem](https://github.com/kmwaseem15). Licensed under the [Apache License 2.0](LICENSE). Copies and derivative works must keep the copyright notices and the [NOTICE](NOTICE) file. The name *EVTX Log Viewer* and its icon identify this original project; see [TRADEMARKS.md](TRADEMARKS.md). Third-party components are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

*Microsoft* and *Windows* are trademarks of the Microsoft group of companies. This project is not affiliated with or endorsed by Microsoft.
