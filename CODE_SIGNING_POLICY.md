# Code signing policy

Diagnorium is a free, local, open-source diagnostic tool for Windows 10/11. This policy covers the project's public Windows release artifacts.

## Current status

**There is currently no active code-signing certificate.** The current release **1.6.0 (28 December 2026)** is **not signed**. Windows SmartScreen warnings about an unknown publisher are expected.

On 25 December 2026 the maintainer applied to the [SignPath Foundation](https://signpath.org/) for a free open-source code-signing certificate (the certificate is issued to SignPath Foundation, not to the individual maintainer). On 26 December 2026 SignPath declined the application: the Foundation program requires a higher level of public visibility and adoption (community adoption, external references and sustained engagement) than the project currently has. SignPath invited the project to reapply once it has gained broader recognition, and noted that a paid SignPath subscription is available in the meantime.

We have not purchased any certificate and do not claim that any artifact is signed before it actually is. This policy will be updated before any signed release, including the certificate issuer and verification details. Re-application to SignPath Foundation, a paid SignPath subscription, or another OV certificate are possible future options; EV certificates are not planned.

If SignPath Foundation approves a future re-application, release artifacts would be signed by SignPath.io using the SignPath Foundation certificate. Signed artifacts would be listed on the download page and in the GitHub release notes with a SHA-256 for each file.

## Roles

The project is maintained by a single maintainer:

- **Author / committer / reviewer / approver:** Stepan Martyanov, GitHub [@martiyanov](https://github.com/martiyanov), email <support@diagnorium.com>.

No other maintainers, signing approvers, or proprietary components are currently part of the release process. Contributions from other people are accepted only through reviewed pull requests. Multi-factor authentication is required for GitHub and SignPath accounts. Every signing request is approved manually by the maintainer after checking the source commit, build log, test results and artifact hashes. No automated or agent-initiated approval is used.

## What is signed and how it is built

- Source repository: <https://github.com/martiyanov/diagnorium-go> (Apache-2.0; a single public repository for the Go core, GUI, reports, site and tests).
- Future signed releases will be built from a tagged commit by the repository's GitHub Actions Windows build workflow (`.github/workflows/windows-build.yml`); release artifacts would be the GUI executable, the CLI executable and the portable ZIP built from that source.
- If SignPath is used, signing would be handled by SignPath.io: the private key is generated and stored on SignPath's HSM and never handled by the project. The project does not sign locally modified or third-party binaries.
- The maintainer approves each signing request only after verifying that: the commit is the intended release tag; the build used the public source and the documented workflow; tests pass; and the artifact hashes match the published values.
- Signed artifacts must not be modified after signing; if a file is changed, it must be rebuilt and signed again.

The current 1.6.0 release is published unsigned as well: no certificate is active, and the release was built locally from the public source. The earlier 1.5.4 release was built before this signing policy and before the CI workflow existed; it remains available for verification and comparison only.

## Security and privacy

- Diagnorium is a defensive, read-only diagnostics tool. It does not exploit vulnerabilities, bypass security controls, include malware or potentially unwanted programs, or perform offensive actions.
- Reports are local. The app has no account system and no telemetry. Diagnorium works locally and does not send diagnostic data or telemetry. The app uses the internet only when the user acts: for the internet connection check and for the update check. Automatic and background update checks do not run. Diagnostic data, reports, the user name and hardware details are not sent. When the user clicks “Check for updates”, the app requests release information from the official website; the server receives standard HTTP request data, including the IP address. A new version is not downloaded, installed or run automatically. External links open in the system browser; HWiNFO sensor CSV import is local. Site analytics are separate and described in the [privacy policy](https://diagnorium.ru/privacy/).
- Software does not change the user's system configuration without explicit action; the portable edition does not install services, drivers or startup items.
- Security reports: see [SECURITY.md](https://github.com/martiyanov/diagnorium-go/blob/main/SECURITY.md) or email <support@diagnorium.com>.
- Contributing and code review: see [CONTRIBUTING.md](https://github.com/martiyanov/diagnorium-go/blob/main/CONTRIBUTING.md).

Release signing checklist and process: [docs/SIGNING-PROCESS.md](docs/SIGNING-PROCESS.md).

## Verification

- Download page and verification guide: <https://diagnorium.ru/download/> (English: <https://diagnorium.com/en/download/>).
- Published checksums: <https://diagnorium.ru/download/SHA256SUMS.txt>.
- GitHub Releases: <https://github.com/martiyanov/diagnorium-go/releases>.
- After signing begins, verify a downloaded file in Windows PowerShell with `Get-AuthenticodeSignature .\Diagnorium.exe` (Status should be `Valid`; SignerCertificate subject will identify the actual certificate issuer) and compare `Get-FileHash .\Diagnorium.exe -Algorithm SHA256` with the published SHA-256. Until then, `Get-AuthenticodeSignature` is expected to report `NotSigned`.

## Contact

Stepan Martyanov · <support@diagnorium.com> · <https://diagnorium.ru/>
