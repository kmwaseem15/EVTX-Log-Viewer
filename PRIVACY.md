# Privacy Policy

**EVTX Log Viewer** · Effective 16 December 2026 · Applies to version 4.4.0 and later, desktop and web editions

> **In short:** EVTX Log Viewer runs entirely on your own computer. It has no accounts, no telemetry, no analytics, no advertising and no update checks, and it makes **no network connections to the internet**. The author never receives your event logs or any information about you or your use of the app. The web edition works the same way inside your browser; see [section 2a](#2a-the-web-edition).

## 1. Who we are

EVTX Log Viewer ("the app") is an open-source (Apache-2.0) Windows event log viewer created and maintained by **Khan Waseem** ([github.com/kmwaseem15/EVTX-Log-Viewer](https://github.com/kmwaseem15/EVTX-Log-Viewer)). In this policy, "we" and "the author" mean the author and maintainers of the project. "You" means the person or organisation using the app.

This policy explains what the app does with information on your computer, and what happens if you interact with the project on GitHub.

## 2. Data the app handles, and where it stays

Everything below stays on the computer where the app runs. Nothing is sent to the author or to anyone else.

| What | Why | Where it is kept | How long |
|---|---|---|---|
| **Event log files you open** (`.evtx`, `.zip`) | To display and search them | Read in place (*Open path*), or as a temporary copy (when added with *Add files* or drag and drop) in `%TEMP%\EVTX_Log_Viewer\session-…` | Deleted when you close the tab, reset the session or stop the app. Folders left by a crash are removed at the next start. |
| **Live event logs from this PC** (System, Application, Security, …) | When you choose *Read from this PC* | A temporary snapshot in the same session folder | As above |
| **Parsed events** | Searching, filtering, the timeline | In memory, plus a temporary XML cache file in the session folder | Until the tab is closed or the app stops |
| **Preferences**: theme, time zone, visible columns and widths, panel layout, your saved filter presets | So your settings survive restarts | `%APPDATA%\EVTX_Log_Viewer\prefs.json`, and your browser's local storage for `127.0.0.1` | Until you change or delete them |
| **Session cookie** | Lets only your own browser tab use the app (security) | Your browser, for the local address only | Ends when the app stops; a new random value is created on every launch |
| **Bookmarks** | To mark events during an investigation | In memory only | Until the session ends |
| **Exports and clipboard copies** (CSV, JSON, XML, Markdown) | Only when you choose to export or copy | Wherever you save them, or your clipboard | Under your control |

The preferences file **never contains event log content**. It holds display settings and the filter text of presets you save yourself.

## 2a. The web edition

The web edition is the same app running inside your browser tab (WebAssembly). The website is static files with no server-side code.

- **Your logs stay on your device.** Files you add are read into the tab's memory and processed there. They are never uploaded, and they disappear when you close or reload the tab.
- **Preferences** (theme, time zone, columns, saved filter presets) are kept in your browser's local storage for the site, and a single flag records that the one-time "support the project" note was shown. You can clear these through your browser's site data settings.
- **Hosting.** The site is served by Cloudflare Pages. Like any web host, Cloudflare processes technical request data (such as your IP address, browser type and the time of the request) to deliver the pages and protect against abuse, under the [Cloudflare Privacy Policy](https://www.cloudflare.com/privacypolicy/). This happens only when the page's files are loaded, never for your logs. The author doesn't use analytics, cookies or tracking on the site.
- **Support links** go to an external page (such as GitHub Sponsors) only if you click them; that site's own privacy policy then applies.

## 3. What the app never does

- It makes **no outbound network connections** (the web edition loads only its own page files from the website). The desktop edition listens only on `127.0.0.1` (your own computer) on a random port, and refuses requests that come from other addresses or carry other host names.
- It does **not** send telemetry, crash reports, usage statistics or analytics, and it never checks for updates.
- It does **not** use advertising, tracking cookies, fingerprinting or third-party services, and it loads no fonts, scripts or images from the internet.
- It does **not** modify, delete or write to your original event log files. It only reads them.
- It does **not** install anything, create services or scheduled tasks, or change system settings.

Your web browser is separate software with its own privacy policy. For example, the browser may keep the local address in its history. That address contains no secret after start-up, because the app swaps its one-time key for a private cookie straight away.

## 4. Personal data inside event logs

Event logs often contain personal data: user names, security identifiers (SIDs), computer names, IP addresses, process command lines, file paths and sometimes free-text messages. When you open logs in the app, **you (or your organisation) decide why and how that data is processed**. Under data protection law that usually makes you the *controller* (GDPR) or *data fiduciary* (India's DPDP Act) for that processing.

Because the app is software running on your own machine and no data reaches us, **the author is neither your controller nor your processor**. Good practice when analysing logs:

- Open only logs you are authorised to access, and only for a legitimate purpose, such as troubleshooting, security monitoring or incident response.
- Use filters so that you export and share only the events you need (data minimisation).
- Store exports securely and delete them when you no longer need them.
- Review or redact personal data before pasting Markdown summaries or exports into tickets, e-mails or chats.
- Follow your organisation's policies on monitoring, retention and cross-border transfers.

## 5. How this fits data protection laws

The app's design, which collects nothing, runs locally and keeps no log data after a session, is intended to be compatible with privacy laws worldwide. In particular:

- **European Union and United Kingdom (GDPR / UK GDPR):** the author does not process personal data through the app. If you use it in your organisation, the app supports the principles of data minimisation, storage limitation and security (Articles 5, 25 and 32): it processes data locally only, deletes temporary copies automatically and protects access to its local interface. Purely personal or household use falls outside the GDPR.
- **India (Digital Personal Data Protection Act, 2023, and DPDP Rules, 2025):** the app does not collect personal data for the author. Organisations that analyse logs containing personal data act as Data Fiduciaries for that processing. The DPDP Rules were notified on 13 November 2025, and most substantive obligations apply from 13 May 2027.
- **United States (including the CCPA/CPRA in California):** we do not collect, sell or share personal information.
- **Other countries:** the same applies under laws such as Brazil's LGPD, Canada's PIPEDA, Singapore's PDPA, Australia's Privacy Act, South Africa's POPIA and Japan's APPI: the app gives the author no personal information.

This policy explains how the app itself behaves. It cannot make your own use of event logs compliant. That depends on your purpose, authorisation and handling of the data.

## 6. The project on GitHub

If you visit the project's GitHub pages, download a release, open an issue, contribute code or star the repository, **GitHub** processes your information under the [GitHub Privacy Statement](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement). Anything you post in issues, discussions or pull requests is public.

**Never attach event logs, exports or screenshots containing personal or confidential data to a public issue.** To report a security problem, use the private channel described in the [Security Policy](SECURITY.md).

## 7. Security

The app protects its local interface with these measures:
- it listens on the loopback address only;
- a random port is chosen on each launch;
- a per-launch session cookie that page scripts cannot read, plus a separate request token;
- host-name checks;
- a strict Content-Security-Policy;
- size limits on uploads and zip archives;
- automatic deletion of temporary files.

Releases include SHA-256 checksums so you can verify that a download is the official build. See the [Security Policy](SECURITY.md).

## 8. Children

The app is a technical tool for IT and security work and is not directed at children.

## 9. Your choices

- **Reset your preferences:** delete `%APPDATA%\EVTX_Log_Viewer\prefs.json`.
- **Clear everything from a session:** use *Reset session* (the circular-arrow button) or stop the app with the power button.
- **Remove the app:** delete `EVTX_Log_Viewer.exe` (and, if you wish, the preferences folder). There is nothing to uninstall.

Because we hold no data about you, there is nothing for us to access, correct, export or delete on request. For personal data contained in event logs, contact the organisation that controls those logs.

## 10. Changes to this policy

The policy is versioned with the app. Changes are listed in the release notes, and the effective date at the top is updated. If a future version ever changes how data is handled (for example, an optional update check), it will be **off by default** and described here first.

## 11. Contact

Questions about this policy: open an issue or discussion on the project's GitHub repository at [github.com/kmwaseem15/EVTX-Log-Viewer](https://github.com/kmwaseem15/EVTX-Log-Viewer). Do not include personal data. For security matters, see the [Security Policy](SECURITY.md).
