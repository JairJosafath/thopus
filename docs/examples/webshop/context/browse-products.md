---
kind: Step
core: action
name: browse-products
standing: stated
trigger: a customer opens the shop
links:
  - {to: product, as: reads}
  - {to: customer, as: tells}
  - {to: sell-online, as: serves}
  - {to: storefront, as: performed by}
---
Shows what is for sale, with its price and whether it is in stock.
