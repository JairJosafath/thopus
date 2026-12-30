# GitHub or GitLab

thopus can keep each app's code, issues and CI in your GitHub organization or GitLab group, instead of the Gitea that
comes with it.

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

## Connect a Git host

[`after v0.34.1`](../reference/status.md) Go to **Settings**, **Git hosts**, and press *Connect a Git host*. The form
says which rights each token needs, and links to the page that makes it:

![The form Connect a Git host for GitHub: which one, the address, the organization, its name here, and what the token must be able to do](images/crop-git-host-form.webp "The top of the form. Demo data.")

thopus looks at the token at once. The list says *Working* once the host has answered. From then on *New idea* asks which
*Git host* the app goes to. The one named `gitea` is chosen first while it works, else the first that works. With one host
it asks nothing and uses that one.

## Use GitHub as the Git host

You need an organization on Team or Enterprise, and an account that administers its repositories. A personal
account works as the organization, but its CI settings stay the defaults.

| In the form | What to give |
| --- | --- |
| *Organization* | Yours. It must exist |
| *The account's user name* | The login of the account whose token this is: by it thopus tells its own reviews from a person's |
| *Token* | A classic one with `repo`, `workflow`, `write:packages`, `admin:org` and `admin:org_hook` |
| *The agents' App ID*, *The App's private key* | From the GitHub App that your agents sign in with |

The form's link makes that App with the right permissions: *Contents* and *Pull requests* read and write, *Issues*
read. Add nothing more: thopus refuses a token with more. It is this link, with your organization for `YOUR-ORG`:

```text
https://github.com/organizations/YOUR-ORG/settings/apps/new?name=thopus-agents-YOUR-ORG&description=Agents+of+the+thopus+factory&url=https%3A%2F%2Fgithub.com%2FJairJosafath%2Fthopus&public=false&webhook_active=false&contents=write&pull_requests=write&issues=read
```

Then generate a private key, install the App on *All repositories*, and delete the `.pem` file once you have connected.

**Then:** every repository of an app you put there is born in your organization, and its pull requests run on GitHub
Actions.

## Use GitLab as the Git host

| You need | Which |
| --- | --- |
| A group | one that holds nothing else, for a first try |
| Project access tokens | Premium on gitlab.com, every tier on your own GitLab |
| An account | one that may create projects there, and is their maintainer |
| Runners | ones that the group's projects can use: thopus brings none. Image jobs need privileged Docker |

The token is that account's personal access token, with the scopes `api` and `write_registry`. You make no token for agents. A
maintainer who merges by hand isn't held to thopus's checks.

For your own packages, set these CI variables on the group, in GitLab. Mark the tokens as masked, not protected, and let
them only read:

| For | Variables |
| --- | --- |
| npm | `THOPUS_NPM_SCOPE`, `THOPUS_NPM_REGISTRY`, `THOPUS_NPM_TOKEN` |
| Python | `THOPUS_PYPI_INDEX`, `THOPUS_PYPI_TOKEN` |
| Your own toolchain images | `THOPUS_CI_IMAGE_GO`, `THOPUS_CI_IMAGE_BASE` |

## Use a Gitea of your own

In the form, choose *Gitea* and give its address, an organization, and a token of a **site administrator**: thopus makes a
restricted user for each app's agents.

## The catalog

The catalog is the set of [templates](../reference/templates.md) your apps start from. A project that you make in the UI
gets it, on any host. For a project on an install without the built-in Gitea, whoever runs the cluster [names it in the
settings](../advanced/git-hosts.md#the-catalog).

### Keep the templates on your own host

Do this when the cluster can't reach github.com, or when you want to hold a copy: [push the templates of your release to a
repository of yours](../advanced/git-hosts.md#keep-the-templates-on-your-own-host).

## Hear about changes at once

thopus asks the host every minute, and needs nothing for that. With a public address the host can tell it at once:
[webhooks from outside](../advanced/git-hosts.md#let-webhooks-reach-thopus).

## Replace a token, or move

Beside the host in **Settings**, **Git hosts**:

| Press | When |
| --- | --- |
| *Replace the token* | It ran out, or you want a new one. thopus uses it within about a minute |
| *Change the address* | The same host has another address now |

The built-in Git host keeps its token itself. To take a host away, [disconnect it by hand](../advanced/git-hosts.md#disconnect).

## When it doesn't work

The list says in words what is wrong with a host, and the host's page has the reason:

| What you see | What to do |
| --- | --- |
| `CredentialsValid` is False | The message says what is wrong with the token: *Replace the token* |
| `AgentAccess` is `NeedsGitHubApp` or `GitHubAppInvalid` | *Replace the token* takes the App's ID and key again |
| No work gets a token, though the host is *Working* | Install the App on *All repositories* |
| `Events` is `DeliveryRefused` | The webhook was changed. thopus sets it again within ten minutes |
| GitLab: no run starts, and the reason is `NeedsProjectAccessTokens` | Check the plan and that the account is a maintainer |
| It keeps saying that it is being checked | The host has not answered. Check its address, and that the cluster can reach it |
