---
kind: Setup
units: [case-app, daily-jobs, case-records]
name: in-the-cluster
---
What the Units run as.

| Kind | Name | Namespace |
| --- | --- | --- |
| Ingress | deposit-back | deposit-back |
| Service | deposit-back-web | deposit-back |
| Deployment | deposit-back-app | deposit-back |
| Service | deposit-back-db | deposit-back |
| StatefulSet | deposit-back-postgres | deposit-back |
| PersistentVolumeClaim | deposit-back-data | deposit-back |
| CronJob | warn-deadlines | deposit-back |
| CronJob | delete-old-cases | deposit-back |
| Secret | deposit-back-secrets | deposit-back |

| From | To | For |
| --- | --- | --- |
| tenant | Ingress/deposit-back | HTTPS |
| Ingress/deposit-back | Service/deposit-back-web |  |
| Service/deposit-back-web | Deployment/deposit-back-app |  |
| Deployment/deposit-back-app | Service/deposit-back-db | SQL |
| Service/deposit-back-db | StatefulSet/deposit-back-postgres |  |
| StatefulSet/deposit-back-postgres | PersistentVolumeClaim/deposit-back-data | stores |
| CronJob/warn-deadlines | Service/deposit-back-db | SQL |
| CronJob/delete-old-cases | Service/deposit-back-db | SQL |
| Deployment/deposit-back-app | Secret/deposit-back-secrets | reads |
| StatefulSet/deposit-back-postgres | Secret/deposit-back-secrets | reads |
| CronJob/warn-deadlines | Secret/deposit-back-secrets | reads |
| CronJob/delete-old-cases | Secret/deposit-back-secrets | reads |
| Deployment/deposit-back-app | landlord | SMTP |
| CronJob/warn-deadlines | tenant | SMTP |
