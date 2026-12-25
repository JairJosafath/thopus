---
kind: Action
core: action
name: open-a-scheme-dispute
standing: assumed
links:
  - {to: no-lawyer-needed, as: serves}
  - {to: deposit-back, as: serves}
  - {to: case, as: changes, effect: "asked > disputed"}
  - {to: case-app, as: performed by}
  - {to: deposit-scheme, as: tells}
  - {to: evidence, as: reads}
---
Open a scheme dispute.
