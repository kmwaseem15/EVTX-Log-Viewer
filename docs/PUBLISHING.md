<!-- Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 -->
# Publishing guide (maintainer)

How to release a new version, put the website online, and keep the public repository safe.

## 1. Release a new version

1. **Create a branch** and make your changes: `git checkout -b my-change`.
2. **Set the version** in one step (needs Python and `pip install markdown`):
   ```sh
   python3 build/set_version.py 4.6.0
   ```
3. **Add a section to `CHANGELOG.md`** that starts with `## 4.6.0`. It becomes the release notes.
4. **Open a pull request** and wait until *test* and *windows* are green. The *windows* check runs `Build.bat` on a clean Windows PC, confirms that the EXE is byte-identical to the Linux build, and starts it.
5. **Merge** with *Squash and merge*.
6. **Publish:** on GitHub, open **Actions → Release → Run workflow**, keep the branch `main`, type the tag `v4.6.0`, and run it.

The workflow tests and builds the source, then creates the tag and the release with:

| File | What it is |
|---|---|
| `EVTX_Log_Viewer-4.6.0-windows-x64.zip` | The EXE with a short read-me, licence and notice |
| `SHA256SUMS.txt` | Checksums of the zip and the EXE inside it |
| Source code (zip) | Added by GitHub. This is what users build with `Build.bat` |

It also stores a signed attestation that GitHub built these files from this repository.

**Check it as a user would:** download the zip from the Releases page, compare its hash, and start the EXE:

```powershell
Get-FileHash .\EVTX_Log_Viewer-4.6.0-windows-x64.zip
gh attestation verify .\EVTX_Log_Viewer-4.6.0-windows-x64.zip -R kmwaseem15/EVTX-Log-Viewer
```

If the release fails, fix the cause on `main` and run the workflow again with the same tag. If the release already exists, the run rebuilds its files.

## 2. Put the website online

Follow [WEBSITE_SETUP.md](WEBSITE_SETUP.md) once: a free Cloudflare account, one secret and one variable. After that, every merge to `main` updates the site. Then:

- add the address to *Web edition* in `README.md`;
- add it to the repository: **About → gear icon → Website**.

## 3. Payment details

Follow [SUPPORT_SETUP.md](SUPPORT_SETUP.md). After every change, scan the new QR code with your own phone before you merge.

## 4. Update the Go version

Go gets security fixes about once a month. When a new version is out:

1. Change it in `go.mod` (`toolchain`), `Build.bat` (`GOVER`, plus `EXPECTED` from <https://go.dev/dl/>, file `goX.Y.Z.windows-amd64.zip`) and every `go-version` in `.github/workflows/`. A test fails if you miss one.
2. Change it in the README's build section, and release a new version.

## 5. Icon and version resource

- **Icon:** edit `build/icon/make_icon.py`, then run it and `build/make_syso.py` (needs `pip install playwright pillow`). If the README's QR code should show the new icon, run `docs/build_support.py` too.
- **README images:** some internet providers, notably in India, block `raw.githubusercontent.com`, where GitHub loads repository images from. The README therefore links to jsDelivr copies, which GitHub delivers through its own image proxy. Each link is pinned to one commit, so the picture (including the payment QR code) can't change unnoticed. After you change an image and merge it, replace the 40-character commit in the README's image links with the new commit from `main`.
- **Windows file properties:** edit `build/versioninfo.json`, then run `python3 build/make_syso.py`.

## 6. Keep the repository safe

- [ ] Two-factor sign-in is on for your GitHub account, with recovery codes stored offline.
- [ ] Merge Dependabot pull requests when their checks are green.
- [ ] For a pull request from someone else, read **Files changed** before you approve its workflows or merge. A red *guard* check means it touches payment details, legal pages or the release process.
- [ ] Never commit passwords, API tokens, certificates or real event logs. Tokens belong in **Settings → Secrets and variables → Actions**.
- [ ] Decline every UPI collect request that claims to come from the project.
- [ ] Look for fake copies now and then (search for "EVTX Log Viewer" on GitHub and the web), and report them as described in [TRADEMARKS.md](../TRADEMARKS.md).

## 7. Get listed

More visibility also helps the next application for free code signing ([CODE_SIGNING_SETUP.md](CODE_SIGNING_SETUP.md)).

- **winget:** submit the release zip with `wingetcreate new <zip URL>`. Users can then run `winget install`.
- **Lists:** open pull requests to *awesome-incident-response* and *awesome-forensics*.
- **Communities:** post in r/computerforensics and r/sysadmin with a screenshot and one concrete use, and follow each community's rules on self-promotion.

