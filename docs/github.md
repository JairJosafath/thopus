# Connect GitHub

When your code has to be in your GitHub organization, thopus can work there
instead of in the Gitea that it installs. Each app becomes a private repository
of the organization, on github.com or a GitHub Enterprise Server. An issue with
the label `status/ready` becomes a pull request there, GitHub Actions checks it,
and the operator (thopus's controller in your cluster) merges it.

> **Status:** tested against a fake GitHub, not yet against a real organization.
> [What the levels mean](reference/status.md)

Not sure that GitHub is the host you want? [Choose a Git host](guides/git-hosts.md)
compares the three.

## What you need

- **The factory installed,** with project `webshop` and the agents' token:
  steps 1 and 2 of [Install with Helm](getting-started.md#1-install-the-factory).
- **An organization on GitHub Team or Enterprise.** On those plans only, GitHub
  gives a private repository rulesets, and a ruleset is what guards `main`.
  A personal account works as an owner too, with
  [two differences](#what-differs-from-gitea).
- **An account that administers the organization's repositories,** whose token
  the operator uses. Make a machine account for it if you can: what the operator
  does shows under its name.
- **A clone of thopus** at the tag of the release you run, for the sample in
  step 5.

## What you create

| What | Where | For whom |
| --- | --- | --- |
| A GitHub App with three permissions | your organization | the agents: each gets a token for one repository, for an hour |
| A classic token with five scopes | the operator's account | the operator: it makes repositories, guards `main`, reviews and merges |
| Secret `github-credentials` | namespace `webshop` | only the operator reads it |
| GitProvider `github` | namespace `webshop` | names the organization and the Secret |

The two identities are separate on purpose. The operator's account passes the
ruleset on `main`; the agents' App doesn't. The operator's token never reaches
an agent.

## 1. The agents' GitHub App

Open this link, with your organization's name for `YOUR-ORG` in both places.
It opens GitHub's form for a new App with every field filled in. Check it and
press *Create GitHub App*:

```text
https://github.com/organizations/YOUR-ORG/settings/apps/new?name=thopus-agents-YOUR-ORG&description=Agents+of+the+thopus+factory&url=https%3A%2F%2Fgithub.com%2FJairJosafath%2Fthopus&public=false&webhook_active=false&contents=write&pull_requests=write&issues=read
```

The App has no webhook, asks nothing of users, and only your organization can
install it. It has these permissions on repositories:

| Permission | Level | What it is for |
| --- | --- | --- |
| Contents | Read and write | the agent clones its repository and pushes its branch; a second, read-only token fetches the project's other repositories |
| Pull requests | Read and write | the agent reads the reviews of its pull request, and may open one |
| Issues | Read-only | the agent reads the issue it works on |
| Metadata | Read-only | GitHub gives it to every App |

Add no others. Without *Workflows*, GitHub refuses a push of an agent that
changes `.github/workflows/`. Without *Administration*, *Checks* and *Commit
statuses*, an agent can't change the ruleset or pass its own check. The
operator refuses a token that comes back with more than it asked for.

Then, on the App's page:

1. Press *Generate a private key*. Your browser saves a `.pem` file, which you
   need in step 3 and nowhere else.
2. Note the *App ID* at the top of the page.
3. Press *Install App*, choose your organization, then *All repositories*. The
   factory makes repositories later, and the App must reach each one.

## 2. The operator's token

Sign in as the operator's account and make a classic token (*Settings →
Developer settings → Personal access tokens → Tokens (classic)*) with these
scopes:

| Scope | What the operator does with it |
| --- | --- |
| `repo` | makes the private repositories, pushes the first commit and the Standard's updates, guards `main` and the release tags, opens, reviews and merges pull requests, files and labels issues, sets commit statuses |
| `workflow` | pushes `.github/workflows/` into a new repository |
| `write:packages` | pushes a release's images to GHCR and publishes npm packages |
| `admin:org` | sets the organization's Actions variables and secrets that the workflows read |
| `admin:org_hook` | registers the organization's webhook |

A fine-grained token has not been tried.

## 3. The Secret

Put three things of yours in this command, then run it: the login of the account that
made the token, the App ID and the name of your `.pem` file. By that login thopus tells
its own reviews from a person's, so don't leave it out:

```bash
printf 'GitHub token (step 2): '; read -rs GH_TOKEN; echo
kubectl -n webshop create secret generic github-credentials \
  --from-literal=username=your-machine-account \
  --from-literal=token="$GH_TOKEN" \
  --from-literal=appId=123456 \
  --from-file=privateKey=./thopus-agents-your-org.private-key.pem
unset GH_TOKEN
```

Then delete the `.pem` file. A key `installationId` is optional: without it the
operator asks GitHub where the App is installed.

## 4. The GitProvider

A GitProvider is the object that names a Git host. Set `owner` to your
organization:

```bash
kubectl apply -n webshop -f - <<'EOF'
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  name: github
spec:
  provider: github
  owner: YOUR-ORG          # url left out: https://github.com
  credentialsSecretRef:
    name: github-credentials
EOF
```

For a GitHub Enterprise Server, add `url: https://github.example.com`. The chart
can make the same object from an entry of `gitProviders`, which suits an install
[without Gitea](guides/git-hosts.md#use-a-gitea-of-your-own)
([the chart's README](../dist/chart/README.md#git-providers)). Every field is
in the reference:
[GitProvider](../config/crd/bases/factory.thopus.io_gitproviders.yaml).

Read what the operator found:

```bash
kubectl -n webshop get gitprovider github -o jsonpath='{.status.operatorLogin}{"\n"}'
kubectl -n webshop get gitprovider github \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

The first command prints the login of the operator's account, so GitHub took
the token. The second prints three conditions. Two of them are `False` on a
GitHub that works:

| Condition | What to expect |
| --- | --- |
| `AgentAccess` | `True`, `Available`: the Secret holds the App. |
| `Capabilities` | `False`, `Missing`. It names what GitHub doesn't have for thopus: runners in your cluster and, until `spec.packages.pypi` names one, a Python index. Nothing to fix. |
| `Events` | `False`, `Registered`: the webhook exists. It turns `True`, `Receiving` when a delivery arrives ([below](#changes-at-once-or-at-the-next-poll)). |

## 5. Build a first app there

[Build an app by hand](getting-started/first-app.md#3-the-model-and-the-crew) builds
`orders-cli`, a small command-line program. The sample
[first-app-github](../config/samples/first-app-github/) is the same app on
GitProvider `github`. Apply it in the clone, instead of the one that page uses,
because a Unit (one app or service) doesn't move to another host later:

```bash
kubectl apply -k config/samples/first-app-github
kubectl -n webshop wait unit/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

File the first issue with GitHub's `gh`, as any member of the organization:

```bash
gh issue create -R YOUR-ORG/orders-cli --label status/ready --title "Total an order" --body "$(cat <<'EOF'
## Goal

`orders-cli total` reads an order from standard input, one line per item as `QUANTITY PRICE` (such as `2 4.50`), and prints the order's total with two decimals.

## Acceptance criteria

- [ ] `printf "2 4.50\n1 10\n" | orders-cli total` prints `19.00` and exits 0.
- [ ] Empty input prints `0.00`.
- [ ] A line that is not two numbers prints an error naming its line number to standard error and exits 1.
- [ ] `orders-cli` without a command prints its usage, which lists `total`, and exits 2.
- [ ] Table tests cover each case, and `make check` passes.
EOF
)"
```

To have thopus plan an app from your words instead, name `github` in the
Problem's `gitProviderRef`:
[Say which host an app uses](guides/git-hosts.md#say-which-host-an-app-uses).

## See that it worked

- The organization has a private repository `orders-cli`, with workflows in
  `.github/workflows/` and a ruleset `thopus: main (rule …)`.
- A pull request opens for the issue. Its job `check` runs on GitHub's runners.
- The operator merges it once the check passes and the reviewer Agent approves.

`kubectl -n webshop get crew,tasks` follows it from the cluster, as in
[Watch it build](getting-started/first-app.md#5-watch-it-build).

## What differs from Gitea

- **CI runs on GitHub's runners:** a job runs on `ubuntu-latest`, in thopus's
  toolchain image from GHCR. To use others, set `spec.ci.githubActions` on the
  GitProvider: `runsOn`, a label of your organization's runners, and
  `images.go` and `images.base`, pinned images that they can pull. The operator
  keeps them in the organization's Actions variables `THOPUS_CI_RUNS_ON`,
  `THOPUS_CI_IMAGE_GO` and `THOPUS_CI_IMAGE_BASE`.
- **Packages go to GitHub's registries:** images to `ghcr.io/YOUR-ORG`, npm
  packages to `https://npm.pkg.github.com/` under the scope `@YOUR-ORG` (GitHub
  takes no other). A Go module is its repository at its tag, fetched with
  `GOPRIVATE=github.com/YOUR-ORG`. Python packages are published only when
  `spec.packages.pypi` names an index. An npm registry of your own is set
  [the same way](../dist/chart/README.md#git-providers).
- **A personal account** has no Actions variables, so its jobs always use the
  defaults. And it gets a webhook per repository instead of one for all, which
  the scope `repo` allows.

### Changes at once, or at the next poll

GitHub's webhook delivers to the chart's `gitEvents.url`. By default that is a
name inside the cluster, which GitHub can't reach. Then the operator asks GitHub
for new issues every minute, and everything works a little later.

For deliveries, set `gitEvents.url` to a public HTTPS address that leads to the
operator's Service, and `gitEvents.from` to GitHub's hook addresses as
`ipBlock`s: the list `hooks` of `https://api.github.com/meta`. Both settings
hold for every Git host of the factory. If you also use the chart's Gitea, name
its namespace in `from` too, and give an address that it reaches as well.

## When it doesn't work

The operator's log is in
`kubectl -n thopus-system logs -l control-plane=controller-manager`.

| What you see | What to do |
| --- | --- |
| `operatorLogin` stays empty | The operator couldn't read the Secret, or GitHub refused the token. The log says which. |
| `AgentAccess` is `NeedsGitHubApp` | The Secret lacks `appId` or `privateKey`. Repositories are made, but no Task starts. |
| `AgentAccess` is `GitHubAppInvalid` | The `appId` isn't a number, or `privateKey` isn't the App's PEM file; the message says which. |
| No Task gets a token, though `AgentAccess` is `Available` | Check that the App is installed on *All repositories*. The condition reads the Secret; it doesn't ask GitHub. |
| `Events` is `RegisterFailed` | The message has GitHub's answer, often a token without `admin:org_hook`. The factory polls until it is fixed. |
| `Events` is `DeliveryRefused` | A delivery came without the right signature: the webhook was changed on GitHub, or something else posted to the address. The operator sets the webhook again within ten minutes. |

## Disconnect

1. Delete the apps that are on GitHub: `kubectl -n webshop delete unit orders-cli`.
   The repository stays on GitHub, with its history.
2. Delete the GitProvider and the Secret, in this order:

   ```bash
   kubectl -n webshop delete gitprovider github
   kubectl -n webshop delete secret github-credentials
   ```

   If the chart made the GitProvider, take its entry out of `gitProviders`
   too, or the next upgrade makes it again.
3. On GitHub, delete the webhook, the App and the classic token. Do this last:
   while the GitProvider exists, the operator makes the webhook again. Delete the
   organization's `THOPUS_` variables and secrets if you set any, and the
   rulesets of the repositories that you keep.

## Next steps

- [Ship releases](getting-started/deploys.md) to a GitHub repository, a cluster
  or AWS.
- [Adopt a repository](adopt.md) that your organization already has.
- [Take requests](getting-started/requests.md) from your users' GitHub issues.
