# Changelog

Notable changes in each release. Versions follow [semantic versioning](https://semver.org).

## 4.6.1 (26 December 2026)

### Fixed
- An event with an invalid level number could be shown as another level, for example 258 as Error. Such numbers are now ignored.
- A request with a log number that is out of range is now rejected. It could reach another open log.
- "Copy as Markdown" lost a backslash from network paths such as `\\server\share`.
- The developer style guide page put text from its address into the page. The app's script rules already stopped it from running code.

## 4.6.0 (26 December 2026)

### New
- **Source lanes in merged view.** Under the timeline, one thin lane per log, in that log's colour, shows when each log was active. Pointing at the timeline lists the count per log.
- **New start-page figure.** Events from three logs run together into one timeline, and the lanes meet at the event under the pointer. It is drawn with the Hairline engine (MIT) and skips the animation when Windows is set to show no animations.

### Changed
- **Message is on screen in every view.** It now comes before Computer and Record ID; in a merged view it used to be cut off at the right edge.
- **Problems stand out.** Critical, Error, Warning and Audit Failure keep their coloured text. Information and Verbose rows have a coloured dot and plain text.
- Rows without a rendered message skip fields that are empty, `-`, a bare GUID or a copy of the time. Search, details and exports still use every field.
- When the details pane is open, the filter bar stays on one line by showing icons only.
- "No events match" now names the filters in use.
- Section titles are in sentence case, and the monospaced font is used for log data only.

### Fixed
- The Help window opened scrolled past its title.
- The most frequent Event IDs in the left pane looked selected when they were not.
- Levels with no events were too faint to read.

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
