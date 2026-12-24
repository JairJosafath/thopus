# Access and single sign-on

After an install, whoever reaches the UI's port-forward can create apps, and nobody signs in.
Connect your OpenID Connect provider so people act under their own name.

![You sign in at your own sign-in provider. The UI and Gitea each are a client of it, so one account opens both. In the UI your changes are made as you, and your cluster decides what you may do. In Gitea your groups become teams.](../drawings/one-name.svg)

[`tested against a stand-in`](../reference/status.md)

## Who can do what

| Who | May do |
| --- | --- |
| Anyone who reaches the UI, no sign-in | create, add a request, pause; with `ui.actions.enabled`, everything except approving |
| With sign-in on, signed out or in no group | **read** all the UI shows, change nothing: limit who reaches the host |
| `actionGroups` | every action, every project |
| `credentialGroups` | set a model key; nobody reads one |
| `groupTeamMap` | file issues, review and approve in that Gitea organization |
| `adminGroup` | everything in Gitea |
| `kubectl` | what your cluster's roles allow; editing a Crew or Agent decides what agents do |

For yourself alone, set `ui.actions.enabled: true` and skip sign-in. Set it up before the UI gets
a host name.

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
      scopes: [openid, email, profile, groups]
      actionGroups: [factory-actors]
```

[Apply it](../install/upgrade.md#change-a-setting). **Then** choose *Sign in* in the UI; the top
bar shows who you are. For one person in one project only:

```bash
kubectl -n webshop create rolebinding ui-actions-alice \
  --clusterrole=thopus-ui-actions --user=oidc:alice@example.com
```

| Also | |
| --- | --- |
| A sign-in ends | with its token, or when the UI restarts: the UI is one pod |
| To undo | set `ui.ingress.enabled` and `ui.actions.enabled` to `false`, remove `ui.auth.oidc`, delete your RoleBindings |
| Devcontainers | they download `thopus-session` from the UI, and can't reach a port-forward's `localhost`: set [`sessionBinaryURL`](../../dist/chart/values.yaml#sessionbinaryurl) |

### What the UI may do

> [!WARNING]
> With sign-in on, the UI's pod may act as **any** user or group of the cluster. Let as few people into that pod as into the operator's.

## Set model keys from the UI

People you name set the key themselves, and nobody can read it back. You need the sign-in above:

```yaml {filename="values.yaml"}
ui:
  credentials: [claude-credentials]
  auth:
    oidc:
      credentialGroups: [factory-admins]
```

Apply it, then use **Agents & models**, tab **Model keys**. They get `patch` on the listed
Secrets and no `get`. To undo it, take the group out.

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

| Good to know | |
| --- | --- |
| Account name | the email before `@`; else `gitea.config.GITEA__oauth2_client__USERNAME` |
| A new client secret | restart `deployment/gitea` |
| Removing a person | stops new sign-ins; an open Gitea session lasts until you prohibit it there |
| Undoing | removing `gitea.auth.oidc` leaves the button until an admin deletes it in Gitea |

## Providers

| Provider | `issuerURL` | Groups |
| --- | --- | --- |
| Keycloak | `https://keycloak.example.com/realms/<realm>` | scope `groups` with a *Group Membership* mapper, *Full group path* off |
| Okta | `https://<org>.okta.com/oauth2/default` | a `groups` claim in the ID token |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant-id>/v2.0` | optional `email` and groups claims; IDs, or roles with `groupsClaim: roles`; no `groups` scope |
| Google Workspace | `https://accounts.google.com` | none: bind roles by hand, or put Dex in front |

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

- [Require your approval](../getting-started/approvals.md).
- [Risks](../concepts/risks.md): what sign-in doesn't limit.
