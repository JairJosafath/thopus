---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: deposit
---
What the tenant paid, and who protects it.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| tenancy_id | uuid | unique, to tenancy |
| amount | money |  |
| paid_on | date |  |
| protected_on | date? |  |
| scheme | text? |  |
