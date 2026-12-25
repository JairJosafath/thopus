---
kind: Action
core: action
name: check-what-is-owed
standing: assumed
links:
  - {to: tenant-knows-their-rights, as: serves}
  - {to: rules-checker, as: performed by}
  - {to: write-the-letter, as: leads to, when: something is owed}
  - {to: deposit, as: reads}
  - {to: legal-rule, as: reads}
  - {to: deadline, as: changes, effect: makes it}
  - {to: deduction, as: reads}
  - {to: case, as: changes, effect: sets property}
  - {to: tenancy, as: reads}
---
Check what is owed.
