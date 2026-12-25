---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
name: case-rule
---
Which legal rule was used on which case.

| Detail | Says |
| --- | --- |
| whose data | nobody |

| Field | Type | Key |
| --- | --- | --- |
| case_id | uuid | primary, to case |
| rule_id | uuid | primary, to legal-rule |
