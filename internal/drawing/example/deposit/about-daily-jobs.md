---
kind: Part
units: [daily-jobs]
name: about-daily-jobs
---
What runs every night.

| Detail | Says |
| --- | --- |
| description | Warns before a deadline, and deletes old cases. |
| technology | Python |
| security | encrypted in transit |

| Talks to | For | How |
| --- | --- | --- |
| case-records | Reads deadlines from, and deletes cases in | SQL |
| tenant | Warns before a deadline | SMTP |
