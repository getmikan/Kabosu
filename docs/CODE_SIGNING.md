# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

## What is signed

The Windows installers, `Kabosu-windows-amd64-installer.exe` and `Kabosu-windows-arm64-installer.exe`, of every release made after SignPath Foundation accepted the project. The notes of such a release say that its installers are signed. Earlier releases are not signed.

The signature covers the installer file. The programs it installs, including the app, the Citrus core and the helper service, are not signed individually. macOS and Linux packages are not covered.

Release files are built from this repository by [GitHub Actions](https://github.com/getmikan/Kabosu/actions/workflows/desktop-artifacts.yml), only for a version tag. Each signing request is approved by hand.

## Check a signature

In File Explorer, open the installer's **Properties → Digital Signatures**. The signer is **SignPath Foundation**. Or in PowerShell:

```powershell
Get-AuthenticodeSignature .\Kabosu-windows-amd64-installer.exe | Format-List Status, SignerCertificate
```

All Windows and Linux release files are also listed in `SHA256SUMS`, and the macOS disk images in `SHA256SUMS-macos`; both are signed separately with the Kabosu minisign key. See [UPDATES.md](./UPDATES.md).

## Team roles

- Committers and reviewers: [Miroshka000](https://github.com/Miroshka000)
- Approvers: [Miroshka000](https://github.com/Miroshka000)

Contributions from anyone else, automated ones included, are reviewed by a committer before they are merged.

## Privacy

See the [privacy policy](./PRIVACY.md) for every network request the app makes and how to turn it off where that is possible. The Windows installer shows a short version of it before installing.

## Changes to your system

The installer adds the app, a Start menu shortcut, a desktop shortcut if you tick it, an uninstaller, the `kabosu://` link handler and a registry value with your choice about the exit IP and flag lookups. If the Microsoft Visual C++ or WebView2 runtime is missing, it installs it.

If you install the helper service from the app, it runs with system privileges to manage the core and the TUN adapter. While TUN is connected on Windows, it keeps IP forwarding and weak host send off on the network adapter the core's traffic leaves through, and restores the previous values when you disconnect; the TUN setting **Protect TUN from connection sharing** turns this off. Proxy mode changes the Windows proxy settings while connected. The kill switch, when you turn it on, blocks internet access while the VPN is down. Launch at startup, when you turn it on, adds the app to the programs Windows starts.

The uninstaller removes the app, the helper service, the shortcuts and the registry value, and, if you tick it, your profiles, settings and logs.

## Report a problem

If you believe a signed file is malicious or was not built from this repository, report it as described in [SECURITY.md](../SECURITY.md).
