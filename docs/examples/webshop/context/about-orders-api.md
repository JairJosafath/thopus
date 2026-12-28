---
kind: Part
name: about-orders-api
units: [orders-api]
---
| Detail | Says |
| --- | --- |
| description | Takes orders and keeps them. |
| technology | FastAPI and PostgreSQL |

| Used by | For | How |
| --- | --- | --- |
| customer | Orders and reorders through | HTTPS |

| Talks to | For | How |
| --- | --- | --- |
| catalog-api | Asks today's price of | HTTPS |
| customer | Shows the new total to | HTTPS |
