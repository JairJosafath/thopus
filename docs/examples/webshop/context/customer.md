---
kind: Customer
core: actor
name: customer
standing: stated
links:
  - {to: sell-online, as: wants}
  - {to: reorder-fast, as: wants}
  - {to: browse-products, as: does}
  - {to: place-order, as: does}
  - {to: reorder, as: does}
---
Buys home goods, and comes back for more.

| Detail | Says |
| --- | --- |
| type | person |
