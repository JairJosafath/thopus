---
kind: Record
core: thing
links:
  - {to: case-records, as: kept by}
  - {to: case, as: relates, verb: is the subject of, affects: to}
  - {to: deposit, as: relates, verb: has, affects: to}
name: tenancy
---
The home, and what was agreed.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| address | text |  |
| start | date |  |
| end | date? |  |
| rent | money |  |
