---
kind: Action
core: action
name: landlord-replies
standing: assumed
nature: true
links:
  - {to: money-comes-back, as: leads to, when: landlord agrees}
  - {to: open-a-scheme-dispute, as: leads to, when: landlord refuses}
  - {to: letter, as: changes, effect: "sent > answered"}
  - {to: prepare-a-court-claim, as: leads to, when: the deposit was never protected}
  - {to: case-app, as: performed by}
---
Landlord replies.
