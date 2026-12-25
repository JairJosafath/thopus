---
kind: Action
core: action
name: warn-before-a-deadline
standing: assumed
trigger: a deadline comes near
nature: true
links:
  - {to: deadline, as: reads}
  - {to: tenant, as: tells}
  - {to: case-app, as: performed by}
  - {to: open-a-scheme-dispute, as: leads to, when: the case is asked and the deposit is protected}
  - {to: contact, as: reads}
---
Warn before a deadline.
