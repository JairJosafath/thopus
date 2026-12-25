---
kind: Action
core: action
name: no-reply-in-time
standing: assumed
trigger: the reply-by date passes
nature: true
links:
  - {to: tenant, as: tells}
  - {to: open-a-scheme-dispute, as: leads to, when: the deposit is protected}
  - {to: prepare-a-court-claim, as: leads to, when: the 30-day rule was broken}
  - {to: case-app, as: performed by}
  - {to: letter, as: reads}
---
No reply in time.
