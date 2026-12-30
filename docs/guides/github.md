# GitHub or GitLab

thopus can keep each app's code, issues and CI in your GitHub organization or GitLab
group, instead of the Gitea that the chart installs.

![Two keys to one Git host. You give thopus a key that makes repositories, guards main and merges. It never reaches an agent. thopus gives each agent a smaller key of its own, which writes to one repository only.](../drawings/git-host-keys.svg)

Decide before you describe an app: a part is made once on one host, and doesn't move.

## Compare the three

| Compare | Gitea | GitHub | GitLab |
| --- | --- | --- | --- |
| You need | nothing | an organization on Team or Enterprise | a group, and project access tokens |
| CI | runners in your cluster | GitHub Actions | GitLab CI |
| Packages | Gitea's registries | `ghcr.io` and GitHub's npm | GitLab's registries |
| An agent's key | a restricted user for the app | writes to one repository, reads the project's others; one hour | one project, two days |
| New repositories | public to whoever reaches Gitea | private | private |
| Can pass every guard | who administers the repository | the same | the same |
| Tested | [Run for real](../reference/status.md): one change, on 0.3.0 | Tested against fakes | Run with stand-ins on a GitLab of its own; gitlab.com not tested |

## Use GitHub as the Git host

| You need | Notes |
| --- | --- |
| An installed factory | with project `webshop` ([Install with Helm](../getting-started.md)) |
| An organization | and an account that administers its repositories |

### 1. The agents' GitHub App

Open this link, with your organization for `YOUR-ORG` (twice), and create the App:

```text
https://github.com/organizations/YOUR-ORG/settings/apps/new?name=thopus-agents-YOUR-ORG&description=Agents+of+the+thopus+factory&url=https%3A%2F%2Fgithub.com%2FJairJosafath%2Fthopus&public=false&webhook_active=false&contents=write&pull_requests=write&issues=read
```

| Permission it asks for | Level |
| --- | --- |
| *Contents*, *Pull requests* | read and write |
| *Issues* | read |

Add nothing more: thopus refuses a token with more. Then generate a private key, note the
*App ID*, and install the App on *All repositories*.

### 2. The operator's token and the Secret

On the administering account, make a classic token with `repo`, `workflow`,
`write:packages`, `admin:org` and `admin:org_hook`. Put it in a Secret. Don't leave out
`username`, that account's login: by it thopus tells its own reviews from a person's.

```bash
printf 'GitHub token: '; read -rs GH_TOKEN; echo
kubectl -n webshop create secret generic github-credentials \
  --from-literal=username=your-machine-account \
  --from-literal=token="$GH_TOKEN" \
  --from-literal=appId=123456 \
  --from-file=privateKey=./thopus-agents-your-org.private-key.pem
unset GH_TOKEN
```

Delete the `.pem` file afterwards.

### 3. The provider, and an app on it

```yaml {filename="github.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  name: github
  namespace: webshop
spec:
  provider: github
  owner: YOUR-ORG
  credentialsSecretRef:
    name: github-credentials
---
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: gift-cards
  namespace: webshop
spec:
  idea: Customers can buy a gift card and pay with one.
  layout: multirepo
  gitProviderRef:
    name: github
```

