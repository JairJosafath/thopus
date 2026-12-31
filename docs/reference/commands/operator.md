# operator

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

The controller manager, which the chart runs. Most of its flags have a
[chart value](../../../dist/chart/values.yaml) that names them; give any other with
[`manager.args`](../../../dist/chart/values.yaml#manager-args). Prefer the value where there is one:
the chart puts some of its own flags after yours, and the last one wins. A list of your own replaces
the default list, so keep `--leader-elect` in it.

A flag takes one dash or two: `-name` and `--name` are the same.

## Flags

### `-agent-image`

string

The image an Agent without spec.image runs, such as the release's agent-go image: its next run and a resumed one use it, and the Agent's status.image says which it is. None: the Tasks of such an Agent wait, reason AgentImageUnknown.

### `-agent-sandboxes-per-node`

int

When above 0, how many agent sandboxes may run at once on each node they may run on (ready, not cordoned, matching `--sandbox-placement`'s nodeSelector and tolerating its taints), so adding nodes adds agents. 0: `--max-agent-sandboxes` alone.

### `-alert-drain-timeout`

duration, default `5s`

How long the operator, stopped by a signal, files the alerts it took and has not filed yet. It has to fit the pod's termination grace period: past it the kill cuts the drain, and what the inbox held then is lost unsaid.

### `-alerts-url`

string

The base address senders outside the cluster deliver alerts to, such as `https://alerts.example.com` through the chart's alert Ingress: each AlertSource's status.url is `<url>/alerts/<namespace>/<name>`. None: status.url starts with `--git-events-url`, the in-cluster address.

### `-chat-homeserver`

string

The Matrix homeserver of a Chat that names none, such as the chart's in-cluster one. None: each Chat names its homeserver.

### `-chat-slack-api-url`

string, default `https://slack.com/api`

Slack's Web API, which a Chat with host: slack makes its channels at and thopus-chat reads them from, such as GovSlack's.

### `-ci-go-cache`

string

Retired and ignored: see `--go-cache-storage-class`.

### `-ci-image-base`

string

The toolchain image a scaffolded GitHub check on the base toolchain runs in when the repository's `THOPUS_CI_IMAGE_BASE` Actions variable is empty, pinned to a tag or digest, such as the release's base image. None: the base image of the operator's own release on ghcr.io/jairjosafath/thopus.

### `-ci-image-go`

string

The toolchain image a scaffolded GitHub check on the go toolchain runs in when the repository's `THOPUS_CI_IMAGE_GO` Actions variable is empty, pinned to a tag or digest, such as the release's go image. None: the go image of the operator's own release on ghcr.io/jairjosafath/thopus.

### `-ci-runner-start-limit`

duration, default `30m0s`

How long a pod of a project's CI runner pool may take to start its runner, its image pull and the copy of its build cache included, before it is replaced. Longer for a node with a slow line.

### `-closed-range`

value

An IPv4 address block to close to agents, CI jobs and test environments over HTTPS, besides 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, which are always closed: such as 100.64.0.0/10. A block with public addresses is refused. Repeatable. Default none; the chart passes its closedRanges.

### `-cluster-dns`

value

Where cluster DNS runs, which the agent and CI fences let port 53 out to: namespace/key=value\[,key=value\] (a namespace and pod labels) or an address block inside the private ranges (169.254.20.10/32 for NodeLocal DNSCache; a bare address means /32). Repeatable. Default kube-system/k8s-app=kube-dns.

### `-cluster-people`

int, default `10000`

How many people at the same moment this cluster is good for: above it, a plan puts an app on AWS when the person has an account there, and else asks about one. The default is an estimate for a cluster of one machine; set more for a larger cluster and less for a smaller one.

### `-enable-http2`

boolean

If set, HTTP/2 will be enabled for the metrics and webhook servers

### `-external-recheck`

duration, default `30s`

How often a Task whose run is outside the cluster reads its issue's markers when no delivery of the Git host wakes it.

### `-fence-check`

boolean, default `true`

Check whether the cluster enforces the NetworkPolicy that fences agents, with three small pods of the operator's own image in its namespace, and say so on each Project (condition FenceEnforced).

### `-fence-check-interval`

duration, default `1h0m0s`

How long an answer of `--fence-check` is good for, 5m or more. A change of the nodes, an open fence and a check that couldn't tell are looked at sooner.

### `-git-events-bind-address`

string, default `0`

The address the receiver of the Git host's deliveries binds to, such as :8082, on the leader. Leave as 0 to receive none: the operator polls the host.

### `-git-events-url`

string

The base address the Git host delivers events to, such as `http://thopus-git-events.<namespace>.svc:8082`: each GitProvider's hook delivers to `<url>/git-events/<namespace>/<name>`. None: no hook, and the operator polls the host.

### `-go-cache-access-mode`

string, default `ReadWriteMany`

The access mode of each Go build cache claim: ReadWriteMany, so pods on every node share it, or ReadWriteOnce, for a cluster of one node.

### `-go-cache-size`

string, default `10Gi`

The size of each Go build cache claim (`--go-cache-storage-class`).

### `-go-cache-storage-class`

string

When set, the StorageClass of each project's two Go build cache claims: one its agent sandboxes share, one its CI runner pods share, so a round or a job compiles only what changed, whichever node it lands on. They are the Project's, deleted with it. Empty: no claims, and pods build on their image's warm cache. Never one claim for both: agents run untrusted code, and Go trusts its cache.

### `-go-proxy`

string, default `https://proxy.golang.org`

The Go proxy asked whether go get finds a released Go module whose path is outside thopus.local/; off asks none, and the Crew's own GitHub source tag is the answer.

### `-health-probe-bind-address`

string, default `:8081`

The address the probe endpoint binds to.

### `-jira-api-url`

string, default `https://api.atlassian.com`

Atlassian's API gateway, which a Problem's request source on Jira Cloud is read and answered at, with the site's cloud ID: `<url>/ex/jira/<cloudID>`.

### `-kubeconfig`

string

Paths to a kubeconfig. Only required if out-of-cluster.

### `-leader-elect`

boolean

Enable leader election for controller manager. Enabling this will ensure there is only one active controller manager.

### `-leader-elect-lease-duration`

duration, default `1m0s`

How long the leader's lease lasts. It renews within two thirds of that, retrying every twelfth. The client default of 15s ends the manager whenever the API server stalls for 10s, which a busy single-node cluster does while agents and CI run.

### `-linear-api-url`

string, default `https://api.linear.app/graphql`

Linear's GraphQL address, which a Problem's request source on Linear is read and answered at.

### `-max-agent-sandboxes`

int, default `1`

How many agent sandboxes may run at once, across all projects; 0 means no limit. Each runs an agent and its checks, which is heavy on a small cluster. With `--agent-sandboxes-per-node`, it caps their sum.

### `-metrics-bind-address`

string, default `0`

The address the metrics endpoint binds to. Use :8443 for HTTPS or :8080 for HTTP, or leave as 0 to disable the metrics service.

### `-metrics-cert-key`

string, default `tls.key`

The name of the metrics server key file.

### `-metrics-cert-name`

string, default `tls.crt`

The name of the metrics server certificate file.

### `-metrics-cert-path`

string

The directory that contains the metrics server certificate.

### `-metrics-secure`

boolean, default `true`

If set, the metrics endpoint is served securely via HTTPS. Use `--metrics-secure`=false to use HTTP instead.

### `-model-price`

value

A model's price, `<model>=<input>,<output>[,<cache read>,<cache write>]` in US dollars per million tokens: a run whose agent reports tokens, on that model, gets a cost worked out from them, marked estimated, in place of one the agent reports. Repeatable. None: a run that reports no cost counts as one without.

### `-model-proxy-url`

string

The model proxy's URL, such as `http://c4-model-proxy.<namespace>.svc:8080`: an agent sandbox whose Agent names a `--shared-secret` Secret holds no token and reaches Claude through it. None: no shared token.

### `-model-servers-dir`

string

The directory with the list of model servers, a file per server: ConfigMap thopus-models, which the model proxy reads too. A run on a server of the list costs what the list says when its model has no `--model-price`, and waits when the list has no price for it and a budget limits it. None: no list.

### `-model-upstream`

value

The name of an upstream the model proxy was given by the install, which wins over a server of the list with the same name. Repeatable.

### `-sandbox-checkpoint-storage-class`

string

The StorageClass of each agent sandbox's checkpoint volume, where an interrupted run is saved to resume in place; empty means the cluster's default class. none gives sandboxes no checkpoint volume, for a cluster without a class to provision one: an interrupted run then runs again.

### `-sandbox-go-cache`

string

Retired and ignored: see `--go-cache-storage-class`.

### `-sandbox-placement`

string

Where agent sandboxes run unless their Agent says: a JSON object of nodeSelector, tolerations, affinity and runtimeClassName, as a pod spec spells them, such as {"nodeSelector":{"pool":"agents"}}. Each field an Agent sets replaces the install's.

### `-sandbox-workspace-memory`

string

When set, such as 3Gi, each agent sandbox's workspace is in memory, up to this size, instead of on the node's disk; it counts against the Agent's memory limit. On a small cluster, checks writing to the disk etcd uses stall the API server.

### `-scaffold-settle`

duration, default `10s`

How long a new Unit waits after its creation before it is scaffolded, so what is applied with it is there; 0 scaffolds at once.

### `-session-binary-url`

string

URL of a linux thopus-session binary for the feature to download; ${arch} becomes amd64 or arm64.

### `-session-feature`

string, default `local`

How scaffolded devcontainers get the Session client: local (write the feature into each repository), none, or a feature reference such as an OCI image.

### `-session-stale-after`

duration, default `2m0s`

How long a Session may go without a heartbeat before it is marked Stale.

### `-shared-pull-secret`

value

An image pull Secret in the operator's namespace to copy into every project namespace labeled factory.thopus.io/shared-secrets=true; repeatable. None: no pull Secret is shared.

### `-shared-secret`

value

The Agents' token Secret in the operator's namespace (`POD_NAMESPACE`), such as claude-credentials, read by the model proxy and never copied: an Agent in a project namespace labeled factory.thopus.io/shared-secrets=true whose credentialsSecretRef names it is on the factory's shared token; repeatable, needs `--model-proxy-url`. None: every Agent's Secret is its project's own.

### `-starter-cronjob`

string

The install's suspended CronJob, as namespace/name, that the operator makes a Job from for each Project with spec.starter, and again after an upgrade. None: no Project gets a starter, and its condition Started says so.

### `-starter-role`

string

The ClusterRole that the ServiceAccount of `--starter-cronjob` has in the Project's namespace while its Job runs.

### `-test-environment-runner-url`

string

Where a remote TestEnvironment's machine that runs a CI job downloads the CI runner, an https:// address in which ${arch} becomes amd64 or arm64, with a SHA256SUMS next to it, such as the CI runner the release attaches beside thopus-env. None: no remote environment runs CI jobs.

### `-test-environment-tools-image`

string

The image holding thopus-env at /usr/local/bin/thopus-env, such as the release's thopus-agent image: a local TestEnvironment's lease pods copy it in. None: no local environment can be leased.

### `-test-environment-tools-url`

string

Where a remote TestEnvironment's machines download thopus-env, an https:// address in which ${os} becomes linux or darwin and ${arch} amd64 or arm64, with a SHA256SUMS next to it, such as the release's thopus-env-${os}-${arch}. None: no remote environment can be leased.

### `-ui-service-account`

string

The UI's ServiceAccount, as namespace/name, let read the pods and their metrics in every project namespace for the Factory view's health. None: the UI sees no agent sandboxes.

### `-ui-settings-group`

value

A group whose members may do the same as a `--ui-settings-user`; repeatable. None: no group may.

### `-ui-settings-role`

string

The ClusterRole that `--ui-settings-user` and `--ui-settings-group` get in each project namespace.

### `-ui-settings-user`

value

A user who may change every project's settings from the UI: the operator binds them to `--ui-settings-role` in each project namespace, while the cluster enforces the admission policies that bound it; repeatable. None: no user may.

### `-unfenced-agents`

string, default `run`

What agents do in a cluster that `--fence-check` hasn't found to enforce NetworkPolicies: run, and each Task that ran in one that ignores them says so, or hold, and none starts until a check finds them enforced. A run outside the cluster never waits for it.

### `-webhook-cert-key`

string, default `tls.key`

The name of the webhook key file.

### `-webhook-cert-name`

string, default `tls.crt`

The name of the webhook certificate file.

### `-webhook-cert-path`

string

The directory that contains the webhook certificate.

### `-webhook-cert-secret`

string

The Secret in the operator's namespace the webhook certificate is kept in; needs `--webhook-service`.

### `-webhook-port`

int, default `9443`

Port the webhook server listens on. Defaults to 9443. Set -1 to disable the webhook server.

### `-webhook-service`

string

The manager's webhook Service in the operator's namespace (`POD_NAMESPACE`): the operator issues the webhook certificate for `<service>.<namespace>.svc` into `--webhook-cert-secret` and patches its CA into the factory.thopus.io CRDs that convert by webhook. None: no webhook server, unless `--webhook-cert-path` names certificates.

### `-zap-devel`

boolean, default `true`

Development Mode defaults(encoder=consoleEncoder,logLevel=Debug,stackTraceLevel=Warn). Production Mode defaults(encoder=jsonEncoder,logLevel=Info,stackTraceLevel=Error)

### `-zap-encoder`

value

Zap log encoding (one of 'json' or 'console')

### `-zap-log-level`

value

Zap Level to configure the verbosity of logging. Can be one of 'debug', 'info', 'error', 'panic' or any integer value > 0 which corresponds to custom debug levels of increasing verbosity

### `-zap-stacktrace-level`

value

Zap Level at and above which stacktraces are captured (one of 'info', 'error', 'panic').

### `-zap-time-encoding`

value

Zap time encoding (one of 'epoch', 'millis', 'nano', 'iso8601', 'rfc3339' or 'rfc3339nano'). Defaults to 'epoch'.
