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
  - {to: deduction, as: relates, verb: argues about, affects: from}
  - {to: contact, as: relates, verb: involves, affects: from}
---
Case.
Holds: lowest amount owed, highest amount owed, opened on, decision, closed on.
About a person.
Kept: 6 years after the case closes (assumed, see question-2).