**Keep `layout: multirepo` on v0.33.0 to v0.33.2.** There a part in TypeScript, Python
or on AWS [fails its first check](../getting-started/problems.md#on-v0332-or-older) in a
shared repository, and no part moves later.

```bash
kubectl apply -f github.yaml
```

**Then:** every repository of this app is born in your organization, and its pull
requests run on GitHub Actions. **What overrules it:** left out, `gitProviderRef` is
`gitea`, and nothing sets it for a whole project.

**In the UI,** *New idea* asks for the *Git host* when the project has several. The one named
`gitea` is chosen first while it works, else the first that works. With one host it asks nothing
and uses that one, whatever its name.

For GitHub Enterprise Server, add `url` under `spec`. A personal account works as
`owner`, but its CI settings stay the defaults.

## Use GitLab as the Git host

| You need | Which |
| --- | --- |
| A group | one that holds nothing else, for a first try |
| Project access tokens | Premium on gitlab.com, every tier on your own GitLab |
| An account | one that may create projects there, and is their maintainer |
| Runners | ones that the group's projects can use: thopus brings none. Image jobs need privileged Docker |

Make a personal access token with the scopes `api` and `write_registry`, and a Secret
with `username` (that account's login) and `token`:

```bash
printf 'GitLab token: '; read -rs GITLAB_TOKEN; echo
kubectl -n webshop create secret generic gitlab-credentials \
  --from-literal=username=your-token-account --from-literal=token="$GITLAB_TOKEN"
unset GITLAB_TOKEN
```

```yaml {filename="gitlab.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  name: gitlab
  namespace: webshop
spec:
  provider: gitlab
  url: https://gitlab.com
  owner: your-group
  credentialsSecretRef:
    name: gitlab-credentials
```

Apply it, then name `gitlab` in `gitProviderRef`. You make no token for agents. A
maintainer who merges by hand isn't held to thopus's checks.

For your own packages, set these CI variables on the group. Mark the tokens as masked,
not protected, and let them only read:

| For | Variables |
| --- | --- |
| npm | `THOPUS_NPM_SCOPE`, `THOPUS_NPM_REGISTRY`, `THOPUS_NPM_TOKEN` |
| Python | `THOPUS_PYPI_INDEX`, `THOPUS_PYPI_TOKEN` |
| Your own toolchain images | `THOPUS_CI_IMAGE_GO`, `THOPUS_CI_IMAGE_BASE` |

## Use a Gitea of your own

| Do this | Where to read |
| --- | --- |
| Make an organization, and a token of a **site administrator**: thopus makes a restricted user for each app's agents | your Gitea |
| Put `username` and `token` in a Secret, and list the host with `provider: gitea` | [`gitProviders`](../../dist/chart/README.md#git-providers) |
| Let its webhooks reach thopus | [Git events](../../dist/chart/README.md#git-events) |

With `gitea.enabled=false` the chart makes no project or Agents: apply your own.

## The catalog

Name the project, whose namespace must exist, and it gets the
[whole catalog](../reference/templates.md), on any host. This needs a release after v0.33.2:

```yaml {filename="values.yaml"}
gitea:
  enabled: false
catalog:
  projects: [webshop]
```

```bash
kubectl -n webshop get frameworks,standards,bundles
```

Each entry names a tag of the public thopus repository, such as `go-cli/v1.4.0`. An
entry that you made yourself stays yours, also when the chart has one of that name.

### Keep the templates on your own host

Do this when the cluster can't reach github.com, or when you want to hold a copy. Make an
empty repository, for example with `gh repo create YOUR-ORG/thopus-templates --private`,
and push the templates of your release (`X.Y.Z`) to it:

```bash
printf 'Git token: '; read -rs GIT_TOKEN; echo; export GIT_TOKEN
docker run --rm -e GIT_TOKEN --entrypoint push-templates \
  ghcr.io/jairjosafath/thopus/seed:X.Y.Z https://github.com/YOUR-ORG/thopus-templates
unset GIT_TOKEN
```

```yaml {filename="values.yaml"}
catalog:
  projects: [webshop]
  templates:
    url: https://github.com/YOUR-ORG/thopus-templates   # or https://gitlab.com/your-group/thopus-templates
```

A private repository works on the host of the project's `GitProvider`: thopus reads it
with that token. On any other host it must be readable without one.

**Before each upgrade,** run the same command with the new release. It adds the new
versions and moves none. **To move to your copy later,** change `url` first, without
upgrading in the same step: a Standard's update reads its old version too.

## See that it worked

```bash
kubectl -n webshop get gitproviders
```

`AGENTS` says `Available`. `EVENTS` says `Receiving` after the first webhook delivery;
until then thopus asks the host every minute.

For deliveries from outside, set the chart's `gitEvents.url` to a public HTTPS address,
and `gitEvents.from` to where they come from (GitHub lists its `hooks` addresses at
`https://api.github.com/meta`). **`from` replaces the default:** with the chart's Gitea,
name its namespace too, and use an address it reaches.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `CredentialsValid` is False | The message says what is wrong with the Secret. thopus sees a new token within about a minute. |
| `operatorLogin` is empty | Read `CredentialsValid`. If it isn't there, the host has not answered yet: read the operator's log. |
| `AgentAccess` is `NeedsGitHubApp` or `GitHubAppInvalid` | Repair `appId` and `privateKey` in the Secret. |
| No Task gets a token, though `AgentAccess` is `Available` | Install the App on *All repositories*. |
| `Events` is `DeliveryRefused` | The webhook was changed. thopus sets it again within ten minutes. |
| `helm` says the `thopus-catalog` Job failed | Its log names the tags that `catalog.templates.url` lacks. Push them, then run `helm upgrade` again. The entries are as they were. |
| GitLab: no run starts, and the Task's `Progressing` says `NeedsProjectAccessTokens` | Check the plan and that the account is a maintainer. |

## Disconnect

Delete the parts on that host, then the `GitProvider` and its Secret, and only then the
webhook, App and tokens on the host: while the provider exists, thopus makes the
webhook again. Delete any `THOPUS_` variables there too. The repositories stay, and so do their rulesets
on GitHub: delete those, or only administrators can merge to `main` and push release
tags. If the chart made the provider, take it out of `gitProviders`, or the next upgrade
makes it again.
