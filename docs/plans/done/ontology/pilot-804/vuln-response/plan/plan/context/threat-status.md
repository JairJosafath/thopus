---
kind: Decision
name: threat-status
links:
  - {to: service-interface, as: decides-part-of}
units: [service]
---
How a threat is found, and when it is open or closed. Threats are worked out from what is stored
each time they are read, so they always reflect the latest assets, network records and
vulnerabilities; only the threat ids must stay stable (derive them from asset, vulnerability,
ecosystem and package, e.g. a short hash, so they are URL-safe).

- A threat is one (assetId, vulnId, ecosystem, package) that any scan ever reported. Its
  `version` is the one from the scan with the latest `scannedAt` that reported it (on a tie, the
  one handed in last).
- **Affected or not.** The reported version is affected when it lies in one of the vulnerability's
  `affected` ranges for the same ecosystem and package: `introduced <= version < fixed`, or
  `introduced <= version` when `fixed` is null. The same package may have several ranges; any one
  is enough. When the vulnerability lists no range for that ecosystem and package (or `affected`
  is empty), trust the scanner: it is affected.
- **Still there or not.** Per asset, look at each scanner's latest scan (by `scannedAt`). The
  threat is gone when a scan of the asset newer than the last scan that reported it no longer
  reports it, *and* that scan is at least as thorough: an unauthenticated scan that misses
  something an authenticated scan found does not close it, since it may simply not see installed
  packages.
- **Status.** `open` when the version reported last is affected and the threat is still there;
  otherwise `closed`. So a vulnerability whose `fixed` changes so the installed version is no
  longer affected closes the threat at once, and changing it back reopens it.
- Scans are judged by `scannedAt`, never by the order they were handed in, and never by the clock.
