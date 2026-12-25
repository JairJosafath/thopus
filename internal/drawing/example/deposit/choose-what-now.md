---
kind: Step
core: action
links:
  - {to: case-app, as: performed by}
  - {to: deposit, as: reads}
  - {to: letter, as: reads}
  - {to: case, as: changes, effect: says what was chosen}
  - {to: get-the-deposit-back, as: serves}
  - {to: money-comes-back, as: leads to, when: the landlord pays}
  - {to: open-a-scheme-dispute, as: leads to, when: the scheme can decide}
  - {to: prepare-a-court-claim, as: leads to, when: only the court is left}
name: choose-what-now
---
The app shows what is possible, and the tenant chooses.

| Detail | Says |
| --- | --- |
| question | What is possible? |
