# Access and single sign-on

After an install, one person signs in on `localhost`, with a password. For more people, or a host name,
connect your OpenID Connect provider so people act under their own name.

![You sign in at your own sign-in provider. The UI and Gitea each are a client of it, so one account opens both. In the UI your changes are made as you, and your cluster decides what you may do. In Gitea your groups become teams.](../drawings/one-name.svg)

Feature status: [Tested against fakes](../reference/status.md).

## Who can do what

| Who | May do |
| --- | --- |
| Anyone who reaches the UI, signed out or in no group | **read** all it shows, change nothing: limit who reaches it |
| Anyone who reaches Gitea's host, signed out too | **read** every repository thopus made ([limit it](gitea.md#set-the-address)) |
| You, signed in on `localhost` ([`after v0.34.1`](../reference/status.md)) | everything, in every project |
| `actionGroups` | every action, every project |
| `credentialGroups` | set a model key; nobody reads one |
| `settingsGroups` ([`after v0.34.1`](../reference/status.md)) | [change every project's settings](#let-people-change-settings); nobody by default |
| `groupTeamMap` | file issues, review and approve in that Gitea organization |
| `adminGroup` | everything in Gitea |
| Whoever may use the cluster itself | what its roles allow |

In v0.34.1 and older nobody signs in on `localhost`: whoever reaches it can create, add a request and pause, and with
`ui.actions.enabled` do every action, **also letting a version into production**.

### For yourself alone

The installer prints a link. Open it and choose a password. Whoever claims it first is the owner, so do it right
away. It works once, for 24 hours.

![The page Make this thopus yours, with the setup code filled in and two fields for a password](../guides/images/crop-claim.webp "The first sign-in. Demo data.")

A sign-in lasts 12 hours, or until you close the tab. **Account settings** has *Change password*, and *Sign out
everywhere* for a machine you no longer have.

> [!IMPORTANT]
> Turn on [your provider's sign-in](#let-people-act-in-the-ui) **before** you give the UI a host name, and keep it on while it has one.

### Lost your password

Get a new link. It ends every sign-in and asks for a new password; nothing else changes. Do the same if someone else
claimed the first one.

| Installed with | Run |
| --- | --- |
| The quickstart | `bash quickstart.sh --new-code` |
| `install.sh` | `deploy/dedicated/install.sh --new-code` |
| Helm | [these commands](../advanced/day-to-day.md#a-new-setup-link) |

### Who can start an agent

Whoever can label an issue `status/ready` can start an agent:

| Git host | Who can label |
| --- | --- |
| Gitea | [Write access](https://docs.gitea.com/usage/access-control/permissions/) to issues |
| GitHub | [Triage role](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization) and above |
| GitLab | [Planner role](https://docs.gitlab.com/user/permissions/) and above, and a Guest while creating the issue |

## What the UI may do

> [!WARNING]
> With your provider, the UI's pod may act as **any** user or group of the cluster; with the password on `localhost`, as `thopus:owner` alone. Let as few people into that pod as into the operator's.

## Let people act in the UI

You need a host name with a certificate, and a client at your provider with redirect URL
`https://factory.example.com/ui/callback`. These lines go in your `customer.yaml`, or with Helm in your
[values file](../install/upgrade.md#change-a-setting):

```yaml {filename="customer.yaml"}
ui:
  ingress:
    enabled: true
    host: factory.example.com
    className: nginx
    tlsSecretName: factory-tls
  actions:
    enabled: true
  auth:
    oidc:
      issuerURL: https://login.example.com
      clientID: thopus-ui
      existingSecret: thopus-ui-oidc
      scopes: [openid, email, profile, groups]   # leave groups out if your provider has no such scope
      actionGroups: [factory-actors]
```

> [!WARNING]
> Your file may have each top-level key, such as `ui:` or `gitea:`, only once. Put new lines under the one you have. With two, the first is silently dropped: your database, host name or sign-in goes with it.

[Run the install command again](../getting-started/dedicated.md#3-install). It asks for the client's secret and stores
it ([`after v0.34.1`](../reference/status.md); [by hand](../advanced/production.md#make-the-secrets-by-hand) before).
**Then** choose *Sign in* in the UI; the top bar shows who you are.

A sign-in ends with its token, or when the UI restarts. A devcontainer downloads `thopus-session` from the UI and
can't reach a `localhost` address, so set [`sessionBinaryURL`](../../dist/chart/values.yaml#sessionbinaryurl).

For one person in one project only, [give them a role](../advanced/day-to-day.md#rights-for-one-person).

To undo sign-in, take the UI off its host name in the same change: set `ui.ingress.enabled` and
`ui.actions.enabled` to `false`, and remove `ui.allowedHosts` and `ui.auth.oidc`. With `install.sh`, also give
your own `requiredValues` without the `ui.` entries.

## Set model keys from the UI

On `localhost` you can already. With your provider, people you name set the key themselves,
and nobody can read it back:

```yaml {filename="customer.yaml"}
ui:
  credentials: [claude-credentials]
  auth:
    oidc:
      credentialGroups: [factory-admins]
```

They then use **Settings**, section **Model keys**. To undo it, take the group out.

## Let people change settings

[`after v0.34.1`](../reference/status.md) **Settings** has forms for projects and budgets, agents, Git hosts,
environments and chat. On `localhost` you have them already. With your provider, nobody does until you name a group:

```yaml {filename="customer.yaml"}
ui:
  auth:
    oidc:
      settingsGroups: [factory-admins]
```

| They may | They may not |
| --- | --- |
| make a project, in a new namespace of its own | make one in a namespace that was there, such as `kube-system` |
| store a token in a project's namespace | read, change or delete one, or make another kind of Secret |
| connect a Git host, an environment or a chat with a token stored for that address | send a stored token to another address, set up Argo CD, change a Git host's CI and package registries or move one that has them, or move a chat to another server |
| change an agent's tool, model and limits, or add one | set its image, its environment variables, or a key of its own |
| say [what waits for a person](../guides/approvals.md) before it merges, and who reviews, verifies and triages | – |
| make a crew from a file | – |
| say from a file what a change must pass: a part's Standard, its checks and its Git host, and a Standard itself | – |
| say from a file [where an app's stored tokens go](../advanced/deploys.md#publish-releases-on-github): releases, requests, alerts and test environments, [`after v0.35.0`](../reference/status.md) | – |
| remove what they or others made in a project, and a project's namespace that was made in the UI | remove any other namespace |
| register [an agent of their own](../guides/external-agents.md) in **Account settings** | register or change one that acts for someone else |

To give their own agent work they also need to be in `actionGroups`.

The cluster holds them to the right-hand column with six admission policies. thopus gives the
rights in a project only while it sees all six enforced, and takes them back within about five
minutes when one is gone.

> [!IMPORTANT]
> Five of the policies hold for **everyone** who can't read a namespace's Secrets, however they write: for a Git host, an environment, a chat, an agent, a project, or an approval rule, who judges a change and what it must pass, and where an app's stored tokens go. Who may create Standards in the namespace may change one too. If someone edits these with a role of their own, let them read Secrets there, or leave such changes to someone who can.

Each form lists the rights its token needs, with a link to where you make it. Good to know:

| When | What happens |
| --- | --- |
| You give a new address | It asks for the token again: a stored token only goes to the address it was given for. A chat can't move at all: disconnect it, then connect another |
| A form stops half way | Nothing uses the new token, and what was there works on. The page says where it stopped. Type the token again to try once more |
| Nothing uses a token any more | It is deleted after a day |
| A Git host's token is wrong, expired or missing | **Git hosts** says so within about ten minutes, with what to do. A new token counts within about a minute |

To undo all of it, take the group out.

### A new project sets itself up

![Projects and budgets. The apps of the project Webshop have cost 7.40 dollars today, and may cost 20 dollars a day](../guides/images/crop-budgets.webp "The list says how far a project is, and what it may spend. Demo data.")

**Projects & budgets** has *New project*, and so has the project switcher. A project gets an organization on the
built-in Git host, the catalog and the agents. Each upgrade updates them. Without the built-in Git host it gets the
catalog, and you [connect a Git host](../guides/github.md#compare-the-three) next.

The list says how far the project is, and offers *Try again* when its setup failed. If the form stops half way, send
it again with the same name: it goes on from there.

The name is the organization's too, so pick one of at most 40 characters, without `--`, that no organization on
Gitea has. One that is there already is left alone, whoever made it, also when it is left from a project you
deleted. Give the new project another name, or have an administrator of Gitea rename the old organization.

## Sign in to Gitea with the same account

Register a second client, redirect URL `https://git.example.com/user/oauth2/sso/callback`. This
needs [an address for Gitea](gitea.md#set-the-address).

```yaml {filename="customer.yaml"}
gitea:
  externalURL: https://git.example.com
  auth:
    oidc:
      issuerURL: https://login.example.com
      clientID: thopus-gitea
      existingSecret: thopus-gitea-oidc
      scopes: [openid, email, profile, groups]
      groupsClaim: groups
      groupTeamMap:
        factory-actors:
          webshop: [builders]
      adminGroup: factory-admins
```

Run the install command again: it asks for this client's secret too. **Then** Gitea shows **Sign in with sso**, makes the account on first use and adds the teams.

An account is named after the part of the email before `@`, or set
`gitea.config.GITEA__oauth2_client__USERNAME`. Removing a person at the provider stops new sign-ins, and an open Gitea
session lasts until you prohibit it there. Removing `gitea.auth.oidc` leaves the button until an
admin deletes it in Gitea. Someone who leaves a group leaves its teams at their next sign-in.

## Providers

| Provider | `issuerURL` | `scopes` | Redirect URLs go in |
| --- | --- | --- | --- |
| Keycloak | `https://keycloak.example.com/realms/<realm>` | `[openid, email, profile, groups]` | *Valid redirect URIs* of each client |
| Okta | `https://<org>.okta.com/oauth2/default` | `[openid, email, profile, groups]` | *Sign-in redirect URIs* of each app integration |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant-id>/v2.0` | `[openid, email, profile]` | *Web* redirect URIs of each app registration |
| Google Workspace | `https://accounts.google.com` | `[openid, email, profile]` | *Authorized redirect URIs* of each OAuth client |

| Provider | To get groups |
| --- | --- |
| Keycloak | a client scope `groups` with a *Group Membership* mapper: token claim name `groups`, *Full group path* off. Add it to **both** clients as an optional scope |
| Okta | a `groups` claim in the ID token |
| Microsoft Entra ID | optional `email` and groups claims; they hold IDs, so write IDs, or use roles with `groupsClaim: roles` |
| Google Workspace | it sends none: [give each person a role](../advanced/day-to-day.md#rights-for-one-person), or put Dex in front |

## Check it with your own provider

No test has met yours. Sign in as someone in the group, then as someone who isn't, and check that
only the first can act. Then remove the first and check they can't sign in.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `Misdirected Request` | the host isn't in `ui.ingress.host` or `ui.allowedHosts` |
| Signed in, an action is refused | check `actionGroups` and that the provider sends groups |
| Gitea's pod doesn't start | the provider didn't answer. [The log](../advanced/production.md#make-the-secrets-by-hand) says why |

## Next steps

- [Require your approval](../guides/approvals.md).
- [Risks](../concepts/fence.md#risks-and-what-is-left-to-you): what sign-in doesn't limit.
