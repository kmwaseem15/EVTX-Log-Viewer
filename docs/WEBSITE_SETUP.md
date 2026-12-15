<!-- Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 -->
# Web edition setup (maintainer guide)

The web edition is the same app compiled to WebAssembly and published as static files. Cloudflare Pages hosts it for free at `https://<project>.pages.dev`, an address that doesn't include your GitHub username. The **Website** workflow (`.github/workflows/site.yml`) builds the site on every change to `main`. It deploys as soon as the two settings in step 3 exist; until then it only builds the site and keeps it as a downloadable artifact.

## 1. Create a free Cloudflare account

Sign up at [dash.cloudflare.com/sign-up](https://dash.cloudflare.com/sign-up) with your personal email. The free plan is enough, and no card is needed for Pages.

## 2. Create an API token and copy your account ID

1. **API token:** in the dashboard, open **My Profile → API Tokens → Create Token → Create Custom Token**.
   - Name: `EVTX Log Viewer Pages deploy`
   - Permissions: **Account → Cloudflare Pages → Edit**
   - Account resources: your account
   - Create it and copy the token (it is shown once).
2. **Account ID:** open **Workers & Pages**; the Account ID is shown on the right side. Copy it.

## 3. Add them to GitHub

Repository → **Settings → Secrets and variables → Actions**:

| Kind | Name | Value |
|---|---|---|
| Secret | `CLOUDFLARE_API_TOKEN` | the token from step 2 |
| Variable | `CLOUDFLARE_ACCOUNT_ID` | the account ID from step 2 |
| Variable (optional) | `CLOUDFLARE_PAGES_PROJECT` | project name, default `evtx-log-viewer` (gives `evtx-log-viewer.pages.dev`) |
| Variable (optional) | `SUPPORT_URL` | where "Support the project" links go, e.g. a Ko-fi, Buy Me a Coffee or Razorpay page. Default: GitHub Sponsors |

Project names are global on pages.dev. If `evtx-log-viewer` is taken, the deploy fails with a message saying so; set `CLOUDFLARE_PAGES_PROJECT` to another name, such as `evtxviewer-app`.

## 4. Deploy

**Actions → Website → Run workflow**. The first run creates the Pages project and deploys it. After that, every change merged to `main` that touches the app redeploys automatically. Then add the address to the README's *Web edition* section.

## Without GitHub Actions

Download the `evtx-log-viewer-site` artifact from any Website run, unzip it, and drag the folder into **Workers & Pages → Create → Pages → Upload assets**.

## Notes

- **Privacy:** the site is static files. It has no server code, analytics, cookies or third-party scripts. `_headers` sets a strict Content-Security-Policy (scripts from the site only, plus `'wasm-unsafe-eval'` so the browser can run the WebAssembly).
- **Custom domain (optional):** in the Pages project, **Custom domains → Set up a domain**. A domain costs about USD 10 a year from any registrar.
- **Cloudflare Web Analytics** stays off by default. If you ever turn it on, Cloudflare injects a script, which the CSP blocks, and the privacy policy would need updating.
