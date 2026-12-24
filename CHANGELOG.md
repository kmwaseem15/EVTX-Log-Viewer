# Changelog

Notable changes in each release. Versions follow [semantic versioning](https://semver.org).

## 4.5.0 (24 December 2026)

### New
- **Redrawn app icon.** The three logs now flow into one timeline as a single shape, and the three-colour node stays readable down to 16 px. Taskbar, Explorer and browser-tab sizes each have their own drawing.
- **Drop a folder onto the EXE** (or pass it on the command line) to open every `.evtx` file in it. Items that can't be opened are now reported instead of being skipped silently.
- `--version` prints the version.
- `Build.bat` has `/test`, `/nopause` and `/?`. It says so when the viewer is still running, or when it was started from inside a zip.

### Changed
- Search matches are highlighted in **violet**, because amber already means Warning.
- The event details header puts source and time on separate lines.
- Built with **Go 1.27.5**, which includes the latest security fixes for the built-in web server and zip handling. `Build.bat` now checks the Go download against a fixed SHA-256.

### Fixed
- A Git clone on Windows now builds the same EXE, byte for byte, as the official one. Line endings used to differ.

### Safer support payments
- The Support page checks the payment details against a pinned fingerprint and hides them if they were changed.
- It says which receiver name to expect before you pay. The UPI ID is hidden until you ask for it.
- The contact address is protected from address harvesters. One click still opens an e-mail.

## 4.4.1 (15 December 2026)

- First public release under the Apache License 2.0.
- Added on 16 December, in the source only: the web edition, the Support page, and the Terms, Privacy and Donation & Refund policies.
