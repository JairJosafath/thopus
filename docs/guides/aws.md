# Deploy to AWS

Have thopus ship an app's releases to your AWS account. The app is built on an
AWS Framework, a template whose code brings its own infrastructure, written with
the AWS CDK. For each release thopus runs that infrastructure as CloudFormation
stacks, in the account and region you name.

> **Status:** tested against a fake AWS, not yet against a real account.
> [What the levels mean](../reference/status.md)

So start with a development account, and check the first deploy
[by hand](#check-the-first-deploy-by-hand).

## What you need

- **thopus, installed,** with a project (`webshop` here) and the agents'
  token: [Install with Helm](../getting-started.md).
- **An AWS account,** and someone who may create roles in it. Use an account
  per tier: one for development, another for production.
- **The AWS CLI,** and the CDK CLI if you bootstrap the account yourself.
- **For a service: a certificate** in AWS Certificate Manager for the app's
  domain, in the region you deploy to, and access to that domain's DNS.

What runs in the account costs money, from the first deploy until you delete
the stacks. thopus never deletes a stack: [you do](#delete-what-it-made).

## 1. Pick a Framework

An app can ship to AWS only on one of these, which the install brings
([every template](../templates.md)).

| Framework | Type | What it builds |
| --- | --- | --- |
| `aws-lambda-ts`, `aws-lambda-go`, `aws-lambda-py` | `function` | an HTTP API on Lambda with a DynamoDB table; each request is signed with AWS credentials |
| `aws-fargate-ts` | `service` | a Node service behind an HTTPS load balancer on the internet; users sign in with Cognito |
| `aws-ec2-ts` | `service` | the same on EC2, behind a load balancer that only its own network reaches |
| `aws-static-site-ts` | `static-site` | a site on S3 behind CloudFront |
| `aws-queue-ts`, `aws-event-ts` | `worker` | a consumer of an SQS queue, or of EventBridge events, on Lambda |
| `aws-schedule-ts` | `job` | a function that runs on a schedule |

> [!IMPORTANT]
> For `aws-fargate-ts` on the Gitea that thopus installs, the job that builds a
> release's image waits until you register a CI runner with the label `image` for
> the project's organization in Gitea. A project gets none by itself.

Each goes with the Standard `aws-standard` and the Deployment `gitea-release`,
and with no Compute. An app on another Framework can't be moved there: it is
scaffolded once.

## 2. Prepare the account

CDK needs a set of roles and a bucket in each account and region, which it
calls the *bootstrap*. Make it yourself, so that you decide what a stack may
do:

```bash
cdk bootstrap aws://123456789012/eu-west-1 \
  --cloudformation-execution-policies arn:aws:iam::123456789012:policy/YOUR-POLICY
```

`YOUR-POLICY` is an IAM policy of yours that allows what your apps' stacks
create. Without the option, the stacks get administrator access.

If the bootstrap is missing and the credential you give thopus may create it, the
operator does so, with administrator access for the stacks. With the credential of
the next step it can't, and the app's status says which command to run.

For `aws-static-site-ts`, use the region `us-east-1`, which CloudFront needs.

## 3. Make the credential

Make an IAM user for thopus with only this policy. Put your account and
region in place of `123456789012` and `eu-west-1`:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "AssumeTheBootstrapRoles",
      "Effect": "Allow",
      "Action": "sts:AssumeRole",
      "Resource": "arn:aws:iam::123456789012:role/cdk-hnb659fds-*-role-123456789012-eu-west-1"
    },
    {
      "Sid": "ReadTheStacks",
      "Effect": "Allow",
      "Action": ["cloudformation:DescribeStacks", "cloudformation:DescribeStackEvents"],
      "Resource": "*"
    },
    {
      "Sid": "ReadTheBootstrapVersion",
      "Effect": "Allow",
      "Action": "ssm:GetParameter",
      "Resource": "arn:aws:ssm:eu-west-1:123456789012:parameter/cdk-bootstrap/*"
    }
  ]
}
```

Make an access key for the user, and put it in a Secret. Only the operator
reads it; no agent does.

```bash
printf 'Access key ID: '; read -r KEY_ID
printf 'Secret access key: '; read -rs KEY; echo
kubectl -n webshop create secret generic dev-aws \
  --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
