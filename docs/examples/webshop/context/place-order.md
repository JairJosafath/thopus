---
kind: Step
core: action
name: place-order
standing: stated
trigger: a customer presses Order
links:
  - {to: order, as: changes, effect: new > placed}
  - {to: order-line, as: changes}
  - {to: product, as: reads}
  - {to: sell-online, as: serves}
  - {to: orders-api, as: performed by}
  - {to: take-payment, as: leads to}
---
Keeps what was ordered, with the price of that moment.
