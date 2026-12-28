---
kind: Step
core: action
name: set-a-price
standing: stated
trigger: the owner changes a price
links:
  - {to: product, as: changes}
  - {to: sell-online, as: serves}
  - {to: catalog-api, as: performed by}
---
The new price counts from that moment, and never for an order that exists.