unset KEY_ID KEY
```

A temporary credential also needs the key `sessionToken`, and stops working
when it expires.

## 4. Add the target

Every field is in the reference:
[DeployTarget](../../config/crd/bases/factory.thopus.io_deploytargets.yaml#spec-cloudformation).

```yaml {filename="aws-dev.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata:
  name: aws-dev
  namespace: webshop
spec:
  cloudFormation:
    region: eu-west-1
    account: "123456789012"
  credentialsSecretRef:
    name: dev-aws
  tier: development
```

`account` is a guard: a key of any other account is refused. Apply it:

```bash
kubectl apply -f aws-dev.yaml
kubectl -n webshop get deploytarget aws-dev
```

`READY` is True once AWS takes the key. `CredentialRefused` means that it
doesn't, or that the key is of another account.

A template's parameters go in the target's `spec.parameters`, for every app
that ships there. They aren't secret:

| Parameter | For | Value |
| --- | --- | --- |
| `CertificateArn` | `aws-ec2-ts`, `aws-fargate-ts`: required | the certificate's ARN, in the target's region |
| `DomainName`, `CertificateArn` | `aws-static-site-ts`: optional, together | the site's domain, and its certificate's ARN in `us-east-1` |
| `AlertEmail` | all | who gets the app's alarms |

Two services with different certificates each need a target of their own.

## 5. Build an app that ships there

This app is a small HTTP API on Lambda. Its Problem says what the software is for,
its Unit is the app, and its Crew is the team of agents. The Unit names the target
in `deploy`:

```yaml {filename="stock.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: stock
  namespace: webshop
spec:
  displayName: Stock
  description: Says how many of each product are left.
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: stock-api
  namespace: webshop
spec:
  problemRef:
    name: stock
  displayName: Stock API
  description: An HTTP API that keeps the stock of each product.
  type: function
  gitProviderRef:
    name: gitea
  frameworkRef:
    name: aws-lambda-ts
  standardRef:
    name: aws-standard
  deploymentRef:
    name: gitea-release
  deploy:
    - target: aws-dev
---
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: stock-api
  namespace: webshop
spec:
  unitRef:
    name: stock-api
  implementer:
    name: implementer
  reviewer:
    name: reviewer
  tagReleases: true
```

Apply it with `kubectl apply -f stock.yaml`. Then [file
issues](../getting-started/first-app.md#4-the-first-issue) and release as for any
app. With `tagReleases`, the Crew tags a version when the [issues of its
milestone](../concepts/releases.md#a-release-is-a-milestone) are done.

For each release, the operator uploads the app's files, makes a change set for
each stack and runs it. The stack is named after the Unit, with
`-development` at the end in the development tier.

## See that it worked

```bash
kubectl -n webshop get unit stock-api -o jsonpath='{range .status.deploys[*]}{.target} {.phase} {.version} {.url} {.reason} {.message}{"\n"}{end}'
```

The entry's `phase` goes from `Deploying` to `Deployed`. Its `url` comes from
the stack's output `EntryPoint`:

- **A function:** the API's address. A plain request is refused, because the
  API takes only requests signed with AWS credentials
  ([step 3 below](#check-the-first-deploy-by-hand)).
- **A service:** the load balancer's name. Make a DNS record that points your
  domain at it, then use the domain, which the certificate is for. `/health`
  answers without a sign-in.
- **A site:** its address. With a domain of your own, point the domain at it.
- **A worker or a job:** no address to open. It names the queue, the rule or
  the schedule.

### Check the first deploy by hand

Check these three with your own access to the account:

1. The bootstrap role trusts the account your key is in. Read
   `AssumeRolePolicyDocument` in the output:

   ```bash
   aws iam get-role --role-name cdk-hnb659fds-deploy-role-123456789012-eu-west-1
   ```

2. The newest change set is from thopus; its name starts with `thopus-`:

   ```bash
   aws cloudformation list-change-sets --stack-name stock-api-development
   ```

3. The app answers. This asks the API of `stock-api`, with a key of yours that
   may call `execute-api:Invoke` (the key you gave thopus may not):

   ```bash
   curl --aws-sigv4 "aws:amz:eu-west-1:execute-api" --user "$KEY_ID:$KEY" "$URL"
   ```

   The `README.md` of the app's repository says which paths it has.

## Go to production

1. Prepare the production account as in steps 2 and 3, with a key of its own
   in a Secret `prod-aws`.
2. Add a target `aws-prod` with that account, that Secret and
   `tier: production`.
3. Ship there after development:

   ```bash
   kubectl -n webshop patch unit stock-api --type json \
     -p '[{"op":"add","path":"/spec/deploy/-","value":{"target":"aws-prod","after":"aws-dev"}}]'
   ```

A production target waits for a person at every version. [Approve a
version](../getting-started/deploys.md#approve-a-version) shows the ways to answer.

thopus looks after the app's stacks and nothing else in the account. For
production, turn on CloudTrail, GuardDuty, Security Hub, AWS Config and a budget
with an alert yourself. In CloudTrail, the sessions of thopus are named
`thopus-<namespace>-<target>`.

### Say what the app promises

The Unit's `spec.operations` sets its backups, its recovery goals and who its
alarms tell. All nine AWS Frameworks read it:

```yaml
spec:
  operations:
    backups:
      retentionDays: 90
    recovery:
      rpo: 15m
      rto: 4h
    alerts:
      email: ops@webshop.example
```

| Field | What it says | When you leave it out |
| --- | --- | --- |
| `backups.retentionDays` | Days that daily backups are kept in production, 0 to 3650. `0` keeps point-in-time recovery only. | 35 |
| `backups.copyToRegion` | A second region that the backups are copied to | No copy |
| `recovery.rpo` | How much data a recovery may lose, such as `15m`, `4h` or `1d` | `1h` |
| `recovery.rto` | How long a recovery may take | `4h` |
| `alerts.email` | Who the alarms tell. The target's parameter `AlertEmail` wins over it. | Nobody |

> [!WARNING]
> Leave `copyToRegion` out for now. thopus ships only to the target's own region,
> and an app that copies its backups has a stack in the second one, so its deploy
> to production fails.

You can change the block later. The operator then opens a pull request that
rewrites `infra/operations.ts`, and merges it when CI passes. The Unit's condition
`OperationsApplied` follows it:

| Reason | What it means |
| --- | --- |
| `Updating`, `UpdateMerged` | The pull request is open, or merged. |
| `ChecksFailed` | Its CI failed. Run CI again, and it merges once that passes. |
| `ChangedAfterScaffold`, `AdoptedRepository` | The operator can't rewrite the file: the repository has none, or it was yours before thopus. File an issue that changes it. |
| `NotReadByFramework` | The Framework isn't one of the nine, so the block does nothing. |

## Delete what it made

thopus leaves the stacks alone when you remove a target, an app or the whole
install. First take the entry out of `spec.deploy`, so that no new version ships.
Then delete the stack. This also deletes the data of a development app:

```bash
aws cloudformation delete-stack --stack-name stock-api-development --region eu-west-1
```

A production stack is protected: turn its termination protection off first. What
holds its data stays after it, and goes on costing money until you delete that too.
`docs/runbook-resources.md` in the app's repository lists what each stack keeps.

## When it doesn't work

The entry's `reason` and `message` say why a deploy failed:

| Reason | What to do |
| --- | --- |
| `Incompatible` | The Framework isn't an AWS one, or the Deployment isn't `gitea-release`. |
| `CredentialRefused` | AWS refused the key. Check the policy of step 3, and the account. |
| `PrerequisiteMissing` | The message says what: the bootstrap is missing or too old (step 2), or a parameter such as `CertificateArn` isn't set (step 4). thopus tries again by itself. |
| `ArtifactMissing` | The release has no file to deploy. Look at the CI run of its tag. |
| `RolledBack`, `RollbackFailed`, `StackFailed` | CloudFormation gave up. The message has its reason, and the stack's events in the AWS console have the rest. This version isn't tried again: repair the cause and release again. A stack whose first deploy failed stays as `ROLLBACK_COMPLETE`, and you delete it first. |
| `StackDeleted` | Somebody deleted the stack, or is doing so. If you want the app there, make a new release once the stack is gone. If not, remove the entry from `spec.deploy`. |

## Next steps

- [Deploy an app](../getting-started/deploys.md): order, approval and going back to an
  earlier version.
- [Turn alerts into issues](../alerts.md): let your monitoring file the bugs.
- [Lease a GPU machine or a Mac on AWS](test-environments.md) for the agents' tests.
