# Contributing to EVTX Log Viewer

Thank you for helping! This guide explains how to contribute safely and efficiently.

## Ground rules

- **No real logs or personal data**, ever, in issues, pull requests, tests or screenshots. Use synthetic or public sample logs.
- **Security problems** go through private reporting, not issues; see [SECURITY.md](SECURITY.md).
- Be respectful; see the [Code of Conduct](CODE_OF_CONDUCT.md).

## How to contribute

1. **Discuss first** for anything bigger than a small fix: open an issue describing the problem or idea.
2. **Fork** the repository and create a branch from `main`.
3. **Make the change,** with tests where it makes sense.
4. **Check it locally:**
   ```sh
   gofmt -l .                 # must print nothing
   go vet ./...
   go test -race ./...
   GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o EVTX_Log_Viewer.exe .
   ```
5. **Sign off every commit** (Developer Certificate of Origin, below): `git commit -s`.
6. **Open a pull request** against `main` and fill in the template. The maintainer reviews every PR. CI must pass before merging.

**Files only the maintainer changes:** payment details, legal pages, the licence, `Build.bat`, the website build and everything in `.github/`. A check fails if a pull request from someone else touches them. If you see a problem there, please open an issue instead.

## Developer Certificate of Origin (DCO)

By adding `Signed-off-by: Your Name <you@example.com>` to a commit (`git commit -s`), you certify the [Developer Certificate of Origin 1.1](https://developercertificate.org/):

- you wrote the contribution, or have the right to submit it under the project's licence (Apache-2.0);
- you understand that the contribution and your sign-off are public and recorded permanently.

Contributions are accepted under the Apache License 2.0, the same as the rest of the project (Apache-2.0, section 5).

## Project conventions

- **No new dependencies.** Go standard library only; the front end is vanilla JavaScript and CSS with no frameworks or CDNs. The app must work fully offline.
- **Privacy guarantees are non-negotiable:** no network calls beyond `127.0.0.1`, no telemetry, and never modify original log files. A change that weakens these will not be merged.
- **Security:** no inline `<script>` or inline event handlers (the CSP blocks them), and every API route goes through the session guard. Add a test for each new endpoint.
- **Design system:** use the tokens in `web/tokens.css`; no hard-coded colours elsewhere. Keep WCAG 2.2 AA contrast and full keyboard access.
- **Docs:** user-facing changes update `HELP.md`; then run `python3 docs/build_pages.py` to regenerate the in-app pages. Architectural changes update `docs/ARCHITECTURE.md`.
- **New files** start with the licence header:
  ```
  // Copyright 2026 Khan Waseem
  // SPDX-License-Identifier: Apache-2.0
  ```
  If you substantially author a new file, you may add your own copyright line beneath it.
- **Reproducible build:** don't add anything that changes the binary between builds (timestamps, random IDs or similar).

## Releases

Only the maintainer creates releases; see [docs/PUBLISHING.md](docs/PUBLISHING.md). The release workflow builds the EXE on GitHub Actions and publishes it with `SHA256SUMS.txt` and a signed build-provenance attestation.
