# Security policy

Diagnorium Go is a local, read-only Windows diagnostic collector. Security issues
are taken seriously because the tool runs on a user's computer and reads system
data.

## Reporting a vulnerability

**Do not open a public issue for a security problem.**

Use GitHub's private vulnerability reporting: on this repository, open **Security**
→ **Advisories** → **Report a vulnerability**. If that is unavailable, email
<support@diagnorium.com> without attaching a report, password, key or other
personal data. Do not post vulnerability details in the public Telegram channel.

Please include the affected version or commit, the operating system, a short
description and a reproduction if possible.

In scope: unexpected writes outside the requested report and temporary files,
network access by the collector, privilege escalation, or a report that could
mislead a user about what was changed.

This is a small project without a bug bounty. Do not test against other people's
computers or data.
