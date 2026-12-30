# The first real run: thopus on EKS, building a fact checker

Written 2026-12-30, from main at 46c2d9e88 and release 0.34.1.

**Status: written and checked offline. Nothing exists in AWS, and nothing was run.** The next step is the owner's
answer to [What only the owner can decide](#what-only-the-owner-can-decide).

## Goal

thopus runs on Amazon EKS and builds the owner's fact checker with real Claude, from the idea to a deployed
release, first on a test cluster that lives a few days. The live cluster then comes from the same files. In the
owner's words, the app is:

> A real-time fact checker. When someone watches a YouTube video, it checks whether the statements are true. The
> data is also stored, so it can easily be retrieved when other videos are watched.

No run on EKS, with a real Slack workspace or with a real deploy to AWS is on record
([Feature status](../reference/status.md)). This one is to be the first.

The setup is in [deploy/eks/](../../deploy/eks/README.md): one script, `eks.sh`, and the files it fills in.

## Before anything: the fence check on EKS (#914)

With the settled design, agents would very likely never start. thopus proves the fence with three pods named
`thopus-fence-check-<run>-listener`, `-control` and `-fenced`. The VPC CNI tells pods on a node apart only by the
name up to its last hyphen, so all three share one policy, the unfenced control is refused too, and the check
proves nothing. With `unfencedAgents: hold` every agent then waits. This was read in both projects' code and in
[AWS's documentation](https://docs.aws.amazon.com/eks/latest/userguide/cni-network-policy.html), and not run.

**Recommended: fix [#914](https://github.com/JairJosafath/thopus/issues/914) and release it before step 3.** It is a
change of a name and its test. The alternative is `UNFENCED=run` after the check by hand in
[Requirements](../install/requirements.md#check-the-network-plugin): agents then also start if the fence later
breaks. Calico instead of the VPC CNI's policies would be a second network plugin to run.

## Steps

| # | Step | Who | Done when |
| --- | --- | --- | --- |
| 1 | thopus 0.34.1 on Kind, and what it needs measured | the other session | CPU and memory of thopus, of one agent and of an image build are written down, and `NODES` and `agentSandboxes.perNode` follow from them |
| 2 | `eks.sh check`: identity, limits, what exists | the owner, or an agent with `iam-read-only.json` once the owner says so | each limit is above what the setup adds, and what already runs in the account is known |
| | **Yes 1: create the test cluster**, with the cost below | the owner | said in words |
| 3 | The test cluster: `budget`, `up`, `install`, the Secrets, `chat` | the owner | the checks below pass, or what failed is an issue |
| 4 | The results: evidence as text in `docs/screenshots/`, the costs, issues for what broke | an agent, from what the owner copies out | each check has its output, and the status page says what was run |
| | **Yes 2: delete the test cluster** | the owner | said in words; what should stay is backed up |
| 5 | `eks.sh down`, and `leftovers` the next day | the owner | `leftovers` lists nothing of `thopus-trial` |
| | **Yes 3: create the live cluster** | the owner | said in words, with the measured cost |
| 6 | The live cluster: the same files, `CLUSTER=thopus-live TIER=production` | the owner | the checks pass again, and a version waits for the owner's yes |

Any later delete, of a cluster, a disk or an image, needs a yes of its own. `eks.sh` asks for the cluster's name
before it makes or deletes anything, but that is a guard against a slip, and not the yes. Agents never touch a
cluster ([AGENTS.md](../../AGENTS.md)), so a person runs steps 3, 5 and 6.

### The checks on the test cluster, in this order

| Check | How | Passes when |
| --- | --- | --- |
| Agent fence | [the check by hand](../install/requirements.md#check-the-network-plugin), then `eks.sh status` | the page loads without the policy and not with it, and `FenceEnforced=True` |
| Storage | `eks.sh status`; delete Gitea's pod | the claims are `Bound` on `gp3`, and Gitea is back with its repositories |
| ECR login | `install` runs it once; look again 13 hours later | `registryPassword` has a length, and a release copies its image after the first password has expired |
| Image route | `hello.yaml`, one web page | its pod runs an image whose name starts with the ECR registry |
| Slack | `status` in `#factcheck-general`, then `approve` under a spec | the answer comes, and the change goes on under the owner's name |
| Fact checker | `factcheck.yaml` | see below |

The image route comes before the fact checker because it has the most parts nobody has run together: the image
runner, Gitea's registry, the copy to ECR, Argo CD and the node's pull. A small app finds a break for a few dollars.

**The fact checker is done when** a person watches a YouTube video in Chrome with the extension loaded, sees a
verdict with a source next to a statement, and, on a second viewing, gets the stored answer without a new check.

## How the design is carried out

| Settled | How, and why |
| --- | --- |
| EKS, standard support | Kubernetes 1.37, which thopus's tests use; standard support ends 2027-12-01. `supportType: STANDARD`, as the default slides into extended support at six times the price |
| `m6a.xlarge`, one zone | A managed node group in `eu-west-1a`. EKS wants subnets in two zones; the second stays empty |
| Fence | Add-on `vpc-cni` with `enableNetworkPolicy`, `unfencedAgents: hold` |
| Storage | The EBS CSI add-on, a default `gp3` class, encrypted; Gitea gets 20 GiB |
| Gitea and the UI private | No Ingress and no public Service: `kubectl port-forward` from the owner's computer |
| ECR passwords last 12 hours | A CronJob every 6 hours. Its AWS role may push below `<cluster>/` only, and its Kubernetes role may change one Secret only. There is no AWS key in the cluster |
| ECR has no repository until someone makes it | `eks.sh repositories` makes one per image. thopus's copy fails until then and is tried again |
| An image runner | The Deployment of [the Gitea guide](../operate/gitea.md#build-container-images) |
| Only the app has a load balancer | One Network Load Balancer, open to one address during the trial. EKS's built-in controller makes it: it gets critical fixes only, but needs no install. For more than this one, use the AWS Load Balancer Controller |
| Budgets | `dailyBudgetUSD: 25`, `taskBudgetUSD: 5`. Both are checked before a run, so a day can end above 25 |

**One tool.** eksctl makes the network, the cluster, the add-ons and the roles from one file, and removes them with
one command. Terraform would add state to keep for a cluster that lives days.

### The browser extension

thopus has no template for a browser extension, at 4ee51c7 or in 0.34.1; `vscode-extension` is for VS Code. The
extension is needed, because YouTube's API gives captions only of videos you can edit, so they are read on the page
in the viewer's browser. [factcheck.yaml](../../deploy/eks/factcheck.yaml) asks for it as a `react-vite` static site
whose build is the unpacked extension, shipped as a Gitea release. Both exist and need no change to thopus.

If the planner says that nothing fits, thopus has an agent draft a template and waits for a person's yes
([shared templates](../guides/shared-templates.md)). That was only tested against fakes too. Either way a person
loads the extension by hand: the Chrome Web Store is not part of this plan.

## What it costs

Public prices for `eu-west-1`, read on 2026-12-29 and 30, in US dollars, **without VAT**, for 24 hours:

| | Price | 2 nodes | 3 nodes |
| --- | --- | --- | --- |
| Nodes, `m6a.xlarge` | $0.1926 an hour each | 9.24 | 13.87 |
| EKS | $0.10 an hour | 2.40 | 2.40 |
| NAT gateway and its address | $0.048 and $0.005 an hour | 1.27 | 1.27 |
| Disks: 100 GiB a node, about 30 GiB of volumes | $0.088 a GB-month | 0.67 | 0.96 |
| **Without the app's load balancer** | | **13.58** | **18.50** |
| Load balancer and its two addresses | $0.0252 and 2 × $0.005 an hour | 0.84 | 0.84 |
| **A day** | | **14.42** | **19.34** |
| **A month of 30.4 days** | | **438** | **588** |

Not in it: traffic through the NAT gateway ($0.048 a GB; image pulls and Claude), traffic out, the load balancer's
use, and ECR ($0.10 a GB-month).

- **The owner's $12 a day for the test cluster is too low**: it is about $14.40 with two nodes and $19.30 with three.
- **$13 to $18 for the live one holds with two nodes only.** With three it is about $19.30.
- **The number of nodes decides it**: each adds $4.91 a day. Nodes with public addresses instead of the NAT gateway
  would save about $1 a day, and put the agents' nodes on the internet: not worth it.
- **Two nodes is a guess** until step 1 is done. thopus requests about 1.1 CPU without its shared image runner, CI
  1.1, the image runner 1, and an agent 1 or more, of 8 CPUs. So `agentSandboxes.perNode` starts at 1.

**Claude for the build** comes on top. The owner's $10 to $40 is not confirmed: a plan alone cost $3.22 on average
([Cost](../operate/cost.md#what-a-plan-costs)), each issue has up to three tries of $5, and `hello` may add up to its
$10 limit. At $25 a day, a dearer build takes more days, and each is a day of cluster too. **The app's own use of a
model, for checking statements, is in none of these numbers.**

## What is made in AWS

| Resource | Count | Size |
| --- | --- | --- |
| EKS cluster, with 6 add-ons | 1 | Kubernetes 1.37 |
| EC2 instances, in one managed node group | 2 (or 3) | `m6a.xlarge`: 4 vCPUs, 16 GiB, amd64 |
| EBS volumes | 1 a node, 1 for Gitea, 1 per database, 1 for each agent at work | 100, 20, 1 and 1 GiB, `gp3` |
| VPC, with 4 subnets, 1 internet gateway, route tables and security groups | 1 | 10.42.0.0/16 |
| NAT gateway, with an Elastic IP address | 1 | |
| Network Load Balancer, only after `expose` | 1 | |
| ECR repositories | 1 per part with an image, about 2 or 3 | |
| IAM roles | about 5: cluster, nodes, VPC CNI, EBS CSI, ECR login | |
| CloudFormation stacks | about 5, made by eksctl | |
| Budgets | 2 | a day, a month |

Everything that takes tags gets `project=thopus` and `thopus-cluster=<name>`. The alerts count the whole account and
not the tag, so a forgotten resource without one counts too. They are hours late, and stop nothing.

### The AWS rights

- **To look:** [iam-read-only.json](../../deploy/eks/iam-read-only.json) is all that `check` and `leftovers` call.
- **To set up:** [iam-setup.json](../../deploy/eks/iam-setup.json), from eksctl's documented minimum, kept to
  `eu-west-1` and to roles named `eksctl-*`. Whoever may make such roles can give them any right, so treat it as an
  administrator's. It wasn't tried.

## Slack, against the code and the docs at v0.34.1

The brief's five scopes, the event `message.groups` and the app token's `connections:write` are what
[the guide](../guides/matrix.md#approve-in-slack) names and what `internal/adapters/slack` calls. What the brief
leaves out:

- Token rotation stays off.
- The Secret is `slack-bot` in the project's namespace, with the keys `botToken` and `appToken`.
- The Chat may name only the person who applies it, by the cluster's name for them. On EKS that is an AWS ARN with
  the account number in it, so `eks.sh chat` reads it at run time.
- Chat acts under that name alone, and the rights EKS gives an AWS identity may not follow. `chat.yaml` therefore
  binds the name to `thopus-ui-actions`. The Slack check shows whether that is enough.

## Risks

| Risk | What we do |
| --- | --- |
| #914 keeps every agent waiting | fix it first; else the owner's choice above |
| A new pod is open until the VPC CNI has set its policy, a second or so | accepted for the trial. Its strict mode needs a policy for every pod in the cluster |
| **The app shares the cluster with thopus.** The docs say not to: agents' code and CI run on the same nodes as the app and its database | the owner's choice for the trial. Before others use the live app, give it a cluster of its own |
| The image runner has seccomp off and runs Dockerfiles that agents write | one project, one owner. Rootless BuildKit was never run on Amazon Linux 2023 with thopus |
| One zone, one Gitea | an outage of the zone stops all of it. Back up before each upgrade |
| The Kubernetes API has a public address | it asks for an AWS login. `publicAccessCIDRs` could narrow it, which locks CloudShell out |
| A tag never moves in ECR | thopus never moves one either |

## What was checked, and what stays untested

Checked offline on 2026-12-30:

| Check | Result |
| --- | --- |
| `cluster.yaml` against eksctl 0.234.0's schema, and read by eksctl itself | no error; eksctl stopped at its first call to AWS, which was cut off on purpose |
| The published chart 0.34.1 with `values.yaml`, `helm template` | renders, with `--unfenced-agents=hold` and `--agent-sandboxes-per-node=1` |
| The render and our manifests, kubeconform for Kubernetes 1.36, ours also for 1.37 | no error |
| The Problems, the DeployTarget and the Chat against thopus's CRDs, their rules included | valid |
| `eks.sh`: shellcheck, and `eks_test.sh` on faked tools | pass |

Untested until step 3: everything that needs AWS, and so whether the IAM rights are enough, the add-ons' settings,
the ECR login, the image route, the load balancer, the teardown, Slack and the fence. Untested after it: many users,
a lost zone, an upgrade of Kubernetes or thopus on EKS, HTTPS, and more than one project.

## What only the owner can decide

1. **Yes 1**: a test cluster at about $14.40 a day with two nodes, plus Claude.
2. **#914**: fix and release first (recommended), or start with `UNFENCED=run`.
3. **Which AWS identity** runs it, and whether an agent may use a read-only key for step 2.
4. **The app's own model key**, its provider and its monthly limit. It is not the key that builds the app.
5. **Who may use the app**: the API needs a sign-in service before it answers. Google is the simplest with a Chrome
   extension.
6. **A domain**, for HTTPS on the live app. The trial can do without.
