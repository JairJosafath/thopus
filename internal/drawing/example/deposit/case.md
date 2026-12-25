---
kind: Record
core: thing
states: [open, asked, disputed, in court, closed]
links:
  - {to: case-records, as: kept by}
  - {to: letter, as: relates, verb: sends, affects: to}
  - {to: evidence, as: relates, verb: is backed by, affects: to}
  - {to: deadline, as: relates, verb: must meet, affects: to}
  - {to: deduction, as: relates, verb: argues about, affects: to}
  - {to: contact, as: relates, verb: involves, affects: to}
  - {to: claim-pack, as: relates, verb: ends in, affects: to}
  - {to: case-rule, as: relates, verb: is judged by, affects: to}
name: case
---
One tenant who wants one deposit back.

| Detail | Says |
| --- | --- |
| whose data | tenant, landlord |
| kept for | 6 years after the case closes |

| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| tenancy_id | uuid | to tenancy |
| opened_on | date |  |
| lowest_owed | money? |  |
| highest_owed | money? |  |
| status | text |  |
| closed_on | date? |  |
