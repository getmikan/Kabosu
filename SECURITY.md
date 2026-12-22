# Security Policy

## Reporting a vulnerability

**Please do not open public issues for security vulnerabilities.**

Report privately via GitHub's **"Report a vulnerability"** (repository → **Security** tab → *Report a vulnerability*), which opens a private security advisory with the maintainers. Include:

- a description of the issue and its impact,
- steps to reproduce (a proof-of-concept if you have one),
- affected version(s) / OS,
- any suggested remediation.

We aim to acknowledge reports within a few days and will coordinate a fix and disclosure timeline with you. Please give us reasonable time to ship a fix before any public disclosure.

## Supported versions

Security fixes target the **latest released version**. Please reproduce on the most recent release before reporting.

## Security model

Kabosu is a fork of Sloth Clash, a Wails desktop client that manages the **mihomo** (Clash.Meta) core. Its earlier UI lineage includes clash-verge-rev. Key security properties:

- **Signed, fail-closed updates.** In-app updates download a `SHA256SUMS` file and its **minisign (ed25519)** signature; the app verifies the signature against a **public key embedded in the binary**, then verifies the installer's SHA-256 against the (now-authenticated) checksums, and only then launches it. Anything unsigned, tampered, or mismatched is **refused**. (See `docs/UPDATES.md`.)
- **Dependency scanning in CI.** Every PR/push runs `govulncheck` (Go) and `pnpm audit` (frontend prod deps); the build fails on known-exploitable vulnerabilities (`.github/workflows/security-audit.yml`).
- **Reproducible core provisioning.** The embedded mihomo core is pinned to an explicit version (not a moving `latest`), so a given commit always ships the same core.
- **Privileged helper service.** A separate, open-source helper service (`sloth-clash-service`) manages the mihomo core and the TUN adapter. Installing it requires a one-time elevation (UAC / `sudo` / `pkexec`); it then lets the unprivileged app start/stop the core without further elevation. The service and its hardening are tracked in its own repository.
- **Privacy.** No analytics/telemetry are sent to the Kabosu project. Every request the app makes, and how to turn it off where that is possible, is listed in the [privacy policy](./docs/PRIVACY.md). Subscription requests include client metadata headers (the app and its version, the OS, the device model and a hardware id) that the provider uses for rate-limiting/classification; the hardware-id header is **user-toggleable** in Advanced → Device identity. With a subscription from a mikan panel, Kabosu also talks to that panel, and to no one else: it reads the account and the devices; it sends a problem report only when you send one (your text and, unless you untick it, the recent app and core logs, cleaned on the device of subscription links and tokens, UUIDs, passwords and keys, and shown to you before sending); and it reports which of the subscription's servers got through (each server's name, address, port, SNI, outcome and latency; the report itself holds no address of yours and nothing about your network, and goes with the same headers as a subscription update). Reach reports are on by default and can be turned off in Settings → Profiles & data.
- **Open source.** Licensed GPL-3.0; the full source is auditable.

## Out of scope

- **OS first-install warnings.** The Windows installers are code-signed from the first release after SignPath Foundation accepted Kabosu (see the [code signing policy](./docs/CODE_SIGNING.md)); until then, and while a new signed release builds reputation, SmartScreen may warn ("Run anyway"). macOS builds are not notarized, so Gatekeeper may require right-click → Open. Neither affects update integrity, which is cryptographically verified as described above.
- Vulnerabilities in upstream dependencies (mihomo, Wails, OS components) should be reported to their respective projects; if they affect Kabosu users, we'll help coordinate.
