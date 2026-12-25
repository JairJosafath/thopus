---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: claim-pack
---
What the tenant gives the court.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| facts | text |  |
| amount | money |  |
| made_on | date |  |
