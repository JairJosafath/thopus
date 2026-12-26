---
kind: Decision
name: threat-ranking
links:
  - {to: service-interface, as: decides-part-of}
  - {to: threat-status, as: builds-on}
units: [service]
---
How open threats are ranked: by what an attacker can do to this asset, not by the CVSS score alone.
Keep the scoring in one pure module, its weights in one place, so it is easy to read and test.

- **Likelihood.** Known exploitation (`exploited: true`) weighs most; then EPSS; then the CVSS
  exploitability parts of the vector (attack vector, complexity, privileges, user interaction).
  Missing values (null score, vector or EPSS) take a cautious middle value, never zero.
- **Exposure.** From the network records: an asset whose `inbound` has `internet` is exposed; one
  reachable from the internet through other assets (follow `inbound` transitively, guarding
  against cycles) is exposed a step less; one with only internal inbound less again; one with an
  empty `inbound` least. An asset with no network record is unknown: treat it as internal, not
  isolated. A vulnerability with attack vector `N` matters most when exposed; `L`/`P` vectors
  depend little on exposure.
- **Impact.** Weigh the vector's C/I/A impacts by the asset's `needs` (high > medium > low); a
  high-need asset hit where it matters ranks above a low-need one with the same CVSS. Without a
  vector, use the CVSS score.
- **Environment.** production > staging > development.
- **Order.** Higher score first; ties broken by a fixed order (e.g. threat id) so ranks are
  stable; ranks are 1..n over all open threats in the service, with no gaps; closed threats have
  rank null and come after the open ones. Filters (`assetId`, `status`) never change a rank.
- **Explanation** names the factors that put the threat where it is (e.g. "known exploited,
  reachable from the internet, production, high integrity need"), and **mitigation** says what to
  do: upgrade to the fixed version when there is one, otherwise cut exposure (e.g. remove
  internet inbound) or other compensating measures.
