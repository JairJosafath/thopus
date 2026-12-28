---
kind: Record
core: thing
name: order-line
standing: assumed
links:
  - {to: orders-api, as: kept by}
  - {to: product, as: relates, verb: is for, affects: from}
---
One product in an order, with the price it had then.

| Detail | Says |
| --- | --- |
| whose data | customer |
| kept for | 7 years |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| order_id | uuid | to order |
| product_id | uuid | to product |
| amount | integer | |
| price_cents | integer | |
