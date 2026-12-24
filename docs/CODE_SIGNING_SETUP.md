<!-- Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 -->
# Code signing setup (maintainer guide)

This guide turns on free Authenticode signing for `EVTX_Log_Viewer.exe` through the **SignPath Foundation** open-source programme. Signed builds stop Windows SmartScreen from flagging the download once the certificate has built up reputation. The release workflow (`.github/workflows/release.yml`) is already wired up: signing switches on by itself as soon as the secret and variable in step 4 exist. Until then, releases are published unsigned exactly as before.

> **Status:** the first application (December 2026) was declined because the project did not have enough public visibility yet (stars, contributors, community use). SignPath invited a new application once it does. When it is approved, add this line back to the top of CODE_SIGNING_POLICY.md and to the README, as SignPath requires: *Free code signing provided by SignPath.io, certificate by SignPath Foundation.*

## 1. Prerequisites

- [ ] Two-factor authentication is on for the GitHub account (`kmwaseem15`). SignPath requires MFA for everyone on the team.
- [ ] [`CODE_SIGNING_POLICY.md`](../CODE_SIGNING_POLICY.md) is on `main` and linked from the README and every release's notes (already done).
- [ ] At least one release exists (v4.4.1).

## 2. Apply

1. Open [signpath.org](https://signpath.org) and choose **Apply**.
2. Give:
   - Project: **EVTX Log Viewer**
   - Repository: `https://github.com/kmwaseem15/EVTX-Log-Viewer`
   - License: Apache-2.0
   - Download page: `https://github.com/kmwaseem15/EVTX-Log-Viewer/releases`
   - Code signing policy: `https://github.com/kmwaseem15/EVTX-Log-Viewer/blob/main/CODE_SIGNING_POLICY.md`
   - Build system: GitHub Actions, GitHub-hosted runners
   - Short description: a portable, offline Windows Event Log (.evtx) viewer. It reads log files and makes no network connections.
3. Wait for approval. SignPath then creates your organization on [app.signpath.io](https://app.signpath.io).

## 3. Configure the SignPath project

In app.signpath.io:

1. **Trusted build system:** add the predefined **GitHub.com** trusted build system to the organization and link it to the project. Optionally install the SignPath GitHub App on the repository (used for audit-log checks).
2. **Project:** slug `EVTX-Log-Viewer`, repository URL as above.
3. **Artifact configuration** (set as the project's default). The workflow uploads the EXE itself, not a ZIP. Check the element names against SignPath's current artifact configuration reference when you paste this in:

   ```xml
   <?xml version="1.0" encoding="utf-8"?>
   <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
     <parameters>
       <parameter name="version" required="true" />
     </parameters>
     <pe-file product-name="EVTX Log Viewer" product-version="${version}">
       <authenticode-sign />
     </pe-file>
   </artifact-configuration>
   ```

   The workflow passes the release tag (for example `v4.4.2`) as `version`. If SignPath compares it with the EXE's version resource (`4.4.2`), drop the `product-version` attribute or strip the `v` in the workflow.
4. **Signing policy:** slug `release-signing`, using the Foundation's release certificate. Require **manual approval**, with yourself as approver, and your user as submitter.
5. **API token:** create one for a user (or CI user) with *submitter* rights on the project and policy.

## 4. Add the GitHub secret and variables

Repository → **Settings → Secrets and variables → Actions**:

| Kind | Name | Value |
|---|---|---|
| Secret | `SIGNPATH_API_TOKEN` | the API token from step 3.5 |
| Variable | `SIGNPATH_ORGANIZATION_ID` | your SignPath organization ID |
| Variable | `SIGNPATH_PROJECT_SLUG` | `EVTX-Log-Viewer` (optional, this is the default) |
| Variable | `SIGNPATH_POLICY_SLUG` | `release-signing` (optional, this is the default) |

Never commit the token to the repository.

## 5. Release with signing

1. Bump the version (`python3 build/set_version.py X.Y.Z`), merge to `main`, and publish a release with a new tag.
2. The Release workflow builds the EXE and sends it to SignPath, then waits up to 4 hours.
3. Approve the signing request in app.signpath.io (you get an email).
4. The workflow publishes the signed `EVTX_Log_Viewer.exe`, `SHA256SUMS.txt` and `REPRODUCIBLE_BUILD.txt`.
5. Check: right-click the downloaded EXE → *Properties → Digital Signatures* should show **SignPath Foundation**.

To re-sign an existing release, run **Actions → Release → Run workflow** with its tag.

## What to expect from SmartScreen

A signature does not silence SmartScreen on day one. Warnings fade as signed downloads build reputation for the certificate, usually over the first releases and a few hundred downloads. Keep releasing from the same signing setup so the reputation carries over.

## Other notes

- If Microsoft Defender itself flags a build (not just SmartScreen), submit it as a false positive at the [Microsoft Security Intelligence portal](https://www.microsoft.com/wdsi/filesubmission).
- SignPath Foundation signs only fully open-source software. A future closed-source edition would need its own certificate.
