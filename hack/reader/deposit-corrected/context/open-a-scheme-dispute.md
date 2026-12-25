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
  - {to: prepare-a-court-claim, as: leads to, when: "the landlord won't take part, or the scheme's time limit has passed"}
  - {to: decision-comes-in, as: leads to}
---
Open a scheme dispute.
