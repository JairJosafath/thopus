---
kind: Action
core: action
name: check-legal-texts
standing: assumed
trigger: before launch and every six months
links:
  - {to: rules-checker, as: performed by}
  - {to: legal-rule, as: changes, effect: sets property}
  - {to: tenant-knows-their-rights, as: serves}
---
Check legal texts.
