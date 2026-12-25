---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: letter
---
What was asked, and the answer.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| text | text |  |
| sent_on | date? |  |
| reply_by | date? |  |
| answer | text? |  |
