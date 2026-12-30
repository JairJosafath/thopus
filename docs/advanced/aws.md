# Deploy to AWS, by hand

For people who know Kubernetes, at your own risk. [Deploy to AWS](../guides/aws.md) prepares the account and adds the environment in the
UI. These are the steps without a form, and the same environment from a file.

## The environment from a file

Store [the key](../guides/aws.md#2-make-the-key), then make the target:

```bash
printf 'Access key ID: '; read -r KEY_ID
printf 'Secret access key: '; read -rs KEY; echo
kubectl -n webshop create secret generic dev-aws \
  --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
unset KEY_ID KEY
```

A temporary credential also needs the key `sessionToken`.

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

## Make the app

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

## Ship to production after development

With a second target `aws-prod`, `tier: production` and a key of its own:

```bash
kubectl -n webshop patch unit receipts --type json \
  -p '[{"op":"add","path":"/spec/deploy/-","value":{"target":"aws-prod","after":"aws-dev"}}]'
```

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

1. Bootstrap it, as in [step 1](../guides/aws.md#1-prepare-the-account), with
   `aws://123456789012/eu-central-1`. thopus never does this for a second region.
2. Let the key work there: in the policy of [step 2](../guides/aws.md#2-make-the-key), make two lists.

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

## Delete what it made

Take the entry out of the part's `spec.deploy`, then run `aws cloudformation delete-stack`. A production stack needs its
termination protection turned off first. [What stays](../guides/aws.md#delete-what-it-made).
