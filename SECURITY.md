# Security

## Report a problem in this project

Please do not describe a security problem in a public issue.

1. Open an issue titled "Security contact request" at https://github.com/ledgersentry/ledgersentry/issues. Give **no details** in it.
2. A maintainer will reply with a private way to send them.

Tell us what you found, how to repeat it, and what an attacker could do with it. This is a volunteer project, so we cannot promise a response time or pay a reward.

## Found a real problem in the Stellar network?

Report it privately to the Stellar Development Foundation, which describes how at https://stellar.org/. Do not post it here.

## Checks for harmful code

Every pull request, every change on `main` and every day, [malware.yml](.github/workflows/malware.yml) looks for:

- files that ClamAV recognises as harmful
- packages that [OSV](https://osv.dev) lists as malicious
- hidden characters, programs nobody can read, and scripts that run by themselves on install

Each run must first recognise known bad examples, so a broken scanner fails instead of saying that all is well.

These checks find known threats and common tricks. They cannot prove that code is safe, and a pull request could change the checks themselves. So a maintainer reads every change, and looks extra carefully at anything under `.github/`.

## Supported versions

There is no stable release yet. Only the newest code on `main` receives fixes.
