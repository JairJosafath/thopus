# Use the factory on your GitHub organization

The factory can keep its repositories in a GitHub organization instead of the
Gitea it installs: a `GitProvider` with `provider: github` scaffolds each
Unit as a repository of your organization on github.com (or a GitHub
Enterprise Server), a Crew takes a labelled issue there to a merged pull
request, and CI is GitHub Actions. This page sets it up and builds
[Your first app](getting-started/first-app.md) on it. The decisions behind it
are in [the plan](plans/done/github-host.md).

Two identities act on your organization, each for its own reason:

- **The operator**, with a token of an account that administers the
  organization's repositories. It makes repositories, fences `main`, opens,
  reviews and merges pull requests, files issues and registers the hook.
- **The agents**, with tokens a GitHub App of yours mints: one repository
  each, for an hour, with three permissions. GitHub tells accounts apart,
  not tokens, so the agents' App can't be the operator: a ruleset the
  operator bypasses would let the App by too, and nobody reviews a pull
  request they opened. A person's token never reaches an agent's sandbox.

## What you need

- **The factory installed**, steps 1 and 2 of
  [Install with Helm](getting-started.md#1-install-the-factory): the release,
  the catalog and Agents in project `webshop`, and Secret
  `claude-credentials`. With `gitea.enabled=false` the release runs with no
  Gitea at all; the GitProvider below is then the project's only one.
- **An organization on GitHub Team or Enterprise.** The repositories the
  factory makes are private, and GitHub gives a private repository rulesets,
  which fence its `main`, on those plans only. A personal account works as
  an owner too, without the organization's Actions variables (*What differs
  from Gitea*, below).
- **An account that administers the organization's repositories** (an
  owner of the organization, or a member with a role that does), whose token
  the operator uses. Make a machine account for it if you can: what the
  operator does shows under its name.

## 1. The agents' GitHub App

