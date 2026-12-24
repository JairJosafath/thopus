# Choose a Git host

thopus keeps each app's code, issues, pull requests, CI and packages on a Git
host: the Gitea that the chart installs, your GitHub organization, or your
GitLab group. Gitea is there after the install, and it is the one host on
which the whole loop has run. Decide before you describe an app: a Unit (one
app or service) is made once on one host, and thopus doesn't move it.

## What you need

- **A factory that runs**, with a project (`webshop` in these pages):
  [Install with Helm](../getting-started.md).
- **For GitHub or GitLab,** an account there for the factory, and the rights
  to give it. Each guide lists them.

## Compare the three

| Question | Gitea | GitHub | GitLab |
| --- | --- | --- | --- |
| What you need | nothing: the chart installs it and makes the token | an organization on Team or Enterprise, an account that administers its repositories, a GitHub App for the agents | a group, project access tokens (Premium on gitlab.com, every tier on a GitLab you run), an account that may create projects |
| Who runs CI | the chart's runners, a pool for each project in your cluster | GitHub Actions, on GitHub's runners or yours | GitLab CI, on GitLab's runners or yours |
| Where packages go | Gitea's registries: images, npm, Python, Go | `ghcr.io` for images, GitHub's npm registry, Go from the repository; Python only to an index that you name | the project's container registry, GitLab's npm registry, Go from the project; Python only to an index that you name |
| What guards the workflow files on `main` | a branch protection rule that names the files; only the operator merges | GitHub refuses a push of an agent that changes `.github/workflows/`; the operator checks the other protected files when it merges | the operator checks them when it merges; `main` takes no pushes |
| How thopus hears of a change | a webhook, inside the cluster | a webhook, if GitHub can reach the cluster; otherwise it asks every minute | the same as GitHub |
| New repositories are | public to whoever reaches Gitea | private | private |
| How it was tested | the whole loop with stand-in agents, and a real run of thopus 0.3.0 from issue to merge | against a fake GitHub | against a fake GitLab |

A person who administers a repository can pass every guard, on each of the
three. Give nobody that right who doesn't need it.

Two things are the same on every host:

- **Requests.** thopus can take ideas from GitHub issues, Linear or Jira
  wherever the code is: [Take requests](../getting-started/requests.md).
- **Releases.** An app's releases can go to a GitHub repository, a GitLab
  project, a cluster or AWS wherever the code is:
  [Deploy an app](../getting-started/deploys.md).

So you can keep the work on Gitea and show the world only the releases.

## Which to choose

1. **You are trying thopus out, or have no reason to leave the cluster:** stay
   on Gitea. There is nothing to set up. Give its volume room before you do
   real work, and [back it up](../operate/backup.md).
2. **Your code must be where your team reviews it today:**
   [connect GitHub](../github.md) or [connect GitLab](gitlab.md). Start with an
   organization or group that holds nothing else, because neither has run
   against the real service yet.
3. **You run a Gitea or a Forgejo already:** use it, as
   [below](#use-a-gitea-of-your-own).

A project can use more than one: it holds a GitProvider (the object that names
a host, an owner and a Secret) for each.

## Say which host an app uses

A new app goes to the GitProvider named `gitea` unless you say otherwise. On a
Problem (the UI calls it an *app*), name another in `gitProviderRef`, and every
Unit that the planner makes for it goes there too. On v0.33.0 to v0.33.2, [give each
Unit a repository of its own](../getting-started/problems.md#on-v0332-or-older) first,
or a Unit in TypeScript, Python or on AWS fails its first check:

```yaml {filename="problem.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: gift-cards
  namespace: webshop
spec:
  idea: Customers can buy a gift card and pay with one.
  gitProviderRef:
    name: github
```

A Unit that you write by hand has the same field. Set it before the first
`kubectl apply`.

## Use a Gitea of your own

1. On your Gitea, make an organization and a token of a **site administrator**.
   thopus makes a restricted user for each app's agents, and Gitea lets only
   an administrator do that.
2. Make a Secret with the keys `username` and `token`, and add an entry to the
   chart's `gitProviders`, with `provider: gitea` for a Forgejo too:
   [Git providers](../../dist/chart/README.md#git-providers).
3. Let its webhooks reach the operator with three settings:
   [Git events](../../dist/chart/README.md#git-events). Without them thopus
   polls.

With `gitea.enabled=false` the chart installs no Gitea. It then also makes no
project, catalog or Agents, because these come with `gitea.projects`: you
apply your own. The catalog lists the templates that apps are made from, and the
chart puts those in its own Gitea only. So push [the templates](../../templates/)
to your host, a tagged repository for each, and name them in your catalog.

## See that it worked

```bash
kubectl -n webshop get gitproviders
```

There is a row for each host. `AGENTS` says `Available` when thopus can give
the agents access there. `EVENTS` says `Receiving` after the first webhook
delivery. Until then it says `Registered`, and thopus polls.

## Next steps

- [Connect GitHub](../github.md): the App, the token and a first app on your
  organization.
- [Connect GitLab](gitlab.md): the same for a group.
- [Build your first app](../getting-started/problems.md): describe an app, on the
  host you chose.
