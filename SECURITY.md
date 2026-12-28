# Security policy

## Reporting a vulnerability

Don't open an issue. [Report it privately on
GitHub](https://github.com/JairJosafath/thopus/security/advisories/new). If that page doesn't let you,
write to the owner, @JairJosafath ([MAINTAINERS.md](MAINTAINERS.md)), privately, through the contact on
their GitHub profile.

Include the version (`vX.Y.Z`, or the commit), what an attacker gains, and how to reproduce it.

It is a vulnerability when somebody gets past a limit that thopus says it holds: an agent that merges
its own work or reads the shared model key, or a person who does more than their Kubernetes rights
allow. [The fence](docs/concepts/fence.md) lists the limits. What it says they don't cover, such as an
agent that reaches a public site over HTTPS, is no vulnerability, but we want to hear of it when the
page leaves it out.

## What happens

- You get an acknowledgement, never later than 14 days. We aim to send it within 3 business days
  ([OpenSSF Best Practices](https://www.bestpractices.dev/en/criteria/0)).
- We aim to give you an estimate for the fix within 10 business days.
- The fix lands on main and ships as a patch release ([SemVer](https://semver.org/)). The release notes
  list it, with a GitHub security advisory, and a CVE when one is warranted.

Security reports are reserved to the owner ([GOVERNANCE.md](GOVERNANCE.md)). Whoever finds one in an
issue, a person or an agent, takes the details out of the issue and sends it to the owner.

## Supported versions

Only the newest [release](https://github.com/JairJosafath/thopus/releases/latest). The project is
before 1.0 (`0.y.z`). [Upgrade](docs/install/upgrade.md) before you report what an older one does, if
you can.

## Check what you install

Each release's images and chart are signed. [Verify a release](docs/getting-started/dedicated.md#check-the-signatures) shows how to
check them.

## Leaked credentials

If a credential turns up in the repository, a pull request or an issue, rotate it first; the owner
holds the project's accounts. Then remove it. The [`secrets` skill](.claude/skills/secrets/SKILL.md)
has the rules for handling credentials in this repository.
