# Help Center

**EVTX Log Viewer**: a viewer for Windows event logs. Open `.evtx` files, search and filter them, merge several logs into one timeline, and export what matters. Everything runs on your own computer.

> **Two editions.** The **web edition** runs in your browser with nothing to install: steps 2–4 below apply, and your files never leave your device. The **desktop edition** (`EVTX_Log_Viewer.exe`) adds reading this PC's live logs, formatted message text and opening very large files in place. The web edition can't read live logs or show message text, because only Windows can supply them.

## 1. Quick start

1. **Start the app.** Double-click `EVTX_Log_Viewer.exe`. Nothing is installed and no window opens; your browser opens the viewer on a private local address.
2. **Add logs.** Click **Add files…** (or press `Ctrl+O`), or drag `.evtx` files or `.zip` archives onto the page. Each log opens in its own tab.
3. **Find events.** Type in the search box, enter Event IDs, or click a level such as *Error* in the left pane.
4. **Correlate.** Click **Merge logs** to view System, Application and Security together on one timeline.
5. **Finish.** Click the power button, or just close the browser tab; the app stops by itself about 90 seconds later and deletes its temporary files.

> **System requirements:** Windows 10 (1803 or later), Windows 11 or Windows Server 2016+, 64-bit. A current browser: Edge, Chrome or Firefox. No administrator rights are needed, except to read the *live* Security log.

## 2. Adding logs

| Method | How | Best for |
|---|---|---|
| **Add files…** | Start page button, the **+** button at the top right, `Ctrl+O`, or drag and drop | Most `.evtx` files and `.zip` archives |
| **Read from this PC…** | Start page button, or **+** → *Read from this PC…* | The live logs of the computer running the app: System, Application, Security, Sysmon, PowerShell… |
| **Open path…** | Start page button, or **+** → *Open path…*, then paste a path | Very large files (read in place, no copy) or a **folder** (adds every `.evtx` in it) |
| **Command line** | `EVTX_Log_Viewer.exe C:\Logs\System.evtx …`, or drop files onto the EXE icon | Opening logs straight from Explorer or scripts |

- **Zip archives:** every `.evtx` inside is added as its own tab (up to 256 files, 4 GB each and 8 GB in total). Zips inside zips are not opened.
- **Upload size:** files added with *Add files…* can be up to 8 GB. Use *Open path…* for anything larger.
- **The Security log** of this PC needs the app to run as administrator: right-click the EXE → *Run as administrator*. As a standard user, *Read from this PC* loads System and Application and tells you how to add Security.
- **Parsing options** (start page → *Parsing options*):
  - *Resolve rendered messages*: shows the same message text as Event Viewer, using the providers installed on this PC. Turn it off to load very large Security logs faster.
  - *Parser*: *Auto* uses the Windows Event Log API and falls back to the built-in parser; or force either one.

## 3. The workspace

- **Header:** the **+** button adds more logs, the circular arrow resets the session, **Local / UTC** switches the time zone, then theme, help and the power button.
- **Tabs:** one per log, named after the file. Double-click a name to rename it; `Delete` closes the focused tab. Closing a tab frees its memory and deletes its temporary copy.
- **Left pane:** log details (events, size, time span, parser), then **Level**, **Top Event IDs**, **Top Providers** and **Top Computers**, with live counts. Click an entry to filter by it. Hide or show the pane with `S` or `Ctrl+K`.
- **Timeline:** event volume over time, coloured by level. Hover for counts, drag across it to zoom into a time range, and double-click to reset. A marker shows where the selected event sits.
- **Event grid:**
  - Click a column header to sort, drag a header edge to resize, and use **Columns** to show or hide columns.
  - Click an Event ID or Record ID to copy it.
  - The grid stays smooth with hundreds of thousands of events.
- **Details drawer:** press `Enter` or click an event.
  - *General* mirrors Event Viewer.
  - *Details* lists every EventData field.
  - *XML* shows the full event, with copy buttons.
  
  Use `↑`/`↓` to move through events while the drawer is open.

## 4. Merging and pivoting

- **Merge logs** (`M`) combines any logs into one timeline, ordered by the time each event was created. A coloured **Source** column shows where each event came from. You can add or remove sources later.
- **±5 min in all logs** (in the details drawer or the right-click menu) opens a merged timeline around the selected event. This is the quickest way to see what happened in System, Application and Security at the same moment.

