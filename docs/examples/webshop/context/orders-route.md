---
kind: Choice
core: rule
name: orders-route
decides: [route orders-api]
picks: kubernetes
over: ["aws: it needs an account, and nobody said there is one"]
assumes: [how-many-customers]
units: [orders-api]
---
The orders run in the cluster, beside their database.
