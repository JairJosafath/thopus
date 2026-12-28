---
kind: Record
core: thing
name: order
standing: stated
states: [new, placed, paid]
links:
  - {to: orders-api, as: kept by}
  - {to: order-line, as: relates, verb: has, affects: to}
---
What one customer bought in one go.

| Detail | Says |
| --- | --- |
| whose data | customer |
| kept for | 7 years |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| customer_email | text | |
| state | text | |
| placed_at | timestamp | |
