<p align="center">
  <img src="build/app.png" alt="EVTX Log Viewer icon" width="96" height="96">
</p>

<h1 align="center">EVTX Log Viewer</h1>

<p align="center">
  A fast, portable Windows Event Log (<code>.evtx</code>) viewer. One EXE, nothing to install, and your logs never leave your computer.
</p>

<p align="center">
  <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/kmwaseem15/EVTX-Log-Viewer?label=release"></a>
  <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/kmwaseem15/EVTX-Log-Viewer/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
  <img alt="Platform: Windows" src="https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-0078D6">
</p>

<p align="center">
  <img src="docs/images/workspace-dark.png" alt="EVTX Log Viewer workspace with a log open, filters, timeline and event grid" width="900">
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

## Download and run

1. Download `EVTX_Log_Viewer.exe` and `SHA256SUMS.txt` from the [latest release](https://github.com/kmwaseem15/EVTX-Log-Viewer/releases/latest).
2. **Verify it** (PowerShell): `Get-FileHash .\EVTX_Log_Viewer.exe -Algorithm SHA256`. The hash must match `SHA256SUMS.txt`. Each release also carries a signed build-provenance attestation, which you can check with `gh attestation verify EVTX_Log_Viewer.exe -R kmwaseem15/EVTX-Log-Viewer`.
3. Double-click it. Your browser opens the viewer. Close the tab when you're done, and the app stops by itself.

> **Windows SmartScreen.** Code signing through the [SignPath Foundation](https://signpath.org) is being set up (see the [code signing policy](CODE_SIGNING_POLICY.md)). Until a release is signed, Windows may show *"Windows protected your PC"*. Verify the hash, then choose *More info → Run anyway*, or build it yourself (below). A signed EXE shows **SignPath Foundation** under *Properties → Digital Signatures*.

**Requirements:** Windows 10 (1803+), Windows 11 or Windows Server 2016+, 64-bit, and a current Edge, Chrome or Firefox. Administrator rights are only needed to read this PC's live Security log.

## Build from source

The build is **reproducible**: the same source and Go version always produce a byte-identical EXE, so your build's SHA-256 matches the official release. (`-buildvcs=false` keeps Git metadata out of the binary, so a Git clone and the source zip build identically.)

- **Windows, no setup:** run `Build.bat`. It downloads portable Go 1.24.7 from Google (checksum-verified) into `.toolchain\` and builds `EVTX_Log_Viewer.exe`.
- **Any OS with Go 1.24.7:**
  ```sh
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o EVTX_Log_Viewer.exe .
  ```
- **Tests:** `go test -race ./...`

The code uses the Go standard library only: no third-party Go modules and no JavaScript frameworks.

## Documentation

| | |
|---|---|
| [Help Center](HELP.md) | Using the app: adding logs, search syntax, merge, bookmarks, exports, shortcuts, troubleshooting, FAQ |
| [Architecture](docs/ARCHITECTURE.md) | How it works inside: components, parsers, query engine, security model, build |
| [Privacy Policy](PRIVACY.md) · [Terms of Use](TERMS.md) · [Acceptable Use](ACCEPTABLE_USE.md) | What the app does with data (nothing leaves your PC) and the rules for using it |
| [Security Policy](SECURITY.md) | Reporting vulnerabilities privately and verifying downloads |
| [Code Signing Policy](CODE_SIGNING_POLICY.md) | Who signs official builds, and how to check a signature |

The same Help and policy pages are built into the app and work offline.

## Contributing

Contributions are welcome: bug reports, ideas and pull requests. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md). **Never attach real event logs or personal data to issues.** Report security problems privately (see [SECURITY.md](SECURITY.md)).

## Code signing policy

Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). Committer, reviewer and approver: [Khan Waseem](https://github.com/kmwaseem15). This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it. Details: [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md).

## Support the project

EVTX Log Viewer is free and open source, and it stays that way. If it saves you time, you can support its development:

- [Sponsor on GitHub](https://github.com/sponsors/kmwaseem15)
- Star the repository and share it with your team
- Report bugs and suggest features in [Issues](https://github.com/kmwaseem15/EVTX-Log-Viewer/issues) or [Discussions](https://github.com/kmwaseem15/EVTX-Log-Viewer/discussions)

## License and attribution

Copyright 2026 [Khan Waseem](https://github.com/kmwaseem15). Licensed under the [Apache License 2.0](LICENSE). Copies and derivative works must keep the copyright notices and the [NOTICE](NOTICE) file. The name *EVTX Log Viewer* and its icon identify this original project; see [TRADEMARKS.md](TRADEMARKS.md). Third-party components are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

*Microsoft* and *Windows* are trademarks of the Microsoft group of companies. This project is not affiliated with or endorsed by Microsoft.
