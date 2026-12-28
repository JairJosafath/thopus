---
kind: Decision
core: rule
name: show-the-total-first
standing: assumed
about: [reorder]
because: [total-before-ordering]
ok: the first click shows the new total, and the second one places the order
no: the first click places the order, and the total comes by email
units: [orders-api, storefront]
---
The two clicks of a reorder are "Order again" and "Confirm". The page between
them shows what it costs in all.
