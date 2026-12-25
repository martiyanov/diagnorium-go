# Code signing policy

**Code signing policy.** Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org).

Diagnorium is a free, local, open-source diagnostic tool for Windows 10/11. This policy covers the project's public Windows release artifacts.

## Current status

The current release **1.5.4 (25 December 2026)** is **not signed**. On 25 December 2026 the maintainer applied for a free SignPath.io subscription for open-source projects. The certificate is issued to **SignPath Foundation**, not to the individual maintainer. Until the application is approved and the first signed release is published, Windows SmartScreen warnings about an unknown publisher are expected. We do not claim that any artifact is signed before it actually is.

When approved, release artifacts will be signed by SignPath.io using the SignPath Foundation certificate. Signed artifacts will be listed on the download page and in the GitHub release notes with a SHA-256 for each file.

## Roles

The project is maintained by a single maintainer:

- **Author / committer / reviewer / approver:** Stepan Martyanov, GitHub [@martiyanov](https://github.com/martiyanov), email <support@diagnorium.com>.

No other maintainers, signing approvers, or proprietary components are currently part of the release process. Contributions from other people are accepted only through reviewed pull requests. Multi-factor authentication is required for GitHub and SignPath accounts. Every signing request is approved manually by the maintainer after checking the source commit, build log, test results and artifact hashes. No automated or agent-initiated approval is used.

## What is signed and how it is built

- Source repository: <https://github.com/martiyanov/diagnorium-go> (Apache-2.0; a single public repository for the Go core, GUI, reports, site and tests).
- Future signed releases will be built from a tagged commit by the repository's GitHub Actions Windows build workflow (`.github/workflows/windows-build.yml`); release artifacts will be the GUI executable, the CLI executable and the portable ZIP built from that source.
- Signing is handled by SignPath.io: the private key is generated and stored on SignPath's HSM and never handled by the project. The project does not sign locally modified or third-party binaries.
- The maintainer approves each signing request only after verifying that: the commit is the intended release tag; the build used the public source and the documented workflow; tests pass; and the artifact hashes match the published values.
- Signed artifacts must not be modified after signing; if a file is changed, it must be rebuilt and signed again.

The current 1.5.4 release was built before this signing policy and before the CI workflow existed; it is therefore published unsigned. It remains available for verification and comparison only.

## Security and privacy

- Diagnorium is a defensive, read-only diagnostics tool. It does not exploit vulnerabilities, bypass security controls, include malware or potentially unwanted programs, or perform offensive actions.
- Reports are local. The app has no account system and no telemetry; the only outbound request is the user-triggered internet connectivity check. Site analytics are separate and described in the [privacy policy](https://diagnorium.ru/privacy/).
- Software does not change the user's system configuration without explicit action; the portable edition does not install services, drivers or startup items.
- Security reports: see [SECURITY.md](https://github.com/martiyanov/diagnorium-go/blob/main/SECURITY.md) or email <support@diagnorium.com>.
- Contributing and code review: see [CONTRIBUTING.md](https://github.com/martiyanov/diagnorium-go/blob/main/CONTRIBUTING.md).

Release signing checklist and process: [docs/SIGNING-PROCESS.md](docs/SIGNING-PROCESS.md).

## Verification

- Download page and verification guide: <https://diagnorium.ru/download/> (English: <https://diagnorium.com/en/download/>).
- Published checksums: <https://diagnorium.ru/download/SHA256SUMS.txt>.
- GitHub Releases: <https://github.com/martiyanov/diagnorium-go/releases>.
- After signing begins, verify a downloaded file in Windows PowerShell with `Get-AuthenticodeSignature .\Diagnorium.exe` (Status should be `Valid`; SignerCertificate subject should name SignPath Foundation) and compare `Get-FileHash .\Diagnorium.exe -Algorithm SHA256` with the published SHA-256. Until then, `Get-AuthenticodeSignature` is expected to report `NotSigned`.

## Contact

Stepan Martyanov · <support@diagnorium.com> · <https://diagnorium.ru/>
