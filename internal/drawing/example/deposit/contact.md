---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: contact
---
A person in the case.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| name | text |  |
| role | text |  |
| email | text? |  |
