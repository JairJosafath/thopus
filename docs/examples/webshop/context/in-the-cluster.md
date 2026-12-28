---
kind: Setup
name: in-the-cluster
units: [storefront, catalog-api, orders-api, payments-worker]
---
What the parts run as.

| Kind | Name | Namespace |
| --- | --- | --- |
| Ingress | storefront | webshop-apps |
| Service | storefront | webshop-apps |
| Deployment | storefront | webshop-apps |
| Service | catalog-api | webshop-apps |
| Deployment | catalog-api | webshop-apps |
| StatefulSet | catalog-api-postgres | webshop-apps |
| Service | orders-api | webshop-apps |
| Deployment | orders-api | webshop-apps |
| StatefulSet | orders-api-postgres | webshop-apps |
| Deployment | payments-worker | webshop-apps |

| From | To | For |
| --- | --- | --- |
| customer | Ingress/storefront | HTTPS |
| Ingress/storefront | Service/storefront | |
| Service/storefront | Deployment/storefront | |
| Deployment/storefront | Service/catalog-api | HTTP |
| Deployment/storefront | Service/orders-api | HTTP |
| Service/catalog-api | Deployment/catalog-api | |
| Service/orders-api | Deployment/orders-api | |
| Deployment/orders-api | Service/catalog-api | HTTP |
| Deployment/catalog-api | StatefulSet/catalog-api-postgres | SQL |
| Deployment/orders-api | StatefulSet/orders-api-postgres | SQL |
| Deployment/payments-worker | Service/orders-api | HTTP |
| Deployment/payments-worker | payment-provider | HTTPS |
