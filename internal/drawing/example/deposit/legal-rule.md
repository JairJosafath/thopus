---
kind: Record
core: thing
origin: given
links:
  - {to: case-records, as: kept by}
  - {to: case-rule, as: relates, verb: judges, affects: to}
name: legal-rule
---
A rule from the law, with its source.

| Detail | Says |
| --- | --- |
| whose data | nobody |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| text | text |  |
| source | url |  |
| valid_from | date |  |
| days | integer? |  |
