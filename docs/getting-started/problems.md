# Problems: describe the app in plain words

A Problem with an idea is the short way to an app: after [1. Install the
factory](../getting-started.md#1-install-the-factory) and [2. The agents'
token](../getting-started.md#2-the-agents-token), you write what the app
should do, and a planner Agent writes its Units, a Crew per Unit and
their first issues. This page builds the webshop that way, then releases a
Problem's apps and takes requests from GitHub, Linear or Jira.

## Your own first Problem

From an installed release to an app of your own, on a real model. You need
v0.33.0 or later: an older install can't be upgraded to it, so make a new one
and bring the repositories over as [Across the v0.33.0
break](operations.md#across-the-v0330-break) says.

1. **Have the factory and the key.** On a machine with Docker,
   `THOPUS_WAIT_MINUTES=45 hack/quickstart.sh --key` makes both, with project
   `webshop` ([With a model key](quickstart.md#with-a-model-key)); v0.33.2's
   script gives a plan only 20 minutes without the setting. Then
   `export KUBECONFIG=~/.thopus/kubeconfig`. On a cluster of yours, do [steps 1
   and 2](../getting-started.md).
2. **On v0.33.0 to v0.33.2, give each Unit a repository of its own.** There,
   the default layout, folders of one repository, fails the first check of
   every Unit in TypeScript, Python or on AWS (#659); Go is fine. Set it before
   the first plan, as a Unit keeps the place it got:

   ```bash
   kubectl -n webshop patch project webshop --type merge -p '{"spec":{"layout":"multirepo"}}'
   ```

3. **Say how you like things built,** if you do. The planner of each Problem
   that states no preferences of its own follows the Project's:

   ```bash
   kubectl -n webshop patch project webshop --type merge \
     -p '{"spec":{"preferences":["TypeScript for anything with a UI","Keep dependencies few"]}}'
   ```

4. **Describe the problem.** Say what it is for, who uses it and what they
   must be able to do; leave the parts and the stack to the planner unless they
   matter to you. In the UI, *Problems*, *Describe an app*, or:

   ```bash
   kubectl apply -f - <<'EOF'
   apiVersion: factory.thopus.io/v1beta1
   kind: Problem
   metadata:
     name: meal-planner
     namespace: webshop
   spec:
     idea: >-
       My family plans the week's dinners on paper and forgets half the
       shopping. We want a page where we pick the dinners for each day and get
       one shopping list from them, on our phones too.
   EOF
   ```

5. **Read the plan.** It takes 10 to 30 minutes. The Problem's card, or its
   status, says which Units it made and why; answer or correct it with a prompt
   on the card:

   ```bash
   kubectl -n webshop wait problem/meal-planner --for=jsonpath='{.status.phase}'=Planned --timeout=45m
   kubectl -n webshop get problem meal-planner -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
   ```

6. **Watch it build.** Each Unit's Crew takes its issues, and a change merges
   once CI and the reviewer pass it. `NeedsInput` or an entry under *Needs you*
   waits for you; [troubleshooting](troubleshooting.md) has the rest:

   ```bash
   kubectl -n webshop get problems,units,crews,tasks
   ```

The rest of this page says what each part does, on the webshop.

## The short path: describe the app

From the release after `0.3.0`, [steps 1 and 2](../getting-started.md) are all you do by hand: install
the factory, make the token Secret, and describe the app in plain words. A
planner Agent writes the Units, a Crew per Unit and the first issues, and
says what it chose; [steps 3 to 5](first-app.md) show the same loop written by hand.

The example is the webshop, the application the factory is judged by, from
the release after `0.28.1`.
[config/samples/webshop/problem.yaml](../../config/samples/webshop/problem.yaml)
says in a customer's words what the shop does: browse, order, pay through an
external payment provider and reorder.
[story.yaml](../../config/samples/webshop/story.yaml) next to it is the model it
is built from: a hand-written Problem, `webshop-core`, about the `webshop`
Domain, and its four Units: a `storefront` web app (`react-vite`) that uses
the `catalog-api` and `orders-api` services (`python-fastapi`), and a
`payments-worker` that uses `orders-api`. Both services name the `postgres`
Connector in `connectorRefs`, so each is scaffolded to keep its data in
Postgres. Each Unit has `k8s-manifests`, so its repository holds a
Dockerfile and its Kubernetes manifests. Apply the model, then the Problem
`webshop`; its planner keeps the model, makes a Crew per Unit and files
their first issues:

```bash
kubectl apply -n webshop -f config/samples/webshop/story.yaml
kubectl apply -n webshop -f config/samples/webshop/problem.yaml
```

A Problem without an idea, such as `webshop-core`, is written by hand: its
phase is `HandWritten`, it has no planner and no repository, and it groups
its Units. A Problem owns its Units, so deleting one deletes its Units and
their Crews; the repositories stay.

`payments-worker` runs on `python-cli` as a `worker`, which `k8s-manifests`
deploys with no Service. Each Unit's `spec.deploy` names DeployTarget
`kind-cluster`, the Argo CD in the factory's own cluster
([deploytarget-argocd.yaml](../../config/samples/webshop/deploytarget-argocd.yaml)):
apply it, with Argo CD installed, and each release ships there; [Deploy to a
cluster with Argo CD](deploys.md#deploy-to-a-cluster-with-argo-cd) says what it needs.
Until it exists nothing ships, and the manifests stay in the repositories.

For an app of your own, write only the idea, and the planner writes the model
too. For a project
of its own, say `cel-lens`, set
`gitea.projects={webshop,cel-lens}` where [step 1](../getting-started.md#1-install-the-factory) says `webshop`. The seed
makes Project `cel-lens`, so the UI offers the project.

Open the UI:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080 &   # http://localhost:8080
```

The UI also serves the Session client, `thopus-session`, under `/downloads/`: a
scaffolded devcontainer's build fetches it from there, by default
`http://localhost:8080/downloads/thopus-session-linux-${arch}` (the port-forward
above) or `https://<ui.allowedHosts[0]>/downloads/...` behind an Ingress,
with no GitHub login, and checks it against the `SHA256SUMS` served next to
it. The GitHub release's `SHA256SUMS` is also signed, keyless with cosign
(`SHA256SUMS.sigstore.json`), which the feature verifies when `cosign` is on
the devcontainer's `PATH`; the UI's `/downloads/` serves no signature, so
from there the checksum alone decides (#1706). The build must reach that address: a port-forward's localhost is the
machine's that runs the port-forward, not a container's, so a devcontainer
outside the cluster needs the chart's `sessionBinaryURL` set to an address it
reaches, or it starts without becoming a Session.

Open *Problems* in the top bar, pick project `cel-lens`, write the idea in the
box under *Describe an app*, and create the Problem. Or, the same without the UI,
[config/samples/problem/cel-lens.yaml](../../config/samples/problem/cel-lens.yaml)
holds the idea from c4factory #240:

```bash
kubectl apply -f config/samples/problem/cel-lens.yaml
```

The Problem's phase goes `Planning` (the planner works in the Problem's own Gitea
repository, `webshop/problem-webshop` for the webshop), `Applying`, then
`Planned`, in 10 to 30 minutes. Its card in the UI, and its status, list what
it chose, the objects it created and the issues it filed; each Unit's
Crew then picks up its issues as in [step 5](first-app.md#5-watch-it-build). The commands here and below name
the webshop's Problem; for cel-lens's, write `-n cel-lens` and `cel-lens`:

```bash
kubectl -n webshop wait problem/webshop --for=jsonpath='{.status.phase}'=Planned --timeout=45m
kubectl -n webshop get problem webshop -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
kubectl -n webshop get thopus
```

Steer it with a follow-up in the card's prompt field, such as "Show the
delivery cost before checkout.". A follow-up never scaffolds a
Unit again: it adds new Units, and turns a change to an existing
one into an issue in its repository. When the planner can't go on without
you, such as an Agent it needs is missing, the phase is `NeedsInput` and the
card says what in one sentence.

While the Crew builds, its reviewer may suggest more work. The card lists the
suggestions waiting under *Reviewer suggestions* (`kubectl get problem` shows
how many), and nothing is built from one until you say so: answer them in a
prompt, such as "Take the reviewer's suggestions about input safety, skip the
rest." or "Yes to linter #5, no to the others.". The factory readies the ones
you take for the Crew and closes the others with your words quoted.

When an issue fails, its agents having given up on it or the Crew having
refused it, the card lists it under *Failed issues*, above the suggestions,
with why in a sentence, and marks it in the issue list (`kubectl get problem`
shows how many under `Failed`). Say in a prompt whether to try it again, such
as "Try the CLI issue again now that the engine's checker is merged.": the
factory adds what you said to the issue and readies it for the Crew. One the
agents already tried three times is filed again, reworded or split, in place
of being tried as it is.

You don't have to answer each one yourself. The Problem's autopilot, `Ask`
unless you set it, looks after what it handed back: what heals by itself (a
usage limit, an agent slot, a Standard change in review) it leaves alone for
a while, and for a failed issue it runs a tending round, a planner round with
no new prompt, that decides to retry it, close or split it, or wait. In `Ask`
it applies none of that: each answer goes under *Needs you* on the card
(`kubectl get problem` shows how many) with what the Problem would do and why,
and a prompt such as "Do what you suggest." or "Close the CLI issue instead."
answers them. *Needs you* also holds what only you can decide, such as a Crew
whose Agent is missing. Set `On` to have the Problem apply its answers itself,
or `Off` for nothing without a prompt, in the create form or with:

```bash
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"autopilot":"On"}}'
```

Either way the Crew's three tries hold, and each tending round is in the
Problem's history, so a prompt can overrule it.

## Release a Problem's app

A Problem's app is released when its plan says so: the planner names the
Units that ship releases in `plan/releases.yaml`, and the Crew the Problem
made for each then tags and prepares releases (`tagReleases` and
`prepareReleases`), once a day by default (*How often a Problem's apps release*,
below). With `every: Release`, each round files that Unit's issues in a release
milestone of its own, the next minor version (`v0.1.0`, then `v0.2.0`, ...),
due a week later, so once the round's issues are merged the Crew prepares the
release (version files and a changelog), tags it and its release run makes the
Gitea release. Nothing on the Crew needs editing by hand.

With `every: Release`, the prepare step waits for the Tasks at work to end, so the changelog lists
what the tag carries. Until they do, the Crew's `Released` condition is
`False`, reason `PrepareWaitsForTasks`, and the Crew's message adds "N ready
issues wait for a release to be prepared": it starts no new ready issue but an
urgent one or a Standard change a Blocked Task waits on until the release is
prepared, then picks them up again.

1. **Ask for it.** If the Problem's choices don't say a Unit ships
   releases, add a prompt, such as "Release the CLI.". The next round turns
   releases on and files at least one issue for it: a release with no merged
   work is never made.
2. **Say where they go**, for releases on GitHub as well. Make the token and
   the Secret as in steps 1 and 2 of [Publish releases to GitHub](deploys.md#publish-releases-to-github), in the
   Problem's namespace, then name the Unit in the Problem's `spec.releases`:

   ```yaml
   spec:
     releases:
     - unit: linter                         # the Unit, as the plan names it
       github:
         repository: your-name/cel-lens     # owner/name on github.com
         tokenSecretRef: {name: cel-lens-github}
       tagPrefix: ""                        # optional, as on a Crew
       latest: true                         # optional, as on a Crew
       source: {path: linter}               # optional, as on a Crew; entries of one repository need folders apart
   ```

   ```bash
   kubectl -n cel-lens patch problem cel-lens --type merge -p \
     '{"spec":{"releases":[{"unit":"linter","github":{"repository":"your-name/cel-lens","tokenSecretRef":{"name":"cel-lens-github"}}}]}}'
   ```

   An entry turns releases on for its Unit by itself, and sets the
   `publishReleases` of the Crew the Problem made for it at once, without
   waiting for a round; the next round's planner sees it too and names the
   Unit if the plan hasn't made it yet. Up to 10 entries, one per
   Unit. With UI actions on, the Problem's page sets them too (*Settings →
   Releases published to GitHub*); the Secret is always yours to make.

Releases only turn on: a later plan that leaves a Unit out, or an entry
removed from `spec.releases`, changes nothing on its Crew, and what is on
GitHub stays. To stop releasing, edit the Crew. A Crew the Problem didn't make,
such as one you made for a Unit of your own, is never changed: its
releases are yours.

The Problem shows each app's releases in `status.apps`: whether they are on,
where they are published, the latest tag with links to its Gitea and GitHub
releases, and a sentence on how they go, such as how to turn them on.
`kubectl get problem` prints the latest tags:

```bash
kubectl -n cel-lens get problem cel-lens
kubectl -n cel-lens get problem cel-lens -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

Why a release run or a publish failed is as in [Publish releases to GitHub](deploys.md#publish-releases-to-github),
on the Crew named after the Unit.

### How often a Problem's apps release

A Problem's apps release once a day by default, at 18:00 UTC: every round,
fixes and features alike, files a released app's issues in the release in
progress, and at the cut the Crew ships what is merged by then and moves the
rest to the next release. A day of fixes alone goes out as the next patch
(`v0.14.1` after `v0.14.0`). Agents keep starting and merging Tasks all day;
only while the cut release's prepare issue runs does a Task ready to merge
wait (`WaitingForRelease`), so the changelog holds all the tag carries.
Choose your own in `spec.releaseCadence`, which the Problem writes onto the
Crews it made:

```yaml
spec:
  releaseCadence:
    every: Day                 # Day, Week, or Release: each release as soon as it is done
    at: "09:00"                # HH:MM, 24-hour; default 18:00
    timeZone: Europe/Amsterdam # an IANA name; default UTC
    # weekday: Monday          # only with every: Week; default Friday
```

`every: Release` keeps a release per round, as before this setting: fixes in
the patch release right after the release in progress, other work in the
next minor. A Problem made before it reads `every: Day`, so set `Release` to
keep that. Something that can't wait, such as a fix of a crash users hit in
the latest release, ships at once: ask for it in a prompt ("ship the login
fix today") and the planner marks it, or add the `release/now` label to the
issue in Gitea yourself; once merged, its release goes out with the day's
work so far. The Problem's app line and `status.apps[].nextRelease` say what
the next release holds and when it goes out; a time zone the operator can't
load stops the Crews (`Ready=False`, `InvalidTimeZone`).

### Take requests from its GitHub issues

A Problem can take requests from the issues of a repository its app publishes
to: an open issue by a person you name becomes input to planning, like a
prompt. It is off unless you turn it on, per entry of `spec.releases`, and an
issue by anyone else is left alone: no comment, no label, and its text never
reaches an agent.

1. **The token's permissions.** Edit the entry's fine-grained token on GitHub
   (*Settings → Developer settings → Fine-grained tokens*) and tick, beside
   *Contents: Read and write*: *Repository permissions → Issues: Read and
   write*, and only if you name `teams`, *Organization permissions → Members:
   Read*. No new Secret: the entry's is used. For a GitHub App, give the App
   *Issues: Read and write* (and *Members: Read* for `teams`) and accept the
   new permissions on its installation.
2. **Turn it on** in the entry:

   ```yaml
   spec:
     releases:
     - unit: linter
       github:
         repository: your-name/cel-lens
         tokenSecretRef: {name: cel-lens-github}
       requests:
         mode: Ask                  # Off (the default), Ask or On
         authors: [your-name]       # GitHub logins whose issues are requests
         teams: [your-org/maintainers]   # optional: org/slug
   ```

   With UI actions on, the Problem's page sets the same in *Settings*: *Requests
   of linter* on an entry, or the requests fields when publishing an app.
   `authors` or `teams` must name someone unless `mode` is `Off`, and only
   one entry per repository may take requests.

In `Ask`, each new request waits under the Problem's *Needs you* until you
accept or decline it: the *Accept* and *Decline* buttons on its page, or its
issue number added to `requests.accepted` or `requests.declined` with kubectl.
`On` lets every request through when first seen. A request declined before a
round takes it gets a comment saying it isn't taken and is closed. The Problem reads the issues every
ten minutes and at once when the entry changes. A request let through starts
a round, like a new prompt; the round takes it or skips it, and the Problem says
on the issue what it became (the issues and their release) or why it was
skipped, and closes a skipped one. The comment when its release ships is step
5 of [the plan](../plans/done/brief-requests.md).

`requests.accepted` and `requests.declined` hold at most 200 numbers each,
and the operator never changes them. Once an issue is closed and done with,
its number does nothing more: the Problem lists those numbers per repository in
`status.requestsSettled`, and *Accept* and *Decline* drop them from both
lists with each answer. With kubectl, remove them yourself when a list nears
200; the API server refuses the 201st. A dropped number whose issue is
reopened is a new request, asked again in `Ask`:

```sh
kubectl get problem app -o jsonpath='{.status.requestsSettled}'
```

The Problem's page lists the open requests with how far each got
(`status.requests`), and the condition `Requests` says whether the issues can
be read:

```bash
kubectl -n cel-lens get problem cel-lens -o jsonpath='{range .status.requests[*]}{.repository}#{.number} {.stage}: {.title}{"\n"}{end}'
kubectl -n cel-lens get problem cel-lens -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `TokenLacksIssues` | Tick *Issues: Read and write* on the token. |
| `TokenLacksMembers` | Tick *Organization permissions → Members: Read*, or remove `teams`. |
| `SecretMissing`, `SecretUnreadable`, `Unauthorized` | As for publishing, above. |
| `TrackerNotFound` | No such repository, or the token can't see it: check `repository` and the token's *Repository access*. |
| `IssuesDisabled` | Turn issues on in the repository's settings. |
| `TrackerUnavailable` | A rate limit, or GitHub failed or couldn't be reached; it reads again on the next ten minutes. |
| `TrackerError` | GitHub answered something the factory doesn't expect; the message says what. It reads again on the next ten minutes. |

Releases still publish while requests can't be read.

### Take requests from Linear or Jira

A Problem can also take requests from a Linear team or a Jira Cloud project,
in `spec.requestSources`: an open item that carries a label you choose is a
request, `Ask` by default, and the factory answers on the item and closes
it. Each page says how to make the account and its token, the scopes it
needs and what the factory writes: [Linear](../requests-linear.md) and
[Jira](../requests-jira.md).
