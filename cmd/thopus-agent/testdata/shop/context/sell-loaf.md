---
kind: Step
core: action
name: sell-loaf
scope: shop
links:
  - {to: till, as: performed by}
  - {to: sold, as: serves}
  - {to: loaf, as: changes, when: the till is open}
---
