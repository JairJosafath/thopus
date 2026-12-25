---
kind: Action
core: action
name: file-the-claim
standing: assumed
trigger: the tenant has the claim pack
links:
  - {to: case, as: changes, effect: "asked, disputed > in court"}
  - {to: county-court, as: tells}
  - {to: claim-pack, as: reads}
  - {to: case-app, as: performed by}
  - {to: deposit-back, as: serves}
  - {to: decision-comes-in, as: leads to}
---
File the claim.
