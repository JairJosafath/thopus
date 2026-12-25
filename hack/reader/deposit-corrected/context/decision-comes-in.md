---
kind: Action
core: action
name: decision-comes-in
standing: assumed
trigger: the scheme or the court decides
links:
  - {to: money-comes-back, as: leads to, when: the tenant wins}
  - {to: close-without-money, as: leads to, when: the tenant loses}
  - {to: case-app, as: performed by}
  - {to: case, as: changes, effect: sets property}
---
Decision comes in.
