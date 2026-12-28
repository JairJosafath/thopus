---
kind: Part
name: about-payments-worker
units: [payments-worker]
---
| Detail | Says |
| --- | --- |
| description | Gets each placed order paid. |
| technology | Python |

| Talks to | For | How |
| --- | --- | --- |
| orders-api | Marks an order as paid in | HTTPS |
| payment-provider | Asks for the money at | HTTPS |
