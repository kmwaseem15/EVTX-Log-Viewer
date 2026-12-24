# Security Policy

**EVTX Log Viewer** · Effective 24 December 2026

## Supported versions

Security fixes are made in the **latest release** only. Please update before reporting.

## Reporting a vulnerability

Please **do not** open a public issue for security problems.

1. Go to the project's repository at [github.com/kmwaseem15/EVTX-Log-Viewer](https://github.com/kmwaseem15/EVTX-Log-Viewer) → **Security** tab → **Report a vulnerability**. This uses GitHub's private vulnerability reporting, so only the maintainers can see your report.
2. Describe the problem, the version, the steps to reproduce it and the impact.
3. **Never include real event logs or personal data.** Use synthetic or sample logs.

You can expect an acknowledgement within **7 days**, and a fix or an agreed plan within **90 days**. Unless you prefer to stay anonymous, you will be credited in the release notes.

## How the app protects you

- **Local only:** the app listens on `127.0.0.1`, on a random port, and refuses other host names (protection against DNS rebinding). It makes no outbound connections.
- **Session security:**
  - the one-time launch key is exchanged for a per-port `HttpOnly`, `SameSite=Strict` cookie;
  - changes also need a separate request token;
  - all comparisons are constant-time.
- **Browser hardening:** a strict Content-Security-Policy with no inline script, plus `nosniff` and `no-referrer`.
- **Input limits:**
  - uploads up to 8 GB;
  - zip archives up to 256 members, 4 GB each and 8 GB in total;
  - nested zips are refused;
  - zip paths cannot escape the session folder.
- **Data hygiene:** temporary copies live in a private per-session folder and are deleted on close. Folders left by crashed runs are cleaned up at the next start.
- **Read-only:** original log files are never modified.

## Payment details

The project's official payment details appear only in the repository's README and on the app's **Support** page. The page checks them against a pinned fingerprint and hides them if they were changed. The project never sends UPI collect requests, and never asks for a PIN, OTP, card number or remote access. If you find a copy with different details, report it as described above.

## Verifying a download

Official builds are published only on the repository's **Releases** page. Each release includes `SHA256SUMS.txt`. The build is reproducible, so building the published source with `Build.bat` gives the same SHA-256 as an unsigned official EXE. Releases signed through the SignPath Foundation also include `REPRODUCIBLE_BUILD.txt` with the SHA-256 of that unsigned build, and show **SignPath Foundation** under *Properties → Digital Signatures*. See the [Code Signing Policy](https://github.com/kmwaseem15/EVTX-Log-Viewer/blob/main/CODE_SIGNING_POLICY.md).

Check a download in PowerShell:

```powershell
Get-FileHash .\EVTX_Log_Viewer.exe -Algorithm SHA256
```

The value must match the one in `SHA256SUMS.txt`. Never run copies from other sources that claim to be official.
