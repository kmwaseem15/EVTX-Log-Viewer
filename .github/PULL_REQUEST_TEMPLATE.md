## What does this change?

<!-- A short description, and the issue it fixes (e.g. "Fixes #12"). -->

## Checklist

- [ ] `gofmt -l .` prints nothing; `go vet ./...` and `go test -race ./...` pass
- [ ] Every commit is signed off (`git commit -s`, see CONTRIBUTING.md)
- [ ] No new dependencies, no network calls beyond 127.0.0.1, no telemetry
- [ ] No real event logs or personal data in code, tests or screenshots
- [ ] User-facing changes are documented in `HELP.md` (and `python3 docs/build_pages.py` was run)
- [ ] New files carry the Apache-2.0 licence header
