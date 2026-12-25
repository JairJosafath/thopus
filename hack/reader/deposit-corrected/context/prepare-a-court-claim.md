---
kind: Action
core: action
name: prepare-a-court-claim
standing: assumed
links:
  - {to: deposit-back, as: serves}
  - {to: case-app, as: performed by}
  - {to: evidence, as: reads}
  - {to: tenancy, as: reads}
  - {to: claim-pack, as: changes, effect: makes it}
  - {to: file-the-claim, as: leads to}
---
Prepare a court claim.
