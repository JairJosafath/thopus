---
kind: Step
core: action
trigger: the landlord keeps the deposit
links:
  - {to: case-app, as: performed by}
  - {to: case, as: changes, effect: makes it}
  - {to: tenancy, as: changes, effect: makes it}
  - {to: deposit, as: changes, effect: makes it}
  - {to: evidence, as: changes, effect: makes it}
  - {to: deduction, as: changes, effect: makes it}
  - {to: contact, as: changes, effect: makes it}
  - {to: know-your-rights, as: serves}
  - {to: look-up-protection, as: leads to}
name: describe-the-case
---
The tenant tells what happened.
