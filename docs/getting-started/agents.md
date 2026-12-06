# Agents: harnesses, models and machines

The Agents the chart brings run Claude Code on the token of [2. The agents'
token](../getting-started.md#2-the-agents-token). This page gives an Agent
another harness or a model you host, and gives agents what a test needs
beyond their sandbox: a browser, a GPU machine, a Mac or real phones.

## Codex instead of Claude Code (experimental)

An Agent with `harness: codex` runs OpenAI's Codex CLI, which the agent
image carries next to Claude Code. It is experimental: its parser was
written from Codex's documentation and nobody has recorded a real run yet
([plans/harnesses.md](../plans/harnesses.md), decision 11). On the shared
Secret, add your OpenAI key to it as `OPENAI_API_KEY`; the model proxy sends
it to OpenAI for a sandbox whose Agent runs Codex, and the sandbox holds a
placeholder:

```bash
read -rs -p 'OpenAI key: ' OPENAI_KEY; echo
[ -n "$OPENAI_KEY" ] && kubectl -n thopus-system patch secret claude-credentials --type merge \
  -p "{\"data\":{\"OPENAI_API_KEY\":\"$(printf '%s' "$OPENAI_KEY" | base64 | tr -d '\n')\"}}"
unset OPENAI_KEY
```

Then give an Agent `harness: codex` and an OpenAI `model`. With a Secret of
its own instead, `CODEX_API_KEY` in it is all a Codex Agent needs. Codex
reports tokens and no dollars, so its runs count as runs without a cost
unless the chart's `manager.modelPrices` has a price for the model; then
each run gets a cost worked out from its tokens, marked estimated. A Codex
run is one session to its end: `sessionTokenLimit` does nothing for it (Codex
compacts its own context), a pause stops it between steps, not between tool
calls, and a resumed run starts its step again from the checkpoint.

## A model you host

A model served in your cluster, by Ollama, vLLM or LiteLLM, is one more
upstream of the model proxy. Sandboxes stay off private addresses; the proxy
reaches the server, where your cluster's policy lets the release namespace
reach it. Add the upstream to the chart's values, with `auth: none` for a
server that takes no key (or `key:` naming one more key of the shared
Secret):

```yaml
agents:
  modelProxy:
    upstreams:
    - {name: openai, url: https://api.openai.com/v1, auth: bearer, key: OPENAI_API_KEY}
    - {name: gemini, url: https://generativelanguage.googleapis.com, auth: header:x-goog-api-key, key: GEMINI_API_KEY}
    - {name: local, url: "http://ollama.models.svc:11434/v1", auth: none}
manager:
  modelPrices:
    qwen3-coder: {input: 0, output: 0}
```

The list replaces the defaults, so keep `openai` and `gemini` if you use
them. Then name the upstream in an Agent on the shared Secret:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata: {name: local-implementer, namespace: webshop}
spec:
  harness: codex          # Codex speaks the Responses API, which Ollama, vLLM and LiteLLM serve
  model: qwen3-coder
  upstream: local
  image: ghcr.io/jairjosafath/thopus/agent-go:<the chart's appVersion>
  credentialsSecretRef: {name: claude-credentials}
```

A `claude-code` Agent may name an upstream too, for a server that speaks
Anthropic's API, such as LiteLLM in front of a hosted model. The operator
doesn't know the proxy's upstreams: a name the proxy lacks fails the run
with the proxy's `404`. An Agent on a Secret of its own calls its vendor
directly, and `upstream` does nothing for it. With a price of 0 in
`manager.modelPrices`, the model's runs count as costing nothing rather
than as runs without a cost.

## Give agents a browser

An agent's sandbox has the repository's toolchain and nothing else: no
browser's system libraries, no display, no emulator. A test or a picture
script that needs one runs in a **test environment**, a place with those
tools that the factory leases to the run that needs it
([plans/done/test-environments.md](../plans/done/test-environments.md)). The chart makes
one in each project, `browser`: Playwright's Chromium, Firefox and WebKit,
and `xvfb-run` for headed programs such as VS Code or an Electron app.

```bash
kubectl -n webshop get testenvironments
# NAME      MAX   READY   REASON   AGE
# browser   2     True    Ready    3m
```

An issue asks for it with the label `env/browser`. The planner and the
triager set it where an issue's criteria need a browser, instead of handing
the work to a person as `kind/by-hand`; you can set it yourself on the Git
host. Each implementer's and verifier's run of that issue leases a pod of
its own, fenced like the sandbox, and runs commands there:

```bash
thopus-env run browser -- npx playwright test
thopus-env run browser -- xvfb-run -a node scripts/pictures.mjs
```

`thopus-env` sends the working tree, runs the command in the same folder
there, shows its output and exits with its code, and writes the files the
command made, such as the pictures, back into the sandbox, where the agent
commits them. An issue that needs an environment the project lacks waits,
`WaitingForEnvironment`, at no cost, until you add one. A Standard or a
Framework can list environments in `spec.testEnvironments` for all its
Containers' runs; one the project lacks shows on the Container as
`TestEnvironments` False.

CI can run the same checks on it. Give the TestEnvironment a pool and have
the workflow name its label:

```bash
kubectl -n webshop patch testenvironment browser --type merge -p '{"spec":{"ci":{"size":1}}}'
```

```yaml
jobs:
  pictures:
    runs-on: env-browser
```

`limits.maxLeases` (2) caps the leases at once, and `limits.maxLeaseMinutes`
(180) how long one lasts. Turn the chart's off with
`testEnvironments.browser.enabled=false`; another environment is a
TestEnvironment of your own, on an image with its tools
(`config/samples/webshop/testenvironment.yaml`). A device on a node comes
through the cluster's device plugin: the release's `env-android` image runs
an Android emulator on KVM (`devices.kubevirt.io/kvm`, in
`testenvironment-android.yaml`; a run boots it with `thopus-env run android
-- android-emulator start`), and `env-godot` runs Godot on an NVIDIA GPU
(`nvidia.com/gpu` under RuntimeClass `nvidia`, in
`testenvironment-godot.yaml`). `local.devices`, `runtimeClassName`,
`nodeSelector` and `tolerations` are the cluster's own names. `kind/by-hand`
stays for what no environment has: an account, a purchase, a person's own
device.

### Lease a GPU machine on AWS

A tool no cluster node has, such as a GPU for a game engine, comes from an
EC2 machine in your AWS account: a TestEnvironment with the `aws` member
(`config/samples/webshop/testenvironment-gpu.yaml`) leases one machine per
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
kubectl -n webshop create secret generic gpu-aws \
  --from-literal=accessKeyId=... --from-literal=secretAccessKey=...
kubectl -n webshop apply -f config/samples/webshop/testenvironment-gpu.yaml
kubectl -n webshop get testenvironment gpu \
  -o jsonpath='{.status.conditions[?(@.type=="CredentialsValid")]}{"\n"}'
```

The key needs `ec2:RunInstances`, `ec2:CreateTags`, `ec2:DescribeInstances`,
`ec2:TerminateInstances`, `ec2:ModifyInstanceMetadataOptions`,
`ec2:DescribeSubnets`, `ec2:DescribeSecurityGroups`,
`ec2:CreateSecurityGroup`, `ec2:DeleteSecurityGroup`,
`ec2:AuthorizeSecurityGroupIngress`, `ec2:RevokeSecurityGroupIngress`,
`ec2:AuthorizeSecurityGroupEgress`, `ec2:RevokeSecurityGroupEgress` and
`pricing:GetProducts`, and no `iam:PassRole`: the machines get no role.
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

### Lease a Mac on AWS

macOS, for an iOS app's tests in the Simulator, comes from an EC2 Mac: the
same `aws` member with a Mac instance type, such as `mac2.metal`, and an EC2
macOS AMI with Xcode (`config/samples/webshop/testenvironment-ios.yaml`). A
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

### Run an app's tests on real phones

An Android or iOS app's tests on real phones come from AWS Device Farm: a
TestEnvironment with the `deviceFarm` member names a Device Farm project and
a device pool in `us-west-2`, Device Farm's one region
(`config/samples/webshop/testenvironment-devices.yaml`). It runs test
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
`devicefarm:GetDevicePool`, `devicefarm:ListTagsForResource`,
`devicefarm:TagResource`, `devicefarm:UntagResource`,
`devicefarm:CreateUpload`, `devicefarm:GetUpload`,
`devicefarm:ListUploads`, `devicefarm:DeleteUpload`,
`devicefarm:ScheduleRun`, `devicefarm:ListRuns`, `devicefarm:StopRun`,
`devicefarm:ListJobs`, `devicefarm:ListUniqueProblems` and
`devicefarm:ListArtifacts`. A lease is a tag on the project, so a project
takes 50 leases at most, of every environment that names it.

#### Run CI jobs on it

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
([Gitea outside the cluster](operations.md#gitea-outside-the-cluster)); without one the
chart's in-cluster Gitea has none, so remote CI is off until you set it, on
the chart or on a GitProvider of your own:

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
`ci` block names `env-gpu` itself), `Unsupported` (no `runnerURL`), or
`OverBudget`.
