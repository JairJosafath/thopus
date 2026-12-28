---
kind: Step
core: action
name: reorder
standing: stated
trigger: a customer presses Order again on a past order
links:
  - {to: order, as: reads}
  - {to: product, as: reads}
  - {to: customer, as: tells}
  - {to: reorder-fast, as: serves}
  - {to: orders-api, as: performed by}
  - {to: place-order, as: leads to, when: the customer confirms the new total}
---
Fills a new order with the lines of a past one, and shows what it costs now.
