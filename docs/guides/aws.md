# Deploy to AWS

thopus ships each release of an AWS app to your account as CloudFormation stacks.

![The way to AWS. You prepare the account, make a key, add a development target and make the app, once. From then on each release ships to development by itself. Once you have added production, it waits there for your approval, and then ships to production.](../drawings/aws-road.svg)

Deploys to AWS are [Tested against fakes](../reference/status.md): start with a
development account. **thopus never deletes a stack**, so it costs money until you do.

## What you need

| You need | For |
| --- | --- |
| An installed factory with project `webshop` | every app |
| An AWS account per tier, someone who may make roles there, and the CDK and AWS CLIs | every app |
| A certificate in the region you deploy to, its domain and access to its DNS | a service |

## The apps that can go

A part ships to AWS only when it was made on one of these Frameworks, with the Standard
`aws-standard` and the Deployment `gitea-release`. It can't move there later.

![What each kind of app becomes in AWS. A function (aws-lambda-ts, aws-lambda-go, aws- lambda-py) is an API Gateway, Lambda and DynamoDB. A site (aws-static-site-ts) is CloudFront and S3. A service is a load balancer, DynamoDB, and Fargate (aws-fargate- ts) or EC2 (aws-ec2-ts). A queue worker (aws-queue-ts) is SQS, Lambda and DynamoDB. An event worker (aws-event-ts) or a scheduled job (aws-schedule-ts) is EventBridge, Lambda and DynamoDB.](../drawings/aws-apps.svg)

| Framework | Who reaches it |
| --- | --- |
| `aws-fargate-ts` | the internet, over HTTPS, with Cognito sign-in |
| `aws-ec2-ts` | the same, but only from its own network |

