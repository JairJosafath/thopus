---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: deadline
---
The last day for something.

| Detail | Says |
| --- | --- |
| whose data | tenant |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| what_for | text |  |
| last_day | date |  |
