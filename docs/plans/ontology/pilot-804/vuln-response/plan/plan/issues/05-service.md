---
title: Plan the upgrades for an asset
labels: [kind/feature]
after: [3]
---
Add `GET /assets/{assetId}/plan` as the `service-interface` context fixes it: one step per
ecosystem and package with an open threat on the asset, with the `targetVersion` the
`upgrade-plan` context describes (the lowest fixed version, newer than the current one, that none
of the package's open vulnerabilities affect; null when there is none).

## Acceptance criteria

- [ ] An unknown asset is `404`; an asset with no open threat answers `{"items": []}`
- [ ] Each package with open threats on the asset has one step with `ecosystem`, `package`, `currentVersion` (the threat's reported version) and `vulnIds` of its open threats only
- [ ] With two vulnerabilities fixed in `2.4.1` and `2.5.0`, the target is `2.5.0`
- [ ] A fixed version that falls in another open vulnerability's range (or another range of the same one) is skipped for the next one that is clear
- [ ] A package with no fix, or whose fixes are all still affected, has `targetVersion: null`
- [ ] Versions compare numerically, so `2.10.0` is chosen over `2.9.0` only when `2.9.0` is not clear
- [ ] Tests cover each criterion above through HTTP
