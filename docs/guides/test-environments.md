# Give agents a browser, a GPU, a Mac or a phone

An agent works in a sandbox that has the tools to build the app and nothing else: no
browser, no screen, no emulator. When a test needs one, the factory lends the run a
**test environment**, a place with those tools, for as long as the run lasts. A
browser comes with the chart; you add the rest here.

## What you need

- A factory that runs, with a project (`webshop` here).
- For an environment of your own, an image with its tools, pinned to a tag or a
  digest.
- For a GPU machine, a Mac or phones on AWS, an AWS account.
- For the samples that this page links, a clone of thopus at your release's tag.

| The tests need | Use | You pay |
| --- | --- | --- |
| Chromium, Firefox, WebKit, or a screen for a desktop app | [The browser](#use-the-browser) that comes with the chart | nothing extra: it runs on your cluster |
| an Android emulator, Godot on a GPU, or tools of your own, on your nodes | [An environment of your own](#add-an-environment-of-your-own) | nothing extra: it runs on your cluster |
| a GPU or another machine that your cluster lacks | [A machine on AWS](#lease-a-gpu-machine-on-aws) | by the minute |
| macOS | [A Mac on AWS](#lease-a-mac-on-aws) | 24 hours at least |
| real phones | [AWS Device Farm](#run-an-apps-tests-on-real-phones) | by the minute |

## Use the browser

The chart makes the environment `browser` in each of its projects. It has
Playwright's Chromium, Firefox and WebKit, and `xvfb-run` for programs with a window,
such as VS Code or an Electron app.

1. Check that it is there:

   ```bash
   kubectl -n webshop get testenvironments
   ```

2. Put the label `env/browser` on the issue, on the Git host. The planner and the
   triager do so themselves when an issue needs a browser.

Each run of the implementer and the verifier for that issue now has a browser. The
agent, not you, runs its commands there with
[`thopus-env`](../reference/commands/thopus-env.md):

```bash
thopus-env run browser -- npx playwright test
```

That sends the working tree, runs the command in the same folder, shows its output
and brings back the files that the command made. A program with a window runs under
`xvfb-run -a`.

To give one to every issue of an app, a Standard or a Framework lists it in
`spec.testEnvironments`. An issue that asks by label for an environment the project
lacks waits, at no cost, until you add it. One that a Standard or a Framework asks
for is left out, and the run goes on.

`limits.maxLeases` (2) is how many runs use it at once, and
`limits.maxLeaseMinutes` (180) how long one may last. To turn the browser off, [set the
chart's](../install/upgrade.md#change-a-setting) `testEnvironments.browser.enabled` to
`false`, and then delete the environment: the chart makes it no more, but doesn't delete it.

### Run CI jobs on the browser

CI can use the same tools, for a repository on Gitea. Give the environment a runner
with the chart, with [the version that is installed](models.md#what-you-need) in `VERSION`.
`--reuse-values` is only for a change at that same version. If you keep a values file, or
installed with `install.sh`, put the setting [in the
file](../install/upgrade.md#change-a-setting) instead, or your next upgrade drops it:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set testEnvironments.browser.ci.size=1
```

`size` is how many runners wait for a job, at most 8. An environment of your own takes
`ci: {size: 1}` in its `spec`. Then name its label in the workflow:

```yaml
jobs:
  pictures:
    runs-on: env-browser
```

## Add an environment of your own

Name an image with the tools. Issues ask for this one with the label
`env/docs-tools`. Agents read `description` to know what is there, so say how to use
it:

```yaml {filename="docs-tools.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: TestEnvironment
metadata:
  name: docs-tools
  namespace: webshop
spec:
  description: LaTeX and Graphviz, to build the manual as a PDF with make manual.
  local:
    image: registry.example.com/docs-tools:1.4.0
    resources:
      requests: {cpu: 500m, memory: 1Gi}
      limits: {cpu: "2", memory: 4Gi}
  limits:
    maxLeases: 1
    maxLeaseMinutes: 60
```

```bash
kubectl apply -f docs-tools.yaml
```

A device of a node comes through your cluster's device plugin. `local.devices`,
`runtimeClassName`, `nodeSelector` and `tolerations` take your cluster's own names.
Two samples use images that come with each release. Put your version in the `image`, and
apply the file with `kubectl -n webshop apply -f`:

| Sample | It needs | The agent runs |
| --- | --- | --- |
| [An Android emulator](../../config/samples/webshop/testenvironment-android.yaml) | KVM on a node (`devices.kubevirt.io/kvm`) | `thopus-env run android -- android-emulator start` |
| [The Godot engine](../../config/samples/webshop/testenvironment-godot.yaml) | an NVIDIA GPU (`nvidia.com/gpu`) and the RuntimeClass `nvidia` | `thopus-env run godot -- godot ...` |

What no environment has, such as an account, a purchase or a person's own device,
stays with you. When the change merges, the operator files an issue labelled
`kind/by-hand` with what is left to do.

## See that it worked

```console
$ kubectl -n webshop get testenvironments
NAME      MAX   READY   REASON               AGE
browser   2     True    Ready                3h
gpu       1     True    Ready                3h
ios       1     False   CredentialsInvalid   3h
```

This is demo data. While a run uses an environment, its status lists the lease:

```bash
kubectl -n webshop get testenvironment browser -o yaml
```

To undo it, take the `env/` label off open issues, and delete the TestEnvironment. An
issue that keeps the label waits for it.

## When it doesn't work

| `REASON` | What to do |
| --- | --- |
| `ImageNotPinned` | Name a tag other than `latest`, or a digest. |
| `FenceMissing` | The project's NetworkPolicy for environments isn't there yet. The operator makes it. If this stays, read the operator's log. |
| `CredentialsInvalid` | The condition `CredentialsValid` says what is wrong with the AWS key: the Secret is missing or lacks a key, AWS refuses it or can't be reached, or it is of another account than the one you named. |

A Task that waits for an environment has the reason `WaitingForEnvironment`. Its
message starts with why: `NotInProject`, `AllLeased` (all are in use), `OverBudget`
(until the next UTC day, or a higher budget), `CredentialRefused`, `Pending` or
`Failed` (it takes another).

## Lease a GPU machine on AWS

> **Status:** the three kinds on AWS are tested against a stand-in for AWS, not yet
> against a real account. [What the levels mean](../reference/status.md)

Start with a small `budgetUSDPerDay`, and look in the AWS console that the machines
end.

Each run that needs this environment gets one EC2 machine, from an image (AMI) with
your tools.

1. Store the key in a Secret that only the operator reads:

   ```bash
   printf 'Access key ID: '; read -r KEY_ID
   printf 'Secret access key: '; read -rs KEY; echo
   kubectl -n webshop create secret generic gpu-aws \
     --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
   unset KEY_ID KEY
   ```

   A temporary credential has a `sessionToken` too. The key must be allowed these
   actions, and needs no `iam:PassRole`:

   ```text
   ec2:RunInstances
   ec2:CreateTags
   ec2:DescribeInstances
   ec2:TerminateInstances
   ec2:ModifyInstanceMetadataOptions
   ec2:DescribeSubnets
   ec2:DescribeSecurityGroups
   ec2:CreateSecurityGroup
   ec2:DeleteSecurityGroup
   ec2:AuthorizeSecurityGroupIngress
   ec2:RevokeSecurityGroupIngress
   ec2:AuthorizeSecurityGroupEgress
   ec2:RevokeSecurityGroupEgress
   pricing:GetProducts
   ```

2. Describe the machine. Put in your own region, account, AMI and subnet:

   ```yaml {filename="gpu.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: TestEnvironment
   metadata:
     name: gpu
     namespace: webshop
   spec:
     description: An NVIDIA A10G GPU with Godot 4; run it headless with --rendering-driver vulkan.
     aws:
       region: eu-west-1
       account: "123456789012"          # refuses a key of another account
       instanceType: g5.xlarge
       imageId: ami-0123456789abcdef0   # Linux with curl, sha256sum and cloud-init
       subnetId: subnet-0123456789abcdef0
       credentialsSecretRef:
         name: gpu-aws
     limits:
       maxLeases: 1
       maxLeaseMinutes: 120
       budgetUSDPerDay: 10              # required
   ```

3. Apply it, and see that AWS takes the key:

   ```bash
   kubectl apply -f gpu.yaml
   kubectl -n webshop get testenvironment gpu \
     -o jsonpath='{.status.conditions[?(@.type=="CredentialsValid")]}{"\n"}'
   ```

**What the machine may do.** It has no instance role and no SSH key, and its metadata
service is off before a run gets it. Its security group lets in HTTPS only, for
`thopus-env`, and lets out only DNS and public HTTPS. The subnet must route to the
internet. The operator ends the machine when the run ends, and the machine shuts itself
down at `maxLeaseMinutes`.

**What it costs.** Each lease costs the instance type's on-demand Linux price for the
time it is held, a minute at least. The status shows what today's leases cost. Past
`budgetUSDPerDay` no lease starts that UTC day, and the leases held finish their run. For an
app with [autopilot](autopilot.md), the Task that waits is then under *Decisions* in the UI.

**What it downloads.** `thopus-env`, from the release on GitHub, checked against its
`SHA256SUMS`. If the subnet can't reach GitHub, set the chart's
`testEnvironments.toolsURL` to an address of your own.

Deleting the TestEnvironment ends its machines and deletes its security group. **Delete the
Secret only after it is gone.** Without the key the operator can end nothing: a machine then
runs until `maxLeaseMinutes`, and a Mac's host stays, and is billed, until you release it in
AWS.

## Lease a Mac on AWS

For an iOS app's tests in the Simulator, use the same `aws` block with a Mac instance
type, such as `mac2.metal`, and an EC2 macOS AMI with Xcode. Start from [the
sample](../../config/samples/webshop/testenvironment-ios.yaml). It is not tested
against a real account either.

A Mac differs from other machines in what it costs, because it runs on a dedicated
host:

- **EC2 bills a host for 24 hours at least.** So the operator keeps each host for
  `aws.mac.keepHostHours` (24 to 168, default 24) and lets later runs use it.
- **The budget pays for the host at once.** The first run on a host counts all of
  those hours against `budgetUSDPerDay`: about 16 US dollars for a `mac2` host's 24
  hours. A budget below that starts none. Later runs on the same host cost nothing
  until its time is over.
- **A host is cleaned after each machine,** which takes about an hour. A run waits for
  that, and does not take another host for a day more.
- **Deleting can take a day.** EC2 refuses to release a host within its 24 hours, so the
  TestEnvironment stays, terminating, until then.

The key needs `ec2:AllocateHosts`, `ec2:DescribeHosts` and `ec2:ReleaseHosts` as well as
the actions above. If you set `testEnvironments.toolsURL`, keep `${os}` in it. Macs
don't run CI jobs.

## Run an app's tests on real phones

AWS Device Farm runs the tests of an Android or iOS app on real phones. It is not tested
against a real account either. The environment names a Device Farm project and a device
pool, in `us-west-2`, Device Farm's only region. Start from [the
sample](../../config/samples/webshop/testenvironment-devices.yaml).

It runs test packages, not commands. For an issue labelled `env/devices` the agent
builds the app and its tests, commits what they were built from, and runs:

```bash
thopus-env test devices --type instrumentation \
  --app app/build/outputs/apk/debug/app-debug.apk \
  --tests app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk
```

| `--type` | The app and its tests |
| --- | --- |
| `instrumentation` | Espresso or UI Automator: an `.apk` and its test `.apk` |
| `xctest` | XCTest: an `.ipa` and a `.zip` |
| `xctest-ui` | XCUITest: two `.ipa` files |

The agent never holds the AWS key. It pushes its request to a branch of the repository,
`thopus-env/<lease>`, and the operator runs it. The report, the tests that didn't pass,
and their screenshots and logs come back into `test-runs/devices/`. The outcome is also a
comment on the pull request, and `status.testRuns` lists each run.

A run costs its device minutes, at Device Farm's list price of 0.17 US dollars a minute,
against the required `budgetUSDPerDay`. Past it a request is answered and nothing runs.
A Device Farm project takes 50 leases at most, over all environments that name it.

The key goes in a Secret like the one above, and must be allowed:

```text
devicefarm:GetDevicePool
devicefarm:ListTagsForResource
devicefarm:TagResource
devicefarm:UntagResource
devicefarm:CreateUpload
devicefarm:GetUpload
devicefarm:ListUploads
devicefarm:DeleteUpload
devicefarm:ScheduleRun
devicefarm:ListRuns
devicefarm:StopRun
devicefarm:ListJobs
devicefarm:ListUniqueProblems
devicefarm:ListArtifacts
```

## Run CI jobs on a leased machine

With `ci: {}` in its `spec`, the environment `gpu` also takes the project's CI jobs that
name `runs-on: env-gpu`, for a repository on Gitea. The operator leases a machine for
each such job that waits, within the same limits and budget as the agents' runs. The
machine gets a runner credential that is good for that one job, and ends with it.

The machine reaches Gitea from the internet, so Gitea needs a public `https://` address on
port 443. The chart sets it from `gitea.externalURL` ([give Gitea an
address](../operate/gitea.md)). On a GitProvider of your own that has its runners in
`ci.giteaActions`, here named `gitea`, set it yourself:

```bash
kubectl -n webshop patch gitprovider gitea --type merge \
  -p '{"spec":{"ci":{"giteaActions":{"publicURL":"https://git.example.com"}}}}'
kubectl -n webshop get testenvironment gpu \
  -o jsonpath='{.status.conditions[?(@.type=="CI")]}{"\n"}'
```

Gitea's own `ROOT_URL` must reach it from there too, because the jobs clone from it. The
AMI needs what the jobs' steps run, such as `git`, and `node` for `actions/checkout`. The
runner comes from the chart's `testEnvironments.runnerURL`.

| The condition `CI` says | It means |
| --- | --- |
| `Serving` | Jobs run there. |
| `NoPublicAddress` | The GitProvider has no `publicURL`. |
| `LabelClash` | The GitProvider's own `ci` block names `env-gpu` already. |
| `Unsupported` | There is no `runnerURL`, or the Git host can't register a runner for one job. |
| `NoGitProvider` | No GitProvider of the project has a `ci` block. |
| `Unreachable` | The Git host or AWS didn't answer; the message says which. |
| `OverBudget` | The day's budget is spent. |

## Next steps

- [Write an issue an agent can build](write-issues.md), and name in it what the browser
  must show.
- [Configure a Crew](crew.md#have-each-change-tried-out), to add a verifier that tries each
  change in the environment.
- [Every field of a
  TestEnvironment](../../config/crd/bases/factory.thopus.io_testenvironments.yaml), for the
  limits and the AWS settings.
