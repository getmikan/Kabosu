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
