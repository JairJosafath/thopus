# Test environments

A test environment lends an agent what its sandbox lacks, such as a browser, a database or a GPU, for as long as
the run lasts.

![How an agent borrows a browser. The issue has the label env/browser. The implementer works in its sandbox and sends its files to a test environment with Playwright, where the tests run. The results come back, and the environment is deleted when the run ends.](../drawings/on-loan.svg)

| The tests need | Use | It costs |
| --- | --- | --- |
| Chromium, Firefox, WebKit or a screen | [The browser](#use-the-browser) | Nothing extra |
| A database, or tools of your own | [An environment of your own](#add-an-environment-of-your-own) | Nothing extra |
| A GPU | [A machine on AWS](#lease-a-gpu-machine-on-aws) | By the minute |
| macOS | [A Mac on AWS](#lease-a-mac-on-aws) | 24 hours at least |
| Real phones | [AWS Device Farm](#run-an-apps-tests-on-real-phones) | By the minute |

The browser and the AWS environments are [tested against fakes](../reference/status.md). The examples use a made-up app, `webshop`.

## Use the browser

The browser comes with the chart. Make the label `env/browser` in the repository (*Issues*, *Labels*,
*New Label*), and put it on an issue before `status/ready`. Its implementer and verifier can then
run, by themselves:

```sh
thopus-env run browser -- npx playwright test
```

At most 2 runs at once, 180 minutes each. The reviewer gets none.

## Add an environment of your own

You build the image. Agents read `description`, so write how to use it:

```yaml {filename="postgres.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: TestEnvironment
metadata:
  name: postgres
  namespace: webshop
spec:
  description: PostgreSQL 17 and Python. Start it with start-db; it listens on localhost.
  local:
    image: registry.example.com/test-postgres:17.0.1   # a fixed tag, not latest
    resources:
      requests: {cpu: 500m, memory: 1Gi}
      limits: {cpu: "2", memory: 4Gi}
  limits:
    maxLeases: 2
    maxLeaseMinutes: 60
```

```sh
kubectl apply -f postgres.yaml
```

An issue with the label `env/postgres` gets it. Make that label too.

There are samples for [an Android
emulator](../../config/samples/webshop/testenvironment-android.yaml) and [the Godot
engine](../../config/samples/webshop/testenvironment-godot.yaml). Apply them with `kubectl apply -n webshop -f`.
The first needs an `amd64` node with KVM and its device plugin, the second an NVIDIA GPU and the RuntimeClass `nvidia`.

A label must be met: without the
environment, the issue waits. What a Standard or Framework lists in `testEnvironments` is skipped when it is missing.

## Lease a GPU machine on AWS

Each run gets one EC2 machine, from an image with your tools. Store a key that only thopus reads:

```sh
printf 'Access key ID: '; read -r KEY_ID
printf 'Secret access key: '; read -rs KEY; echo
kubectl -n webshop create secret generic gpu-aws \
  --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
unset KEY_ID KEY
```

The key must be allowed these actions:

```text
ec2:AuthorizeSecurityGroupEgress
ec2:AuthorizeSecurityGroupIngress
ec2:CreateSecurityGroup
ec2:CreateTags
ec2:DeleteSecurityGroup
ec2:DescribeInstances
ec2:DescribeSecurityGroups
ec2:DescribeSubnets
ec2:ModifyInstanceMetadataOptions
ec2:RevokeSecurityGroupEgress
ec2:RevokeSecurityGroupIngress
ec2:RunInstances
ec2:TerminateInstances
pricing:GetProducts
```

Put in your own region, account, image and subnet:

```yaml {filename="gpu.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: TestEnvironment
metadata:
  name: gpu
  namespace: webshop
spec:
  description: An NVIDIA A10G GPU with CUDA and Python.
  aws:
    region: eu-west-1
    account: "123456789012"          # refuses a key of another account
    instanceType: g5.xlarge
    imageId: ami-0123456789abcdef0   # Linux with curl, sha256sum and cloud-init
    subnetId: subnet-0123456789abcdef0   # must route to the internet
    credentialsSecretRef: {name: gpu-aws}
  limits:
    maxLeases: 1
    maxLeaseMinutes: 120
    budgetUSDPerDay: 10              # required
```

```sh
kubectl apply -f gpu.yaml
```

Past `budgetUSDPerDay`, no machine starts that day (UTC). One that runs goes on until its run ends, so the bill
can pass the budget. Start with a small one, and look in the AWS console that the machines end.

> [!WARNING]
> Delete the environment and wait until it is gone, which can take a day for a Mac. Only then delete its Secret.
> Without the key a machine runs on until its time is up, and a Mac's host is billed until you release it in AWS.

### Lease a Mac on AWS

Start from [the sample](../../config/samples/webshop/testenvironment-ios.yaml). Apply it with `-n webshop`. It names the
Secret `ios-aws`: make it like `gpu-aws`. AWS bills a Mac's host for 24
hours at least, about 16 dollars for a `mac2`, all of it from that day's budget. The key also needs:

```text
ec2:AllocateHosts
ec2:DescribeHosts
ec2:ReleaseHosts
```

### Run an app's tests on real phones

Start from [the sample](../../config/samples/webshop/testenvironment-devices.yaml). Apply it with `-n webshop`. It
names the Secret `devices-aws`: make it like `gpu-aws`. The agent runs test
packages, not commands:

```sh
thopus-env test devices --type instrumentation --app app-debug.apk --tests app-debug-androidTest.apk
```

The report comes back into the repository and onto the pull request. The key needs:

```text
devicefarm:CreateUpload
devicefarm:DeleteUpload
devicefarm:GetDevicePool
devicefarm:GetUpload
devicefarm:ListArtifacts
devicefarm:ListJobs
devicefarm:ListRuns
devicefarm:ListTagsForResource
devicefarm:ListUniqueProblems
devicefarm:ListUploads
devicefarm:ScheduleRun
devicefarm:StopRun
devicefarm:TagResource
devicefarm:UntagResource
```

## Run CI jobs on a leased machine

On Gitea, a workflow's job can use an environment too. Give it a runner:

| Environment | Setting |
| --- | --- |
| The browser | `testEnvironments.browser.ci.size: 1` in the chart |
| Your own, on the cluster | `ci: {size: 1}` in its `spec` |
| A machine on AWS, not a Mac | `ci: {}` in its `spec`, and [a public address for Gitea](../operate/gitea.md) |

```yaml
jobs:
  pictures:
    runs-on: env-browser
```

## When it doesn't work

The list has a reason for each environment that isn't ready:

```sh
kubectl get testenvironments -n webshop
```

| Reason | What to do |
| --- | --- |
| `ImageNotPinned` | Name a tag other than `latest` |
| `CredentialsInvalid` | Check the AWS key and its account |
| `WaitingForEnvironment`, on a Task | Its message says whether it is missing, in use or over budget |

## Next steps

- [Write a good issue](write-issues.md): say what the browser must show.
- [Models](models.md#have-each-change-tried-by-a-verifier): add a verifier that tries each change.
