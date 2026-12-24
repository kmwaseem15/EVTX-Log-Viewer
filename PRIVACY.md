# Privacy Policy

**EVTX Log Viewer** · Effective 16 December 2026 · Applies to version 4.4.0 and later, the desktop and web editions, the project's websites and voluntary support payments

> **In short:** EVTX Log Viewer runs entirely on your own device. It has no accounts, no telemetry, no analytics, no advertising and no update checks. **Your event logs never reach the author or anyone else.** The only personal data the author ever receives is what you choose to send: a support payment (name, payment ID, amount) or an email. That data is used only to handle the payment or reply to you, and is never sold.

## 1. Who we are

EVTX Log Viewer ("the app") is open-source (Apache-2.0) software created and maintained by **Khan Waseem**, an individual based in Mumbai, Maharashtra, India ("the author", "we", "us"). The official project is at [github.com/kmwaseem15/EVTX-Log-Viewer](https://github.com/kmwaseem15/EVTX-Log-Viewer).

For the limited personal data described in sections 6 and 7, the author is the **controller** (GDPR) and **Data Fiduciary** (India's Digital Personal Data Protection Act, 2023). Contact and grievances: **khanwaseem0215 [at] gmail [dot] com** (see section 18).

## 2. Desktop edition: data the app handles, and where it stays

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

## 3. Web edition

The web edition is the same app running inside your browser tab (WebAssembly). The website is static files with no server-side code.

- **Your logs stay on your device.** Files you add are read into the tab's memory and processed there. They are never uploaded, and they disappear when you close or reload the tab.
- **Preferences** (theme, time zone, columns, saved filter presets) are kept in your browser's local storage for the site, together with a single flag recording that the one-time "support the project" note was shown. You can clear these in your browser's site data settings. The site sets **no cookies**.
- **Hosting.** The site is served by Cloudflare Pages. Like any web host, Cloudflare processes technical request data (such as your IP address, browser type and the time of the request) to deliver the pages and protect against abuse, under the [Cloudflare Privacy Policy](https://www.cloudflare.com/privacypolicy/). This happens only when the page's own files load, never for your logs. The author does not receive these request logs for analytics, and uses no analytics, tracking pixels or advertising on the site.

## 4. What the app never does


- It makes **no outbound network connections** (the web edition loads only its own page files from the website). The desktop edition listens only on `127.0.0.1` (your own computer) on a random port, and refuses requests that come from other addresses or carry other host names.
- It does **not** send telemetry, crash reports, usage statistics or analytics, and it never checks for updates.
- It does **not** use advertising, tracking cookies, fingerprinting or third-party services, and it loads no fonts, scripts or images from the internet.
- It does **not** modify, delete or write to your original event log files. It only reads them.
- It does **not** install anything, create services or scheduled tasks, or change system settings.

Your web browser is separate software with its own privacy policy. For example, the browser may keep the local address in its history. That address contains no secret after start-up, because the app swaps its one-time key for a private cookie straight away.


## 5. Personal data inside event logs


Event logs often contain personal data: user names, security identifiers (SIDs), computer names, IP addresses, process command lines, file paths and sometimes free-text messages. When you open logs in the app, **you (or your organisation) decide why and how that data is processed**. Under data protection law that usually makes you the *controller* (GDPR) or *data fiduciary* (India's DPDP Act) for that processing.

Because the app is software running on your own machine and no data reaches us, **the author is neither your controller nor your processor**. Good practice when analysing logs:

- Open only logs you are authorised to access, and only for a legitimate purpose, such as troubleshooting, security monitoring or incident response.
- Use filters so that you export and share only the events you need (data minimisation).
- Store exports securely and delete them when you no longer need them.
- Review or redact personal data before pasting Markdown summaries or exports into tickets, e-mails or chats.
- Follow your organisation's policies on monitoring, retention and cross-border transfers.


## 6. Voluntary support payments

Supporting the project is optional (see the [Donation & Refund Policy](DONATIONS.md)). If you pay, the payment is processed by your bank or UPI app, **Razorpay** or **PayPal**, under their own privacy policies. **The author never receives your card number, CVV, UPI PIN or banking passwords.**

| Method | What the author receives | From |
|---|---|---|
| UPI (QR code or UPI app) | Your name as registered with your bank, your UPI ID, amount, date, transaction reference (UTR) and any note you add | The author's bank or UPI app |
| Razorpay payment page | Name, email, phone number (if you give them), amount, date, payment ID, payment method type, any note you add | Razorpay |
| PayPal | Name, email, country, amount, date, transaction ID, any note you add | PayPal |

**We use this data only to:**
1. record and reconcile the payment;
2. meet tax, accounting and anti-fraud obligations;
3. handle refunds, disputes and chargebacks;
4. reply if you contact us about the payment.

We do not send newsletters or marketing, do not publish supporters' names without asking, do not build profiles, and never sell or rent the data.

## 7. When you contact us

If you email us or open a GitHub issue, we receive your name, address or username and whatever you write. We use it only to answer you and keep a record of the conversation. Please do not send event logs, exports or other sensitive data.

## 8. Legal bases

- **GDPR / UK GDPR:**
  - Payment data is processed to carry out your request to make a payment (Art. 6(1)(b)), to meet legal obligations such as tax and accounting rules (Art. 6(1)(c)), and for legitimate interests in preventing fraud and handling disputes (Art. 6(1)(f)).
  - Correspondence is processed for our legitimate interest in answering you (Art. 6(1)(f)).
- **India (DPDP Act, 2023):**
  - You voluntarily give payment and contact data for a specific purpose, so it is processed for that purpose (section 7(a)), and to comply with law (section 7).
  - Where consent is needed, you can withdraw it at any time by emailing us. Withdrawing consent does not affect processing the law still requires, such as keeping tax records.

## 9. Sharing and international transfers

We share personal data only:
- with the payment providers and banks that process your payment;
- with professional advisers (such as a chartered accountant) under a duty of confidentiality;
- with authorities when the law requires it.

We never sell, rent or trade it.

The author is in **India**, so data from supporters in other countries is processed in India. For the EU and UK, the transfer is necessary to carry out the payment you request (GDPR Art. 49(1)(b)), and the payment providers apply their own transfer safeguards.

## 10. Retention

| Data | How long |
|---|---|
| Payment records | As long as Indian tax and accounting laws require (up to 8 years), then deleted |
| Emails and messages | Up to 2 years after the conversation ends, unless needed longer for a dispute or by law |
| Web edition and desktop edition | Nothing is kept by the author (sections 2 and 3) |

## 11. Your rights

You can ask us to:
- give you a copy or summary of the personal data we hold about you;
- **correct** or complete it;
- **delete** it, except where the law requires us to keep it (such as payment records for tax);
- restrict or object to processing, or receive your data in a portable format (GDPR);
- **withdraw consent** where processing is based on consent;
- **nominate** another person to exercise your rights if you die or become incapable (DPDP Act, section 14).

Email **khanwaseem0215 [at] gmail [dot] com** with your request. We may ask for proof of identity, such as the transaction reference, before acting. We reply within **30 days**.

**Complaints:**
- **India:** you can take a grievance that we have not resolved to the **Data Protection Board of India**.
- **EU / UK:** you can complain to your local data protection authority, such as the authority in your EU country or the UK Information Commissioner's Office.

## 12. How this fits data protection laws

- **European Union and United Kingdom (GDPR / UK GDPR):**
  - The app processes event logs only on your device, so the author is not your controller or processor for them. The app supports the principles of data minimisation, storage limitation and security (Articles 5, 25 and 32).
  - For payment and contact data, the author is the controller, as described in sections 6 to 11.
- **India (Digital Personal Data Protection Act, 2023, and DPDP Rules, 2025):**
  - Organisations that analyse logs containing personal data act as Data Fiduciaries for that processing.
  - The author is a Data Fiduciary only for payment and contact data, and follows sections 6 to 11.
  - The DPDP Rules were notified on 13 November 2025, and most obligations apply from 13 May 2027.
  - The author also follows the reasonable security practices expected under section 43A of the **Information Technology Act, 2000**.
- **United States (including the CCPA/CPRA):** we do not sell or share personal information for advertising, and we collect only the payment and contact data described above.
- **Other countries:** the same approach is intended to meet laws such as Brazil's LGPD, Canada's PIPEDA, Singapore's PDPA, Australia's Privacy Act, South Africa's POPIA and Japan's APPI.

## 13. The project on GitHub


If you visit the project's GitHub pages, download a release, open an issue, contribute code or star the repository, **GitHub** processes your information under the [GitHub Privacy Statement](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement). Anything you post in issues, discussions or pull requests is public.

**Never attach event logs, exports or screenshots containing personal or confidential data to a public issue.** To report a security problem, use the private channel described in the [Security Policy](SECURITY.md).


## 14. Security


The app protects its local interface with these measures:
- it listens on the loopback address only;
- a random port is chosen on each launch;
- a per-launch session cookie that page scripts cannot read, plus a separate request token;
- host-name checks;
- a strict Content-Security-Policy;
- size limits on uploads and zip archives;
- automatic deletion of temporary files.

Releases include SHA-256 checksums so you can verify that a download is the official build. See the [Security Policy](SECURITY.md).


Payment and contact data is kept in the author's email and payment-provider accounts, protected with strong passwords and two-factor authentication, and is not copied to other systems.

## 15. Children

The Services are technical tools for IT and security work and are not directed at children. People under 18 should not send payments or personal data. If we learn that we hold personal data of a child without a parent's or guardian's verifiable consent, we will delete it, except where the law requires us to keep it.

## 16. Your choices

- **Reset your preferences:** desktop: delete `%APPDATA%\EVTX_Log_Viewer\prefs.json`. Web: clear the site's data in your browser.
- **Clear everything from a session:** use *Reset session* (the circular-arrow button), stop the desktop app with the power button, or close the web edition's tab.
- **Remove the desktop app:** delete `EVTX_Log_Viewer.exe` (and, if you wish, the preferences folder). There is nothing to uninstall.
- **Payment and contact data:** use the rights in section 11.

## 17. Changes to this policy

The policy is versioned with the app. Changes are listed in the release notes, and the effective date at the top is updated. If a future version ever changes how data is handled (for example, an optional update check), it will be **off by default** and described here first.

## 18. Contact and grievance officer

**Khan Waseem**, Mumbai, Maharashtra, India · **khanwaseem0215 [at] gmail [dot] com**

This is the contact for privacy questions, requests to exercise your rights, and grievances under the DPDP Act and the Information Technology Act. We acknowledge messages within 7 days and resolve them within 30 days. For security problems, use the private channel in the [Security Policy](SECURITY.md).
