---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: evidence
---
Photos, receipts and messages.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| kind | text |  |
| file | bytes |  |
| taken_on | date |  |
