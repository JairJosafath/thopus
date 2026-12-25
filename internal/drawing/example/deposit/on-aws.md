---
kind: Setup
units: [case-app, daily-jobs, case-records]
name: on-aws
---
The deposit example runs in Kubernetes. This is how it could run on AWS, to
show that notation.

| AWS group | ID | Name | In |
| --- | --- | --- | --- |
| AWS Cloud | cloud |  |  |
| Region | region | eu-west-2 | cloud |
| Virtual private cloud (VPC) | vpc |  | region |

| AWS service | ID | Name | In |
| --- | --- | --- | --- |
| Application Load Balancer | lb |  | vpc |
| Amazon ECS | app | Case app | vpc |
| Amazon ECS | jobs | Daily jobs | vpc |
| Amazon RDS | db | Case records | vpc |
| Amazon SES | mail | Letters and warnings | region |
| Amazon EventBridge | timer | Every night | region |

| From | To | For |
| --- | --- | --- |
| tenant | lb | HTTPS |
| lb | app |  |
| app | db | SQL |
| app | mail | letter |
| mail | landlord | letter |
| mail | tenant | warning |
| timer | jobs | starts |
| jobs | db | SQL |
| jobs | mail | warning |
