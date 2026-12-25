# Kubernetes: what runs

The drawing shows the objects in a cluster, with the icons of the Kubernetes community, and which one leads to which.

![The deposit example in Kubernetes](pictures/kubernetes.svg)

## Rules

A drawing that breaks one is refused, with the rule's name.

| Rule | Asks |
| --- | --- |
| `name` | Each object has a name that a cluster accepts, and that no other of its kind has. |
| `symbols` | Only kinds that have an icon here. |
| `namespace` | An object stands in its namespace; a Node or PersistentVolume in none. |
| `direction` | An Ingress leads to a Service, a Service to what runs, and nothing leads on from a Secret or ConfigMap. From outside a request comes in through an Ingress or a Service. |
| `connected` | No object stands alone. A Unit that uses one on AWS has an arrow to it. |
| `login` | What calls a Unit on AWS has an arrow to the ServiceAccount that it logs in as. |

The rules of the page, which hold for every notation, are in [the index](README.md#rules-of-every-drawing).

## A Unit on the other side

![A CronJob in a cluster that calls a function on AWS](pictures/kubernetes-across.svg)

A Unit that runs on AWS stands outside the cluster and says so. [The other half](aws.md#a-unit-on-the-other-side)
of the same call is in the AWS drawing.

## Styling

| What | Looks like |
| --- | --- |
| Object | Its icon, with its name and kind under it |
| Cluster | A blue rounded frame with the Kubernetes logo |
| Namespace | A dashed blue frame with its icon |
| Arrow | Solid, filled head, the way the request or the reference goes |
| Legend | None: each icon has its kind in words |

## Source

[Kubernetes Icons Set](https://github.com/kubernetes/community/tree/master/icons), as downloaded on 2026-12-25; it has no version number.

The set says what the icons are and gives an example; it has no rules for a drawing. The rules here come from what a cluster accepts. **Licence:** Apache-2.0 or CC BY 4.0, as you choose. Both allow our use when the maker is named, so the files are in `internal/drawing/kubernetes/files`, unchanged, and each drawing names them. The Kubernetes logo is a trademark of the Linux Foundation; it stands only beside the word.

## Wrong

![A wrong example](pictures/kubernetes-wrong.svg)

The Ingress skips the Service, the Secret seems to use the app, and a cluster refuses the name `Case_App`.
