# AWS: what runs in Amazon

An AWS architecture diagram shows the services in use, and the account, Region and network that they stand in.

![The deposit example as it would run on AWS](pictures/aws.svg)

## Rules

A drawing that breaks one is refused, with the rule's name.

| Rule | Asks |
| --- | --- |
| `name` | A service has the name that AWS gives it, with Amazon or AWS in front where AWS has it. |
| `label` | A name takes at most two lines. |
| `groups` | A Region is in the AWS Cloud, a VPC in a Region, a subnet in a VPC. A service stands where it runs: Amazon S3 beside the VPC, Amazon RDS in it, Amazon CloudFront in no Region. No group is empty. |
| `connected` | No service stands alone. A Unit in a cluster that uses one here has an arrow to it. |
| `login` | What calls from a cluster has an arrow to AWS Identity and Access Management, or to AWS Security Token Service, that says how it logs in. |

The rules of the page, which hold for every notation, are in [the index](README.md#rules-of-every-drawing).

## A Unit on the other side

![A function on AWS that a part in a cluster calls](pictures/aws-across.svg)

A Unit that runs in a cluster stands outside AWS and says so. [The other half](kubernetes.md#a-unit-on-the-other-side)
of the same call is in the Kubernetes drawing. [How a part logs in](../guides/aws-from-cluster.md) without a key is in the guide.

## Styling

| What | Looks like |
| --- | --- |
| Service | Its icon at the size of the package, never stretched, cropped or recoloured, in dark and without colour too, with the name under it |
| Groups | Frames in AWS's colours with the icon in the top left corner: Region dotted, Availability Zone and Auto Scaling group dashed, the others solid |
| Person | Our own figure in AWS's dark blue, or the icon of a package that you give |
| Arrow | Thin, with an open head, straight or with right angles |
| Letters | Arial, 12 |
| Legend | None: each icon and group has its name |

## Source

[AWS Architecture Icons](https://aws.amazon.com/architecture/icons/), release of 2026-07-31, with the guidelines in its PowerPoint deck.

**Licence:** CC BY-ND 2.0, which [AWS gives for its icons](https://github.com/awslabs/aws-icons-for-plantuml#license-summary):
anyone may pass them on, unchanged and with their maker named. The ones that
thopus can bring are in it, taken from
[theSVG](https://github.com/JairJosafath/thesvg), and each drawing names AWS, the
release and the licence. [The list](../../internal/drawing/aws/files/README.md)
has every file. A service that isn't in it is a plain box, and the drawing says
so. For another service or release, download the package and give its folder:

```sh
thopus-agent context draw -svg -aws-icons FOLDER aws
```

## Wrong

![A wrong example](pictures/aws-wrong.svg)

The VPC stands in no Region, "S3 bucket" isn't how AWS names the service, and neither Amazon S3 nor Amazon SES runs in a VPC.

## About the example

The deposit example runs in Kubernetes. This drawing shows the notation, not a
decision of the example. It leaves out Availability Zones, subnets and gateways,
which a drawing for who builds it would have.
