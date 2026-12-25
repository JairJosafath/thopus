---
kind: Setup
units: [price-function]
name: on-aws
---
What the price function runs as. Its address takes signed requests only.

| AWS group | ID | Name | In |
| --- | --- | --- | --- |
| AWS Cloud | cloud |  |  |
| Region | region | eu-west-2 | cloud |

| AWS service | ID | Name | In |
| --- | --- | --- | --- |
| AWS Identity and Access Management | iam |  | cloud |
| Amazon API Gateway | api |  | region |
| AWS Lambda | function | Price function | region |

| From | To | For |
| --- | --- | --- |
| price-watcher | iam | cluster token for a role |
| price-watcher | api | signed HTTPS |
| api | function |  |
