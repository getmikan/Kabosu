# In-app updates — signing & release guide

Kabosu ships a **fail-closed, signed** in-app updater. This document is for
maintainers cutting releases and managing the signing key.

## Kabosu's signing key

Kabosu checks releases at `getmikan/Kabosu` and trusts one minisign key, id `E8E0BE39879F25E4`, embedded in `app_update_verify.go`. Its private half and password are kept offline by the maintainer and in the repository secrets below. Builds before `0.1.1-beta.5` trust only the upstream project's key, which no Kabosu release was ever signed with, so they must be updated by hand once.

A fork must generate its own key, replace the embedded one and configure the matching CI secrets. Keep signature verification enabled: unsigned or differently signed Windows updates are rejected.

SignPath uses repository variables `SIGNPATH_PROJECT_SLUG` and `SIGNPATH_SIGNING_POLICY`, plus the fork's `SIGNPATH_ORGANIZATION_ID` and API token. An upstream project slug must not be reused.

## Trust model

There are **two independent** signing concerns — don't conflate them:

| Concern | Mechanism | Needed for | Cert authority |
| --- | --- | --- | --- |
| **Update authenticity** | self-generated **minisign** (ed25519) key | in-app updates (this doc) | none — we generate it |
| **OS install-trust** | Authenticode (Win) / notarization (mac) | removing the first-install SmartScreen / Gatekeeper warning | paid CA / Apple — **out of scope** |

The updater downloads the installer + a `SHA256SUMS` file + its minisign
signature `SHA256SUMS.minisig`, **verifies the signature against the public key
embedded in the binary**, then verifies the installer's SHA-256 against the
(now-authenticated) checksums, and only then launches it. Anything unsigned or
tampered is **refused** (closes audit findings **F1 / F8**).

## One-time: generate the signing key

```bash
# install minisign: winget install jedisct1.minisign | brew install minisign | apt install minisign
minisign -G -p kabosu-updates.pub -s kabosu-updates.key
```

- **`kabosu-updates.pub`** — public, embed in the app (see below). Not secret.
- **`kabosu-updates.key`** — **private, password-encrypted**. Store the
  offline backup in a password manager / offline media. **Never commit it.**

### Embed the public key

The trusted keys live in `apps/sloth-clash-desktop/app_update_verify.go`:

```go
var trustedUpdateKeys = []string{
    "RWQ...AprY", // the second line of kabosu-updates.pub
}
```

It is an **array for rotation** (see below).

### CI secrets

Add two **repository secrets** (Settings → Secrets and variables → Actions):

- `MINISIGN_SECRET_KEY` — the **full contents** of `kabosu-updates.key`
  (both lines: the `untrusted comment:` line + the base64 key line).
- `MINISIGN_SIGN_PASSWORD` — the password that encrypts the key.

The release job (`.github/workflows/desktop-artifacts.yml`) uses them to sign
`SHA256SUMS` → `SHA256SUMS.minisig`. The signing step is guarded by
`if: env.MINISIGN_SECRET_KEY != ''`, so forks without the secret still build. In
`getmikan/Kabosu` a missing secret fails the release, and so does a signature
from a key that `app_update_verify.go` does not trust.

## Cutting a release

1. Bump the version (`apps/sloth-clash-desktop/version.go` + desktop version).
2. Push a tag `vX.Y.Z`. The **Desktop artifacts** workflow:
   - builds Windows installer `.exe` (exposed as a raw release asset),
     macOS `.dmg`, Linux `.tar.gz`;
   - generates `SHA256SUMS` over the Windows and Linux assets (by basename);
   - **minisign-signs** it → `SHA256SUMS.minisig`;
   - publishes the release as soon as Windows and Linux are built;
   - adds the two `.dmg` once both Mac jobs succeed (`release-macos`), with
     their own `SHA256SUMS-macos` + `SHA256SUMS-macos.minisig`, signed with the
     same key. `SHA256SUMS` is never replaced after publishing, so the Windows
     updater verifies the same file before and after the DMGs arrive.
   GitHub's hosted macOS runners are often not to be had: the job waits about
   15 minutes and is cancelled ("not acquired by Runner of type hosted").
   `macos-retry.yml` then re-runs the failed Mac jobs of that tag's run (when
   the run ends, and hourly for 3 days, up to 24 attempts); **Re-run failed
   jobs** on the run does the same by hand. Only the Mac jobs and
   `release-macos` run again.

   Every build bundles the kabosu-service of its target's release, so the
   `service` and `mac-service` jobs first check that those releases hold at
   least `expectedSlothServiceVersion` (`scripts/service-release.mjs`). The
   version is the one at the commit of the service's Release CI run that
   uploaded them, and the files must still be the ones that run uploaded.
   Otherwise the app would ask for a service reinstall that brings back the
   same older service. When `service` fails, nothing is built for Windows and
   Linux and nothing is published: re-run it once the service's Release CI has
   uploaded them. The service's own Mac jobs wait for runners too, so its Mac
   releases can lag behind. Then only `mac-service` fails: Windows and Linux
   are published, and `macos-retry.yml` re-runs `mac-service` and the Mac jobs
   once both Mac releases hold the version. Waiting for them takes no attempt.
