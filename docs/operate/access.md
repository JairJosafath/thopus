# Access and single sign-on

After an install, one person signs in on `localhost`, with a password. For more people, or a host name,
connect your OpenID Connect provider so people act under their own name.

![You sign in at your own sign-in provider. The UI and Gitea each are a client of it, so one account opens both. In the UI your changes are made as you, and your cluster decides what you may do. In Gitea your groups become teams.](../drawings/one-name.svg)

Feature status: [Tested against fakes](../reference/status.md).

## Who can do what

| Who | May do |
| --- | --- |
| Anyone who reaches the UI on `localhost`, signed out | **read** all the UI shows, change nothing ([`after v0.34.1`](../reference/status.md)) |
| The one signed in there, `thopus:owner` | every action, every project; set a model key, which nobody reads back |
| The same, in v0.34.1 or with `ui.auth.account.enabled: false` | create, add a request, pause; with `ui.actions.enabled`, every action, **also letting a version into production**. Only approving a spec or a held change, and setting a model key, need sign-in |
| With your provider, signed out or in no group | **read** all the UI shows, change nothing: limit who reaches the host |
| Anyone who reaches Gitea's host, signed out too | **read** every repository the factory made ([limit it](gitea.md#set-the-address)) |
| `actionGroups` | every action, every project |
| `credentialGroups` | set a model key; nobody reads one |
| `settingsGroups` | [change every project's settings](#let-people-change-settings); nobody by default ([`after v0.34.1`](../reference/status.md)) |
| `groupTeamMap` | file issues, review and approve in that Gitea organization |
| `adminGroup` | everything in Gitea |
| `kubectl` | what your cluster's roles allow; editing a Crew or Agent decides what agents do |

### For yourself alone

[Get the link](../getting-started.md#1-install-the-factory) and choose a password. Whoever claims it
first is the owner, so do it right after the install. Lost it, or did someone else claim it? The
notes that Helm printed have the command that ends every session and makes a new code.

> [!IMPORTANT]
> Turn sign-in on **before** you give the UI a host name, and keep it on while it has one.

> [!WARNING]
> Your file may have each top-level key, such as `ui:` or `gitea:`, only once. Put new lines under the one you have. With two, Helm silently drops the first: your database, host name or sign-in goes with it.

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

You need an Ingress controller, a host name with a certificate, and a client at your provider with
redirect URL `https://factory.example.com/ui/callback`. Put its secret in a file of mode 0600
with no line break:

```bash
kubectl -n thopus-system create secret generic thopus-ui-oidc \
  --from-file=client-secret=./client-secret
```

```yaml {filename="values.yaml"}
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

[Apply it](../install/upgrade.md#change-a-setting). **Then** choose *Sign in* in the UI; the top
bar shows who you are. For one person in one project only:

```bash
kubectl -n webshop create rolebinding ui-actions-alice \
  --clusterrole=thopus-ui-actions --user=oidc:alice@example.com
```

A sign-in ends with its token, or when the UI restarts: the UI is one pod. A devcontainer
downloads `thopus-session` from the UI and can't reach a port-forward's `localhost`, so set
[`sessionBinaryURL`](../../dist/chart/values.yaml#sessionbinaryurl).

To undo sign-in, take the UI off its host name in the same change: set `ui.ingress.enabled` and
`ui.actions.enabled` to `false`, remove `ui.allowedHosts` and `ui.auth.oidc`, then delete your
RoleBindings. With `install.sh` the chart refuses this, unless you give your own `requiredValues`
without the `ui.` entries.

## Set model keys from the UI

The owner on `localhost` can already. With your provider, people you name set the key themselves,
and nobody can read it back:

```yaml {filename="values.yaml"}
ui:
  credentials: [claude-credentials]
  auth:
    oidc:
      credentialGroups: [factory-admins]
```

Apply it, then use **Settings**, section **Model keys**. They get `patch` on the listed
Secrets and no `get`. To undo it, take the group out.

## Let people change settings

[`after v0.34.1`](../reference/status.md) **Settings** has forms for agents, Git hosts, environments and chat. Those for
projects are still to come.
The owner on `localhost` has them already. With your provider, nobody does until you name a group:

```yaml {filename="values.yaml"}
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
| say [what waits for a person](../guides/approvals.md) before it merges | – |
| remove what they or others made in a project, and a project's namespace that was made in the UI | remove any other namespace |
| register [an agent of their own](../guides/external-agents.md) in **Account settings** | register or change one that acts for someone else |

To give their own agent work they also need the right to change that crew: `actionsGroups`.

The cluster holds them to the right-hand column with five admission policies. The operator gives the
rights in a project only while it sees all five enforced, and takes them back within about five
minutes when one is gone: the Project's condition `SettingsGranted` says which.

> [!IMPORTANT]
> Four of the policies hold for **everyone** who can't read a namespace's Secrets, however they write: for a Git host, an environment, a chat, an agent, a project or an approval rule. If someone edits these with a role of their own, let them read Secrets there, or leave such changes to someone who can.

A token that nothing uses any more is deleted after a day, with an event on the Project. To undo all
of it, take the group out.

Each form lists the rights its token needs, with a link to where you make it. Two things to know:

- **A new address asks for the token again.** A stored token only ever goes to the address it was given for. A chat
  can't move at all: whoever runs the cluster deletes it, then you connect a new one.
- **If a form stops half way,** nothing uses the new token and what was there works on. The page says where it
  stopped. Type the token again to try once more.

A Git host whose token is wrong, expired or missing says so there, with what to do, and in the GitProvider's
[condition `CredentialsValid`](../reference/conditions.md#connections). A new token counts within about a
minute; one revoked on the host shows within about ten. A host that is down for a moment isn't reported as a
refused token.


### A new project sets itself up

A project made this way, with `spec.starter: Default`, gets what one of `gitea.projects` has: an organization on the
built-in Gitea, the catalog and the agents. Each upgrade updates them. Without the built-in Gitea it gets the catalog,
and you [connect a Git host](../guides/github.md#compare-the-three) next. The Project's condition
[`Started`](../reference/conditions.md#project-benchmark-and-scorer) says how far it is and, when it failed, what to do.

In the UI, *Settings*, *Projects & budgets* has *New project*, and so has the project switcher. The list says how far
the project is, and offers *Try again* when its setup failed. If the form stops half way, send it again with the same
name: it goes on from there. A project's daily budget, and an app's own, are set in the same place.

The name is the organization's too, so pick one of at most 40 characters, without `--`, that no organization on Gitea has.
An organization that is there already is left alone, whoever made it, and the project says so.

Deleting a project's namespace keeps its organization, with the repositories. A new project of that name is refused
too: give it another name, or have an administrator of Gitea rename or delete the old organization, then try again.

## Sign in to Gitea with the same account

Register a second client, redirect URL `https://git.example.com/user/oauth2/sso/callback`. This
needs [an address for Gitea](gitea.md#set-the-address).

```bash
kubectl -n gitea create secret generic thopus-gitea-oidc \
  --from-file=client-secret=./gitea-client-secret
```

```yaml {filename="values.yaml"}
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

**Then** Gitea shows **Sign in with sso**, makes the account on first use and adds the teams.

An account is named after the part of the email before `@`, or set
`gitea.config.GITEA__oauth2_client__USERNAME`. A new client secret needs a restart of
`deployment/gitea`. Removing a person at the provider stops new sign-ins, and an open Gitea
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
| Google Workspace | it sends none: bind roles by hand, or put Dex in front |

## Check it with your own provider

No test has met yours. Sign in as someone in the group, then as someone who isn't, and check that
only the first can act. Then remove the first and check they can't sign in.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `Misdirected Request` | the host isn't in `ui.ingress.host` or `ui.allowedHosts` |
| Signed in, an action is refused | check `actionGroups` and that the provider sends groups |
| Gitea's pod doesn't start | the provider didn't answer: `kubectl -n gitea logs deployment/gitea -c setup` |

## Next steps

- [Require your approval](../guides/approvals.md).
- [Risks](../concepts/fence.md#risks-and-what-is-left-to-you): what sign-in doesn't limit.
