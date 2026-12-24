# Access and single sign-on

Straight after an install, whoever can reach the UI's port-forward can create apps,
add requests to them and pause them, and nobody signs in. This page connects your
sign-in provider, so that people act under their own name, and says who may do what.

> **Status:** both sign-ins are tested against a stand-in provider, not yet against the
> ones named here. [What the levels mean](../reference/status.md)

## Who can do what

| Who | Sees | May do |
| --- | --- | --- |
| Anyone who reaches the UI, no sign-in set up | All that the UI shows | Create an app, add a request, pause and resume. With `ui.actions.enabled`, every action except approving a spec or a change that waits for a person, all in the UI's own name |
| Anyone who reaches the UI, sign-in set up | The same. **Reading needs no sign-in** | Nothing: an action answers "Sign in to act" |
| Signed in, in no group of yours | The same | Nothing, until you [bind them a role](#let-people-act-in-the-ui) |
| In one of `actionGroups` | The same | Every action, in every project |
| In one of `credentialGroups` | The same | [Set a model key](#set-model-keys-from-the-ui). Nobody can read one |
| In a Gitea team, through `groupTeamMap` | That organization in Gitea | File and label issues, review and approve pull requests |
| In `adminGroup` | All of Gitea | Everything in Gitea, its settings and the rules that guard `main` included |
| With `kubectl` | What your cluster's roles allow | The same. Whoever may edit a Crew or an Agent decides what agents do |

The role that you pick on the UI's first visit is a preference of your browser. It gives
no rights and takes none.

## What you need

For a sign-in:

- An Ingress controller, a host name for the UI, and a certificate for it. The
  sign-in works over `https` only.
- A sign-in provider that speaks OpenID Connect, such as Keycloak, Okta,
  Microsoft Entra ID, Google Workspace or Dex, and the right to register a
  client there.
- Your settings in a file ([Change a setting](../install/upgrade.md#change-a-setting)).
  A [production install](../getting-started/dedicated.md) asks for these settings
  when you install.

The examples use `factory.example.com` for the UI and `git.example.com` for Gitea.

**If only you use it,** you need none of that. Set `ui.actions.enabled: true`, and the
UI does everything in its own name for whoever reaches the port-forward. Set up the
sign-in before you give the UI a host name, and keep it for as long as the UI has one.

Turning sign-in on gives the UI's pod far-reaching rights in the cluster. Read
[what the UI may do](#what-the-ui-may-do) first.

## Let people act in the UI

Signed in, a person can change a Problem's and a Crew's settings, run a release
or a scaffold again, run a Unit's checks, approve a version for a deploy, add a
schedule or run one now, answer a Standard's update, make a Task from a goal, start
a Benchmark and move a Standard to another version. They can also approve a spec or a
change that waits for a person, or ask for changes to it.
Each change is made in that person's name, so your cluster's own permissions
decide.

1. Register the UI as a client at your provider, with the redirect URL
   `https://factory.example.com/ui/callback`.
   [Providers](#providers) says what each one calls it.

2. Put the client's secret in a file that only you can read, with no line break after
   it, because the UI sends the file's content as it is. Then make a Secret of it:

   ```bash
   kubectl -n thopus-system create secret generic thopus-ui-oidc \
     --from-file=client-secret=./client-secret
   ```

3. Add this to your settings file:

   ```yaml {filename="values.yaml"}
   ui:
     ingress:
       enabled: true
       host: factory.example.com
       className: nginx              # empty: the cluster's default class
       tlsSecretName: factory-tls    # yours or cert-manager's
     actions:
       enabled: true
     auth:
       oidc:
         issuerURL: https://login.example.com       # exactly as its ID tokens name it
         clientID: thopus-ui
         existingSecret: thopus-ui-oidc
         scopes: [openid, email, profile, groups]   # leave groups out if your provider has no such scope
         actionGroups: [factory-actors]             # these groups may take every action
   ```

   With an Ingress of your own instead, leave `ui.ingress` out, set
   `ui.allowedHosts: [factory.example.com]`, and send the host to Service
   `thopus-ui`, port 8080, with TLS.

4. [Apply the file](../install/upgrade.md#change-a-setting).

5. To give one person the actions in one project only, bind the role yourself:

   ```bash
   kubectl -n webshop create rolebinding ui-actions-alice \
     --clusterrole=thopus-ui-actions --user=oidc:alice@example.com
   ```

   The UI acts as `oidc:` and the person's verified email, with `oidc:` and
   each of their groups. `usernamePrefix` and `groupsPrefix` change that
   beginning. Because of it, nobody who signs in becomes a user that the
   cluster knows already.

**See that it worked.** Open `https://factory.example.com/` and choose **Sign
in**. You go to your provider and come back to the same page, and the top bar
shows who you are. Signed out, an action answers:

```text
Sign in to act: the UI makes writes only as a person signed in
```

**To undo it,** take the UI off its host name in the same change: set
`ui.ingress.enabled: false`, remove `ui.allowedHosts` and `ui.auth.oidc`, set
`ui.actions.enabled: false`, and apply. You then reach the UI over a
port-forward again. With `install.sh`, the profile asks for these values: give
your own `requiredValues` without the `ui.` entries, as in
[A production install](../getting-started/dedicated.md). Then delete the
RoleBindings that you made yourself.

A sign-in ends when its ID token expires, or when the UI restarts: the UI keeps
sign-ins in memory. For the same reason it runs as one pod while sign-in is on.

### What the UI may do

- Everyone who reaches the page can **read** what it shows, signed in or not.
  Limit who reaches the host if that matters.
- With sign-in on, the UI's pod may act as **any** user or group of the
  cluster. Kubernetes can't limit that to the names that begin with `oidc:`.
  So allow as few people to run commands in that pod, or to read its token, as
  for the operator's. [One install is one trust
  domain](../concepts/fence.md#one-install-is-one-trust-domain) says why.

### Let devcontainers register

A devcontainer that the factory made downloads `thopus-session` from the UI,
under `/downloads/`. Its build must reach that address. With a port-forward the
address is `localhost`, which a container can't reach: set
[`sessionBinaryURL`](../../dist/chart/values.yaml#sessionbinaryurl) to one that
it can. Without it the devcontainer starts, but the UI doesn't show it as a
Session.

The download is checked against the `SHA256SUMS` beside it. The UI serves no
signature. A GitHub release does, and it is checked when `cosign` is in the
devcontainer.

## Set model keys from the UI

The people you name set the agents' model key themselves, so it doesn't pass
through whoever runs the cluster. The UI shows whether a key is set, when and by
whom. Nobody can read one back.

You need the sign-in above.

1. Name the groups in your settings file, and
   [apply it](../install/upgrade.md#change-a-setting):

   ```yaml {filename="values.yaml"}
   ui:
     credentials: [claude-credentials]        # the default
     auth:
       oidc:
         credentialGroups: [factory-admins]   # may set the keys
   ```

   The UI makes a Secret that is missing, empty. One that you made with
   `kubectl` stays as it is.

2. In the UI, open **Agents & models**, tab **Model keys**, and sign in. Pick
   `CLAUDE_CODE_OAUTH_TOKEN` for a token from `claude setup-token`, or
   `ANTHROPIC_API_KEY`, and paste the value.

**See that it worked.** The tab says that the key is set. Within a minute or so
the agents use it, with no restart.

Setting a key replaces that key and leaves the Secret's others. **To undo it,**
take the group out of `credentialGroups`. An empty `ui.credentials` hides the
tab. The Secret stays.

What this gives, exactly:

- ClusterRole `thopus-ui-credentials` lets those groups `patch` the listed
  Secrets, in the release's namespace alone. It has no `get`, so they can't read
  the key with `kubectl` either. For anyone else, make a RoleBinding to it
  there.
- Role `thopus-ui-credentials-keeper` lets the UI's own account make Secrets in
  that namespace, and `get` the listed ones. The UI asks only for their
  metadata.

Without a sign-in there is no tab. Then store the key
[with `kubectl`](../install/credentials.md).

## Sign in to Gitea with the same account

People then read issues and review pull requests without a password of Gitea's,
and whoever you remove at the provider can't sign in to either.

You need [an address for Gitea outside the cluster](gitea.md), which is where
the provider sends people back to. The UI's sign-in isn't needed, but the two
are usually set together.

1. Register a second client at the provider, of Gitea's own, with the redirect
   URL `https://git.example.com/user/oauth2/sso/callback`. The `sso` in it is
   `gitea.auth.oidc.name`.

2. Put its secret in Gitea's namespace, from a file that only you can read, again
   with no line break after it:

   ```bash
   kubectl -n gitea create secret generic thopus-gitea-oidc \
     --from-file=client-secret=./gitea-client-secret
   ```

3. Add this to your settings file, and
   [apply it](../install/upgrade.md#change-a-setting):

   ```yaml {filename="values.yaml"}
   gitea:
     externalURL: https://git.example.com
     auth:
       oidc:
         issuerURL: https://login.example.com   # the same provider
         clientID: thopus-gitea                 # not the UI's client
         existingSecret: thopus-gitea-oidc
         scopes: [openid, email, profile, groups]
         groupsClaim: groups
         groupTeamMap:                          # group: {organization: [team, ...]}
           factory-actors:
             webshop: [builders]
         adminGroup: factory-admins             # optional: these people are Gitea admins
   ```

**See that it worked.** Gitea's sign-in page has a button **Sign in with sso**.
The first time a person uses it, Gitea makes their account and adds them to
their groups' teams.

What to know:

- **Names.** An account is named after the part of the email before the `@`.
  For another claim, set `gitea.config.GITEA__oauth2_client__USERNAME` to
  `preferred_username` or `nickname`.
- **Teams.** The factory makes a team in `groupTeamMap` that is missing, with
  write access to the organization's repositories, and never changes one that
  exists. The organization must be one of `gitea.projects`, or `templates`.
  Someone who leaves a group leaves its teams at their next sign-in.
- **Passwords.** Nobody can make an account with a password. The admin, the
  agents' accounts and older accounts keep theirs.
- **A new client secret** needs a restart:
  `kubectl -n gitea rollout restart deployment/gitea`.
- **Removing someone.** At the provider, this stops new sign-ins. A session they
  have in Gitea lasts until it expires. To end it at once, prohibit their
  sign-in in Gitea, under *Site Administration*.

**To undo it,** take `gitea.auth.oidc` out of your file and apply. The button
stays until an admin deletes it in Gitea, under *Site Administration*,
*Authentication Sources*.

## Providers

Use the same groups in the UI's `actionGroups` and in Gitea's `groupTeamMap`.

| Provider | `issuerURL` | `scopes` | Where the redirect URLs go |
| --- | --- | --- | --- |
| Keycloak | `https://keycloak.example.com/realms/<realm>` | `[openid, email, profile, groups]` | *Valid redirect URIs* of each client |
| Okta | `https://<org>.okta.com/oauth2/default` | `[openid, email, profile, groups]` | *Sign-in redirect URIs* of each app integration |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant-id>/v2.0` | `[openid, email, profile]` | *Web* redirect URIs of each app registration |
| Google Workspace | `https://accounts.google.com` | `[openid, email, profile]` | *Authorized redirect URIs* of each OAuth client |

Getting the groups takes one more step at each:

- **Keycloak.** Add a client scope `groups` with a *Group Membership* mapper:
  token claim name `groups`, *Full group path* off. Make it an optional scope of
  both clients.
- **Okta.** Add a `groups` claim to the authorization server, in the ID token,
  with a filter such as *Matches regex* `.*`.
- **Microsoft Entra ID.** In each app registration's *Token configuration*, add
  the optional `email` claim and a groups claim. It holds the groups' object
  IDs, so write those IDs in `actionGroups`, `groupTeamMap` and `adminGroup`. Or
  give the app roles and set `groupsClaim: roles`.
- **Google Workspace.** Google sends no groups. Give people access one by one,
  with a RoleBinding for the UI and a team in Gitea. Or put a provider in front
  that reads Google's groups, such as Dex with its Google connector, or
  Keycloak.

## Check it with your own provider

No test has met your provider, so check it by hand:

1. Sign in to the UI and to Gitea as someone in the group: an action in the UI
   works, and Gitea shows the team.
2. Sign in as someone who isn't: the same action is refused.
3. Remove the first person at the provider: they can't sign in again.

## When it doesn't work

| What you see | Why, and what to do |
| --- | --- |
| `Misdirected Request: this server does not answer for that host` | The name isn't in `ui.ingress.host` or `ui.allowedHosts`. |
| Signed in, an action is refused | Your cluster gave this person no right. Check that the group is in `actionGroups`, and that the provider sends the groups ([Providers](#providers)). |
| "Sign in to act", though you were signed in | The sign-in ended: its token expired, or the UI restarted. |
| Gitea's pod doesn't start | The provider didn't answer, or `issuerURL` is wrong. `kubectl -n gitea logs deployment/gitea -c setup` says which. The provider has to answer the first time. Later, Gitea starts without it. |
| A devcontainer doesn't show as a Session | It couldn't download `thopus-session` ([Let devcontainers register](#let-devcontainers-register)). |

## Next steps

- [Configure the built-in Gitea](gitea.md), which its sign-in needs.
- [Require your approval](../getting-started/approvals.md): with names behind it, an
  approval says who gave it.
- [Risks of agents that merge code](../concepts/risks.md): what sign-in doesn't limit.