3. A tag with a suffix (`vX.Y.Z-beta.N`) makes a **prerelease**: signed the same
   way, but it only reaches the beta channel. The stable channel queries
   `releases/latest`, which GitHub excludes prereleases from.

> Sanity check: `go test ./... -run TestVerifyMinisign` covers the parser, and
> `SLOTH_CHECK_RELEASE=<tag> go test . -run TestIntegrationPublishedReleaseIsSigned`
> runs the Update button's check against a published release. For an end-to-end
> check, install the previous version and use **Check for updates**.

## Platform support

| OS | In-app apply | Notes |
| --- | --- | --- |
| **Windows** | ✅ download → verify → run installer → restart | full path |
| **macOS** (`.dmg`) | ❌ → opens the **release page** | Gatekeeper needs notarization we don't have |
| **Linux** (`.tar.gz`) | ❌ → opens the **release page** | not an AppImage; no in-place self-replace defined |

On non-Windows the Settings UI shows a note and an **Open release page** button.

## Windows: handing the session to the installer

An update must not let traffic out around the VPN, so the kill switch stays on
from the old version to the new one (`update_handoff.go`):

1. After the download is verified, the app writes a hand-off note
   (`%APPDATA%\SlothClash\update-resume.json`) when a session is up, then
   launches the installer with `/S /UPDATE=<its pid> /D=<install dir>`.
   ShellExecute returns once Windows has the user's consent, so the tunnel is
   still up during the prompt; a declined prompt or a failed launch removes
   the note and changes nothing.
2. The app drains TUN and stops the core, but leaves the kill switch (and the
   egress guard) on in the service, then exits without `shutdown()`, which
   would lift them. With the kill switch off it disarms as before.
3. The installer waits for that pid to exit (up to a minute, then ends that
   process alone: it must not kill the process tree, which holds the
   installer itself), replaces the files and refreshes the service's core pin
   with `sc control sloth_clash_service paramchange`. The service (2.8.0+)
   re-reads the pin and keeps running, so its firewall filters stay; an older
   service refuses the control and is restarted as before, which drops them.
4. On success and on failure alike, the installer starts Kabosu again as the
   desktop user. The new process adopts the kill switch the service still
   holds (`GET /killswitch`) before anything can sync it, reads the note, and
   the frontend connects as with "Auto-connect on startup". When the service
   starts the new core from its new path, it moves the kill switch's permit to
   that path in the same firewall transaction.

The note is taken once and only within 30 minutes. A kill switch the service
still holds at start counts as a session to resume even without a note: the
previous run ended without Disconnect. Run by hand, without `/UPDATE=`, the
installer behaves as before (wizard, no automatic start).

## Key rotation

`trustedUpdateKeys` is an array so a key can be rotated without bricking
auto-update:

1. Generate a new keypair.
2. Ship an app build that trusts **both** old and new public keys.
3. Once that build is widely adopted, switch CI to sign with the new key.
4. In a later build, drop the old public key.

## Escape hatch (local testing only)

`SLOTH_ALLOW_UNVERIFIED_UPDATE=1` downgrades to best-effort (verify if present,
else allow). **Never set this in production** — an *invalid* signature is refused
regardless.

## Out of scope: OS install-trust

Authenticode (Windows SmartScreen) and Apple notarization (macOS Gatekeeper)
only affect **first-install** UX, not update integrity. The Windows installers
are signed from the first release after SignPath Foundation accepted Kabosu, see
[CODE_SIGNING.md](./CODE_SIGNING.md); until then, first-install users may see a
SmartScreen warning and must choose "Run anyway". macOS builds are not
notarized: right-click → Open.
