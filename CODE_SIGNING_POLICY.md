<!-- Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 -->
# Code signing policy

Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org).

Official Windows builds of EVTX Log Viewer (`EVTX_Log_Viewer.exe`) are built from this repository's source by GitHub Actions on GitHub-hosted runners, and are signed only after a maintainer approves each release. Only the files published on this repository's [Releases](https://github.com/kmwaseem15/EVTX-Log-Viewer/releases) page are official. A signed file shows **SignPath Foundation** as the publisher in its Windows file properties (*Properties → Digital Signatures*).

## Team roles

| Role | People |
|---|---|
| Committers and reviewers | [Khan Waseem (@kmwaseem15)](https://github.com/kmwaseem15) |
| Approvers | [Khan Waseem (@kmwaseem15)](https://github.com/kmwaseem15) |

Changes from outside contributors are reviewed by a committer before they are merged. Every signing request is approved by an approver. All team members use multi-factor authentication for GitHub and SignPath.

## Privacy

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.

EVTX Log Viewer serves its interface only on `127.0.0.1` (your own computer) and makes no network connections of its own. Links to this project's website open in your browser only when you click them. See the [Privacy Policy](PRIVACY.md).

## How builds are verified

- **Reproducible build:** building a release tag with `Build.bat` gives a byte-identical unsigned EXE. For signed releases, its SHA-256 is published in `REPRODUCIBLE_BUILD.txt`.
- **Build provenance:** each release EXE carries a signed GitHub attestation. Check it with `gh attestation verify EVTX_Log_Viewer.exe -R kmwaseem15/EVTX-Log-Viewer`.
- **Checksums:** `SHA256SUMS.txt` lists the SHA-256 of the published EXE.

Report a signed file that you believe is malicious or misused to the maintainer through [private vulnerability reporting](https://github.com/kmwaseem15/EVTX-Log-Viewer/security/advisories/new), and to SignPath Foundation at [signpath.org](https://signpath.org).
