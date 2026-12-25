---
kind: Thing
core: thing
name: case
standing: assumed
states: [open, asked, disputed, in court, closed]
links:
  - {to: case-app, as: kept by}
  - {to: tenancy, as: relates, verb: is about, affects: from}
  - {to: letter, as: relates, verb: sends, affects: from}
  - {to: evidence, as: relates, verb: is backed by, affects: from}
  - {to: deadline, as: relates, verb: must meet, affects: from}
  - {to: claim-pack, as: relates, verb: ends in, affects: from}
---
Case.
Holds: tenant, landlord, amount owed, opened on.
About a person.
Kept: 6 years after the case closes (assumed, see question-2).
