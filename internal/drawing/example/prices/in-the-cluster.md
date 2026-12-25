---
kind: Setup
units: [price-watcher]
name: in-the-cluster
---
What the price watcher runs as. No key is kept: it logs in to AWS with the
token of its ServiceAccount.

| Kind | Name | Namespace |
| --- | --- | --- |
| CronJob | price-watcher | price-watch |
| ServiceAccount | price-watcher | price-watch |

| From | To | For |
| --- | --- | --- |
| CronJob/price-watcher | ServiceAccount/price-watcher | logs in to AWS as |
| CronJob/price-watcher | price-function | signed HTTPS |
