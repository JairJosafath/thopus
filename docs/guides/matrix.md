# Chat on Matrix

With a Chat, a project gets six rooms. thopus posts its news there and asks its
questions, and you answer from your phone: approve a spec, let `v1.2.0` into
production, ask for a change, pause a Problem. Each command runs in the cluster
as the person who typed it, so nobody can do in chat what they can't do with
`kubectl`.

> **Status:** tested against a fake homeserver, not yet against a real one or a
> real client. [What the levels mean](../reference/status.md)

This page sets it up on Matrix, and has [the rooms and
commands](#rooms-and-commands) for Slack too. A project has one Chat. To put it
in a Slack workspace, see [Chat on Slack](../chat-slack.md).

> [!IMPORTANT]
> The rooms are private and by invitation, but they are not end-to-end encrypted.
> Whoever runs the homeserver can read them.

## What you need

- **A factory that runs,** with a project (`webshop` here), and
  [its version](../install/upgrade.md#know-your-two-versions) in `VERSION`.
- **A Matrix homeserver:** the one the chart can install, or yours.
- **A Matrix client,** such as [Element](https://element.io).
- **Your Kubernetes user name:** `kubectl auth whoami`.

Which homeserver?

| Question | The chart's | Yours |
| --- | --- | --- |
| Who can join? | only the people whose accounts you list | whoever has an account that yours can invite |
| Who can reach it? | your cluster, until you put an Ingress in front | as you set it up |
| Can you back it up? | `backup.sh` and `restore.sh` stop at an install that runs it, because they don't copy its rooms ([Back up and restore](../operate/backup.md)) | yours to do; the scripts work |

For an install that you must be able to restore, use one of yours.

## 1. Turn chat on

Do one of the two. The commands with `--reuse-values` are for a change at the
installed version. If you keep a settings file, or installed with `install.sh`, put
the settings in the file and [apply it](../install/upgrade.md#change-a-setting)
instead, or your next upgrade from the file drops them.

### With the chart's own homeserver

It takes no registrations and doesn't talk to other homeservers. `accounts` lists
the people who get an account:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values \
  --set chat.enabled=true --set chat.homeserver.enabled=true \
  --set chat.homeserver.serverName=thopus.internal \
  --set 'chat.homeserver.accounts={ada}'
```

> [!CAUTION]
> Choose `serverName` well: it is part of every name in chat, and you can't change
> it without losing the homeserver's data.

A Job makes the bot, `@thopus:thopus.internal`, and puts its token in Secret
`matrix-bot` of each project in `gitea.projects`. For a project that isn't in that
list, add its namespace to `chat.homeserver.bot.namespaces`.

The Job also makes Ada's account. Read its first password and hand it over:

```bash
kubectl -n thopus-system get secret thopus-matrix-account-ada \
  -o jsonpath='{.data.password}' | base64 -d; echo
```

Ada connects through a port-forward, signs in at the homeserver
`http://localhost:8008`, and changes the password in the client:

```bash
kubectl -n thopus-system port-forward svc/thopus-matrix 8008
```

A phone can't use a port-forward. For that, put an Ingress of your own, with TLS, in
front of the Service `thopus-matrix`.

### With a homeserver of yours

1. Make an ordinary account there for the bot, and copy its access token from its
   client's settings.
2. Tell the factory the address:

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system --reuse-values \
     --set chat.enabled=true --set chat.homeserverURL=https://matrix.example.com
   ```

3. Make the Secret in the project's namespace:

   ```bash
   printf "The bot's access token: "; read -rs TOKEN; echo
   printf '%s' "$TOKEN" | kubectl -n webshop create secret generic matrix-bot \
     --from-file=accessToken=/dev/stdin
   unset TOKEN
   ```

## 2. Make the project's Chat

`matrixID` is your name on the homeserver, and `user` is what
`kubectl auth whoami` says:

```yaml {filename="chat.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Chat
metadata:
  name: webshop
  namespace: webshop
spec:
  credentialsSecretRef:
    name: matrix-bot
  people:
    - matrixID: "@ada:thopus.internal"
      user: ada@example.com
```

```bash
kubectl apply -f chat.yaml
```

**Each person adds their own entry.** The cluster takes an entry only from the user
it names, with groups that user is in. So an administrator can't add someone else,
and nobody can act as another person from chat. The next person runs
`kubectl -n webshop edit chat webshop` as themselves. If your permissions come from a
group, list it under `groups`. A user or a group that starts with `system:` is
refused: [give your own user a role](#give-people-the-right) instead.

Every field is in the reference:
[Chat](../../config/crd/bases/factory.thopus.io_chats.yaml).

## 3. Join and try it

Your client shows an invitation to a Space named after the project. Join it and its
six rooms, then type `status` in `general`.

## See that it worked

The bot answers with three counts: the Tasks at work, waiting and failed, the Units
(apps and services) that are ready, and the Problems. In the cluster, both
conditions are `True`:

```bash
kubectl -n webshop get chat webshop \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

`Ready` names the Space and says that its six rooms are ready. `Invited` says that
everyone has an invitation.

## Rooms and commands

These hold for Slack too, where each room is a channel. A command in a thread is
about the item that the thread is about.

| Room | What thopus posts | What you type | What you must be allowed to do |
| --- | --- | --- | --- |
| `updates` | merges, releases, deploys and planning rounds, collected every 10 minutes | nothing: it is for reading | |
| `general` | answers to commands | `status` | |
| `general` | | `problem <idea>` starts a new app | create `problems` |
| `general` | | `prompt <problem>: <text>` asks for a change to one | patch `problems` |
| `general` | | `pause <problem>`, `resume <problem>` | patch `problems` |
| `triage` | questions about an issue, a thread for each | your answer | patch `tasks` |
| `specs` | specs to approve | `approve`, or `changes: <text>` | patch `tasks` |
| `reviews` | changes that wait for a person | `approve`, or `changes: <text>` | patch `tasks` |
| `reviews` | deploys that wait for a person | `approve <version>` | patch `units` |
| `alerts` | what failed | `retry`, for a Unit that failed | patch `units` |

`help` in any room lists what you can type there. An idea is at most 4,000
characters, and a prompt 2,000.

A decision is the same one wherever you take it. This spec waits in the UI, whose
buttons open its pull request on the Git host. It is also a thread in `specs`, where
you answer `approve` or `changes: refund to the card`:

![A spec that waits for approval, with a summary, links to its pull request and issue, and the buttons Approve spec and Ask for changes](images/crop-decision-spec.webp "One decision in the UI, which you can also take in chat. Demo data.")

Someone who isn't in the Chat's `people` gets an answer that nothing was done.

### Give people the right

When you may not do something in the cluster, the bot answers *The cluster refused it
for* and your user name, with the reason. Someone who administers the cluster can give
you a role. With `ui.actions.enabled`, the chart makes the ClusterRole
`thopus-ui-actions`, which covers the whole table. Bind it in the project's namespace:

```bash
kubectl -n webshop create rolebinding ada-actions \
  --clusterrole=thopus-ui-actions --user=ada@example.com
```

### Change how it posts

- `spec.digestMinutes` is how often `updates` posts: 10 minutes by default, and `0`
  posts each item at once.
- `spec.rooms` renames a room, on Matrix only.
- Posts link to the UI, at `http://localhost:8080` when it has no address of its own.
  A phone can't open that. If your UI has an address, give it as `chat.uiURL`, in the
  same way as `chat.enabled` in [step 1](#1-turn-chat-on).

## When it doesn't work

The conditions say why. thopus tries again every minute until the Chat is ready.

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete` | Make the Secret with the key `accessToken`. |
| `HomeserverUnset` | Set `chat.homeserverURL`, or `spec.homeserver` in the Chat. |
| `CredentialRefused` | The homeserver refused the token. Make a new one. |
| `Unreachable` | The operator can't reach the homeserver. Check the address. |
| `AliasTaken` | Another room has this address. Delete this Chat, and make it again with another `aliasPrefix`. |
| `Duplicate` | The namespace has another Chat. Keep one. |
| `InviteRefused` | The message names the person. Check their `matrixID`. |

If the Chat is `Ready` and the bot answers nothing, look at the log of the program
that reads the rooms: `kubectl -n thopus-system logs deploy/thopus-chat`.

## Turn it off

1. Delete the Chat and its Secret:

   ```bash
   kubectl -n webshop delete chat webshop
   kubectl -n webshop delete secret matrix-bot
   ```

   The rooms stay on the homeserver, with what was said. Leave them in your client.
2. When no project has a Chat, set `chat.enabled=false` and
   `chat.homeserver.enabled=false`, as in [step 1](#1-turn-chat-on). The volume of the
   chart's homeserver stays until you delete it.

## Next steps

- [Turn alerts into issues](../alerts.md): let a monitor file issues that show up in
  these rooms.
- [Require your approval](../getting-started/approvals.md): what waits in
  `specs` and `reviews`, and what doesn't.
- [Chat on Slack](../chat-slack.md): the same rooms in a Slack workspace.
