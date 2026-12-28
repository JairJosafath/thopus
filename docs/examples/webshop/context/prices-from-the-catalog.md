---
kind: Agreement
core: rule
name: prices-from-the-catalog
standing: assumed
about: [orders-api/uses/catalog-api, storefront/uses/catalog-api]
ok: "GET /products/mug answers price_cents 900 and in_stock 12"
no: "GET /products/mug answers price 9.00, and nobody knows in which currency"
---
A price is a whole number of euro cents.
