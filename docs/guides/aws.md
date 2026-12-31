# Deploy to AWS

thopus ships each release of an AWS app to your account as CloudFormation stacks.

![The way to AWS. You prepare the account, make a key, add a development target and make the app, once. From then on each release ships to development by itself. Once you have added production, it waits there for your approval, and then ships to production.](../drawings/aws-road.svg)

Deploys to AWS are [Tested against fakes](../reference/status.md): start with a development account. **thopus never
deletes a stack**, so it costs money until you do.

## What you need

| You need | For |
| --- | --- |
| An AWS account per environment, someone who may make roles there, and the CDK and AWS CLIs | every app |
| A certificate in the region you deploy to, its domain and access to its DNS | a service |

## The apps that can go

A part ships to AWS only when it was made for it. It can't move there later.

![What each kind of app becomes in AWS. A function (aws-lambda-ts, aws-lambda-go, aws- lambda-py) is an API Gateway, Lambda and DynamoDB. A site (aws-static-site-ts) is CloudFront and S3. A service is a load balancer, DynamoDB, and Fargate (aws-fargate- ts) or EC2 (aws-ec2-ts). A queue worker (aws-queue-ts) is SQS, Lambda and DynamoDB. An event worker (aws-event-ts) or a scheduled job (aws-schedule-ts) is EventBridge, Lambda and DynamoDB.](../drawings/aws-apps.svg)

| Framework | Who reaches it |
| --- | --- |
| `aws-fargate-ts` | the internet, over HTTPS, with Cognito sign-in |
| `aws-ec2-ts` | the same, but only from its own network |

On the built-in Gitea, `aws-fargate-ts` waits until you [register an image
runner](../operate/gitea.md#build-container-images).

Some need values, which aren't secret. Write them under *Settings of the place*, one `name=value` a line:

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

Then make an access key for that user.

## 3. Add the environment

[`after v0.34.1`](../reference/status.md) Go to **Settings**, **Environments**, press *Add an environment* and choose *AWS*:

| Field | Example |
| --- | --- |
| Region | `eu-west-1` |
| Account | `123456789012` |
| Its name here | `aws-dev` |
| What it is for | *Development*: every release ships by itself |
| Access key | The ID and the secret part from step 2. A temporary one has a session token too |

It says *Ready* once AWS takes the key. `CredentialRefused` means that it doesn't, or that the key is of another account.

## 4. Make the app

Press *New idea* and say where it must run:

```text
A small HTTP API that keeps the receipt of each order.
Run it on AWS, as a function.
```

The planner asks for your yes before it uses AWS. Then [turn its releases on](deploys.md#turn-releases-on), and
[send it to `aws-dev`](deploys.md#choose-where-an-app-goes).

## 5. Add production

Give the production account its own bootstrap and key, and add an environment `aws-prod`, *What it is for*
*Production*. On the app, [send it to `aws-dev`, then `aws-prod`](deploys.md#choose-where-an-app-goes). Each version
then waits for [your approval](deploys.md#approve-a-version) before production.

**What overrules your yes:** *Every release ships by itself* on the environment. thopus looks after the stacks and
nothing else: turn on CloudTrail, GuardDuty, Security Hub, AWS Config and a budget yourself.

## Say what the app promises

[`after v0.34.1`](../reference/status.md) Open the part, *Backups and recovery*, and press *Change what it promises*:

| Field | What it does |
| --- | --- |
| *How much data may be lost*, *How fast it must be back* | Goals, written in the part's guide for emergencies. They switch nothing |
| *Who is told when something is wrong* | One email address for every alarm. AWS first sends it a link to confirm. The address stands in the part's code |
| *How long daily backups are kept* | Production can always go back to any moment of the last 35 days. Longer reaches further, and costs more |
| *Copy them to another AWS region* | Costs more too. [Prepare that region first](../advanced/aws.md#copy-the-backups-to-a-second-region), or production gets no new version |

**It doesn't count at once.** thopus opens a pull request and merges it once its checks pass. The promise holds from the
next version that ships to production, and the panel says where that is.

## See that it worked

The part's page shows what runs in each environment, and its address:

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

**Deleting a development stack deletes its data too. In production, what holds your data stays, and costs money, until
you delete it.** `docs/runbook-resources.md` in the app's repository lists what each stack keeps. [How to take it
down](../advanced/aws.md#delete-what-it-made).

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `Incompatible` | The part wasn't made for AWS. |
| `PrerequisiteMissing` | The message names it: a region's bootstrap, a region the app doesn't name, or a parameter. thopus tries again. |
| `CredentialRefused` | Check the key, its policy and the account. Then *Replace the token* in **Settings**, **Environments**. |
| `ArtifactMissing` | The release has no file to deploy. Look at its tag's CI run. |
| `RolledBack`, `RollbackFailed`, `StackFailed` | Repair and release again. A failed first stack must be deleted first. |
| `StackDeleted` | Release again once it is gone, or [take the environment off the part](../advanced/aws.md#delete-what-it-made). |
