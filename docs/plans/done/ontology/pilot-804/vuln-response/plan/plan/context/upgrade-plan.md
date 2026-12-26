---
kind: Decision
name: upgrade-plan
links:
  - {to: service-interface, as: decides-part-of}
  - {to: threat-status, as: builds-on}
units: [service]
---
How `GET /assets/{assetId}/plan` picks `targetVersion` for a package with open threats.

- Candidates are the `fixed` versions of the ranges, for that ecosystem and package, of the
  package's open vulnerabilities on the asset.
- The target is the lowest candidate newer than `currentVersion` that lies in none of the
  ranges of any of those vulnerabilities (a fix of one may fall in another's range, or in a later
  range of the same one). Lowest, since the smallest upgrade is the least risky.
- `null` when no candidate does: no fix yet, or every fix is still affected by another.
- `currentVersion` is the threat's `version` (the one reported last).
