# EVTX Log Viewer — Architecture & Technical Reference

> **Version:** 4.6.0 · **Document revision:** 2026-12-24 · **Platform:** Windows 10 (1803+) / 11 / Server 2016+, x64
> **Form factor:** one windowless EXE (~9.2 MB) that serves a private web UI on `127.0.0.1`
> **Language:** Go 1.26+ (standard library only) · vanilla HTML / CSS / JavaScript (no frameworks, no build step for the UI)
> **Source of truth:** [github.com/kmwaseem15/EVTX-Log-Viewer](https://github.com/kmwaseem15/EVTX-Log-Viewer) (Apache-2.0) · release packages contain the same tree under `source/` · **Expected EXE SHA-256 (Go 1.27.5):** `a0be576a139c54ad384174867f9620168edda5990513340f5599ac970b7c6331`
> **Audience:** maintainers and security reviewers. Section links use explicit anchors, so they work in any Markdown renderer.

---

## Table of contents

1. [What the app is](#1-what-the-app-is)
2. [Feature summary](#2-feature-summary)
3. [High-level architecture](#3-high-level-architecture)
4. [Repository layout](#4-repository-layout)
5. [Process lifecycle](#5-process-lifecycle)
6. [Backend components](#6-backend-components)
   - 6.1 [`main.go`: start-up, port, session key, shutdown](#61-maingo--start-up-port-session-key-shutdown)
   - 6.2 [`server.go`: HTTP layer, guards, API handlers](#62-servergo--http-layer-guards-api-handlers)
   - 6.3 [`store.go`: log store and ingestion pipeline](#63-storego--log-store-and-ingestion-pipeline)
   - 6.4 [`wevt_windows.go`: Windows Event Log API engine](#64-wevt_windowsgo--windows-event-log-api-engine)
   - 6.5 [`internal/binxml`: built-in EVTX / BinXML parser](#65-internalbinxml--built-in-evtx--binxml-parser)
   - 6.6 [`fastxml.go` + `event.go`: normalisation and event model](#66-fastxmlgo--eventgo--normalisation-and-event-model)
   - 6.7 [`query.go`: filter compiler, parallel scan, facets, merge, cache](#67-querygo--filter-compiler-parallel-scan-facets-merge-cache)
   - 6.8 [`security.go`: session, CSP, saved preferences](#68-securitygo--session-csp-saved-preferences)
   - 6.9 [Concurrency and lock map](#69-concurrency-and-lock-map)
7. [Frontend](#7-frontend)
   - 7.1 [Files and loading order](#71-files-and-loading-order)
   - 7.2 [Client state model](#72-client-state-model)
   - 7.3 [Tabs and the merged view](#73-tabs-and-the-merged-view)
   - 7.4 [Virtualised event grid](#74-virtualised-event-grid)
   - 7.5 [Timeline histogram](#75-timeline-histogram)
   - 7.6 [Details drawer](#76-details-drawer)
   - 7.7 [Shared UI module (`ui.js`)](#77-shared-ui-module-uijs)
   - 7.8 [Design system (`tokens.css`)](#78-design-system-tokenscss)
   - 7.9 [Accessibility](#79-accessibility)
   - 7.10 [Keyboard shortcuts](#710-keyboard-shortcuts)
   - 7.11 [Preferences and storage keys](#711-preferences-and-storage-keys)
8. [Local HTTP API reference](#8-local-http-api-reference)
9. [Data model reference](#9-data-model-reference)
10. [Search and filter language](#10-search-and-filter-language)
11. [Merge algorithm](#11-merge-algorithm)
12. [Exports](#12-exports)
13. [Security model](#13-security-model)
14. [Performance and memory](#14-performance-and-memory)
15. [Testing and validation](#15-testing-and-validation)
16. [Build system](#16-build-system)
17. [Command-line options](#17-command-line-options)
18. [Error handling and resilience](#18-error-handling-and-resilience)
19. [Known limitations](#19-known-limitations)
20. [Troubleshooting](#20-troubleshooting)
21. [Extending the app](#21-extending-the-app)
22. [History: v3 → v4.2](#22-history-v3--v42)
23. [Design decisions (ADRs)](#23-design-decisions-adrs)

---

<a id="1-what-the-app-is"></a>

## 1. What the app is

EVTX Log Viewer is a portable analyser for Windows Event Log files (`.evtx`). It is aimed at support and security engineers who receive log bundles from customer machines and need to answer questions such as *"what happened on this host between 10:02 and 10:07?"* across several logs at once.

Double-clicking `EVTX_Log_Viewer.exe`:

1. starts a private HTTP server bound to `127.0.0.1` on a **random free port**,
2. generates a **128-bit random session key** and a separate **128-bit request token**,
3. opens the default browser at `http://127.0.0.1:<port>/?k=<key>`, which the server immediately exchanges for an `HttpOnly` cookie and redirects to a clean `/`.

The EXE has **no window of its own** (GUI subsystem). It stops when the user clicks **Shut down** in the app, or about **90 seconds after the last browser tab closes**. Nothing is installed. Temporary data lives only in `%TEMP%\EVTX_Log_Viewer\session-<pid>-<id>\` and is deleted on exit.

---

<a id="2-feature-summary"></a>

## 2. Feature summary

| Area | Capability |
|---|---|
| **Inputs** | Upload one or many `.evtx` files; `.zip` archives of `.evtx`; open a file **or folder** by path (no upload copy); live channels from the local PC (System, Application, Security, Sysmon, PowerShell…); files dropped onto the EXE icon; files passed on the command line |
| **Parsing** | Windows Event Log API (same engine as Event Viewer and `Get-WinEvent`) with rendered messages; automatic fallback to a built-in pure-Go BinXML parser |
| **Multi-log** | Each log is a tab named after its file; per-tab filters, sort, scroll and selection; rename tabs; close tabs to free memory |
| **Merge** | Combine any 1…N logs into one timeline ordered by `TimeCreated` (100 ns precision), with a colour-coded **Source** column; add/remove sources live |
| **Triage** | Row context menu (right-click, `Shift+F10`, Menu key): only/hide Event ID, filter by provider/computer, ±5/±1 min in all logs, bookmark, copy as text/Markdown |
| **Presets** | 12 built-in investigations (logon failures, lockouts, log cleared, new services, PowerShell 4104, Sysmon 1…) plus up to 30 saved user presets |
| **Bookmarks** | Star events in any tab (`B`); **Bookmarked** shows only them, time-ordered across logs — an incident timeline |
| **Ticket export** | Copy the current view or the bookmarks as a Markdown summary (header + table) for Jira, ServiceNow or e-mail |
| **Filtering** | Free-text search (AND terms, phrases, exclusions, field prefixes); Event ID lists, ranges and exclusions; level and audit facets; provider/computer/channel/user filters; time range |
| **Analysis** | Stacked severity timeline with drag-to-zoom; top Event IDs, providers and computers; **±1 / ±5 min pivot** from any event into a merged view of all logs |
| **Details** | General / Details (EventData, UserData) / XML tabs; copy XML with the rendered message, the original XML, EventData or JSON |
| **Export** | CSV (Excel-friendly), JSON (with EventData and XML), XML (Event Viewer "Save as XML" layout); streamed from the server |
| **UX** | Light/dark themes (OS default, live sync across tabs), Local/UTC time, keyboard shortcuts, WCAG 2.2 AA, resizable columns and drawer, hideable side panel |
| **Security** | Loopback only, random port, HttpOnly session cookie + request token, Host-header check, hash-based CSP (no inline script), input size limits, no CORS, no outbound traffic |

---

<a id="3-high-level-architecture"></a>

## 3. High-level architecture

```mermaid
flowchart LR
  subgraph Browser["Browser tab (UI)"]
    UI["index.html<br/>app.js · ui.js<br/>tokens.css · app.css"]
  end

  subgraph EXE["EVTX_Log_Viewer.exe (single Go process)"]
    direction TB
    HTTP["HTTP server<br/>hostCheck → guard(key)"]
    API["API handlers<br/>server.go"]
    Q["Query engine<br/>query.go"]
    C["Result cache<br/>LRU × 24"]
    ST["Event store<br/>store.go"]
    SP[("XML spill files<br/>%TEMP%")]
    subgraph Parsers
      W["Windows Event Log API<br/>wevt_windows.go"]
      B["Built-in BinXML parser<br/>internal/binxml"]
    end
    N["Event-XML reader<br/>fastxml.go"]
    WEB["Embedded web assets<br/>go:embed web/"]
  end

  EVTX[(".evtx / .zip<br/>files")]
  CH[("Live channels<br/>this PC")]

  UI -- "JSON over HTTP<br/>cookie + X-Session-Key" --> HTTP
  UI -. "SSE presence stream" .-> HTTP
  HTTP --> API
  HTTP --> WEB
  API --> Q --> C
  Q --> ST
  API --> ST
  ST --> W & B
  W --> N
  B --> N
  N --> ST
  ST <--> SP
  EVTX --> W & B
  CH --> W
```

**Key design decisions**

| Decision | Why |
|---|---|
| Local server + browser UI, not a desktop GUI toolkit | Rich, fast UI with zero runtime dependencies; one static binary |
| Data stays on the server; the browser fetches only visible rows | Scales to hundreds of thousands of events without browser memory pressure |
| Two parsers behind one normalised XML format | Windows API gives rendered messages; the built-in parser handles files Windows refuses and non-Windows hosts |
| Event XML spilled to disk, not kept in RAM | Roughly halves memory; XML is needed only for the details view and exports |
| Merge = a query over several logs | No data copying and no merged files; merged views are as fast as single-log views |
| Go standard library only | Reproducible, auditable build; works fully offline (`GOPROXY=off`) |

---

<a id="4-repository-layout"></a>

## 4. Repository layout

```
EVTX_Log_Viewer_v4/
├── Build.bat                         Pure-batch local build (downloads Go if needed)
├── README.txt                        One-page quick start
├── SHA256SUMS.txt                    Package checksums + expected EXE hash
├── EVTX_Log_Viewer_White_Paper.pdf   User-facing white paper
├── EVTX_Log_Viewer_White_Paper.html  Same, standalone HTML
└── source/
    ├── go.mod                        module evtxviewer · go 1.26 · no requirements
    ├── main.go                       Start-up, random port, session key, browser, idle shutdown
    ├── security.go                   Session cookie + request token, CSP builder, saved preferences
    ├── proc_windows.go / proc_other.go  Process-alive check for stale-folder cleanup
    ├── *_test.go                     Engine, HTTP/security, store, parser tests (go test -race ./...)
    ├── server.go                     HTTP routing, guards, API handlers, exports, SSE presence
    ├── store.go                      Log store, ingestion pipeline, spill files, zip support
    ├── query.go                      Filter compiler, parallel scan, facets, histogram, merge sort, cache
    ├── event.go                      Event model, level/audit helpers, encoding/xml reference decoder
    ├── fastxml.go                    Fast event-XML reader + string interner
    ├── wevt_windows.go               wevtapi.dll / shell32 / kernel32 / user32 bindings (Windows only)
    ├── wevt_other.go                 Stubs for non-Windows builds
    ├── decode_test.go                Validates fast reader vs encoding/xml on real samples
    ├── resource_windows_amd64.syso   Pre-compiled icon, version info, manifest
    ├── build.sh                      Linux/macOS cross-compile
    ├── build/                        Icon (app.ico/png), manifest, versioninfo.json
    ├── cmd/evtxdump/main.go          CLI test tool for the BinXML parser
    ├── internal/binxml/binxml.go     EVTX file/chunk/record + BinXML decoder
    ├── docs/
    │   ├── guide.src.html            White paper source ({{img:…}} placeholders)
    │   └── build_guide.py            Inlines screenshots, fonts and tokens → web/guide.html
    └── web/                          Embedded into the EXE with go:embed
        ├── index.html                App shell
        ├── tokens.css                Design tokens (single source of truth)
        ├── app.css                   Components and layout
        ├── ui.js                     Shared UI module (theme, toasts, dialogs, shortcuts, prefs)
        ├── app.js                    Application logic
        ├── figure.js                 Start-page line figure (module; decoration only)
        ├── vendor/hairline.js        Hairline drawing engine for figure.js (MIT, unchanged)
        ├── guide.html                Built white paper (served at /guide.html)
        ├── styleguide.html           Developer-only component gallery (not linked)
        ├── favicon.svg
        └── fonts/                    Inter (variable), JetBrains Mono 400/600 + OFL licences
```

Approximate size: about 4,500 lines of Go plus 820 lines of tests, and about 2,350 lines of front-end code (excluding the generated guide and fonts).

---

<a id="5-process-lifecycle"></a>

## 5. Process lifecycle

```mermaid
sequenceDiagram
  autonumber
  participant U as User
  participant E as EVTX_Log_Viewer.exe
  participant FS as %TEMP%
  participant B as Browser

  U->>E: double-click
  E->>FS: purge session-* folders whose PID is gone (or older than 12 h)
  E->>FS: create session-<pid>-<id>/
  E->>E: 128-bit key + 128-bit token · listen 127.0.0.1:0 (OS picks port)
  E->>B: open http://127.0.0.1:<port>/?k=<key>
  E-->>B: 303 → "/" + Set-Cookie evtx_sid_<port> (HttpOnly, SameSite=Strict)
  B->>E: GET /api/prefs.js (restores saved preferences before first paint)
  B->>E: GET /api/session → request token
  B->>E: GET /api/info, /api/logs
  B-->>E: EventSource /api/events (presence)
  U->>B: add files / channels
  B->>E: POST /api/upload | /api/open | /api/channel
  E->>E: parse in background (2 logs at a time)
  B->>E: poll /api/logs while parsing
  B->>E: POST /api/query → GET /api/rows (paging)
  alt user clicks Shut down
    B->>E: POST /api/shutdown
  else last tab closed
    E->>E: no SSE client for 90 s
  end
  E->>FS: close spill files, delete uploads, remove session folder
  E->>E: exit
```

**Stop conditions** (`server.go › watchClients`, checked every 5 s):

- `Shut down` button → `/api/shutdown`.
- At least one tab connected before, and no tab connected for `--idle-exit` (default **90 s**).
- No tab ever connected within **5 minutes** of start (for example, the browser never opened).
- `Ctrl+C` / `SIGTERM` when started with `--console`.

---

<a id="6-backend-components"></a>

## 6. Backend components

<a id="61-maingo--start-up-port-session-key-shutdown"></a>

### 6.1 `main.go` — start-up, port, session key, shutdown

| Step | Detail |
|---|---|
| Flags | `--port`, `--no-browser`, `--console`, `--idle-exit` (see [§17](#17-command-line-options)) |
| GC tuning | `debug.SetGCPercent(60)`: a lower heap ceiling while parsing large files |
| Stale cleanup | `staleSession()`: a `session-<pid>-<tag>` folder is removed at once when that PID no longer runs (`OpenProcess` + `GetExitCodeProcess`; access denied counts as alive), and after 12 h regardless (PIDs are reused). Never the current PID |
| Secrets | `randHex()` from `crypto/rand`: launch key (cookie value), request token, folder tag — three independent values; the folder name reveals nothing about the key |
| Session folder | `session-<pid>-<6 hex random tag>`, mode 0700 |
| Preferences | `prefStore{path: os.UserConfigDir()/EVTX_Log_Viewer/prefs.json}` (`%APPDATA%` on Windows) |
| Listener | `net.Listen("tcp","127.0.0.1:0")`, so the OS assigns a free port |
| HTTP server | `ReadHeaderTimeout: 15s`; no write timeout (needed for SSE and large exports) |
| Startup files | command-line arguments → `filepath.Abs` → `store.AddFile` |
| Browser | `rundll32 url.dll,FileProtocolHandler <url>`; on failure a native message box shows the URL |
| Shutdown | `sync.Once`: `httpSrv.Shutdown(2s)` → `store.CloseAll()` → `os.RemoveAll(session dir)` |
| Errors | `fatal()` shows a native `MessageBoxW` (there is no console window) |

<a id="62-servergo--http-layer-guards-api-handlers"></a>

### 6.2 `server.go` — HTTP layer, guards, API handlers

**Middleware chain**

```
request ─► hostCheck ─► mux
                         ├─ "/"            ─► sessionExchange (/?k= → cookie, 303 "/") ─► noCache + CSP ─► static (embed FS)
                         ├─ "/api/session" ─► apiHeaders ─► hSession (cookie required)
                         └─ "/api/"        ─► apiHeaders ─► guard (cookie / token rules) ─► api mux ─► handler
```

| Middleware | Behaviour |
|---|---|
| `hostCheck` | Only `Host: 127.0.0.1:<port>` or `localhost:<port>` is served, otherwise 403 (DNS-rebinding defence) |
| `sessionExchange` | `GET /?k=<key>`: if the key matches, sets cookie `evtx_sid_<port>` (`HttpOnly`, `SameSite=Strict`, `Path=/`); always 303 to `/` so the key never stays in the address bar or history |
| `guard` | `GET`/`HEAD`: cookie **or** token. Any other method: cookie **and** `X-Session-Key` token. Constant-time compares; otherwise 401. `?k=` is not accepted on `/api/` |
| `noCache` | `Cache-Control: no-store`, `nosniff`, `Referrer-Policy: no-referrer`, CSP built once at start-up (see [§6.8](#68-securitygo--session-csp-saved-preferences)) |
| `apiHeaders` | `no-store`, `nosniff`, `no-referrer` on every API response |

**Server-Sent Events presence (`/api/events`)**: every open tab holds one long-lived stream (`retry: 3000`, a comment ping every 20 s). Unlike JavaScript timers, SSE connections are not throttled in background tabs, and they close immediately when the tab closes, so the server knows reliably whether anyone is using it.

**Query result cache key**: `json(query) + store.version + [ids of logs ready for this run]`. The ready-set component means a merged view is recomputed as soon as another source finishes parsing.

**`limit=0`**: `POST /api/query?limit=0` runs (or reuses) the query and returns its `qid` and counts with no rows. The client calls it right before an export or *Copy XML*, so a result evicted from the 24-entry LRU never makes an export fail with 410.

**`hEvent`** reads the `Events` slice header and name under `Log.mu.RLock` (the slice is replaced wholesale when parsing finishes); elements are immutable afterwards.

**Uploads**: `Content-Length` above `maxUploadBytes` (8 GiB) is refused up front, and the body is wrapped in `http.MaxBytesReader`; both give **413**. *Open path* reads files in place and has no such cap.

<a id="63-storego--log-store-and-ingestion-pipeline"></a>

### 6.3 `store.go` — log store and ingestion pipeline

```mermaid
flowchart TD
  A["AddFile(path) / AddChannel(name)"] --> B{"magic bytes"}
  B -- "PK\x03\x04" --> Z["addZip: base-name only, size-capped extract<br/>of each *.evtx to the session dir"] --> A2["addFile(allowZip=false)"]
  A2 --> B
  B -- "ElfFile\0" --> L["create Log{status: queued}"]
  B -- other --> X["error: not an EVTX file"]
  L --> S["parse() goroutine<br/>semaphore: 2 concurrent"]
  S --> P{"parser option"}
  P -- "auto / api (Windows)" --> W["readWithAPI"]
  P -- builtin --> BX["binxml.ParseFile"]
  W -- "error on file (auto)" --> BX
  W --> D["decodeEventXML + interner"]
  BX --> D
  D --> SPILL["append XML to spill file<br/>(1 MiB buffered writer)"]
  D --> R["collect Event records"]
  R --> SORT["sort by RecordID, then arrival"]
  SORT --> IDX["assign Seq · compute first/last,<br/>levels, audit, channels, computers"]
  IDX --> RDY["status = ready<br/>version++ (inside the lock)"]
  RDY --> GC["debug.FreeOSMemory()"]
```

| Concept | Detail |
|---|---|
| `Store` | `map[uint16]*Log` + insertion order; `version atomic.Int64` bumps on add, remove and parse completion |
| Concurrency | At most **2 logs parse at once** (`sem: make(chan struct{}, 2)`); each parse itself uses all cores |
| Status | `queued → parsing → ready \| error`; `Progress` 0…1 for the UI |
| Spill file | `log<ID>-*.xml` in the session folder; `Event.xmlOff/xmlLen` point into it; read back with `ReadAt` and passed through `xmlClean()` (drops characters XML 1.0 forbids) |
| Notes | "Windows API refused this file … used the built-in parser", "File header is marked dirty …" |
| Zip limits | `maxZipEntries` 256 members · `maxZipEntryBytes` 4 GiB · `maxZipTotalBytes` 8 GiB. Checked on the declared size **and** enforced with `io.LimitReader` on the bytes actually written. Members are opened with `allowZip=false`, so a zip inside a zip (renamed `.evtx`) is refused instead of recursing. Skipped members are listed in the error when nothing usable remains |
| Zip Slip | Display name = `filepath.Base` of the member (after `\` → `/`); the file itself gets a random `os.CreateTemp` name in the session folder, so `../` paths cannot escape (covered by `TestZipSlipIsContained`) |
| Removal | `Remove(id)` sets `cancel`, waits for the parser to stop, then closes and deletes the spill file and uploaded copy |
| Reset | `/api/reset` removes every log but keeps the server running |
| Race fix | `version.Add(1)` happens **before** `Status = "ready"` becomes visible, so a client never gets a stale cached result for a log that just finished |

<a id="64-wevt_windowsgo--windows-event-log-api-engine"></a>

### 6.4 `wevt_windows.go` — Windows Event Log API engine

Bound with `syscall.NewLazyDLL`; no cgo.

| API | Use |
|---|---|
| `EvtQuery` | Open a file (`EvtQueryFilePath \| Forward \| TolerateQueryErrors`) or a channel (`EvtQueryChannelPath`, reverse when a "newest N" limit is set) |
| `EvtNext` | Read handles in batches of **256** (infinite timeout) |
| `EvtRender(EvtRenderEventXml)` | Event XML; the buffer grows on `ERROR_INSUFFICIENT_BUFFER` |
| `EvtOpenPublisherMetadata` | Once per provider **per worker** (cached), for message rendering |
| `EvtFormatMessage(EvtFormatMessageEvent)` | Rendered message; partial results kept on `ERROR_EVT_UNRESOLVED_VALUE_INSERT` |
| `EvtOpenLog` + `EvtGetLogInfo(EvtLogNumberOfLogRecords)` | Record count for progress |
| `EvtOpenChannelEnum` / `EvtNextChannelPath` | Channel list for "Read from this PC…" |
| `IsUserAnAdmin` (shell32) | Admin badge; Security channel hint |
| `MessageBoxW` (user32), `AllocConsole` / `SetConsoleTitleW` (kernel32) | Windowless UX and `--console` |

**Pipeline**: one reader goroutine runs `EvtNext` and distributes handles to `clamp(NumCPU, 2, 8)` workers. Each worker renders the XML, extracts the provider, gets its cached publisher handle, formats the message, closes the handle and emits `(seq, xml, msg)`. Errors such as access denied for Security as a standard user become friendly messages.

<a id="65-internalbinxml--built-in-evtx--binxml-parser"></a>

### 6.5 `internal/binxml` — built-in EVTX / BinXML parser

A complete, dependency-free implementation of the EVTX format, used as the fallback parser.

| Layer | Handling |
|---|---|
| File header | `ElfFile\0` signature, version, flags (**dirty**, full), next record ID |
| Chunks | 64 KiB each, `ElfChnk\0`. Found by **scanning the file**, not by trusting the header's chunk count, so dirty or truncated copies still yield every intact chunk |
| Parallelism | Chunks are independent (own string and template tables) and are decoded concurrently on all cores |
| Records | `**\0\0` signature, size, record ID, write time, BinXML body; resynchronises on the next signature after damage |
| BinXML tokens | Fragment header, template instance (inline and back-referenced definitions), open/close element, attributes, value text, normal and optional substitutions, CDATA, char/entity references, PI |
| Value types | String (UTF-16/ANSI), Int8…UInt64, Real32/64, Bool, Binary, GUID, SizeT, FILETIME, SYSTEMTIME, SID, HexInt32/64, nested BinXML, and arrays of each |
| Output | Exactly like `EvtRender`: single-quoted attributes, `{GUID}`, `S-1-5-…`, `0x3e7`, `2024-01-02T03:04:05.1234567Z`, upper-case hex binary; invalid XML characters stripped |
| Robustness | `recover()` per record: a corrupt record is counted (shown as "damaged records skipped") and never aborts the file |

`cmd/evtxdump` prints records (base64 XML) for comparison testing.

<a id="66-fastxmlgo--eventgo--normalisation-and-event-model"></a>

### 6.6 `fastxml.go` + `event.go` — normalisation and event model

Both parsers produce event XML. A purpose-built, allocation-light reader (`evParser`) turns it into an `Event`:

- **System**: Provider (`Name`, falling back to `EventSourceName`), EventID, Version, Level, Task, Opcode, Keywords, `TimeCreated/@SystemTime` → `TimeNs`, EventRecordID, ActivityID, ProcessID, ThreadID, Channel, Computer, `Security/@UserID`.
- **EventData**: every `Data` element (unnamed ones become `Data[1]`, `Data[2]`… as in Event Viewer), `Binary`, and other children such as `ComplexData`.
- **UserData**: every leaf below the provider wrapper element, with dotted names for deeper nesting.
- **RenderingInfo/Message**: used when present.
- **Level 0** (LogAlways) is shown as **Information**, as in Event Viewer.
- **Audit**: Keywords bit `0x0020000000000000` = Audit Success, `0x0010000000000000` = Audit Failure.

**Memory techniques**

| Technique | Effect |
|---|---|
| `interner` | One shared copy of repetitive strings (provider, computer, channel, user, field names) |
| `strings.Clone` on values | Stops retained substrings from pinning whole XML documents |
| Exact-capacity `Data` slices | No append over-allocation |
| `TimeString()` on demand | No stored timestamp strings |
| XML in a spill file | Not kept in RAM |

`decodeEventXMLStd` (encoding/xml) is kept only as a test reference.

<a id="67-querygo--filter-compiler-parallel-scan-facets-merge-cache"></a>

### 6.7 `query.go` — filter compiler, parallel scan, facets, merge, cache

```mermaid
flowchart LR
  Q["Query JSON"] --> CMP["compile()<br/>ID ranges · list filters · search terms · time"]
  CMP --> SEG["split selected logs into<br/>segments of 20,000 events"]
  SEG --> PAR["parallel scan on all cores"]
  PAR --> F1{"matchBase<br/>(IDs, provider, computer,<br/>channel, user, text)"}
  F1 -- yes --> H["histogram sample<br/>(if level/audit match)"]
  F1 -- yes --> F2{"matchTime"}
  F2 -- yes --> FAC["level/audit facet counts"]
  FAC --> F3{"matchLA<br/>(level, audit)"}
  F3 -- yes --> REF["ref{log, index}<br/>top IDs / providers / computers"]
  REF --> MERGE["concatenate parts"]
  MERGE --> SORT["stable sort<br/>(time → source → record ID)"]
  SORT --> CACHE["LRU cache (24)<br/>→ qid"]
```

| Aspect | Detail |
|---|---|
| Facets | Level and audit counts ignore the level/audit filter itself, so users see how many errors they would get before clicking |
| Histogram | 180 buckets over the result's time span, stacked: critical+error, warning, information, verbose. It ignores the time filter so the brush keeps its context |
| Tops | 15 Event IDs, 12 providers, 8 computers; per-source counts for merged views |
| Text matching | Allocation-free ASCII case-insensitive substring search (`containsFold`); Unicode fallback |
| Sort keys | time (default), level, eventId, provider, computer, task, user, record, source; all tie-break on time → source → record ID |
| Paging | The first response returns up to 400 rows (2 client pages); `/api/rows` serves more by offset; `focusLog/focusSeq` finds an event's index for pivots |

---

<a id="68-securitygo--session-csp-saved-preferences"></a>

### 6.8 `security.go` — session, CSP, saved preferences

**Session model**

```mermaid
sequenceDiagram
  participant B as Browser tab
  participant E as EXE (127.0.0.1:port)
  B->>E: GET /?k=<launch key>
  E-->>B: 303 Location: / · Set-Cookie evtx_sid_<port>=<key> (HttpOnly, SameSite=Strict, Path=/)
  B->>E: GET /  (cookie)
  B->>E: GET /api/session  (cookie)
  E-->>B: {"token": "<request token>"}
  B->>E: GET /api/rows, /api/export, /api/events  (cookie)
  B->>E: POST/PUT …  (cookie + X-Session-Key: <token>)
```

| Rule | Why |
|---|---|
| Cookie name includes the port | Cookies are not port-scoped; two running instances must not overwrite each other |
| `HttpOnly` | Page script (and any injected script) cannot read the key |
| `SameSite=Strict` | Not sent on requests started by other sites |
| Token required for state changes | Cookies on `127.0.0.1` are shared across ports, so a page served by *another* local app could ride on the cookie; it can never read the token (no CORS, Same-Origin Policy) |
| GET needs only the cookie | Lets `<a download>`, `EventSource` and `<script src>` work without putting secrets in URLs |

**CSP** — `buildCSP(fs)` walks the embedded `web/` tree at start-up, hashes the body of every attribute-less inline `<script>` (only the white paper's 1-line theme bootstrap and the style guide's demo script), and emits:

```
default-src 'self'; script-src 'self' 'sha256-…' 'sha256-…'; style-src 'self' 'unsafe-inline';
img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none';
base-uri 'none'; form-action 'none'; frame-ancestors 'self'
```

No `'unsafe-inline'` for scripts and no inline event handlers (a test fails if one appears). `style-src 'unsafe-inline'` remains because runtime values — per-log colours, histogram bar widths, the grid column template — are applied as `style` attributes; style injection cannot execute code under this policy.

**Saved preferences**

| Piece | Behaviour |
|---|---|
| File | `%APPDATA%\EVTX_Log_Viewer\prefs.json` (`os.UserConfigDir`); the only file written outside `%TEMP%` |
| `GET /api/prefs` | `{prefs, persisted}` |
| `PUT /api/prefs` | Whole object replaced. Limits: 16 KB, 64 keys, key ≤ 64 chars without `/ \ NUL`; JSON object only. Atomic write: temp file in the same folder → `rename` |
| `GET /api/prefs.js` | Loaded by `index.html` **before** `ui.js`: writes saved values into `localStorage` once per launch (marker `evtx._launch`), so theme, time zone, columns and widths are right on first paint. `json.Marshal` escapes `< > &` and U+2028/2029, so values cannot break out of the script |
| Client | `pref.set/remove` call `pref.onChange` → debounced (600 ms) `PUT` of `pref.dump()` (every `evtx.*` key except `evtx._*`). Changes made in the white-paper tab arrive through the `storage` event and are pushed too |

<a id="69-concurrency-and-lock-map"></a>

### 6.9 Concurrency and lock map

There are no nested locks: no code path holds one of these while acquiring another, so lock-order deadlocks are impossible by construction.

| Lock | Guards | Held by |
|---|---|---|
| `Store.mu` (RW) | `logs` map, `order`, `nextID` | `add`, `Get`, `List`, `Remove`, `CloseAll` — briefly, never across I/O |
| `Log.mu` (RW) | `Status`, `Progress`, `Error`, `Note`, counters, the `Events` slice header, `Name` | parser on progress and on completion; `hLogs`, `hEvent`, `readyLogs`, rename |
| `Log.spillMu` | spill file writer / reader offsets | `writeSpill` during parse, `XML()` on reads |
| `resultCache.mu` | LRU list + map | `lookup`, `put`, `get`, `clear` |
| `Server.clientsMu` | SSE client count, `lastSeen`, `everSeen` | `hEvents`, `watchClients` |
| `prefStore.mu` | `prefs.json` read/write | `load`, `save` |
| `Store.sem` (chan, 2) | concurrency of parses | `parse()` |
| `Store.version` (atomic) | cache invalidation | bumped on add / remove / parse completion, *before* `ready` is visible |

`Events` is written only by the parser goroutine before `Status = "ready"`; the query engine reads it only for logs it saw as `ready` under `Log.mu`, so scans need no per-event locking. `go test -race ./...` (including `TestEventEndpointRace`) runs clean.

<a id="7-frontend"></a>

## 7. Frontend

<a id="71-files-and-loading-order"></a>

### 7.1 Files and loading order

```html
<link rel="stylesheet" href="tokens.css">   <!-- 1. all design values -->
<link rel="stylesheet" href="app.css">      <!-- 2. components + layout -->
<script src="/api/prefs.js"></script>      <!-- 3. restores saved preferences into localStorage (cookie-authenticated) -->
<script src="ui.js"></script>               <!-- 4. shared module: esc, pref, Theme, toast, modal, Shortcuts -->
<script src="app.js"></script>              <!-- 5. application: fetches the request token, then boots. figure.js then draws the start page's line figure -->
```

There are no frameworks or bundlers. Everything is embedded in the EXE and served from the same origin, which the CSP requires. `app.js` (~1,630 lines) is deliberately still one classic script; see [ADR-7](#23-design-decisions-adrs).

<a id="72-client-state-model"></a>

### 7.2 Client state model

`app.js` keeps a single state object `S`:

| Field | Meaning |
|---|---|
| `info` | `/api/info` result (version, port, OS, admin, API availability) |
| `logs` | `Map<id, logJSON>` from `/api/logs` |
| `colorOf` | `Map<id, paletteIndex>`, the stable source colour per log |
| `tabs` | `[{ key: "L<id>" \| "M", type: "log" \| "merged", logId \| logs[], f: filters (incl. `pinned`), sort, desc, scroll, sel, res }]` |
| `active` | Key of the active tab |
| `pending` | Uploads in flight (shown as temporary tabs with %) |
| `qid`, `matched`, `pages`, `inflight` | Current result handle, row count, page cache (`Map<page, rows>`), pages being fetched |
| `sel`, `selKey` | Selected row index and `log:seq` |
| `drawer` | `{ open, tab, ev }` |
| `pins` | `Set<"log:seq">` — bookmarks for this session; removed with their log and on reset |
| `tz`, `cols`, `widths` | Display preferences |

**Polling**: while any log is `queued` or `parsing`, `/api/logs` is polled every 450 ms. When a log in the active tab becomes ready, the tab re-queries automatically.

<a id="73-tabs-and-the-merged-view"></a>

### 7.3 Tabs and the merged view

- Log tabs: colour dot, file name, count (or % while parsing), close ×. Double-click renames.
- Merged tab: there is one per session, placed after the log tabs. Its **Sources** panel lists every log with a checkbox and per-source match count.
- WAI-ARIA tabs pattern: `role=tablist/tab/tabpanel`, `aria-selected`, roving `tabindex`, ←/→/Home/End to move, Delete to close.
- **Pivot** (`±1 / ±5 min in all logs`): builds or extends the merged tab with all ready logs, sets the time window, and queries with `focusLog/focusSeq` so the same event is scrolled to and selected.

**Log and query lifecycle**

```mermaid
stateDiagram-v2
  [*] --> queued: upload / open path / channel
  queued --> parsing: parse slot free (max 2)
  parsing --> ready: done · version++
  parsing --> error: unreadable
  parsing --> [*]: tab closed (cancel)
  ready --> [*]: tab closed / reset
  state ready {
    [*] --> idle
    idle --> querying: filter, sort, activate tab
    querying --> shown: POST /api/query → qid + first 400 rows
    shown --> paging: scroll → GET /api/rows
    paging --> shown
    shown --> querying: filters change
    paging --> querying: 410 (qid evicted) → re-run
    shown --> exporting: Export / Copy XML
    exporting --> shown: limit=0 refresh → GET /api/export
  }
```

A merged tab queries the logs that are `ready` and reports the rest as `pending`; because the ready set is part of the cache key, each source that finishes triggers a fresh result.

<a id="74-virtualised-event-grid"></a>

### 7.4 Virtualised event grid

| Detail | Value |
|---|---|
| Row height | 28 px (`--row-height`) |
| Page size | 200 rows per `/api/rows` call; the 2 nearest pages are prefetched |
| Rendering | Only visible rows ± 8 are in the DOM, built as an HTML string per frame (`requestAnimationFrame`) |
| Page cache | Up to 120 pages; pages more than 40 away from the viewport are evicted |
| Columns | Bookmark ☆, Source (merged only), Time, Level, Event ID, Provider, Task, Computer, Channel, User, Record ID, Message/EventData |
| Behaviour | Sortable headers with `aria-sort`; resizable widths; column picker; numeric columns right-aligned; full text on hover; **click Event ID or Record ID to copy**; search matches highlighted |
| Context menu | `contextmenu` on a row, or `Shift+F10` / Menu key for the selected row → `openRowMenu()` in the shared popover with `role=menu`, first item focused, ↑/↓/Home/End to move, Esc to close. Actions reuse `toggleId`, `setFilter`, `pivot`, `togglePin`, `copyText` |

<a id="75-timeline-histogram"></a>

### 7.5 Timeline histogram

A `<canvas>` with device-pixel-ratio scaling. Bar heights use a power-scaled total (exponent 0.55), so small bursts stay visible next to large spikes; segments are stacked proportionally. Interactions:

- hover: a tooltip shows the bucket time range and per-severity counts;
- drag: sets the time range;
- click: zooms to one bucket;
- double-click: clears the range.

The **selected event** is drawn as an accent playhead (line + small triangle) at its timestamp; `select()` redraws the canvas. With zero matches the canvas shows a centred label ("No timeline data for the current filters" / "No bookmarked events in this view") and its `aria-label` says so.

Colours come from `--color-chart-*` tokens and update with the theme.

<a id="76-details-drawer"></a>

### 7.6 Details drawer

| Tab | Content |
|---|---|
| **General** | Rendered message (or an EventData table, first 40 fields, then a **Show all N fields in Details** link); quick actions (±5 min, ±1 min, only/hide this ID, **Bookmark**); Event Viewer field grid with filter-by-value buttons |
| **Details** | Every EventData/UserData name and value; search for or copy each value |
| **XML** | Pretty-printed, syntax-highlighted XML; **Copy XML + Message** (adds `<RenderingInfo><Message>`) or **Copy original XML** |

The drawer is resizable (width remembered), its tabs follow the ARIA tabs pattern with arrow keys, and ↑/↓ moves through events while it stays open.

<a id="77-shared-ui-module-uijs"></a>

### 7.7 Shared UI module (`ui.js`)

| Export | Purpose |
|---|---|
| `esc(v)` | HTML escaping. All event text is escaped before display |
| `pref` / `uiPref` | Guarded `localStorage` access; `uiPref` stores under the separate key `evtx.ui.v1`; `pref.onChange` hook and `pref.dump()` feed `prefs.json` |
| `Theme` | OS default (no attribute) or saved `light`/`dark`; live sync across tabs via the `storage` event; `onChange` listeners redraw the canvas |
| `toast(msg, kind)` | `role=status`, or `role=alert` for errors |
| `modal()` / `closeModal()` / `confirmModal()` | WAI-ARIA dialog: `aria-labelledby`, focus trap, Esc, focus returned to the opener |
| `copyText()` | Clipboard API with `execCommand` fallback |
| `Shortcuts` | Registry: `{ keys, when: "always" \| "noField", run }`; a single keydown listener; dialogs take priority |

<a id="78-design-system-tokenscss"></a>

### 7.8 Design system (`tokens.css`)

All visual values are semantic CSS custom properties defined in one file. A grep finds no hex or rgb colours and no `font-family` declarations anywhere else.

| Group | Tokens |
|---|---|
| Typography | `--font-sans` (Inter → Segoe UI), `--font-mono` (JetBrains Mono → Cascadia Mono); `--text-xs 11` · `sm 12` · `base 13` · `md 14` · `lg 16` · `xl 20` · `2xl 24` · `display 36`; leading tight/normal/relaxed; weights |
| Spacing (4 px grid) | `--space-0 2` · `1 4` · `2 8` · `3 12` · `4 16` · `5 20` · `6 24` · `8 32` · `10 40` · `16 64` |
| Radii | `xs 4` · `sm 6` · `md 8` · `lg 12` · `xl 16` · `full` |
| Sizes | `--control-sm 28` · `md 32` · `lg 40`; `--touch-target 44`; `--row-height 28` |
| Motion | `--duration-fast 120ms` · `normal 200ms`; zeroed under `prefers-reduced-motion` |
| Layers | drawer 40 · overlay panel 45 · drop zone 50 · popover 60 · modal 70 · toast 80 · fatal 90 |
| Colour | surfaces 1–4, bg, borders (subtle / default / **strong** for controls), text primary/secondary/tertiary, accent, focus ring, severity ×5 (+ bg), audit ×2, row states, highlight, source ×8, chart ×4, code ×4, callouts |

**Theme resolution**

```
:root                                         → light tokens (default and print)
@media screen and (prefers-color-scheme: dark)
  :root:not([data-theme="light"])             → dark tokens (follow OS)
@media screen { :root[data-theme="dark"] }    → dark tokens (explicit choice)
```

Printing and the PDF white paper always use the light theme. `/styleguide.html` (developer-only, not linked) renders every token and component in both themes side by side.

<a id="79-accessibility"></a>

### 7.9 Accessibility

Target: **WCAG 2.2 AA**.

| Requirement | Implementation |
|---|---|
| Text contrast ≥ 4.5:1 | Verified for every text token on every surface it appears on, including the selected-row background, in both themes |
| Non-text contrast ≥ 3:1 | `--color-border-strong` on inputs, search, chips, toggles |
| Focus | One `:focus-visible` ring (2 px accent, 2 px offset) everywhere |
| Keyboard | Full operation; tabs, drawer tabs and dialogs follow WAI-ARIA patterns |
| Screen readers | Labelled icon buttons, `aria-live` toasts, `role=status/alert` states, `aria-invalid` on bad Event ID input, progress bars with `aria-valuenow` |
| Motion | `prefers-reduced-motion` disables animations and transitions |
| Touch | 44 px minimum targets under `@media (pointer:coarse)` |
| Responsive | No horizontal page scroll; under 1100 px the side panel becomes an overlay (Esc closes it) |

<a id="710-keyboard-shortcuts"></a>

### 7.10 Keyboard shortcuts

| Key | Action | Key | Action |
|---|---|---|---|
| `/` | Focus search | `S` · `Ctrl+K` · `Ctrl+B` | Hide / show left panel |
| `↑ ↓` · `j k` | Move selection | `PgUp` `PgDn` · `Ctrl+Home/End` | Page / jump |
| `Enter` | Open details | `Esc` | Close dialog → popover → details → overlay panel |
| `Alt+1…9` | Switch tab | `← →` (tab focused) · `Delete` | Move between / close tabs |
| `M` | Merge logs | `Ctrl+O` | Add files |
| `B` | Bookmark the selected event | `Shift+F10` · Menu key | Row actions menu |
| `Ctrl+Backspace` | Reset filters | `?` | Help |

Single-letter shortcuts are ignored while typing in a text field.

<a id="711-preferences-and-storage-keys"></a>

### 7.11 Preferences and storage keys

All keys use `localStorage` on the session origin and are mirrored to `prefs.json` ([§6.8](#68-securitygo--session-csp-saved-preferences)). Every access is wrapped in `try/catch`, and the app works without storage.

| Key | Content |
|---|---|
| `evtx._launch` | Launch marker written by `/api/prefs.js` (not saved to `prefs.json`) |
| `evtx.theme` | `light` / `dark` (absent = follow OS) |
| `evtx.tz` | `local` / `utc` |
| `evtx.cols`, `evtx.widths` | Visible columns, column widths |
| `evtx.side`, `evtx.dw` | Left panel visible, drawer width |
| `evtx.parser`, `evtx.messages` | Default parser option, message rendering |
| `evtx.ui.v1` | `{ drawerTab, sort, desc, advOpen }`: newer UI preferences (`advOpen` = More filters expanded) |
| `evtx.presets` | `[{ name, f: { text, ids, prov, comp, chan, user, levels, audit } }]`, newest first, max 30 |

> The port changes on every launch, so the origin changes too. Saved preferences are therefore restored from `prefs.json` at each start rather than relied on in `localStorage`. The session key and request token are never stored by the page.

---

<a id="8-local-http-api-reference"></a>

## 8. Local HTTP API reference

All `/api/*` endpoints require a loopback `Host` header. `GET`/`HEAD` need the session cookie; every other method needs the cookie **and** `X-Session-Key: <request token>`. Secrets never appear in API URLs.

**Status and error contract** — errors are `application/json` `{"error": "<message for the user>"}`.

| Code | Meaning | Client reaction |
|---|---|---|
| 200 | OK | — |
| 303 | `/?k=` exchanged for the cookie | browser follows to `/` |
| 400 | Invalid input (query syntax, not an EVTX, bad prefs) | inline validation or toast |
| 401 | No / wrong session | "This page needs a session key" or "stopped" state |
| 403 | Foreign `Host` header (DNS rebinding) | — |
| 404 | Unknown log or event | toast |
| 405 | Wrong method | — |
| 410 | Result id expired from the LRU cache | re-run the query (rows) or `limit=0` (exports) |
| 413 | Upload / zip member / prefs over the limit | toast suggesting *Open path* |
| 500 | Unexpected I/O failure | toast with details |

| Method & path | Request | Response |
|---|---|---|
| `GET /api/session` | cookie only | `{token}` |
| `GET /api/prefs` | — | `{prefs:{…}, persisted}` |
| `PUT /api/prefs` | JSON object ≤ 16 KB, ≤ 64 keys | `{ok}` |
| `GET /api/prefs.js` | — | `text/javascript` bootstrap |
| `GET /api/info` | — | `{version, os, host, apiAvailable, apiName, admin, port, pid, started, cpus}` |
| `GET /api/logs` | — | `[logJSON]` (see §9) |
| `POST /api/upload?name=&parser=&messages=` | raw file body (`.evtx` or `.zip`) | `{ids:[…]}` |
| `POST /api/open?parser=&messages=` | `{"path": "C:\\Logs\\x.evtx" \| "C:\\Logs"}` | `{ids, errors}` |
| `POST /api/channel` | `{channel, max, messages}` | `{ids:[id]}` |
| `GET /api/channels` | — | `{channels:[…], available, admin}` |
| `POST /api/remove?id=` | — | `{ok}` |
| `POST /api/rename?id=&name=` | — | `{ok}` |
| `POST /api/reset` | — | `{ok, removed}` |
| `POST /api/query?limit=&focusLog=&focusSeq=` | `Query` JSON (§9) | `{qid, matched, total, stats, rows, ms, pending, focus, offset}`; `limit=0` → no rows |
| `GET /api/rows?qid=&offset=&limit=` | — | `{offset, rows}`; `410` if the result has expired |
| `GET /api/event?log=&seq=` | — | full event (§9) |
| `GET /api/export?qid=&format=csv\|json\|xml&name=&inline=&q=` | — | streamed file; with `q` (query JSON) an evicted result is recomputed instead of 410 |
| `GET /api/events` | — (cookie) | `text/event-stream` presence |
| `POST /api/shutdown` | — | `{ok}`, then the process exits |

**Example: query a merged view**

```http
POST /api/query?limit=400
Cookie: evtx_sid_51234=…
X-Session-Key: 9b1e…
Content-Type: application/json

{"logs":[1,2,3],"text":"\"logon failure\" -svchost","eventIds":"4624,4625,!4634",
 "levels":[2,3],"audit":"","provider":"","computer":"","channel":"","user":"",
 "from":1700000000000,"to":1700000300000,"sort":"time","desc":false}
```

---

<a id="9-data-model-reference"></a>

## 9. Data model reference

**`Query`**

| Field | Type | Notes |
|---|---|---|
| `logs` | `uint16[]` | One ID = log tab; several = merged view |
| `text` | string | Search language (§10) |
| `eventIds` | string | `4624, 4600-4700, !4688` |
| `levels` | `int[]` | Buckets: 1 Critical, 2 Error, 3 Warning, 4 Information (incl. level 0), 5 Verbose |
| `audit` | string | `""`, `success`, `failure` |
| `provider`, `computer`, `channel`, `user` | string | Contains; comma = OR; `!` excludes |
| `from`, `to` | int64 | Unix ms; 0 = open |
| `sort`, `desc` | string, bool | See §6.7 |
| `pins` | `string[]` | Bookmarked events as `"log:seq"`, max 10,000 |
| `pinsOnly` | bool | Restrict to `pins` (an empty list then matches nothing) |

**`logJSON`** (from `/api/logs`): `id, name, source, kind (file|channel), size, parser, messages, status, progress, error, note, bad, parseMs, count, first, last, levels[6], auditOk, auditFail, channels[], computers[], providers`.

**Row (grid, compact keys)**

| Key | Field | Key | Field |
|---|---|---|---|
| `l` | log ID | `p` | provider |
| `s` | sequence in log | `c` | computer |
| `t` | TimeCreated (7-digit UTC string) | `ch` | channel |
| `ms` | Unix ms (float) | `u` | user SID |
| `lv` | level | `r` | record ID |
| `a` | audit (1/2) | `tk`, `op` | task, opcode |
| `id` | Event ID | `m` | message preview (≤ 360 chars, single line) |

**Full event (`/api/event`)**: `log, seq, logName, time, ms, level, levelName, audit, eventId, recordId, provider, computer, channel, userId, keywords, task, opcode, version, processId, threadId, activityId, data:[{k,v}], eventData, message, xml`.

---

<a id="10-search-and-filter-language"></a>

## 10. Search and filter language

| Input | Example | Meaning |
|---|---|---|
| Words | `logon failure` | All words must appear (any field, case-insensitive) |
| Phrase | `"account was locked"` | Exact phrase |
| Exclude | `-svchost` | Exclude events containing the word |
| Field prefix | `id:4625` `record:1234` | Exact Event ID / Record ID |
| | `provider:` `computer:` `channel:` `user:` `task:` `level:` | Restrict the term to one field |
| | `data:` · `msg:` | EventData only · rendered message only |
| Bare number | `4625` | Also matches Event ID or Record ID exactly |
| Event ID box | `4624, 4600-4700, !4688` | Exact IDs, inclusive ranges, `!`/`-` excludes; invalid input is shown inline |
| List boxes | `Kernel, Disk` · `!Defender` | Contains; comma = OR; `!` excludes |

Fields searched by default: message, EventData names and values, provider, computer, channel, user, task, opcode, keywords, level name and audit name.

---

<a id="11-merge-algorithm"></a>

## 11. Merge algorithm

1. The merged tab holds a list of log IDs. The query sends all of them.
2. `readyLogs()` keeps the logs that are ready and reports the rest as `pending` (the UI shows "N still parsing").
3. All logs are scanned in parallel segments. Matches become `ref{log, index}`; no events are copied.
4. Refs are stably sorted by **TimeCreated (UTC, 100 ns)**, then **log ID**, then **Event Record ID**. This makes the order deterministic and identical between the view and exports.
5. The result is cached under a key that includes the ready-set. When a pending log finishes, the next query (triggered automatically by the client) gets a fresh result.

Because times are compared in UTC, logs from machines in different time zones line up correctly.

---

<a id="12-exports"></a>

## 12. Exports

Exports stream directly from the cached result (current tab, filters and sort), so large exports never load into the browser.

| Format | Content |
|---|---|
| **CSV** | UTF-8 with BOM, CRLF. Columns: Source, Record ID, Time (UTC), Level, Audit, Event ID, Provider, Task, Opcode, Computer, Channel, User ID, Keywords, Process ID, Thread ID, EventData, Message |
| **JSON** | Array of objects with all fields, an `eventData` object, the message and the raw XML |
| **XML** | `<Events>` with each event as rendered by Windows, plus `<RenderingInfo Culture='en-US'><Message>…<Level>…<Keywords>` when a message exists (Event Viewer "Save as XML" layout) |
| **Copy filtered XML** | Same as the XML export, to the clipboard; warns above 50,000 events |
| **Copy as Markdown summary** | Client-side: re-runs the view with `limit=0`, fetches up to 500 rows, and copies a header (logs, filters, count, span, time zone) plus a table *Time · Source · Event ID · Level · Provider · Message* (160 chars, pipes escaped) |
| **Copy bookmarked as Markdown** | Same, for the tab's bookmarks in time order (filters ignored) |

XML output (exports, *Copy XML*, the drawer's XML tab) passes through `xmlClean()` on the server and an equivalent filter in `prettyXml()` on the client: C0 control characters other than tab/CR/LF, U+FFFE/U+FFFF, lone surrogates and invalid UTF-8 bytes are removed, so the result always parses. Before every export the client refreshes the result id with `limit=0` ([§6.2](#62-servergo--http-layer-guards-api-handlers)).

File names follow the tab, for example `Security_filtered.csv` or `Merged_System+Application+Security.xml`.

---

<a id="13-security-model"></a>

## 13. Security model

Event logs contain user names, SIDs, host names, IP addresses and command lines. The design keeps that data on the machine and out of reach of other software and web pages.

| Threat | Control |
|---|---|
| Network access | Listens on `127.0.0.1` only; no firewall prompt |
| Port guessing / clashes | Random free port per launch |
| Other local apps or pages calling the API | 128-bit key in an `HttpOnly`, `SameSite=Strict`, per-port cookie; state changes additionally need a 128-bit request token in a custom header; constant-time compares |
| Cross-site request forgery | `SameSite=Strict` + token header that no other origin can read or set without a CORS preflight (which fails) |
| DNS rebinding | `Host` header must be `127.0.0.1:<port>` or `localhost:<port>` |
| Cross-site requests | No CORS headers; custom header forces a preflight that fails |
| XSS from event content | All event text HTML-escaped; CSP `script-src 'self'` + hashes of the embedded inline scripts (no `'unsafe-inline'`), `object-src 'none'`, `base-uri 'none'`, `form-action 'none'`; no inline event handlers (tested) |
| Key leakage | The launch URL is answered with a 303 to `/`, so the key leaves the address bar and history immediately; afterwards it lives only in an `HttpOnly` cookie; no secrets in API or download URLs; `Referrer-Policy: no-referrer` |
| Hostile input files | Upload cap 8 GiB (413); zip: 256 members, 4 GiB each, 8 GiB total, enforced on extracted bytes; no nested zips; Zip Slip impossible (base name + random temp name); BinXML decoder recovers per record and was mutation-tested ([§15](#15-testing-and-validation)) |
| Data exfiltration | No outbound requests, CDNs, fonts or telemetry |
| Privilege | Manifest `asInvoker`; admin only needed for the live Security channel |
| Residual data | Uploads and spill files in a private session folder (0700), deleted on tab close, reset and exit; folders of crashed runs purged at the next start (PID check); `prefs.json` holds UI settings only — never event data or secrets |
| Source integrity | Files opened by path and live channels are read-only |
| Supply chain | No third-party Go modules; `GOPROXY=off`; Build.bat verifies the Go toolchain against Google's published SHA-256; reproducible EXE hash |

---

<a id="14-performance-and-memory"></a>

## 14. Performance and memory

Measured with the built-in parser on a 2-vCPU / 8 GB virtual machine:

| Workload | Result |
|---|---|
| Decode 269 MB EVTX, 298,912 events (BinXML only) | 2.2 s |
| Full ingest (decode + normalise + index + spill) | 5.6–8 s |
| Resident memory after ingest (no messages) | ≈ 290 MB (≈ 1 KB/event) |
| Unfiltered query with facets and histogram, 299k events | ≈ 60 ms |
| Event ID list + range + exclusion | ≈ 10 ms |
| Free-text search across all fields | 75–180 ms |
| Merged query, 4 logs / 300k events | 10–60 ms |
| Scroll to row 150,000 | One page fetch; renders in under a frame |

Notes:

- With the Windows API and messages on, ingest time is dominated by `EvtFormatMessage` (the same cost Event Viewer pays). Turning messages off makes large Security logs load several times faster.
- Memory grows with event count plus message text. Use **Open path…** for very large files to avoid an upload copy.
- Memory work that got here (heap went from 839 MB to 288 MB on the same file): string interning, cloning, exact slices, XML spill, `FreeOSMemory` after parse, `SetGCPercent(60)`.

**Binary size budget** (EXE 9.1 MB, `-s -w`)

| Part | Size | Note |
|---|---|---|
| Go code: runtime, stdlib (`net/http`, `encoding/*`, `archive/zip`, `crypto/*`) and the app | ≈ 7.0 MB | fixed cost |
| Embedded white paper `guide.html` | ≈ 1.8 MB | screenshots as WebP since 4.1 (was 3.0 MB as JPEG) |
| Fonts (Inter, JetBrains Mono ×2, WOFF2, + OFL texts) | ≈ 0.1 MB | served to the UI; also inlined in the guide |
| UI (`index.html`, `app.js`, `ui.js`, CSS, style guide) | ≈ 0.17 MB | uncompressed |
| Icon, manifest, VERSIONINFO (`.syso`) | 31 KB | |

Budget rule: the EXE should stay under 12 MB; anything embedded beyond the guide and fonts needs a reason.

---

<a id="15-testing-and-validation"></a>

## 15. Testing and validation

| Test | Result |
|---|---|
| **BinXML parser vs python-evtx** on EVTX-ATTACK-SAMPLES (278 files, 37,364 events) | All records decoded, zero failures; element-by-element identical structure and values. The only differences are formatting conventions where python-evtx deviates from Windows (base64 vs hex, date format, padded hex) |
| **Fast XML reader vs encoding/xml** (`decode_test.go`, same corpus) | Identical System fields and EventData; the fast reader additionally preserves CR/LF and keeps non-`Data` EventData children |
| **End-to-end UI** (Playwright) | Upload, zip, open by path, parse progress, filters, search, timeline brush, details, pivot, merge (including while parsing), export CSV/JSON/XML, reset session, side panel toggle, both themes |
| **Keyboard / ARIA** | Ctrl+K/S/`/`, tab arrows, drawer arrows, Enter/Esc, dialog focus trap and focus return, click-to-copy IDs |
| **Unit / HTTP tests** (`go test -race ./...`, 24 tests + 1 fuzz target) | Bookmark filter (across logs, empty list, combined with filters, bad keys); export recompute from `q`;  Filter compiler and ID syntax; facets ignore their own filter; text/field/phrase/negation search; merge order with ties across 20k-event segments; histogram coverage; cache keys; launch-URL → cookie exchange; guard matrix (GET/POST × cookie/token); Host check; CSP has no `unsafe-inline` and covers every inline script; prefs round-trip, limits and script-breakout escaping; upload 413; `limit=0`; export formats; well-formed XML with control characters; `hEvent` race; Zip Slip containment; zip bomb / total / entry-count caps; nested zip; stale-folder rules |
| **Parser robustness** | `FuzzChunk` (Go native fuzzing, seeded with real chunks) plus a 40,000-input structured-mutation run (byte flips, block splices, extreme length/offset values) on real chunks: no crash, no hang, worst case 118 ms per 64 KB chunk |
| **Security (end to end)** | Key removed from the URL by redirect, `HttpOnly`+`Strict` cookie not visible to `document.cookie`, no API request carries the key, tokenless POST → 401, a fresh browser without the cookie gets the session page, no CSP violations in the app, white paper or style guide |
| **Preferences (end to end)** | Theme changed → `prefs.json` written; relaunch on a new port → theme correct at `DOMContentLoaded` |
| **Idle exit** | Server stays alive with a background tab; exits after the tab closes |
| **Contrast** | Script-verified ratios for every token pair, both themes |

Run the tests:

```bash
go test -race ./...                                            # everything (needs cgo for -race)
EVTX_SAMPLES=/path/to/EVTX-ATTACK-SAMPLES go test -v .        # + decoder comparison on real logs
go test ./internal/binxml -run '^$' -fuzz FuzzChunk -fuzztime 10m
go run ./cmd/evtxdump some.evtx 5
```

> The Windows API path is exercised on Windows only. The built-in parser path and the whole UI were tested on Linux builds of the same code.

---

<a id="16-build-system"></a>

## 16. Build system

### Build.bat (recommended, on the target PC)

The package ships source, not a pre-built EXE. A locally compiled EXE carries no Mark of the Web, so **SmartScreen does not flag it**.

```mermaid
flowchart TD
  A["Build.bat"] --> B{"Go ≥ 1.22 in .toolchain or PATH?"}
  B -- yes --> G["compile"]
  B -- no --> C{"zip path given?"}
  C -- yes --> E["tar.exe extract"]
  C -- no --> D["curl.exe: SHA-256 from dl.google.com"]
  D --> D2["curl.exe: go1.27.5.windows-amd64.zip<br/>(retry with --ssl-no-revoke if the<br/>revocation server is blocked)"]
  D2 --> D3{"certutil hash = expected?"}
  D3 -- no --> X["fail, delete zip"]
  D3 -- yes --> E
  E --> G["GOOS=windows GOARCH=amd64 CGO_ENABLED=0<br/>GOTOOLCHAIN=local GOPROXY=off<br/>go build -trimpath -buildvcs=false -ldflags '-s -w -H windowsgui'"]
  G --> H["EVTX_Log_Viewer.exe + SHA-256"]
```

| Usage | |
|---|---|
| `Build.bat` | Build (downloads Go the first time) |
| `Build.bat /run` | Build and start |
| `Build.bat /clean` | Build, then delete `.toolchain\` |
| `Build.bat D:\go1.27.5.windows-amd64.zip` | Offline build with a copied Go zip |
| `set HTTPS_PROXY=http://proxy:port & Build.bat` | Behind a corporate proxy |

It uses only tools built into Windows 10 1803+ (`curl.exe`, `certutil`, `tar.exe`), needs no PowerShell and no admin rights, and writes only into `.toolchain\`.

**Before extracting**, right-click the zip → Properties → **Unblock**, so `Build.bat` itself runs without a warning.

### Reproducibility

The same source and Go version always produce the same EXE bytes. The expected hash is in each release's `SHA256SUMS.txt`.

### Other paths

- `source/build.sh`: cross-compile from Linux or macOS.
- Resources: `resource_windows_amd64.syso` (icon, VERSIONINFO, `asInvoker` manifest, long-path aware), generated by `build/make_syso.py` from `build/`. The icon itself comes from `build/icon/make_icon.py` (run it, then regenerate the `.syso`, after any icon change).
- White paper: `python3 docs/build_guide.py <screenshots-dir>` inlines screenshots (WebP), fonts and tokens into `web/guide.html`; the PDF is printed with headless Chromium from a JPEG copy (PDF has no WebP support, so WebP would be stored uncompressed).

---

<a id="17-command-line-options"></a>

## 17. Command-line options

```
EVTX_Log_Viewer.exe [--port N] [--no-browser] [--console] [--idle-exit D] [file.evtx ...]
```

| Option | Default | Meaning |
|---|---|---|
| `--port N` | `0` (random) | Fixed loopback port |
| `--no-browser` | off | Don't open the browser |
| `--console` | off | Open a console window with the address and log output (troubleshooting) |
| `--idle-exit D` | `90s` | Stop after the last tab has been closed for D; `0` = never |
| `file.evtx …` | — | Load at start-up (also used when files are dropped on the EXE) |

---

<a id="18-error-handling-and-resilience"></a>

## 18. Error handling and resilience

| Situation | Behaviour |
|---|---|
| Windows API refuses a file (Auto mode) | Falls back to the built-in parser; the Log panel shows a note |
| Dirty or truncated file | All intact chunks are scanned; a note is shown |
| Damaged records | Skipped and counted ("N damaged records were skipped") |
| Access denied on a live Security channel | Friendly error: run as administrator |
| Not an EVTX / empty zip | Clear error toast; nothing is added |
| Query fails | Error state with **Retry** and expandable technical details |
| Invalid Event ID expression | Inline validation under the field (`aria-invalid`) |
| Result expired (LRU) | Rows: client re-runs the query transparently. Exports / Copy XML / Markdown: id refreshed with `limit=0` first, and downloads carry `q` so the server recomputes — a download is never an error JSON |
| Standard user picks *Read from this PC → System, Application* | Security is not requested (no guaranteed access-denied toast); a note explains *Run as administrator* |
| Upload or zip member too large | 413 / clear error naming the file; nothing partial is added |
| `prefs.json` missing, unreadable or corrupt | Defaults are used; the next change rewrites it atomically |
| Server gone (shut down or idle exit) | Full-page "EVTX Log Viewer has stopped" state with **Try again** |
| No session cookie (bare address, other browser) | `/api/session` → 401 → "This page needs a session key" state |
| Browser can't be opened | Native message box with the address |
| Start-up failure | Native error message box; process exits |

---

<a id="19-known-limitations"></a>

## 19. Known limitations

- **Rendered messages** need the provider's message DLL on the analysing PC. Logs from servers with roles or products not installed locally show EventData instead; Event Viewer has the same limitation.
- **Live Security channel** requires running the EXE as administrator.
- **Memory** scales with event count (~1 KB/event plus message text); multi-million-event logs need a machine with enough RAM.
- **Preferences** are restored from `%APPDATA%\EVTX_Log_Viewer\prefs.json`; delete that file to reset them. It is the one thing the app leaves on disk between runs.
- **Uploads** over 8 GiB are refused; use *Open path* for such files.
- **Unsigned binary**: when distributed by download or email, it should be code-signed (`signtool sign /fd SHA256 …`) or rebuilt locally with `Build.bat`.
- Windows x64 only for the full feature set. Non-Windows builds run with the built-in parser only.

---

<a id="20-troubleshooting"></a>

## 20. Troubleshooting

| Symptom | Fix |
|---|---|
| SmartScreen "Windows protected your PC" | Build locally with `Build.bat`, or unblock the zip before extracting |
| Build: `CRYPT_E_REVOCATION_OFFLINE` | Retried automatically with `--ssl-no-revoke` (the download is still hash-verified) |
| Build: cannot reach dl.google.com | `set HTTPS_PROXY=…`, or `Build.bat <path-to-go-zip>` |
| Build blocked by AppLocker/AV | Ask IT to allow the Go toolchain, or build on another PC and copy the EXE |
| Browser didn't open | Use the address from the message box; or run with `--console` |
| "This page needs a session key" | The tab has no session cookie (bare address, or a different browser). Double-click the EXE again |
| Preferences not restored | Check that `%APPDATA%\EVTX_Log_Viewer\` is writable; `--console` logs save errors |
| "Viewer has stopped" | It was shut down or idle-exited. Reloading cannot help (new port, new key): start the EXE again; **Close this tab** closes the old tab where the browser allows it, otherwise explains `Ctrl+W` |
| Message column shows `Name=Value \| …` | Provider not installed locally, or messages were turned off for that log |
| Times look shifted | Check the Local/UTC switch |

---

<a id="21-extending-the-app"></a>

## 21. Extending the app

**Add a grid column**

1. Make sure the field exists on `Event` (populate it in `fastxml.go › closeElem/attr`).
2. Add it to `rowJSON` and `toRow()` in `server.go`.
3. Add a `COLS` entry in `app.js` (`id, label, w, sort?, cls?, num?`) and a case in `cellHTML()` and `cellTip()`.
4. If it should be sortable, add a key to `sortRefs()` in `query.go`.

**Add a filter**

1. Add a field to `Query` (`query.go`) and to `compiled` via `compile()`.
2. Apply it in `matchBase()`; it then automatically affects facets, histogram and exports.
3. Add an input in `index.html`, map it in `FIELDS` (`app.js`), and include it in `buildQuery()`.

**Add an API endpoint**

Register it inside the `api` mux in `server.go › routes()`, so it inherits `hostCheck` and `guard`. State-changing endpoints must not use `GET` (the guard only demands the request token for other methods). Use `writeJSON` and `httpErr`, cap request bodies with `http.MaxBytesReader`, and add a case to `TestGuardRules`.

**Add a UI component**

Use only tokens from `tokens.css`; put styles in `app.css`; add the component to `styleguide.html`; use `stateHTML()` for empty/error/progress states and `data-sact` buttons instead of inline handlers (the CSP blocks inline handlers). A new inline `<script>` in an embedded page is allowed automatically by hash; prefer a file anyway.

**Add a shortcut**

`Shortcuts.add({ keys: "ctrl+x", when: "noField", run: () => … })` in `app.js`, and list it in `openHelp()`.

---

<a id="22-history-v3--v42"></a>

## 22. History: v3 → v4.2

| Area | v3 (PowerShell) | v4 |
|---|---|---|
| Delivery | `.bat` + `.ps1`, ExecutionPolicy bypass, console window | One windowless EXE, compiled locally by `Build.bat` |
| Port | Fixed 8765 | Random free loopback port |
| Logs per session | One | Unlimited tabs, named after files |
| Merge | — | Any 1…N logs, timestamp-ordered, Source column |
| Parsing | `Get-WinEvent`, single-threaded, full JSON to browser | Windows API multi-threaded + built-in BinXML fallback; server-side query engine |
| Filters | Text, exact Event ID, level, provider/computer/channel | + ID lists/ranges/exclusions, multi-level, audit, user, time range, field search, facets |
| Timeline / pivot | — | Severity histogram with drag-to-zoom; ±1/±5 min pivot |
| Details | Bottom overlay | Side drawer with General / Details / XML |
| Security | Open CORS, no auth | HttpOnly cookie + request token, Host check, hash CSP, input limits, no CORS |
| Design | Ad-hoc styles | Token-based design system, light/dark, WCAG 2.2 AA |

**v4 change log highlights**

- Windowless EXE with SSE-based idle exit; native message boxes; `--console`.
- `Build.bat` (pure batch) with checksum-verified portable Go and revocation-check retry.
- Reset filters / Reset session; one Add files… entry point; hideable side panel (`S`, `Ctrl+K`, `Ctrl+B`).
- Design-system pass: `tokens.css`, `ui.js`, ARIA tabs and dialogs, state components, click-to-copy IDs, style guide page.
- Merge fixes: redrawn merge icon; merged view refreshes when a still-parsing source finishes (cache race fixed); "1 log" pluralisation.

**v4.6.0: source lanes, readable merged view, quieter interface**

`Histogram.Lanes` holds one count array per log when several are merged; `drawHist()` draws them under the bars. `Event.dataPreview()` leaves empty, `-`, GUID and `UtcTime` fields out of the table's Message text only. The Message column comes before Computer and Record ID. The filter bar has a third, icon-only state (`.filters.tight`). `figure.js` draws the start-page figure on the unchanged Hairline engine.

**v4.5.0 — new icon, current Go, protected payment details**

Icon redrawn as one seamless shape without filters or blend modes, with separate drawings for 16, 20–32 and 40–256 px. Go 1.27.5 (pinned by SHA-256 in `Build.bat`). `build/make_syso.py` writes the Windows resource, replacing goversioninfo; `build/set_version.py` sets the version everywhere. `support.json` is checked against a SHA-256 pinned in `support.js`. CI runs `Build.bat` on Windows, compares its EXE with the Linux build byte for byte, and starts it. `repo_test.go` guards version, Go version, payment pin and plain addresses.

**v4.4.1 — open-source release (Apache-2.0)**

Published at github.com/kmwaseem15/EVTX-Log-Viewer under the Apache License 2.0: `LICENSE`, `NOTICE`, SPDX headers in every source file, EXE copyright field and a copyright line in the Help dialog; `README.md`, `CONTRIBUTING.md` (DCO sign-off), `CODE_OF_CONDUCT.md`, `TRADEMARKS.md`, issue and PR templates, `CODEOWNERS`, Dependabot for Actions; CI (gofmt, vet, `go test -race`, Windows build) and a tag-triggered release workflow that builds the EXE, publishes `SHA256SUMS.txt` and a signed build-provenance attestation. All builds use `-buildvcs=false`, so a Git checkout and the source zip produce the same EXE.

**v4.4.0 — Help Center and policies**

The project now ships user-facing documentation and policies, written once as Markdown at the repository root (where GitHub displays them) and rendered into offline pages inside the EXE by `docs/build_pages.py` (python-markdown; shared `web/doc.css`, theme via external `web/doc.js`, so no inline script and the CSP stays strict).

| Repository file | In-app page | Content |
|---|---|---|
| `HELP.md` | `help.html` | Full user guide: quick start, adding logs, workspace, merge and pivot, search syntax, presets, bookmarks, exports, shortcuts, data and settings, command-line options, troubleshooting, FAQ |
| `PRIVACY.md` | `privacy.html` | What the app handles and where it stays (table), what it never does (no network, telemetry, tracking), personal data inside logs (the user is controller/data fiduciary), GDPR/UK GDPR, India DPDP Act 2023 + Rules 2025 (notified 13 Nov 2025; most obligations from 13 May 2027), CCPA/CPRA and others, GitHub interactions |
| `TERMS.md` | `terms.html` | Licence takes precedence; ownership and attribution (© Khan Waseem; forks must not pose as official); user responsibilities; read-only and not a certified forensic tool; no warranty; limitation of liability; Microsoft non-affiliation; export control; governing law India with consumer-law carve-out |
| `ACCEPTABLE_USE.md` | `acceptable-use.html` | Allowed uses; prohibited: unauthorised access, unlawful surveillance, privacy violations, malicious redistribution, misrepresentation |
| `SECURITY.md` | `security.html` | Private vulnerability reporting, response times, protections, verifying downloads with SHA-256 |
| `THIRD_PARTY_NOTICES.md` | `notices.html` | Go (BSD-3-Clause, full text), Inter and JetBrains Mono (OFL 1.1), Windows Event Log API (system library, not redistributed) |

Entry points: footer links on the start page (Help · Privacy · Terms · Acceptable use) and a link row plus *Open Help Center* in the `?` dialog. Verified in light and dark, at 390 px width, with no CSP violations and no broken links.

**v4.3.1 — header actions folded into "+"**

Once logs are loaded, the header no longer repeats the start page's *Add files… / Read from this PC… / Open path…* buttons. A single **+** icon button sits before **Reset session** (both appear only when logs are open) and opens a small menu with the same three actions (`role=menu`, first item focused, arrow keys; *Read from this PC…* disabled where the Windows API is unavailable). `Ctrl+O` still opens the file picker directly. The header now holds only the brand on the left and icon controls on the right: **+**, Reset, Local/UTC, theme, help, shut down.

**v4.3.0 — minimal, professional chrome**

Header, tab bar and start page restyled after the patterns of shadcn/ui (the most widely used of the component libraries reviewed): short bars with hairline borders, medium-weight titles, quiet "ghost" actions and a borderless centred empty state. Styles live in the `4.3: minimal chrome` block at the end of `app.css`, using only existing tokens.

| Area | Before | Now |
|---|---|---|
| Header | 52 px, bold title, version pill, four labelled actions incl. Reset session | 48 px, hairline border, 22 px logo, medium-weight title, version as muted text; Reset session is an icon button on the right (shown only when logs are open); compact Local/UTC switch; 30 px icon buttons (labelled add actions replaced by **+** in 4.3.1) |
| Tab bar | Boxed browser-style tabs, tinted Merge button | Line tabs: no box, an underline marks the active tab; plain counts; outline *Merge logs* button |
| Start page | Dashed card, large illustration, three paragraphs, options always visible | Borderless, centred: muted icon tile, *Open event logs*, one short description, one button row (primary with `Ctrl+O` hint, outline, ghost); parser options under a *Parsing options* disclosure; API status as one line with a coloured dot. The dashed outline appears only while files are dragged over the page |
| Fixes | *Read from this PC…* on the start page stayed enabled where the Windows API is unavailable | Disabled with "Requires Windows", like the header button |

**v4.2.7 — "Merge mark" app icon (dark, three-way blend)**

The app merges many event logs into one timeline; the icon is that merge, drawn as a corporate brand mark. On a midnight-navy tile, three coloured log bands (cyan, blue, lavender) converge on one point and blend like light — where they overlap they add up to white — becoming one white timeline that ends in a white node; inside the node a three-colour pie (cyan, lavender, amber) stands for the logs merged into it. Chosen after exploring some 20 directions (pulse sheet, monogram, strata, radial histogram, braid, delta, vortex, Fluent 3D, galaxy variants, cobalt / light / midnight merge marks, arrow and plain endings).

| Piece | Detail |
|---|---|
| Geometry | Bands of equal width on a 256-unit grid; all three bands end on the same point and are drawn with `mix-blend-mode: screen` inside an isolated group, so none sits on top of the others and their overlap brightens to white; the trunk fades in from transparent white, so the blend continues seamlessly into it; soft drop shadow under the node only (filter region in user space); top sheen in soft-light blend |
| Generator | `build/icon/concepts/merge.py` → `merge_final(uid, w, small, end="node", dark=True)` and `pie()` |
| Variants | 40–256 px: inset tile, band width 30, pie radius 0.40·w; 24–32 px: full-bleed tile, width 36, larger node and pie (0.62·w) so the three colours stay visible; 16–20 px: width 42; small sizes get a faint light rim so the dark tile separates from dark taskbars |
| Build | `build/icon/make_icon.py` renders with Chromium → `build/app.ico` (10 sizes, PNG entries), `build/app.png`, `web/favicon.svg`; then regenerate the `.syso` |
| In the app | The app-bar logo is `<img src="favicon.svg">` (one file for tab and app bar) |

**v4.2 (UI / UX / CX review)**

| Review item | Verdict | Change |
|---|---|---|
| 1.1 Duplicate `class` on the drawer hint | Confirmed | Single class; now a **Show all N fields in Details** link that switches tab |
| 1.2 No selected-event marker on the timeline | Confirmed | Accent playhead at the selected event |
| 1.3 Filters wrap and steal grid height | Confirmed | Provider / Computer / Channel / User fold behind **More filters** (badge) when the bar would wrap — measured on the bar, so side pane and drawer count |
| 1.4 Blank timeline when nothing matches | Confirmed | Centred empty-state label + `aria-label` |
| 2.1 Preferences lost every launch | Already fixed in 4.1 | `prefs.json` (presets now stored there too) |
| 2.2 Copy XML copies error JSON on 410 | Already fixed in 4.1 | Errors raise a toast; id refreshed first; `q` fallback added |
| 2.3 No row context menu | Confirmed | Right-click / `Shift+F10` menu with keyboard navigation |
| 2.4 No filter presets | Confirmed | 12 built-ins + saved user presets |
| 2.5 No bookmarks | Confirmed | ☆ column, `B`, drawer button, **Bookmarked** filter (server-side `pins`) |
| 3.1 Security always requested as standard user | Confirmed | Only System + Application; note on *Run as administrator* |
| 3.2 Dead-end **Try again** on the stopped screen | Confirmed | Removed; clear restart text and **Close this tab** |
| 3.3 Export can download error JSON | Mostly fixed in 4.1 | Remaining window closed: server recomputes from `q` |
| 3.4 No ticket-ready output | Confirmed | Markdown summary of the view or of the bookmarks |
| *(found while testing)* App name wrapped to 3 lines at ~1000 px | New | Name hidden below 1180 px; logo and version stay |

**v4.1 (architecture review fixes)**

| Review item | Verdict | Change |
|---|---|---|
| Preferences reset every launch | Confirmed | `prefs.json` in `%APPDATA%`, `/api/prefs`, `/api/prefs.js` bootstrap |
| CSP allows inline script | Confirmed | Hash-based `script-src`, plus `object-src`, `base-uri`, `form-action` |
| Session key in URLs (`?k=` on exports and SSE) | Confirmed | Cookie exchange + request token; no secrets in URLs |
| Zip Slip | Not reproducible (already safe) | Regression test added |
| Zip bomb / unbounded upload | Confirmed | Upload and zip caps, nested-zip refusal |
| Stale temp folders kept 12 h | Confirmed | PID-liveness check |
| Export fails with 410 after cache eviction | Confirmed | `limit=0` refresh before export / copy |
| XML export can be malformed | Confirmed | `xmlClean()` server-side + client filter |
| Few automated tests | Confirmed | 22 tests, race detector, fuzz target |
| Large binary / single large `app.js` | Partly | Guide 3.0 → 1.8 MB (WebP), EXE 10.1 → 9.1 MB; `app.js` split deferred (ADR-7) |
| *(found during review)* `hEvent` read `Events` without lock | New | Read under `Log.mu.RLock` |

---

<a id="23-design-decisions-adrs"></a>

## 23. Design decisions (ADRs)

Short records of decisions that are easy to second-guess later. Status is *accepted* unless noted.

**ADR-1 — Local web UI served by a Go EXE instead of a desktop toolkit.** Go's standard library gives a static, dependency-free binary with an HTTP server, zip, crypto and Windows syscalls; the browser gives a mature, accessible UI layer for free. Rejected: Electron/WebView2 (installer or runtime dependency, 100+ MB), WinForms/WPF (.NET runtime, no reuse of the v3 web UI).

**ADR-2 — Random loopback port per launch.** Avoids clashes and fixed, guessable endpoints. Consequence: the browser origin changes every launch, which is why preferences live in `prefs.json` (ADR-6) and why the cookie name includes the port.

**ADR-3 — Cookie + request token instead of a bearer key in URLs.** The key in `?k=` leaked into history, exports and the SSE URL. An `HttpOnly`, `SameSite=Strict` cookie keeps it away from page script and URLs; the separate token closes the gap that cookies are shared across ports on `127.0.0.1`. GET stays cookie-only so downloads, `EventSource` and `<script src>` work natively.

**ADR-4 — Hash-based CSP computed at start-up.** Hashes are derived from the embedded files, so editing an inline script can never silently break or weaken the policy. Nonces were rejected: the pages are static embedded files, and per-response templating would add complexity for no gain.

**ADR-5 — Server-side query engine; the browser only renders.** Keeps memory in one process, makes 300k-event merges fast (parallel scan, 10–60 ms) and lets exports stream from the cached result. The browser holds at most ~120 pages of 200 rows.

**ADR-6 — Preferences in `%APPDATA%`, restored by a cookie-authenticated script.** A synchronous `<script src="/api/prefs.js">` restores settings before first paint without inline script (CSP) and without a flash of the wrong theme. Trade-off: the app now leaves one small file on disk between runs; it holds UI settings only.

**ADR-7 — `app.js` stays a single classic script for now** (*deferred*). Splitting ~1,630 lines into ES modules would not change behaviour or security; the shared pieces already live in `ui.js`. The split is worth doing together with the next feature that touches several areas, with the end-to-end suite as the safety net.

**ADR-8 — Built-in BinXML parser as fallback, not primary.** The Windows API renders messages exactly as Event Viewer does; the built-in parser covers files the API refuses, non-Windows builds and speed-first loads. It is validated against python-evtx and mutation-tested.
