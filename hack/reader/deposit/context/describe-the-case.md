---
kind: Action
core: action
name: describe-the-case
standing: assumed
trigger: landlord keeps the deposit
links:
  - {to: case-app, as: performed by}
  - {to: check-what-is-owed, as: leads to}
  - {to: case, as: changes, effect: makes it}
  - {to: tenancy, as: changes, effect: makes it}
  - {to: deposit, as: changes, effect: makes it}
  - {to: evidence, as: changes, effect: makes it}
  - {to: look-up-protection, as: leads to}
---
Describe the case.
