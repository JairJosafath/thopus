# Deploy to AWS

thopus ships each release of an AWS app to your account as CloudFormation stacks, in
the account and region you name.

![What lands in your account. thopus takes a release and runs it as CloudFormation stacks in AWS. For a function app, the stacks hold an API Gateway in front of a Lambda function and a DynamoDB table. You delete the stacks.](../drawings/into-aws.svg)

Deploys to AWS are [Tested against fakes](../reference/status.md): start with a
development account. **thopus never deletes a stack**, so it costs money until you do.

## What you need

| You need | For |
| --- | --- |
| An installed factory with project `webshop` | every app |
| An AWS account per tier, someone who may make roles there, and the CDK CLI | every app |
| A certificate in the region you deploy to, and its domain | a service |

## The apps that can go

A part ships to AWS only when it was made on one of these Frameworks, with the Standard
`aws-standard` and the Deployment `gitea-release`. It can't move there later.

| Framework | What it builds |
| --- | --- |
| `aws-lambda-ts`, `-go`, `-py` | an HTTP API with a DynamoDB table |
| `aws-fargate-ts`, `aws-ec2-ts` | a service behind a load balancer |
| `aws-static-site-ts` | a site on S3 behind CloudFront |
| `aws-queue-ts`, `aws-event-ts`, `aws-schedule-ts` | workers and jobs |

On Gitea, `aws-fargate-ts` waits until you [register an image
runner](../operate/gitea.md#build-container-images).

## 1. Prepare the account

```bash
cdk bootstrap aws://123456789012/eu-west-1 \
  --cloudformation-execution-policies arn:aws:iam::123456789012:policy/YOUR-POLICY
```

`YOUR-POLICY` allows what your stacks create. **Without it, stacks get administrator
access.** A static site needs `us-east-1`.

## 2. Make the key

An IAM user for thopus may only take the bootstrap's roles and read the stacks:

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
kubectl -n webshop create secret generic prod-aws \
  --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
unset KEY_ID KEY
```

## 3. Deploy to AWS

```yaml {filename="aws.yaml",hl_lines=["6-8"]}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: aws-prod, namespace: webshop}
spec:
  cloudFormation:
    region: eu-west-1
    account: "123456789012"
  credentialsSecretRef: {name: prod-aws}
  tier: production
```

```bash
kubectl apply -f aws.yaml
kubectl -n webshop patch unit orders-api --type merge \
  -p '{"spec":{"deploy":[{"target":"aws-prod"}]}}'
```

**Then:** each release waits for your yes, then becomes stacks in that account. A key of
another account is refused. **What overrules it:** `approval: None` on the target.
Production stacks are protected from deletion. Certificates and `AlertEmail` go in the
target's `spec.parameters`.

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
kubectl patch unit orders-api -n webshop --type merge --patch-file operations.yaml
```

Leave `backups.copyToRegion` out: thopus ships only to the target's region, so the
production deploy fails.

## See that it worked

`kubectl -n webshop get unit orders-api -o jsonpath='{.status.deploys}'` shows the
phase and the address. Before you trust it, check that the newest change set is thopus's:

```bash
aws cloudformation list-change-sets --stack-name orders-api
```

A development stack's name ends in `-development`.

## Delete what it made

Take the entry out of `spec.deploy`, turn off termination protection, then
`aws cloudformation delete-stack`. What holds your data stays until you delete it too.

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `PrerequisiteMissing` | The message names it: the bootstrap, or a parameter. |
| `CredentialRefused` | Check the key, its policy and the account. |
| `RolledBack`, `StackFailed` | Read the message, repair, release again. A first deploy that failed must be deleted first. |
