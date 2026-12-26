---
title: Take scans and derive threats with their status
labels: [kind/feature]
after: [2]
---
Add `POST /scans`, `GET /scans/{scanId}`, `GET /threats` and `GET /threats/{threatId}` as the
`service-interface` context fixes them, deciding each threat's `status` as the `threat-status`
context says: one threat per asset, vulnerability, ecosystem and package; open while the version
reported last is affected and no newer, at-least-as-thorough scan dropped it.

Threats are worked out from what is stored when read, so they always reflect the latest assets,
network records and vulnerabilities. Rank open threats in this issue by a simple order (CVSS
score, highest first, ties by id) with ranks 1..n and `null` for closed ones; the next issue
replaces that order with the contextual score. `explanation` and `mitigation` may be short here.

## Acceptance criteria

- [ ] `POST /scans` answers `201` with the scan as sent plus a string `id`, and `GET /scans/{scanId}` answers the same; an unknown scan id is `404`
- [ ] A scan with an unknown `assetId` or `vulnId`, an empty `scanner`, a bad `scannedAt` or version, or a missing field answers `422` and stores nothing
- [ ] Reporting the same asset, vulnerability, ecosystem and package in several scans gives one threat, whose `version` is the one from the latest `scannedAt`, and whose `id` is URL-safe and stays the same
- [ ] A finding whose version lies outside the vulnerability's ranges for that package is `closed`; a vulnerability with no range for the package is trusted as affecting it
- [ ] A later authenticated scan of the asset that no longer reports a threat closes it; a later unauthenticated scan that misses what an authenticated scan found does not; a scan with an older `scannedAt`, handed in later, closes nothing
- [ ] Replacing a vulnerability so the installed version is fixed closes its threat on the next read, and replacing it back reopens it
- [ ] `GET /threats` lists open threats by `rank` 1..n without gaps, then closed ones with `rank: null`; `assetId` and `status` query parameters filter without changing any rank
- [ ] Tests cover each criterion above through HTTP
