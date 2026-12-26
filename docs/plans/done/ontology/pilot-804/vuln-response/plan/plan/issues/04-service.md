---
title: Rank threats by their real context
labels: [kind/feature]
after: [3]
---
Replace the simple order of open threats with the contextual score the `threat-ranking` context
describes: known exploitation and EPSS, the CVSS vector, how the asset is reached from the
internet through the network records, what the business needs of the asset, and its environment.
Write an `explanation` that names the factors behind each threat's place and a `mitigation` that
says what to do about it.

## Acceptance criteria

- [ ] The scoring lives in one module with its weights in one place, and is unit-tested apart from HTTP
- [ ] With otherwise equal threats, a known exploited one ranks above one that is not, and a higher EPSS above a lower one
- [ ] With otherwise equal threats, an asset with `internet` inbound ranks above one reachable from the internet only through another asset, which ranks above one with only internal inbound, which ranks above one with empty inbound; reachability follows `inbound` transitively and survives cycles
- [ ] A network attack vector (`AV:N`) on an internet-facing asset outranks the same score with `AV:L`
- [ ] With otherwise equal threats, production ranks above staging above development, and an asset with a high need in the vector's impacted part ranks above one with a low need
- [ ] A vulnerability with null `cvssScore`, `cvssVector` and `epss` still gets a rank, neither first nor last by default
- [ ] Changing an asset's network record or environment, or a vulnerability's `exploited`, changes the ranks on the next `GET /threats`
- [ ] Ranks are stable for equal scores, and `explanation` mentions the exploitation, exposure, environment and need it used; `mitigation` names the fixed version when there is one and otherwise a way to cut exposure
