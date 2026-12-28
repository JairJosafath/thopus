---
kind: Decision
core: rule
name: todays-prices
standing: stated
about: [reorder]
ok: a mug was 8 euros in May and is 9 euros now, so the new order says 9 euros
no: the new order says 8 euros, copied from the order in May
units: [orders-api, storefront]
---
A reorder is a new order at today's prices. What is out of stock is left out,
and the page says so. The old order never changes.
