# The context of Unit storefront

Problem webshop's context files that name this Unit, then what they link to one step away. The operator writes this file from the Problem's context/ each round; don't edit it.

## context/cart.md

---
kind: Concept
name: cart
links:
  - {to: stock, as: reserves}
  - {to: orders-api, as: built-by}
units: [orders-api, storefront]
---
A customer's cart holds items until checkout; it reserves stock.

## context/empty.md

---
kind: Actor
name: empty
units: [storefront]
links: [{to: storefront}, {to: cart, as: a  few words}]
---

# Linked one step away

## context/stock.md

---
kind: Flibbertigibbet
name: stock
links: [{to: warehouse, as: kept-in}]
---
Stock is counted nightly.