## 5. Searching and filtering

All filters combine (AND), apply as you type, and are kept separately for each tab. **Reset filters** (`Ctrl+Backspace`) clears them.

| You type | It finds |
|---|---|
| `logon failure` | Events containing **all** the words, in any field, ignoring case |
| `"exact phrase"` | The phrase as written |
| `-svchost` | Events **without** the word |
| `id:4625` · `record:1234` | An exact Event ID or Record ID |
| `provider:` `computer:` `channel:` `user:` `task:` `level:` `data:` `msg:` | The word in one field only (`data:` = EventData, `msg:` = message) |
| **Event IDs box:** `4624, 4625` · `4600-4700` · `!4688` | Listed IDs · a range · exclude |
| **Provider / Computer / Channel / User** boxes: `Kernel, Disk` · `!Defender` | "Contains"; comma means OR; `!` excludes |

- **Time:** the **Any time** chip sets a From/To range, *Last hour / 24 h / 7 days* of the log, or ±1/±5 minutes around the selected event.
- **More filters:** in a narrow window, Provider, Computer, Channel and User move behind **More filters**. Its badge counts the active ones.
- **Presets** (next to Reset filters) apply common investigations in one click:
  - logon failures (4625), successful logons (4624), special-privilege logons (4672) and account lockouts (4740);
  - audit log cleared (1102, 104);
  - new services (7045, 4697) and service crashes (7031, 7034);
  - scheduled tasks created (4698, 106) and unexpected shutdowns (41, 6008);
  - PowerShell script blocks (4104), Sysmon process creation, and errors & critical.
  
  **Save current filters as preset…** stores up to 30 of your own. Presets keep your current time range.

## 6. Bookmarks and quick actions

- **Bookmark** important events with the ☆ at the start of a row, the `B` key or the drawer's **Bookmark** button. This works in any tab, including merged views.
- **Bookmarked** (above the grid) then shows only those events in time order: an incident timeline in a few clicks. Bookmarks last until the session ends.
- **Right-click** an event, or press `Shift+F10` or the Menu key on the selected row, for:
  - Open details, Bookmark;
  - Only or Hide this Event ID;
  - Filter by provider or computer;
  - ±5 or ±1 min in all logs;
  - Copy row as text or Markdown.

## 7. Exporting and sharing

**Export** always uses the current view: the active tab, with its filters and sort order.

| Option | Result |
|---|---|
| **CSV** | Opens cleanly in Excel: source, record, time (UTC), level, Event ID, provider, task, computer, user, EventData, message |
| **JSON** | Every field, EventData as an object, message and raw XML |
| **XML** | Event Viewer "Save as XML" layout, with messages |
| **Copy filtered XML** | The same XML, copied to the clipboard |
| **Copy as Markdown summary** | Ticket-ready text: logs, filters, count, time span, plus a table of up to 500 events, for Jira, ServiceNow or e-mail |
| **Copy bookmarked as Markdown** | The same, for your bookmarked events |

> **Before sharing:** exports can contain user names, computer names, IP addresses and command lines. Filter to what is needed, and review or redact personal data first. See the [Privacy Policy](PRIVACY.md).

## 8. Time zone, theme and layout

- **Local / UTC:** switches every displayed time. Exports always include UTC.
- **Theme:** the half-circle button switches between light and dark.
- Your theme, time zone, columns, column widths, panel layout and presets are remembered between launches.

## 9. Keyboard shortcuts

| Keys | Action |
|---|---|
| `/` | Focus search |
| `↑` `↓` · `j` `k` | Move selection |
| `PgUp` `PgDn` · `Ctrl+Home` `Ctrl+End` | Page through events · first / last event |
| `Enter` | Open event details |
| `Esc` | Close details, dialogs and menus |
| `B` | Bookmark the selected event |
| `Shift+F10` · Menu key | Actions for the selected event |
| `Alt+1…9` | Switch tab |
| `M` | Merge logs |
| `Ctrl+O` | Add files |
| `Ctrl+Backspace` | Reset filters |
| `S` · `Ctrl+K` (also `Ctrl+B`) | Hide or show the left pane |
| `?` | Help |

## 10. Your data and settings

