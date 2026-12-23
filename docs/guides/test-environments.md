# Give agents a browser, a GPU, a Mac or a phone

An agent works in a sandbox that has the tools to build the app, and nothing
else: no browser, no screen, no emulator. When a test or a script that makes
pictures needs one, the factory leases the agent a **test environment**, a
place with those tools, for as long as the run lasts. This guide uses the
browser that comes with the chart, and adds other environments.

## What you need

- A factory that runs, with a project (`webshop` here).
- For an environment of your own: an image with its tools, pinned to a tag or
  a digest.
- For a GPU machine, a Mac or phones on AWS: an AWS account, and a clone of
  thopus at your release's tag for the samples.

| You need | Use | Costs |
| --- | --- | --- |
| Chromium, Firefox, WebKit, or a screen for a desktop app | [the browser](#use-the-browser) that comes with the chart | your cluster's own |
| an Android emulator, or Godot on a GPU, on your nodes | [an environment of your own](#add-an-environment-of-your-own) | your cluster's own |
| a GPU or another machine that your cluster lacks | [a machine on AWS](#lease-a-gpu-machine-on-aws) | by the minute |
| macOS | [a Mac on AWS](#lease-a-mac-on-aws) | 24 hours at least |
| real phones | [AWS Device Farm](#run-an-apps-tests-on-real-phones) | by the minute |

> [!IMPORTANT]
> Nobody has tried the three on AWS against a real account yet: their tests use
> a stand-in for AWS. Start with a small `budgetUSDPerDay`, and look in the AWS
> console that the machines end.

## Use the browser

The chart makes the environment `browser` in each of its projects. It has
Playwright's Chromium, Firefox and WebKit, and `xvfb-run` for programs with a
window, such as VS Code or an Electron app.

1. Check that it is there:

   ```bash
   kubectl -n webshop get testenvironments
   # NAME      MAX   READY   REASON   AGE
   # browser   2     True    Ready    3m
   ```

2. Put the label `env/browser` on the issue, on the Git host. The planner and
   the triager do so themselves when an issue needs a browser.

3. That is all. Each run of the implementer and the verifier for that issue
   now leases a browser, and the agent runs its commands there:

   ```bash
   thopus-env run browser -- npx playwright test
   thopus-env run browser -- xvfb-run -a node scripts/pictures.mjs
   ```

[`thopus-env`](../reference/commands/thopus-env.md) sends the working tree, runs
the command in the same folder, shows its output and brings back the files that
the command made. Nobody types this: it is what the agent does.

An issue whose environment the project lacks waits, at no cost, until you add
it (`WaitingForEnvironment`). To give one to every issue of an app, a Standard
or a Framework can list it in `spec.testEnvironments`.

**Limits.** `limits.maxLeases` (2 by default) is how many run at once, and
`limits.maxLeaseMinutes` (180) how long one may last.

**Turn it off** with the chart's value `testEnvironments.browser.enabled=false`.

### Run CI jobs on the browser

CI can use the same tools. Give the environment a runner, and name its label
in the workflow. This is for a repository on Gitea. The chart keeps `browser`,
so set it there, with the version you run in `VERSION`:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set testEnvironments.browser.ci.size=1
```

If you keep a settings file, or installed with `install.sh`, put this setting in
the file and [apply it](../install/upgrade.md#change-a-setting) instead.
Otherwise your next upgrade from the file drops it.

An environment of your own takes `ci: {size: 1}` in its `spec`.

```yaml
jobs:
  pictures:
    runs-on: env-browser
```

## Add an environment of your own

Name an image with the tools. The name of the environment is the label's end:
issues ask for this one with `env/docs-tools`.
Every field is in the reference:
[TestEnvironment](../../config/crd/bases/factory.thopus.io_testenvironments.yaml).

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: TestEnvironment
metadata:
  name: docs-tools
  namespace: webshop
spec:
  description: LaTeX and Graphviz, to build the manual as a PDF.
  local:
    image: registry.example.com/docs-tools:1.4.0
    resources:
      requests: {cpu: 500m, memory: 1Gi}
      limits: {cpu: "2", memory: 4Gi}
  limits:
    maxLeases: 1
    maxLeaseMinutes: 60
```

Agents read `description` to know what is there, so say how to use it.

A device of a node comes through your cluster's device plugin. `local.devices`,
`runtimeClassName`, `nodeSelector` and `tolerations` take your cluster's own
names. Two samples use images that come with each release:

| Sample | What it needs | How a run uses it |
| --- | --- | --- |
| [testenvironment-android.yaml](../../config/samples/webshop/testenvironment-android.yaml), an Android emulator | KVM on a node (`devices.kubevirt.io/kvm`) | `thopus-env run android -- android-emulator start` |
| [testenvironment-godot.yaml](../../config/samples/webshop/testenvironment-godot.yaml), the Godot engine | an NVIDIA GPU (`nvidia.com/gpu`) and the RuntimeClass `nvidia` | `thopus-env run godot -- godot ...` |

What no environment has, such as an account, a purchase or a person's own
device, stays with a person. When the change merges, the operator files an
issue labelled `kind/by-hand` with what is left to do.

## See that it worked

`READY` is True for the environment:

| Reason | What to do |
| --- | --- |
| `ImageNotPinned` | Name a tag other than `latest`, or a digest. |
| `FenceMissing` | The project's NetworkPolicy for environments isn't there yet. The operator makes it; if this stays, read the operator's log. |
| `CredentialsInvalid` | For AWS: the condition `CredentialsValid` says what is wrong with the key. |

While a run holds a lease, the environment lists it:

```bash
kubectl -n webshop get testenvironment browser -o yaml
```

A Task that waits for one says so, with why: every lease is taken
(`AllLeased`), or the day's budget is spent (`OverBudget`).

## Lease a GPU machine on AWS

A tool no cluster node has, such as a GPU for a game engine, comes from an
EC2 machine in your AWS account: a TestEnvironment with the `aws` member
([testenvironment-gpu.yaml](../../config/samples/webshop/testenvironment-gpu.yaml)) leases one machine per
run, from an AMI with the tools, in a subnet that routes to the internet.
The machine gets no instance role and no SSH key, a security group the
operator makes in the subnet's VPC (`thopus-env-<namespace>-<name>-<uid>`:
HTTPS in, where `thopus-env` serves, and only DNS and public HTTPS out), and
its metadata service turned off before a run gets it. The run reaches it
over HTTPS with its certificate pinned, as it reaches a local one, and the
operator terminates it when the run ends; it shuts itself down, which
terminates it, at `limits.maxLeaseMinutes`.

Its credential is a Secret only the operator reads, with the keys a
`cloudFormation` DeployTarget's has:

```bash
read -rp 'Access key ID: ' KEY_ID
read -rsp 'Secret access key: ' KEY; echo
kubectl -n webshop create secret generic gpu-aws \
  --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
unset KEY_ID KEY
kubectl -n webshop apply -f config/samples/webshop/testenvironment-gpu.yaml
kubectl -n webshop get testenvironment gpu \
  -o jsonpath='{.status.conditions[?(@.type=="CredentialsValid")]}{"\n"}'
```

The key needs these actions, and no `iam:PassRole`, since the machines get no
role:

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

`CredentialsValid` is False, and a run that needs the environment waits
(`WaitingForEnvironment`, `CredentialRefused`), while the Secret is missing,
lacks a key, or holds a key AWS refuses or of another account than
`aws.account`.

Each lease costs the instance type's on-demand Linux price, which the
operator reads from the AWS Price List, for the time it is held (a minute
at least); the TestEnvironment's status shows what today's leases cost.
`limits.budgetUSDPerDay` is required: past it no lease starts that UTC day
(`OverBudget`, a Needs-you item) and the leases held finish their run.

The machine downloads `thopus-env` from the chart's
`testEnvironments.toolsURL`, the binaries attached to the release on GitHub,
and checks it against the `SHA256SUMS` next to it; a subnet that can't reach
GitHub needs an address of your own there. The AMI needs a Linux with
`curl`, `sha256sum` and cloud-init. Deleting the TestEnvironment terminates
its machines and deletes its security group.

## Lease a Mac on AWS

macOS, for an iOS app's tests in the Simulator, comes from an EC2 Mac: the
same `aws` member with a Mac instance type, such as `mac2.metal`, and an EC2
macOS AMI with Xcode ([testenvironment-ios.yaml](../../config/samples/webshop/testenvironment-ios.yaml)). A
Mac runs on a dedicated host, which EC2 bills for 24 hours at least from its
allocation and scrubs after each machine, so the operator keeps its hosts:
it allocates one in the subnet's zone when every host it keeps is busy,
places each lease's machine on a free one, and keeps each for
`aws.mac.keepHostHours` from its allocation (24 by default, at least 24),
then releases it once no machine is on it. A lease waits while the host it
would take is scrubbed (about an hour) rather than allocating another for a
day more.

The lease whose machine is the first on a host counts the host's on-demand
price for `keepHostHours` against `limits.budgetUSDPerDay` at once (a `mac2`
host's 24 hours are about 16 US dollars), so the budget must cover them; a
lease on a host kept costs nothing until the host's kept time is over. The
key needs `ec2:AllocateHosts`, `ec2:DescribeHosts` and `ec2:ReleaseHosts`
beside the calls above. The machine downloads `thopus-env`'s darwin build,
so `testEnvironments.toolsURL` must name `${os}`, as its default does.
Deleting the TestEnvironment releases its hosts, which EC2 refuses within a
host's 24 hours: the TestEnvironment stays, terminating, until they are
released, a day at most.

## Run an app's tests on real phones

An Android or iOS app's tests on real phones come from AWS Device Farm: a
TestEnvironment with the `deviceFarm` member names a Device Farm project and
a device pool in `us-west-2`, Device Farm's one region
([testenvironment-devices.yaml](../../config/samples/webshop/testenvironment-devices.yaml)). It runs test
packages rather than commands: Espresso or UI Automator instrumentation
tests (`--type instrumentation`, an `.apk` and its test `.apk`), XCTest
(`xctest`, an `.ipa` and a `.zip`) or XCUITest (`xctest-ui`, two `.ipa`s).
A run whose issue is labelled `env/devices` builds the app and its tests,
commits what they were built from, and runs:

```bash
thopus-env test devices --type instrumentation \
  --app app/build/outputs/apk/debug/app-debug.apk \
  --tests app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk
```

The run never holds the credential and can't reach the operator, so the
request goes over the Git host: `thopus-env test` pushes it, signed with the
lease's token, to the lease's branch `thopus-env/<lease>`. The operator reads
it on its poll, runs it on the pool's devices, pushes the report, each
device's result, the tests that didn't pass and their screenshots and logs
back to the branch, which `thopus-env test` writes into `test-runs/devices/`
for the run to commit, and comments the outcome on the Task's pull request.
The TestEnvironment's status lists each run (`status.testRuns`). The branch
is deleted once the lease is returned; no CI runs on it.

A run costs its metered device minutes, at Device Farm's list price of 0.17
US dollars a minute, against the required `limits.budgetUSDPerDay`; past it
a request is answered with nothing run. The credential is a Secret with an
`aws` member's keys, read by the operator alone; its key needs
these actions:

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

A lease is a tag on the project, so a project
takes 50 leases at most, of every environment that names it.

## Run CI jobs on a leased machine

With `ci: {}` (as the sample has it), the environment runs the project's CI
jobs that name `runs-on: env-gpu` too: for each such job that waits, the
operator registers a Gitea runner for that one job to the GitProvider's
organization and leases a machine that runs it, within `limits.maxLeases`
and the day's budget, which it shares with the agents' runs. The machine
shuts down, which terminates it, when its job ends, and the operator deletes
its runner. The organization's registration token never leaves the
operator: the machine gets the runner's own credential, which takes that
one job.

The machines reach Gitea from the internet, so the GitProvider's
`ci.giteaActions.publicURL` gives Gitea's public address, `https://` on port
443, the one port their fence lets out. The chart sets it on its Gitea's
GitProviders from `gitea.externalURL` when that is such an address
([Give Gitea an address](../operate/gitea.md)); without one the
chart's in-cluster Gitea has none, so remote CI is off until you set it, on
the chart (`gitea.externalURL`) or, as here, on a GitProvider of your own that
has its runners in `ci.giteaActions`:

```bash
kubectl -n webshop patch gitprovider gitea --type merge \
  -p '{"spec":{"ci":{"giteaActions":{"publicURL":"https://git.example.com"}}}}'
kubectl -n webshop get testenvironment gpu \
  -o jsonpath='{.status.conditions[?(@.type=="CI")]}{"\n"}'
```

Gitea's own `ROOT_URL` must reach it from there too: the jobs clone from
it. The machine downloads the runner from the chart's
`testEnvironments.runnerURL`, the build of the runner image's version
attached to the release, checked against the same `SHA256SUMS`; the AMI
needs what the jobs' steps run on the machine, such as `git` and `node` for
`actions/checkout`. The `CI` condition says `Serving` once jobs run there,
and why not otherwise: `NoPublicAddress`, `LabelClash` (the GitProvider's
`ci` block names `env-gpu` itself), `Unsupported` (no `runnerURL`, or a Git
host that can't register a runner for one job), `NoGitProvider`,
`Unreachable`, or `OverBudget`.

## What next

- [Choose models and providers](models.md)
- [Deploy to AWS](aws.md)
