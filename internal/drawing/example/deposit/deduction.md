---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: deduction
---
What the landlord wants to keep, and why.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| reason | text |  |
| amount | money |  |
| accepted | boolean |  |
