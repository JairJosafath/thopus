---
kind: Action
core: action
name: prepare-a-court-claim
standing: assumed
links:
  - {to: deposit-back, as: serves}
  - {to: case, as: changes, effect: "asked, disputed > in court"}
  - {to: case-app, as: performed by}
  - {to: evidence, as: reads}
  - {to: tenancy, as: reads}
  - {to: claim-pack, as: changes, effect: makes it}
---
Prepare a court claim.
