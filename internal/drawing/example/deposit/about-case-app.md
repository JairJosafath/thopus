---
kind: Part
units: [case-app]
name: about-case-app
---
The pages that the tenant and the lawyer use.

| Detail | Says |
| --- | --- |
| description | Keeps the case, works out what is owed and writes the letter. |
| technology | Python and Django |
| shape | web |
| security | only the tenant opens a case; encrypted in transit |

| Used by | For | How |
| --- | --- | --- |
| tenant | Describes the case and records replies in | HTTPS |
| housing-lawyer | Corrects the legal texts in | HTTPS |

| Talks to | For | How |
| --- | --- | --- |
| case-records | Reads and writes cases in | SQL |
| landlord | Sends the letter to | SMTP |
| deposit-scheme | Prepares the dispute for | PDF |
| county-court | Makes the claim pack for | PDF |
