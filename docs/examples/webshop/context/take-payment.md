---
kind: Step
core: action
name: take-payment
standing: assumed
links:
  - {to: order, as: changes, effect: placed > paid}
  - {to: payment-provider, as: tells}
  - {to: sell-online, as: serves}
  - {to: payments-worker, as: performed by}
---
Asks the payment provider for the money and marks the order as paid.
