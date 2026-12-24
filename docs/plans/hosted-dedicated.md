# A cluster for one customer

Step 6 of [open-and-hosted.md](open-and-hosted.md), the roadmap. Written
2026-12-09 from main at 9b2ad09. Issues: one per agent step below, #611 to
#617.

**Status: the agents' steps are done (2026-12-09); the owner's are open.**
Steps 1 to 7 are merged and #611 to #617 are closed. What is left is
[For the owner](#for-the-owner), below: it needs accounts, money, a
signature or a cluster, so the plan stays here, not in `docs/plans/done/`,
until the owner's steps 1 to 5 are done for one customer.

## Goal

The owner sells thopus run for one customer on a cluster of its own. The
roadmap's step 6 is done when:

- one command and a values file make a customer's install;
- an upgrade, a backup and a restore are written procedures;
- single sign-on works with the customer's provider;
- what one customer costs a month is measured.

Agents build everything here that needs no account of the owner's, in the
open and off by default. The owner registers, prices, signs, runs and
measures (*For the owner*, below).

## Where we stand (main at 9b2ad09)

**The roadmap's decisions this plan keeps** ([open-and-hosted.md](open-and-hosted.md)):

- Everything is open; what is paid is running it (decision 1). Nothing here
  is held back, and a self-hosted team can use every piece.
- The hosted code lives in this repository, off by default (decision 5).
  Only the owner's AWS configuration, the customers and the secrets stay in
  a private repository.
- The offer is one cluster for one customer, in an AWS account of the
  owner's organization that holds nothing else, at a flat price
  (decision 6). The install is the chart as anyone installs it; nothing in
  the chart or the operator learns that the owner's clusters are EKS. The
  customer brings the model key and says which Git host.
- Agents build the hosted service and never run it (decision 8).

**What the chart already does** (`dist/chart/values.yaml`,
[operations.md](../getting-started/operations.md)):

- **The install** is `helm install` of the chart, after Agent Sandbox and
  two namespaces made by hand ([getting-started.md](../getting-started.md),
  *1. Install the factory*). `hack/quickstart.sh` wraps it for Kind only.
  There is no profile for a production install: each choice below is a
  value someone has to know to set.
- **The upgrade** is `helm upgrade --reuse-values`, safe while Tasks run
  ([operations.md](../getting-started/operations.md#upgrading)).
  `hack/upgrade-break.sh` names an API break between two releases from
  `test/compat/breaks.txt`; Verify Release uses it, nothing else does.
- **Single sign-on, in the UI only.** `ui.auth.oidc` (UI v2 step 8, #574):
  authorization code with PKCE at any issuer, every write impersonated as
  `oidc:` + the verified email and groups, `actionGroups` bound to
  `thopus-ui-actions` ([operations.md](../getting-started/operations.md#ui-actions-behind-an-ingress)).
  `ui/test/decide.e2e.mjs` already has a fake issuer. The chart's Gitea has
  its own accounts: a customer's people who read an issue or review a pull
  request there sign in with a Gitea password the seed never made for them.
- **Surviving a node.** `manager.replicas`, `ui.replicas`,
  `gitea.persistence.storageClassName`, `gitea.database` and
  `checkpointStorageClass` are the settings for it
  ([operations.md](../getting-started/operations.md#when-a-node-goes-away)).
- **No backup.** The only word on it is "`gitea dump` and a restore do",
  for moving SQLite to a server. The factory's objects and their status are
  in the API server and nowhere else.
- **The agents' key** is Secret `claude-credentials`, made with `kubectl`
  by whoever installs ([getting-started.md](../getting-started.md#2-the-agents-token)).
  The UI writes no Secret.
- **Numbers.** `thopus-session report` writes the factory's numbers over a
  period; the operator's metrics include `thopus_tasks_cost_usd`, what the
  model cost on the customer's key. Nothing reports what the install itself
  uses: nodes, sandbox time, storage.

## Decisions, and why

1. **The customer's install is a profile anyone can use, in
   `deploy/dedicated/`.** Three files: `values.yaml`, the settings every
   install for one team in production shares; `customer.example.yaml`, the
   few a customer differs in; and `install.sh`. With them sit `backup.sh`
   and `restore.sh` (decision 6).
   - **Why a directory and not chart defaults.** The chart's defaults are
     the quickstart's: one node, Kind, no Ingress. Changing them would
     break the five-minute first run.
   - **Why not `hack/`.** `hack/` is the project's own tooling. This is
     what a user runs against their cluster, so it gets a place of its own
     that [docs/dev/structure.md](../dev/structure.md) names.
   - **Why open.** It is "thopus for a team in production", whoever runs
     it. Decision 1 of the roadmap: the profile is open, and the owner's
     service is the owner running it.
2. **The profile names no cloud.** The owner's EKS choices (a `gp3` class,
   an AWS load balancer, an IAM role) go in the customer's file, which
   lives in the owner's private repository. A test refuses an AWS-only
   name in the profile (step 1).
   - **What the profile does set.** OIDC on for the UI and Gitea;
     `ui.actions.enabled`; an Ingress for each with TLS; two operator
     replicas with a spread. It also sets a network StorageClass as a
     required value for Gitea and the checkpoints, since a node-local class
     loses the data with the node.
   - **What the customer's file sets.** The host names, the issuer and
     client, the StorageClass and the Ingress class, the Git host (the
     chart's Gitea by default, or GitHub through `gitProviders` and
     `gitea.enabled: false`, [github-host.md](done/github-host.md)) and the
     projects.
   - **No Secret values in either file.** Both name Secrets that exist
     before the install, so the customer's file can sit in Git.
3. **One command: `deploy/dedicated/install.sh -f customer.yaml
   --version X.Y.Z`, the same for install and upgrade.** It runs these
   steps, each idempotent:
   1. Check the tools and the context, and print the cluster it will
      change.
   2. Apply the pinned Agent Sandbox with its patch.
   3. Make the namespaces.
   4. Refuse, naming each, the Secrets the values name that don't exist,
      without reading their values.
   5. Refuse a version across an API break (`hack/upgrade-break.sh`, moved
      or copied where the install can reach it).
   6. Run `helm upgrade --install` with the profile and the customer's
      file, and wait.
   7. Check the result: pods ready, the GitProviders `Ready`, the UI's and
      Gitea's hosts answering.

   - **Why one command for both.** An upgrade that is a different command
     from the install drifts from it. `--reuse-values` hides what the
     customer's file says now; the file in Git is the truth, so the script
     never reuses values.
   - **Why a script and not a Helm plugin or a Go binary.** Its steps are
     `kubectl` and `helm`, as the getting-started guide's are, and
     `hack/quickstart.sh` already has the style and the shell tests.
4. **Single sign-on is one issuer for the UI and Gitea.**
   - **Gitea.** A chart value, `gitea.auth.oidc`, makes the seed add Gitea's
     OpenID Connect sign-in (`gitea admin auth add-oauth --provider
     openidConnect`, kept up to date by `update-oauth`). It also signs a
     person up on first sign-in, maps the provider's groups to the
     organization's teams (`groupTeamMap`) and turns password sign-up off.
   - **Why Gitea too.** Without it, a customer's people get a second
     account to manage, and the customer's offboarding doesn't reach it.
   - **One issuer, two clients.** The UI and Gitea are two clients at the
     customer's provider, each with its own redirect URL and Secret. A
     shared client would need both redirect URLs on it, and taking one away
     would take the other with it.
   - **The provider is generic OIDC, tested against a fake issuer.**
     Entra ID, Okta, Google Workspace and Keycloak differ in the groups
     claim and the scopes. The guide gives a few lines on each; no test
     names one. The customer's real provider is checked by a person on the
     customer's install (*For the owner*, step 5).
   - **On GitHub.** A customer whose Git host is GitHub signs in to GitHub
     with GitHub's own sign-in; only the UI is thopus's to wire.
5. **The customer's people use the UI and the Git host; the cluster's API
   is the owner's.**
   - **Why.** The owner runs the cluster and answers for it, and the
     customer's people outside it are outside the fence. Every write the UI
     makes is still the person's, through impersonation and the customer's
     RBAC.
   - **What it leaves out.** `kubectl` for the customer, the Session client
     and external Agents (`cmd/thopus`) need the API. They wait until a
     customer asks for them; then the owner's infrastructure gives the API
     server the customer's issuer, and nothing here changes.
6. **A backup is the Git host's data and the factory's objects with their
   status; a restore goes onto a new cluster made by `install.sh`.**
   - **The Gitea part.** `gitea dump` of the repositories, issues,
     packages, images and database, from the running pod. It works on
     SQLite and on a database server, onto any StorageClass and any cloud.
     A volume snapshot does neither.
   - **The objects.** Every `factory.thopus.io` object, spec and status,
     without `uid`, `resourceVersion` and `ownerReferences`. Children name
     their parent in `spec`, so the operator sets the owner references
     again.
   - **Why status is kept.** A Unit is scaffolded once. Restored without
     its status it would be scaffolded a second time over its own
     repository. `restore.sh` writes status through the status
     subresource. A spec (step 5) shows that a Unit restored with its
     status opens no new repository and writes no file.
   - **Secrets are listed by name, never written.** The model key, the
     OIDC clients' secrets and the GitHub App's key come back from where
     they came from. The Gitea tokens come back with Gitea's database.
   - **Where a backup goes is a setting.** The scripts write to a
     directory; copying it off the cluster (to S3, for the owner) and
     running it on a schedule are whoever runs it. No bucket is in the
     open code.
   - **Running Tasks.** A backup is taken while they run. A restored
     `Running` Task whose Sandbox is gone runs its round again from its
     branch, as after any lost sandbox. Step 5's spec holds whatever the
     operator does, and fixes it if it loses the round.
7. **An upgrade is `install.sh` with the new version, after a backup.**
   - **Across a break.** The script refuses a version across an API break,
     because a customer's objects don't survive one (v0.33.0 replaced the
     C4 kinds with no migration). Until a break ships a migration, the
     procedure is: back up, install the new version on a new cluster, and
     bring the customer's work over as the break's notes say.
   - **Where it is written.** The procedure goes in
     [operations.md](../getting-started/operations.md), *Upgrading*, for
     every install, not only the owner's.
8. **The customer sets the model key in the UI, write-only.**
   - **Why.** The roadmap says the customer brings the model key (decision
     6). Without this, the key travels to the owner by mail or chat and the
     owner types it into the cluster, and every rotation is a ticket. This
     way it never passes through the owner's hands.
   - **How.** A UI action, made as the signed-in person, sets one key of
     the Secrets the chart lists in `ui.credentials` (by default
     `claude-credentials`) with a JSON merge patch. ClusterRole
     `thopus-ui-credentials` grants `patch` on those names only, bound with a
     RoleBinding in the release namespace to `ui.auth.oidc.credentialGroups`.
     RBAC can narrow `patch` by name but not `create`, so the Secret exists
     before the person writes it: the UI's ServiceAccount makes it, empty.
   - **As built (#614), and why it differs from the first draft.** `patch`,
     not `update`: an update sends the whole Secret, so without reading it
     the UI would wipe its other keys (an OpenAI key beside the Claude
     token). The UI makes the empty Secret, not the chart: a Secret the
     chart rendered would clash with one an install already made with
     `kubectl` (Helm refuses to adopt it), and Helm, Argo CD and Flux would
     own and could reset what a person wrote (the `secrets` skill: the pod
     that needs a Secret makes it). A RoleBinding, not a ClusterRoleBinding,
     so a project's Secret of the same name stays out of reach. To show
     whether and when a key is set without reading it, the UI asks the API
     for the Secret's metadata only and reads `managedFields`.
   - **What it never does.** The UI never reads a Secret back: it shows
     only whether a key is set and when.
   - **The proxy.** The model proxy already answers 503 while the Secret
     has no key, so an empty Secret is the state "not set yet".
   - **Off by default.** A self-hosted user gets it by setting the value.
9. **The cost is measured from the AWS bill. What drives it is reported by
   `thopus-session report`.**
   - **Why the bill.** Each customer has an AWS account of its own
     (roadmap decision 6), so the account's bill is the number, and only
     the owner can read it.
   - **What the open code adds: what the install used over a period,**
     with no price and no cloud:
     - the nodes by `node.kubernetes.io/instance-type` and hours;
     - the requests of the release's pods, the baseline that runs with no
       work;
     - sandbox hours from the Tasks' runs;
     - the CI runners' pod hours;
     - the volumes' GiB.
   - **An estimate, if given prices.** `--prices prices.yaml`, the owner's
     own figures per instance type, GiB-month and load balancer, turns the
     usage into a month's estimate.
   - **Why both.** The owner compares the estimate with the bill. The
     split between the baseline and the sandbox hours is what a flat price
     and a later metered one are set from. Model spend stays the customer's,
     on their key, and is reported beside, from `thopus_tasks_cost_usd`.
   - **Where the arithmetic lives.** In `internal/model`, as a pure
     function with table tests; the command only reads the cluster.

## Steps

Each is one issue, one builder and one pull request with `make check`. No
step needs a cluster or an account; the tiers are those of
[AGENTS.md](../../AGENTS.md).

1. **#611: The profile and the customer's values file (done).** Needs nothing.
   - **What.** `deploy/dedicated/values.yaml` and `customer.example.yaml`,
     as decision 2 says.
   - **Where.** Also `docs/dev/structure.md`, and a page,
     `docs/getting-started/dedicated.md`, *A production install for one
     team*, linked from the guide's index. `hack/validate-yaml.sh` renders
     the chart with both files.
   - **Tests.**
     - Tier 1: a Go test in `test/chart/` renders the chart with both
       files. It checks the UI's OIDC and actions on, an Ingress for the UI
       and Gitea with TLS, two operator replicas, and a StorageClass set
       for Gitea and the checkpoints. It checks that no value holds a
       Secret's data, and that the profile names nothing AWS-only (`gp3`,
       `alb`, `eks.amazonaws.com`, `arn:`).
     - Tier 1: the chart refuses the profile without the customer's host or
       StorageClass, naming the value.
     - Tier 2: the render passes `make validate-yaml`.
   - **Done when.** `helm template` with the two files gives an install
     that needs only the customer's values to apply, and the page says
     what each customer value is.
   - **As built.** The chart had no Ingress for the UI, so it gained
     `ui.ingress` (off by default, always TLS, its host joining the hosts
     the UI answers). The refusal is a chart value, `requiredValues`: the
     dotted paths the profile lists, refused by name while empty, so any
     profile can name what only its user gives. The UI stays one replica:
     the chart refuses more with OIDC on. The profile's Gitea sign-in lines
     are #613's.
2. **#612: The install command (done).** Needs step 1.
   - **What.** `deploy/dedicated/install.sh`, decision 3's steps, with
     `--dry-run` printing what it would run.
   - **Where.** `deploy/dedicated/`. Its shell test sits where `make
     test-hack` finds it; the step extends `hack/test-hack.sh` to
     `deploy/` if needed. The page from step 1 gets the command.
   - **Tests.** Tier 1, shell tests with a fake `kubectl` and `helm` on
     `PATH`, in the style of `hack/quickstart_test.sh`:
     - a missing Secret is refused by name, and its value is never read;
     - a version across a break is refused, with the break's reason;
     - a second run changes nothing;
     - the `helm` call carries the profile, then the customer's file, and
       never `--reuse-values`;
     - the check at the end fails when a GitProvider isn't `Ready`.
   - **Done when.** `install.sh -f customer.example.yaml --version X.Y.Z
     --dry-run` prints the whole install. The tests show each refusal.
   - **As built.**
     - **What it checks comes from the chart.** A template,
       `templates/profile/install-needs.yaml`, renders ConfigMap
       `thopus-install-needs`: the namespaces made before the install, the
       Secrets the values name that nothing in the release makes (not one
       cert-manager makes for an Ingress with its annotation, nor the model
       key the UI makes with `ui.credentials`), and the addresses to check.
       The script reads it with `helm template --show-only` from the clone's
       chart, offline, so the knowledge of which value names a Secret sits
       beside the values and a `test/chart` spec holds it; the ConfigMap in
       the cluster says the same to #615's backup.
     - **The clone is the release.** `--version` defaults to the clone's
       chart version and refuses another: the profile, the needs and the
       break list are that release's. Upgrading is checking out the new tag
       and running its `install.sh`.
     - **The order changes the cluster last.** The version gate runs before
       anything is made, then the namespaces, then the Secret refusal, so a
       refused run leaves at most the namespaces; Agent Sandbox and the
       release come after. The script also refuses a version below the
       installed (`helm rollback` or a restore, #616).
     - **Gitea's namespace is made first.** The profile sets
       `gitea.createNamespace: false`, as the guide's install does, so the
       Secrets Gitea reads (its sign-in's client secret) can exist before
       the release.
     - **Agent Sandbox once per version.** Re-applying `sandbox.yaml` would
       undo the patch and roll the controller twice on every run, so an
       annotation on `agent-sandbox-system` records the version applied and
       patched, and a second run leaves it alone.
     - **"GitProviders `Ready`".** GitProvider has no `Ready` condition; the
       check holds each to what the operator can tell: `status.operatorLogin`
       read from the host (its token and URL work) and `AgentAccess` True.
     - **The addresses answer** when they return anything but a server error
       (the UI sends a person not signed in to the issuer). Both checks retry,
       `THOPUS_CHECK_TRIES` times `THOPUS_CHECK_SLEEP` seconds apart.
     - **Where the test runs.** `deploy/dedicated/install_test.sh`;
       `hack/test-hack.sh` runs the tests under `deploy/` too.
3. **#613: Single sign-on for Gitea, and one issuer for the UI and Gitea.
   (done)** Needs step 1 for the profile's lines only; the chart part can
   start at once.
   - **Built.** Gitea has no API for sign-in sources, so the chart's Gitea
     pod adds or updates the sign-in with Gitea's CLI in its setup container
     on every start (`dist/chart/files/gitea-oidc.sh`, which
     `hack/gitea-local.sh oidc` runs in the tests); the seed Job makes the
     teams `groupTeamMap` names, since Gitea only puts people in teams that
     exist. The values add `name` (the redirect URL's part, `sso`) and
     `existingSecretKey` to the issue's list. A first start refuses an
     issuer that doesn't answer; later starts keep the last settings, so an
     issuer's outage never stops the Git host. The profile sets the
     Secret's name, the customer's file the issuer, Gitea's client and a
     `groupTeamMap`, and both are required values.
   - **What.** Decision 4: `gitea.auth.oidc` (`issuerURL`, `clientID`,
     `existingSecret`, `scopes`, `groupsClaim`, `groupTeamMap`,
     `adminGroup`). The seed adds or updates the sign-in, signs a person up
     on first sign-in and turns password sign-up off while it is set.
     Unset, Gitea is as today.
   - **Where.** The chart's Gitea templates and the seed (`hack/seed/`),
     the profile, the dedicated page, and a section in
     [operations.md](../getting-started/operations.md), *Single sign-on*.
     That section has a few lines for each of Entra ID, Okta, Google
     Workspace and Keycloak: the groups claim, the scopes, the redirect
     URLs. `docs/design.md`'s table of what the chart makes gets the row.
   - **Tests.**
     - Tier 1: chart renders, set and unset.
     - Tier 3, `make test-gitea` and `make seed-local`: a fake OIDC issuer
       (discovery, keys, token endpoint, in the style of
       `ui/test/decide.e2e.mjs`'s) on localhost.
       - The seed adds Gitea's sign-in for it, and a second seed run
         changes nothing.
       - A sign-in through it makes the user and puts them in the team
         their group maps to.
       - Password sign-up is refused.
   - **Done when.** A person of the customer's provider signs in to the UI
     and to Gitea with one account, against the fake issuer in the tests.
4. **#614: The model key from the UI, write-only.** Needs nothing. **Done.**
   - **What.** Decision 8: `ui.credentials` (default
     `[claude-credentials]`, off unless `ui.auth.oidc` and
     `ui.credentials` are set), the empty Secrets the UI makes, and
     ClusterRole `thopus-ui-credentials` with `patch` on those names. It
     is bound in the release namespace to `ui.auth.oidc.credentialGroups`. A settings page shows
     each key as set or not set, and when it was set, and takes a new one.
   - **Where.** `ui/` (server and page), the chart's UI templates,
     [operations.md](../getting-started/operations.md), and
     `docs/design.md`'s UI section.
   - **Tests.**
     - The UI's check (`make ui-test`): the server never returns a
       Secret's data, a write is made impersonated, and a person outside
       the groups is refused.
     - Tier 1: the chart's role names only the listed Secrets and only
       `patch` (decision 8, *As built*).
     - Tier 4: the generated role grants nothing more; a role naming the
       `secrets` resource is the one the test allows.
     - The model proxy answers 503 on the empty Secret and serves once it
       is written (`internal/modelproxy`).
   - **Done when.** A signed-in person in the credential groups sets the
     key and the agents run on it. Nobody can read it back through the UI.
5. **#615: Backup and restore (done).** Needs nothing; step 2's `install.sh` makes
   the new cluster a restore goes onto, and the procedure names it once
   step 2 is in.
   - **What.** Decision 6: `deploy/dedicated/backup.sh --to DIR` and
     `restore.sh --from DIR`.
     - The backup holds the `gitea dump`, every `factory.thopus.io`
       object with its status and the names of the Secrets the install
       needs.
     - The restore loads the dump into the new install's Gitea, then
       applies the objects, parents first, and their status through the
       status subresource.
     - Both refused a chat homeserver they didn't cover, naming it, until
       #754 added it (below).
   - **Where.** `deploy/dedicated/`, and *Backup and restore* in
     [operations.md](../getting-started/operations.md) for every install.
     That section says what is kept, what comes back from elsewhere, how
     long a restore takes, and how to try one.
   - **Tests.**
     - Tier 1: shell tests with fakes. Objects are written without `uid`,
       `resourceVersion` and `ownerReferences`; a Secret's data is never
       written; the restore's order is parents first.
     - Tier 3: on a local Gitea, a dump of an organization with a
       repository, an issue and a package, restored into a fresh one,
       gives the same.
     - Tier 4 (envtest), with the issue named in each spec:
       - A Unit restored with its status opens no repository and pushes
         nothing (the fake Git host records no call that writes).
       - A restored child gets its ownerReference again.
       - A restored `Running` Task whose Sandbox is gone runs its round
         again and does not fail. If it fails today, the step fixes it.
   - **Done when.** The procedure is written, and the specs show a
     restored install carries on without scaffolding again.
   - **Built, and the choices it made.**
     - The restore scales the operator to zero until every status is
       back, and keeps its replicas in an annotation for a run again. A
       status written after the object leaves a moment in which the
       operator sees a Unit without one; it would scaffold it again, and a
       Task it would start from round 1. Stopping it covers every kind at
       once, with no change to the operator.
     - The dump's `app.ini` comes back with the data: the database's
       encrypted fields need its secret key, and the chart's settings are
       applied over it when Gitea starts. The restore then runs the seed
       again (a copy of the newest seed Job), which replaces the project
       tokens the restored database doesn't know.
     - With SQLite the database is in the dump's data. With a database
       server the restore stops after the files: a person loads
       `gitea-db.sql` with the server's client, and runs it again.
     - The envtest specs play the restore on the running operator: a gate it
       already has (the scaffold's settle window, a missing Agent) stands
       in for it being down until the status is written. The fake Git host
       records each call that writes to a repository (`fake.Git.Writes`).
     - The shell test is `deploy/dedicated/backup_test.sh`, where `make
       test-hack` finds it; the tier 3 round trip is `make
       test-backup-gitea`, outside `make check`, as `make test-gitea` is.
     - The new cluster is made by `install.sh` (#612) with the same
       values file, or by the chart as the guide installs it; the
       operations page names both.
   - **#754: what was lost without a word.**
     - **The chart refuses an upgrade across a break itself,** since the
       documented way is `helm upgrade`. It reads the installed version from
       its manager Deployment's `helm.sh/chart` label with `lookup`, and its
       own copy of `breaks.txt`. The way through is a value that names the
       break, `upgrade.crossedBreak: v0.33.0`, not a yes: left in a values
       file, a yes would wave the next break through. The guided crossing
       needs none, since its new cluster has no older thopus.
     - **A backup fails when a GitProvider points at the chart's Gitea**
       (`gitea.NAMESPACE.svc`) and that isn't the one it dumps, before it
       writes. `--no-gitea` is for who backs that Gitea up another way.
     - **The chat homeserver is copied while it is stopped.** Its image has no
       shell to ask it for an online backup, and files copied under a running
       database are no backup. A pod of the chart's kubectl image copies the
       volume; chat is away for that long, and comes back if the copy fails.
     - **Its load keeps #694's promise:** what was on the volume waits there
       until the last step, and a step that fails, or the run after one that
       was killed, puts it back.
     - **No Secret is in the backup, so the bot's password is set anew.** The
       restored accounts have the old install's passwords. The homeserver
       sets the bot's to the one in the new install's Secret, and the accounts
       Job runs again for the tokens; it stays after it is done for that.
       People keep the passwords they had.
     - **Tests.** `backup_test.sh`; `test/chart` holds the pod to the chart's
       StatefulSet; `make test-backup-matrix` does the round trip on the
       pinned homeserver, and the *Backup* workflow runs it and Gitea's.
6. **#616: The upgrade procedure (done).** Needs steps 2 and 5.
   - **What.** Decision 7, in
     [operations.md](../getting-started/operations.md), *Upgrading*, and
     on the dedicated page.
     - The order: back up, run `install.sh` with the new version, check.
     - What to do across a break.
     - How to go back: `helm rollback` within a version's minor, or a
       restore.
   - **Where.** The docs, `install.sh`'s refusal message, and
     `test/compat/breaks.txt` if its format needs the break's notes link.
   - **Tests.**
     - Tier 1: shell tests show `install.sh` refuses a version across the
       v0.33.0 break with the line from `breaks.txt`, and allows a patch
       upgrade.
     - A `test/chart` spec holds the page's `VERSION` to the release's, as
       `guide_version_test.go` does for the guide.
   - **Done when.** The procedure is written, and the refusal is tested.
   - **As built.**
     - **The procedure** is [operations.md](../getting-started/operations.md#upgrading),
       *Upgrading*: back up from a clone at the new tag, `install.sh` (or
       `helm upgrade --reuse-values` for the guide's install), check; then
       *Across an API break* and *Going back*. The dedicated page has the
       three commands and links there.
     - **A break's notes are on its line.** `breaks.txt` keeps its format
       (`release why`) and each why ends `; notes: PAGE#ANCHOR`, so
       `hack/upgrade-break.sh` and Verify Release read it unchanged and
       `install.sh`'s refusal prints the notes' place with the reason. A
       `test/chart` spec holds each anchor to a heading of its page.
     - **v0.33.0's notes bring the Git host over, not the objects.** The old
       model's kinds and every kind that named a container (Crew, Task, Session,
       Benchmark, Scorer) have no place at v0.33.0, and the chart makes the
       Project, Agents, catalog and GitProviders again from the values
       file. So the notes restore a copy of the backup with `objects.json`
       emptied (Gitea alone: `backup_test.sh` shows it applies no object),
       then a Problem per software system and a Unit per container that
       adopts its repository (`spec.adopt`), so nothing is scaffolded twice.
     - **Going back:** `helm rollback` within a minor, since a patch
       release holds only fixes ([dev/releases.md](../dev/releases.md)) and adds
       no field; across a minor a restore onto a new cluster of the old
       release, since an older schema drops a newer field from an object
       on its next write. `install.sh` still refuses a version below the
       installed, and says which.
     - **The page's `VERSION`:** `guide_version_test.go` already held every
       `VERSION` under `docs/getting-started/` to the chart's; it now also
       requires the dedicated page to set one.
7. **#617: What an install used, for the cost (done).** Needs nothing.
   Built as written, with two choices the step left open: a run records
   `startedAt`, its pod's making, a new optional field of
   `status.runs[]`, since a run held no start before; and the baseline is
   the pods in `--baseline-namespaces` (default `thopus-system,gitea`).
   How to read it is in [operations.md](../getting-started/operations.md#what-the-install-used-for-its-cost);
   the dedicated page links there.
   - **What.** Decision 9: `thopus-session report --usage` adds what the
     install used over the period, and `--prices FILE` adds the estimate.
     - Nodes are read from the API, and sandbox hours from the Tasks'
       `status.runs[]`. The baseline is the release's pods' requests.
     - CI runner pod hours and volume GiB are counted as they exist now,
       stated as a lower bound when a pod has no history.
     - Model spend is reported beside, from the cost the runs recorded.
   - **Where.**
     - The arithmetic: `internal/model` (`model.InstallUsage`).
     - The reading: `cmd/thopus-session`.
     - An example prices file: `deploy/dedicated/prices.example.yaml`,
       with made-up numbers marked as such.
     - The page: how to read the report.
   - **Tests.**
     - Tier 1: table tests for the usage and the estimate (a run with no
       end, a node that came and went in the period, an instance type with
       no price named as missing, not counted as zero).
     - Tier 4: an envtest report over Tasks with runs gives the sandbox
       hours.
     - A `test/chart` test checks the chart's own requests total, so the
       baseline the guide states (about 2.1 CPU and 3.4 GiB) can't drift.
   - **Done when.** The report on envtest gives the hours and, with the
     example prices, an estimate. The owner can run it on a customer's
     cluster with no change.

All seven are merged. The order was: steps 1, 3, 4, 5 and 7 at once, step 2
after step 1, and step 6 after steps 2 and 5.

## For the owner

These need the owner's accounts, money, signature or a cluster, so no agent
does them ([GOVERNANCE.md](../../GOVERNANCE.md), "Reserved to the owner";
AGENTS.md, "Agents Never Touch a Cluster"). The roadmap's owner steps 1 to 6
come first: the registrations, the company, the AWS organization and a
payment provider, the prices, the terms and the audience. Then, for this
step:

1. **The customer's account and cluster, in the private repository.** An
   AWS account per customer in the organization, the cluster, its node
   groups, a network StorageClass, DNS for the customer's two hosts and
   their certificates. The customer's values file names these. Agents write
   none of it (roadmap decision 5).
2. **The first install.** Run `install.sh` with the customer's file, after
   the customer has registered the UI's and Gitea's clients at their
   provider and the client secrets are in the cluster. If the Git host is
   GitHub, the GitHub App is installed in the customer's organization
   ([github-host.md](done/github-host.md)). The customer sets the model key in
   the UI (step 4). The owner holds no account of the customer's and
   registers nothing in the customer's name.
3. **The cost, measured.** Run a test customer's cluster for a month with
   the stand-in agent, then with a real one on a key of the owner's own.
   Then:
   - read the account's bill and `thopus-session report --usage --prices`
     beside it;
   - write the baseline and the cost of a sandbox hour into this plan,
     under *Measured*;
   - set the flat price from them (the roadmap's owner step 4).
4. **A restore drill,** once on a real cluster before the first customer
   and then on a schedule: back up, make a new cluster, restore, and check
   that a Crew takes an issue to a merged change. Write how long it took
   on the operations page. Also: where the backups are copied to and how
   often (an S3 bucket in the customer's account is the obvious one), and
   who is told when one fails.
5. **Single sign-on with the customer's real provider,** checked on their
   install: a person signs in to the UI and Gitea, their group grants the
   actions, and removing them at the provider keeps them out.
6. **Being paged.** Where the chart's alerts go for each customer
   (`alerts`), and what the owner promises to answer and how fast. The
   terms say it (the roadmap's owner step 5).

## Not in this plan

- The shared service a person signs up for: tenants, sign-up, metering
  and billing (the roadmap's step 8).
- A cluster in the customer's own AWS account: asked for by a customer
  before it is planned (roadmap decision 6).
- `kubectl`, the Session client and external Agents for a customer's
  people (decision 5).
- The infrastructure code of the owner's clusters, which is private.

## Done when

Steps 1 to 7 are merged, and the owner's steps 1 to 5 are done for one
customer. Then the roadmap's step 6 is done: one command and a values file
made the install, the procedures are on the operations page, a person
signed in with the customer's provider, and the measured month is written
here. The evidence for the agents' steps is their test output, saved in
`docs/screenshots/` when the plan is done.
