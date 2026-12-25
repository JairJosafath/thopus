---
kind: Action
core: action
name: record-the-reply
standing: assumed
trigger: the landlord answers
links:
  - {to: case-app, as: performed by}
  - {to: letter, as: changes, effect: "sent > answered"}
  - {to: money-comes-back, as: leads to, when: the landlord agrees}
  - {to: open-a-scheme-dispute, as: leads to, when: the landlord refuses and the deposit is protected}
  - {to: prepare-a-court-claim, as: leads to, when: the landlord refuses and the 30-day rule was broken}
---
Record the reply.
