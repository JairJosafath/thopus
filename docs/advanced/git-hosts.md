# Git hosts from files

For people who know Kubernetes, at your own risk. [Settings, Git hosts](../guides/github.md#connect-a-git-host) connects a host
without a file. A Git host is a `GitProvider` object with a Secret.

## GitHub from a file

Open this link, with your organization for `YOUR-ORG` (twice), and create the App:

```text
https://github.com/organizations/YOUR-ORG/settings/apps/new?name=thopus-agents-YOUR-ORG&description=Agents+of+the+thopus+factory&url=https%3A%2F%2Fgithub.com%2FJairJosafath%2Fthopus&public=false&webhook_active=false&contents=write&pull_requests=write&issues=read
```

[Its permissions and the token](../guides/github.md#use-github-as-the-git-host) are the same as in the form. Put both in a Secret:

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
or on AWS [fails its first check](day-to-day.md#on-v0332-or-older) in a
shared repository, and no part moves later.

```bash
kubectl apply -f github.yaml
```

**Then:** every repository of this app is born in your organization, and its pull
requests run on GitHub Actions. **What overrules it:** left out, `gitProviderRef` is
`gitea`, and nothing sets it for a whole project.

For GitHub Enterprise Server, add `url` under `spec`. A personal account works as
`owner`, but its CI settings stay the defaults.

## GitLab from a file

The Secret has `username`, the account's login, and [its token](../guides/github.md#use-gitlab-as-the-git-host):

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

Apply it, then name `gitlab` in an app's `gitProviderRef`.

## A Gitea of your own

| Do this | Where to read |
| --- | --- |
| Make an organization, and a token of a **site administrator** | your Gitea |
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

### Let webhooks reach thopus

For deliveries from outside, set the chart's `gitEvents.url` to a public HTTPS address,
and `gitEvents.from` to where they come from (GitHub lists its `hooks` addresses at
`https://api.github.com/meta`). **`from` replaces the default:** with the chart's Gitea,
name its namespace too, and use an address it reaches.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `operatorLogin` is empty | Read `CredentialsValid`. If it isn't there, the host has not answered yet: read the operator's log |
| `AgentAccess` is `NeedsGitHubApp` or `GitHubAppInvalid` | Repair `appId` and `privateKey` in the Secret |
| `helm` says the `thopus-catalog` Job failed | Its log names the tags that `catalog.templates.url` lacks. Push them, then run `helm upgrade` again. The entries are as they were |

The rest is in [GitHub or GitLab](../guides/github.md#when-it-doesnt-work).

## Disconnect

Delete the parts on that host, then the `GitProvider` and its Secret, and only then the
webhook, App and tokens on the host: while the provider exists, thopus makes the
webhook again. Delete any `THOPUS_` variables there too. The repositories stay, and so do their rulesets
on GitHub: delete those, or only administrators can merge to `main` and push release
tags. If the chart made the provider, take it out of `gitProviders`, or the next upgrade
makes it again.
