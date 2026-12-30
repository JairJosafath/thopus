# The first real run: thopus on EKS, building a fact checker

Written 2026-12-30, from main at 46c2d9e88 and release 0.34.1.

**Status: written and checked offline. Nothing exists in AWS, and nothing was run.** Two blockers come first, then
the owner's yes.

## Goal

thopus runs on Amazon EKS and builds the owner's fact checker with real Claude, from the idea to a deployed
release, first on a test cluster that lives a few days. The live cluster then comes from the same files. In the
owner's words, the app is:

> A real-time fact checker. When someone watches a YouTube video, it checks whether the statements are true. The
> data is also stored, so it can easily be retrieved when other videos are watched.

No run on EKS, with a real Slack workspace or with a real deploy to AWS is on record
([Feature status](../reference/status.md)). This one is to be the first.

The setup is in [deploy/eks/](../../deploy/eks/README.md): one script, `eks.sh`, and the files it fills in.

## Two blockers to clear first

Fix both and release them before step 3. The first was read in code, never run; the second was seen on Kind.

- **[#914](https://github.com/JairJosafath/thopus/issues/914): agents would very likely never start.** The VPC CNI tells
  pods on a node apart only by their name up to the last hyphen. The three pods of thopus's fence check share that
  part, so the check proves nothing, and with `unfencedAgents: hold` every agent waits. Until it is fixed,
  `UNFENCED=run` starts them without a proven fence. That is not this plan's choice.
- **[#904](https://github.com/JairJosafath/thopus/issues/904): a part without an image is released without its files.**
  The built-in Gitea 1.27.3 skips the job that makes the release, so the browser extension would have no download.
  The Kind rehearsal tries `gitea.image.tag: 1.26.4-rootless`. If that works, it can go in `values.yaml` until the fix
  is out, on a new install only.

## Steps

| # | Step | Who | Done when |
| --- | --- | --- | --- |
| 1 | A short rehearsal on Kind, for the small bugs | the other session | thopus installs, #904's workaround is tried, and CPU, memory and disk are measured against [Size](#size) |
| 2 | `eks.sh check`, read only | whoever the owner lets sign in to AWS | each limit is above what the setup adds, and what runs in the account is known |
| | **Yes 1: create the test cluster** | the owner | said in words |
| 3 | The test cluster: `budget`, `up`, `install`, `chat` | whoever the owner names; the owner stores the Secrets | the checks below pass, or what failed is an issue |
| 4 | Use it as a user would, through the UI, from the idea to the app, with footage | a session, once the owner has let it on the cluster | the fact checker is done, as defined below |
| 5 | The results: text in `docs/screenshots/`, pictures in the pull request | an agent | each check has its output, and the status page says what was run |
| | **Yes 2: delete the test cluster** | the owner | said in words; what should stay is backed up |
| 6 | `eks.sh down`, and `leftovers` the next day | as step 3 | nothing of `thopus-trial` is left |
| | **Yes 3: create the live cluster** | the owner | said in words, with the measured cost |
| 7 | The live cluster: the same files, `CLUSTER=thopus-live TIER=production` | as step 3 | the checks pass again, and a version waits for the owner's yes |

Any later delete, of a cluster, a disk or an image, needs a yes of its own. `eks.sh` asks for the cluster's name
before it makes or deletes anything; that guards against a slip and is not the yes. [AGENTS.md](../../AGENTS.md)
keeps agents off every cluster, so a session works on this one only where the owner says so.

### The checks on the test cluster, in this order

| Check | How | Passes when |
| --- | --- | --- |
| Agent fence | [the check by hand](../install/requirements.md#check-the-network-plugin), then `eks.sh status` | the page loads without the policy and not with it, and `FenceEnforced=True` |
| Storage | `eks.sh status`; delete Gitea's pod | the claims are `Bound` on `gp3`, and Gitea is back with its repositories |
| ECR login | `install` runs it once; look again 13 hours later | `registryPassword` has a length, and a release copies its image after the first password has expired |
| Image route | `hello.yaml`, one web page | its pod runs an image whose name starts with the ECR registry |
| Slack | `status` in `#factcheck-general`, then `approve` under a spec | the answer comes, and the change goes on under the owner's name |
| The extension's release (#904) | open it in Gitea, under *Releases*, and download its files | the release exists and holds the built extension, with `manifest.json` in it, and Chrome loads it unpacked. A green release run is no proof: #904 shows one too |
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
| ECR passwords last 12 hours | A CronJob every 6 hours. Its AWS role may push below `<cluster>/` only, and its Kubernetes role may change one Secret only. There is no AWS key in the cluster |
| ECR has no repository until someone makes it | `eks.sh repositories` makes one per image. thopus's copy fails until then and is tried again |
| Only the app has a load balancer; Gitea and the UI are reached by port-forward | One Network Load Balancer, open to one address during the trial. EKS's built-in controller makes it: it gets critical fixes only, but needs no install. For more than this one, use the AWS Load Balancer Controller |
| Budgets | `dailyBudgetUSD: 25`, `taskBudgetUSD: 5`. Both are checked before a run, so a day can end above 25 |

eksctl makes and removes all of it from one file, with no state to keep.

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
- **Start with two nodes**, and add the third when pods wait: see [Size](#size).

**Claude for the build** comes on top. The owner's $10 to $40 is not confirmed: a plan alone cost $3.22 on average
([Cost](../operate/cost.md#what-a-plan-costs)), each issue has up to three tries of $5, and `hello` may add up to its
$10 limit. At $25 a day, a dearer build takes more days, and each is a day of cluster too. **The app's own use of a
model, for checking statements, is in none of these numbers.**

### Size

Requests of the published chart, rendered with `values.yaml`:

| | CPU | Memory |
| --- | --- | --- |
| thopus, Gitea and its shared runners | 1.16 | 1.5 GiB |
| The project's image runner | 1 | 2 GiB |
| The project's warm CI pods (read in the code, not rendered) | 1.1 | 2.1 GiB |
| Two agents that write code; the planner and the reviewer ask half | 2 | 4 GiB |
| **Together** | **5.3** | **9.6 GiB** |
| Two `m6a.xlarge` | 8 | 32 GiB |

Argo CD and Agent Sandbox request nothing. The EKS add-ons are not in the table: about 1 CPU, from memory and not
looked up. So two nodes hold one agent each, which is why `agentSandboxes.perNode` is 1, and leave little for builds
that use more than they ask. The 100 GiB node disk holds an image build's 20 GiB, the workspaces and the images.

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

The five bot scopes, the event `message.groups` and `connections:write` are what
[the guide](../guides/matrix.md#approve-in-slack) names and `internal/adapters/slack` calls. Two things to know: token
rotation stays off, and the Chat names its person as the cluster does, on EKS an AWS ARN with the account number.
`eks.sh chat` reads that at run time and gives the name its own rights, as EKS's may not reach chat.

## Risks

| Risk | What we do |
| --- | --- |
| A new pod is open until the VPC CNI has set its policy, a second or so | accepted for the trial. Its strict mode needs a policy for every pod in the cluster |
| **The app shares the cluster with thopus.** The docs say not to: agents' code and CI run on the same nodes as the app and its database | the owner's choice for the trial. Before others use the live app, give it a cluster of its own |
| The image runner has seccomp off and runs Dockerfiles that agents write | one project, one owner. Rootless BuildKit was never run on Amazon Linux 2023 with thopus |
| One zone, one Gitea | an outage of the zone stops all of it. Back up before each upgrade |
| The Kubernetes API has a public address | it asks for an AWS login. `publicAccessCIDRs` could narrow it, which locks CloudShell out |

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

1. **The three yeses** above, the first at about $14.40 a day with two nodes, plus Claude.
2. **Who signs in to AWS**, and whether a session may, for step 2 and for steps 3 and 4.
3. Before the fact checker can be used: **a model key for the app itself**, with a monthly limit, and **who may sign
   in** to its API. Google is the simplest with a Chrome extension.
4. Before the live app: **a domain**, for HTTPS.
