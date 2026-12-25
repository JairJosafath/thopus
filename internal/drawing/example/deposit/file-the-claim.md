---
kind: Step
core: action
links:
  - {to: case-app, as: performed by}
  - {to: claim-pack, as: reads}
  - {to: case, as: changes, effect: asked > in court}
  - {to: county-court, as: tells}
  - {to: get-the-deposit-back, as: serves}
  - {to: decision-comes-in, as: leads to}
name: file-the-claim
---
The tenant files the pack. The app may not.

| Detail | Says |
| --- | --- |
| message | claim pack |
