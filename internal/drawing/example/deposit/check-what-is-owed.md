---
kind: Step
core: action
links:
  - {to: case-app, as: performed by}
  - {to: deposit, as: reads}
  - {to: tenancy, as: reads}
  - {to: deduction, as: reads}
  - {to: legal-rule, as: reads}
  - {to: case, as: changes, effect: says what is owed}
  - {to: case-rule, as: changes, effect: makes it}
  - {to: deadline, as: changes, effect: makes it}
  - {to: know-your-rights, as: serves}
  - {to: write-the-letter, as: leads to, when: "yes"}
  - {to: nothing-is-owed, as: leads to, when: "no"}
name: check-what-is-owed
---
Compares the deposit, the deductions and the legal rules.

| Detail | Says |
| --- | --- |
| question | Is something owed? |
