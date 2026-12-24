# Security policy

Diagnorium is a local, read-only Windows diagnostics tool. Security issues are
taken seriously because it runs on a user's computer and reads system data.

## Reporting a vulnerability

**Do not open a public issue for a security problem.**

Use GitHub's private vulnerability reporting: on this repository, open
**Security** → **Advisories** → **Report a vulnerability**. If that is
unavailable, contact the maintainer at <https://t.me/step_n_m> without
attaching a report, password, key or other personal data.

Please include the affected version or commit, the operating system, a short
description and a reproduction if possible.

In scope: unexpected writes outside the requested report and temporary files,
network access by the diagnostic code, privilege escalation, or a report that
could mislead a user about what was changed.

This is a small project without a bug bounty. Do not test against other
people's computers or data. Do not attach real reports to a public issue.