- **Logs are never sent anywhere.** The app listens only on your own computer (`127.0.0.1`) and makes no internet connections.
- **Temporary copies** of added logs are kept in `%TEMP%\EVTX_Log_Viewer\session-…`. They are deleted when you close a tab, reset the session or stop the app.
- **Preferences** are stored in `%APPDATA%\EVTX_Log_Viewer\prefs.json`. Delete this file to restore the defaults.
- **Original log files are only read, never changed.**

Details: [Privacy Policy](PRIVACY.md) · [Terms of Use](TERMS.md) · [Acceptable Use](ACCEPTABLE_USE.md).

## 11. Sessions and stopping the app

- **Reset session** (circular arrow) closes every log and filter and frees memory; the app keeps running.
- The **power button** stops the app immediately.
- When the last browser tab closes, the app stops by itself after about **90 seconds**.
- After it has stopped, reloading the old tab cannot bring it back: start the EXE again, which opens a new tab.

**Command-line options** (for troubleshooting or scripts):

| Option | Meaning |
|---|---|
| `--console` | Show a console window with the address and log messages |
| `--port N` | Use a fixed port instead of a random one |
| `--no-browser` | Do not open the browser automatically |
| `--idle-exit 5m` | Stop after this long without an open tab (`0` = never) |
| `--version` | Print the version and exit |
| `file.evtx`, `logs.zip` or a folder | Open these at start. You can also drop them onto the EXE; a folder opens every `.evtx` file in it |

## 12. Troubleshooting

| Problem | What to do |
|---|---|
| Windows shows "Windows protected your PC" (SmartScreen) | The EXE is unsigned, or newly signed and still building reputation. Check its SHA-256 against `SHA256SUMS.txt` (see the [Security Policy](SECURITY.md)), then *More info → Run anyway*, or build it yourself with `Build.bat`. |
| The browser didn't open | Run with `--console` and open the address it prints. |
| "This page needs a session key" | The tab has no session (for example, a different browser or a bookmarked address). Double-click the EXE again. |
| "EVTX Log Viewer has stopped" | It was shut down, or stopped after its tab was closed. Start the EXE again. |
| Security log: access denied | Run the EXE as administrator, or export the log with Event Viewer and open the file. |
| The Message column shows `Name=Value \| …` | The provider that writes the message isn't installed on this PC, or messages are turned off. The EventData is still complete. |
| Times look shifted | Check the **Local / UTC** switch. |
| A very large file is slow or won't upload | Use *Open path…* (no copy). Turn off *Resolve rendered messages* for very large Security logs. |
| Settings aren't remembered | Make sure `%APPDATA%\EVTX_Log_Viewer\` is writable. |

## 13. Frequently asked questions

**Does the app send my logs or any data anywhere?**
No. It has no telemetry, no update checks and no internet connections; see the [Privacy Policy](PRIVACY.md).

**Does it change my log files?**
No. It only reads them. Files added by upload are copied to a temporary folder, which is deleted afterwards.

**Does it work offline?**
Yes. Everything it needs is inside the EXE.

**Can I use it at work or for clients?**
Yes, under the open-source licence, provided you are authorised to access the logs. See the [Terms of Use](TERMS.md) and the [Acceptable Use Policy](ACCEPTABLE_USE.md).

**Can it open logs from another computer?**
Yes. Copy the `.evtx` files and open them. Messages are rendered with the providers installed on *this* PC; where a provider is missing, the EventData is shown instead.

**Is it really free? How can I support it?**
Yes. Every feature is free for everyone, with no ads or tracking. If it helps you, you can support the project by UPI, card or PayPal from the **Support** page (the heart button in the header). Support is a voluntary gift; see the [Donation & Refund Policy](DONATIONS.md).

**How do I know my download is genuine?**
Compare its SHA-256 with `SHA256SUMS.txt` on the official Releases page, or build it yourself from source; the build is reproducible.

## 14. Getting help

- **Questions and bugs:** open an issue on the project's GitHub repository at [github.com/kmwaseem15/EVTX-Log-Viewer](https://github.com/kmwaseem15/EVTX-Log-Viewer). **Never attach real logs or personal data**; use sample logs or describe the problem.
- **Security problems:** report them privately; see the [Security Policy](SECURITY.md).
- **Technical details:** the white paper (`guide.html`) and the architecture document cover how the app works inside.
