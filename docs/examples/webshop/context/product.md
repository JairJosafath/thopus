---
kind: Record
core: thing
name: product
standing: stated
origin: given
links:
  - {to: catalog-api, as: kept by}
---
Something the shop sells. The shop's owner fills these in.

| Detail | Says |
| --- | --- |
| whose data | nobody |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| name | text | |
| price_cents | integer | |
| in_stock | integer | |