On Gitea, `aws-fargate-ts` waits until you [register an image
runner](../operate/gitea.md#build-container-images).

Some need values in the target's `spec.parameters`, which aren't secret:

| Parameter | For | Value |
| --- | --- | --- |
| `CertificateArn` | a service: required | the certificate's ARN, in the target's region |
| `DomainName` and `CertificateArn` | a site: optional, only together | its domain, and a certificate in `us-east-1` |
| `AlertEmail` | all | who gets the alarms |

## 1. Prepare the account

![Who may do what in your account. thopus reads the key from a Secret. The key may only take the roles of the bootstrap and read the stacks. With those roles thopus hands the release to CloudFormation, which makes the stacks with your policy. If the bootstrap has no policy of yours, CloudFormation works with administrator access.](../drawings/aws-keys.svg)

```bash
cdk bootstrap aws://123456789012/eu-west-1 \
  --cloudformation-execution-policies arn:aws:iam::123456789012:policy/YOUR-POLICY
```

`YOUR-POLICY` allows what your stacks create. **Without it, stacks get administrator
access.** Do this step before you give thopus a key: if the bootstrap is missing and the
key may make it, thopus makes it with administrator access. A static site needs
`us-east-1`.

## 2. Make the key

Give an IAM user for thopus this policy, and no more:

```json
{"Version": "2012-10-17", "Statement": [
  {"Effect": "Allow", "Action": "sts:AssumeRole",
   "Resource": "arn:aws:iam::123456789012:role/cdk-hnb659fds-*-role-123456789012-eu-west-1"},
  {"Effect": "Allow", "Resource": "*",
   "Action": ["cloudformation:DescribeStacks", "cloudformation:DescribeStackEvents"]},
  {"Effect": "Allow", "Action": "ssm:GetParameter",
   "Resource": "arn:aws:ssm:eu-west-1:123456789012:parameter/cdk-bootstrap/*"}
]}
```

```bash
printf 'Access key ID: '; read -r KEY_ID
printf 'Secret access key: '; read -rs KEY; echo
kubectl -n webshop create secret generic dev-aws \
  --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
unset KEY_ID KEY
```

A temporary credential also needs the key `sessionToken`.

## 3. Add a development target

```yaml {filename="aws.yaml",hl_lines=["6-8"]}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: aws-dev, namespace: webshop}
spec:
  cloudFormation:
    region: eu-west-1
    account: "123456789012"
  credentialsSecretRef: {name: dev-aws}
  tier: development
```

```bash
kubectl apply -f aws.yaml
kubectl -n webshop get deploytarget aws-dev
```

`READY` is `True` once AWS takes the key. `CredentialRefused` means that it doesn't, or
that the key is of another account.

## 4. Make the app

`receipts` is a small HTTP API, with a Crew that tags releases:

```yaml {filename="receipts.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: receipts, namespace: webshop}
spec:
  description: Keeps the receipt of each order.
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: receipts, namespace: webshop}
spec:
  problemRef: {name: receipts}
  type: function
  gitProviderRef: {name: gitea}
  frameworkRef: {name: aws-lambda-ts}
  standardRef: {name: aws-standard}
  deploymentRef: {name: gitea-release}
  deploy:
    - target: aws-dev
---
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: receipts, namespace: webshop}
spec:
  unitRef: {name: receipts}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  tagReleases: true
```

```bash
kubectl apply -f receipts.yaml
```

**Then:** file its issues in a [milestone](../concepts/releases.md#a-release-is-a-milestone)
named `v0.1.0` with a due date. Once they are done, the Crew tags the release. Without a
milestone nothing ships.

## 5. Add production

Give the production account its own bootstrap, a key in a Secret `prod-aws`, and a
target `aws-prod` with `tier: production`. Then ship there after development:

```bash
kubectl -n webshop patch unit receipts --type json \
  -p '[{"op":"add","path":"/spec/deploy/-","value":{"target":"aws-prod","after":"aws-dev"}}]'
```

**What overrules your yes:** `approval: None` on the target. thopus looks after the stacks and nothing else: turn on CloudTrail, GuardDuty,
Security Hub, AWS Config and a budget yourself.

## Say what the app promises

You say how much data you may lose and how fast it is back. thopus writes the rest into
the app, by pull request.

```yaml {filename="operations.yaml"}
spec:
  operations:
    backups: {retentionDays: 90}
    recovery: {rpo: 15m, rto: 4h}
    alerts: {email: ops@webshop.example}
```

```sh
kubectl patch unit receipts -n webshop --type merge --patch-file operations.yaml
```

### Copy the backups to a second region

Add `copyToRegion: eu-central-1` to `backups`, after its owner prepares that region:

1. Bootstrap it, as in [step 1](#1-prepare-the-account), with
   `aws://123456789012/eu-central-1`. thopus never does this for a second region.
2. Let the key work there: in the policy of [step 2](#2-make-the-key), make two lists.

```json
"Resource": ["arn:aws:iam::123456789012:role/cdk-hnb659fds-*-role-123456789012-eu-west-1",
             "arn:aws:iam::123456789012:role/cdk-hnb659fds-*-role-123456789012-eu-central-1"]
"Resource": ["arn:aws:ssm:eu-west-1:123456789012:parameter/cdk-bootstrap/*",
             "arn:aws:ssm:eu-central-1:123456789012:parameter/cdk-bootstrap/*"]
```

**Then:** the next release to production first makes the stack `receipts-backup-copy` in
`eu-central-1`, which holds the copies, then updates `receipts`. Your one approval covers both.
Without the bootstrap neither starts, and the deploy says `PrerequisiteMissing`. If you take the
setting out, the stack and its copies stay until you delete them.

## See that it worked

`kubectl -n webshop get unit receipts -o jsonpath='{.status.deploys}'` shows the phase
and the address:

| App | The address |
| --- | --- |
| Function | takes only requests signed with AWS credentials |
| Service | the load balancer: point your domain's DNS record at it. `/health` needs no sign-in |
| Site | the site itself |

Before you trust it, check that the newest change set is thopus's: its name starts with
`thopus-`.

```bash
aws cloudformation list-change-sets --stack-name receipts-development
```

The production stack is named `receipts`.

## Delete what it made

**Deleting a development stack deletes its data too. In production, what holds your data
stays, and costs money, until you delete it.** `docs/runbook-resources.md` in the app's
repository lists what each stack keeps. Take the entry out of `spec.deploy`, then run `aws cloudformation delete-stack`. A
production stack needs its termination protection turned off first.

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `Incompatible` | The part wasn't made for AWS. |
| `PrerequisiteMissing` | The message names it: a region's bootstrap, a region the app doesn't name, or a parameter. thopus tries again. |
| `CredentialRefused` | Check the key, its policy and the account. |
| `ArtifactMissing` | The release has no file to deploy. Look at its tag's CI run. |
| `RolledBack`, `RollbackFailed`, `StackFailed` | Repair and release again. A failed first stack must be deleted first. |
| `StackDeleted` | Release again once it is gone, or remove the entry. |