Open this link, with your organization's name for `YOUR-ORG` in both places
(an App's name is unique on GitHub). It opens GitHub's form for a new App of
the organization with every field the factory needs filled in; check it and
press *Create GitHub App*:

```text
https://github.com/organizations/YOUR-ORG/settings/apps/new?name=thopus-agents-YOUR-ORG&description=Agents+of+the+thopus+factory&url=https%3A%2F%2Fgithub.com%2FJairJosafath%2Fthopus&public=false&webhook_active=false&contents=write&pull_requests=write&issues=read
```

It is GitHub's
[registration by URL parameters](https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-using-url-parameters):
one link that a person opens and checks, where the manifest flow needs a
form posted to GitHub and a code traded back. The App has no webhook, no
user authorization and can be installed only on your organization. Its
permissions are repository permissions, and only these three:

| Permission | Level | What the factory does with it |
| --- | --- | --- |
| Contents | Read and write | the agent clones its Unit's repository and pushes its branch; a second token, read-only, lets a run and a CI job fetch the project's other repositories (a Go module, a related Unit) |
| Pull requests | Read and write | the agent may open its branch's pull request and read the reviews on it, as the adapter asks it to be able to (`agentPermissions`); the operator's own account opens, reviews and merges the factory's |
| Issues | Read-only | the agent reads the issue it works on; it files and edits none |
| Metadata | Read-only | GitHub gives it to every App: the repository's name and settings |

What it never has, so an agent's token can't leave the fence: Workflows
(GitHub refuses a push that changes `.github/workflows/`), Administration
(the rulesets and the repository's settings), Actions variables and
secrets, Commit statuses and Checks (an agent can't pass its own check),
Packages, Members. The operator asks GitHub for each token with exactly the
three permissions for one repository, and refuses a token that comes back
wider.

Then, on the App's page:

1. *Generate a private key*: your browser saves a `.pem` file. Keep it for
   step 3 and nowhere else.
2. Note the *App ID* at the top of the page.
3. *Install App* → your organization → *All repositories*. The factory
   makes repositories later, and each must be one the App may mint a token
   for.

## 2. The operator's token

Signed in as the account that administers the repositories, make a classic
token (*Settings → Developer settings → Personal access tokens → Tokens
(classic)*) with these scopes:

| Scope | What the operator does with it |
| --- | --- |
| `repo` | makes the private repositories, pushes the scaffold and the Standard's updates, fences `main` and the release tags with rulesets, opens, reviews and merges pull requests, files and labels issues, sets commit statuses, reads releases and keeps a rule in a repository's Actions variable |
| `workflow` | pushes the scaffold's `.github/workflows/`, which GitHub refuses from a token without it |
| `write:packages` | pushes a release's images to GHCR and publishes npm packages to GitHub's registry |
| `admin:org` | sets the organization's Actions variables and secrets the workflows read: the runner, the CI images, the package registries and the read token |
| `admin:org_hook` | registers the organization's webhook, so a change reconciles at once |

A fine-grained token has not been tried; the scopes above are what the
adapter's calls need, and [#362](https://github.com/JairJosafath/thopus/issues/362)
checks them against a real organization.

## 3. The Secret

In the project's namespace, a Secret only the operator reads, made by you;
the chart renders none:

```bash
read -rsp 'GitHub token (step 2): ' GH_TOKEN; echo
kubectl -n webshop create secret generic github-credentials \
  --from-literal=token="$GH_TOKEN" \
  --from-literal=appId=123456 \
  --from-file=privateKey=./thopus-agents-your-org.2026-12-05.private-key.pem
unset GH_TOKEN
```

`token` is step 2's, `appId` and `privateKey` step 1's. An `installationId`
key is optional: without it the operator asks GitHub for the App's
installation on the organization. Then delete the `.pem` file.

## 4. The GitProvider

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
kubectl -n webshop get gitprovider github -o jsonpath='{.status.operatorLogin}{"\n"}'
kubectl -n webshop get gitprovider github \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

A GitHub Enterprise Server adds `url: https://github.example.com`; its API
is under `/api/v3`. The chart makes the same GitProvider from
`gitProviders` (`provider: github`, `owner`, `existingSecret:
github-credentials`), which a release with `gitea.enabled=false` uses
([the chart's README](../dist/chart/README.md#git-providers)).
Every field is in the reference: [GitProvider](../config/crd/bases/factory.thopus.io_gitproviders.yaml).

The first command prints the login of the operator's account, once GitHub
took its token. The conditions say what the provider has:

- `AgentAccess`: `Available` with the App. Without `appId` and
  `privateKey` it is False, `NeedsGitHubApp`: the provider scaffolds and
  reads issues, and no Task starts.
- `Capabilities`: `Missing`, naming "own runners" (GitHub's runners take the
  jobs) and "PyPI" (GitHub has no Python index) until `spec.packages.pypi`
  names one.
- `Events`: `Registered` once the hook is made, `Receiving` after its first
  verified delivery (*What differs from Gitea*).

## 5. The first app

The model and the Crew of
[Your first app](getting-started/first-app.md#3-the-model-and-the-crew) are
unchanged but for one field: Unit `orders-cli` names GitProvider `github`.
[config/samples/first-app-github/](../config/samples/first-app-github/)
is the first app with that patch:

```bash
kubectl apply -k config/samples/first-app-github
kubectl -n webshop wait unit/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

Your organization now holds the private repository `orders-cli`: a Go
module whose path is `github.com/YOUR-ORG/orders-cli`, the Standard's
`Makefile` and guides, `.github/workflows/` with the check and the release
run, and `main` fenced by the ruleset `thopus: main (rule …)`, which only
the operator's account bypasses. File the first issue with the same title,
body and label as [Your first app's](getting-started/first-app.md#4-the-first-issue),
here with `gh` as any member of the organization:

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

Then [watch it build](getting-started/first-app.md#5-watch-it-build) as on Gitea: the
implementer's branch and the pull request the operator opens appear on
GitHub, the `check` job runs on GitHub's runners, and the operator merges
once it passes and the reviewer approves.

## See that it worked

- The organization has the private repository `orders-cli`, and its `main` has
  the ruleset.
- `kubectl -n webshop get gitprovider github` says `Available` under
  `AGENTS`.
- The first issue ends in a pull request that the operator merged.

## What differs from Gitea

Everything else on the factory's side is the same: the controllers learn
nothing about the host. Three things differ, each because GitHub is not in
your cluster.

- **CI runs on GitHub's runners.** The Standards render their workflows
  under `.github/workflows/` (`.thopus/ci/githubActions/` in each
  Standard), a job runs on `ubuntu-latest` in the release's toolchain image
  on GHCR, and the operator reads a job's result as GitHub reports it. The
  project gets no pool of the chart's runners. `spec.ci.githubActions`
  names other ones: `runsOn`, a label of your organization's own runners,
  and `images.go` and `images.base`, pinned images your runners can pull;
  the operator keeps them in the organization's Actions variables
  `THOPUS_CI_RUNS_ON`, `THOPUS_CI_IMAGE_GO` and `THOPUS_CI_IMAGE_BASE`. A
  personal account has no such variables, so its jobs run on the defaults.
- **Packages go to GitHub's registries:** images to `ghcr.io/<owner>`, npm
  packages to `https://npm.pkg.github.com/` under the scope `@<owner>`
  (GitHub's registry takes no other), and a Go module is its repository at
  its tag, fetched with `GOPRIVATE=github.com/<owner>`. GitHub has no
  Python index: `spec.packages.pypi` names yours, or Python packages aren't
  published. A registry of your own for npm is set the same way
  ([the chart's README](../dist/chart/README.md#git-providers)).
- **A cluster GitHub can't reach works by polling.** The operator registers
  one webhook on the organization, which delivers to `gitEvents.url`. Left
  empty, that is the Service's cluster name, which GitHub can't reach: the
  hook is registered, no delivery arrives, and the operator polls GitHub as
  it always does, a change showing up at the next poll instead of at
  once. To have deliveries, give `gitEvents.url` a public
  HTTPS address that reaches the operator's Service (an Ingress), and
  `gitEvents.from` GitHub's hook addresses as `ipBlock`s (the `hooks` list
  of `https://api.github.com/meta`), since GitHub's deliveries don't come
  from Gitea's namespace.

## What has not been checked yet

The adapter passes the six contract suites against a fake GitHub on every
change. A person runs the same suites against a real test organization
(`make test-github`, [testenv.md](dev/testenv.md#a-real-github-organization))
and this page's path, the first app to a merged pull request, in
[#362](https://github.com/JairJosafath/thopus/issues/362). Until that run,
what the fake encodes of GitHub is GitHub's documentation, with the links in
[the plan](plans/done/github-host.md), and not GitHub's own answers.

## What next

- [Ship releases](getting-started/deploys.md) to a GitHub repository, a
  cluster or AWS.
- [Adopt a repository](adopt.md) that your organization already has.
- Take requests from
  [GitHub issues](getting-started/requests.md).
