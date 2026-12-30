# Slack and Matrix

A Chat gives a project six channels, rooms on Matrix, where thopus posts news and
questions, and where you answer `approve` from your phone.

![Approving from your phone. A change or a release waits. You answer approve in Slack or Matrix, in the signed-in browser, or with kubectl. All three go to the cluster, which asks what your own user may do, and only then does thopus go on.](../drawings/approve-in-slack.svg)

Slack and Matrix are [Tested against fakes](../reference/status.md). The rooms are
private, but not end-to-end encrypted.

## What you need

- A running factory, with a project (`webshop`) and your version in `VERSION`.
- Your Kubernetes user name: `kubectl auth whoami`.
- Turn chat on:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set chat.enabled=true
```

If you keep a settings file, or installed with `install.sh`, put this setting in the file
and [apply it](../install/upgrade.md#change-a-setting) instead, or your next upgrade drops
it.

## Approve in Slack

1. At [api.slack.com/apps](https://api.slack.com/apps), make an app with *Socket Mode*
   on. It gives an app token with `connections:write`.
2. Give the bot the scopes `groups:write`, `groups:read`, `groups:history`,
   `chat:write` and `reactions:write`, subscribe it to `message.groups`, leave token
   rotation off, and install it.
3. Store both tokens, then apply your Chat:

```bash
printf 'Bot token: '; read -rs BOT_TOKEN; echo
printf 'App token: '; read -rs APP_TOKEN; echo
printf 'botToken=%s\nappToken=%s\n' "$BOT_TOKEN" "$APP_TOKEN" |
  kubectl -n webshop create secret generic slack-bot --from-env-file=/dev/stdin
unset BOT_TOKEN APP_TOKEN
```

```yaml {filename="chat.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Chat
metadata:
  name: webshop
  namespace: webshop
spec:
  host: slack
  credentialsSecretRef: {name: slack-bot}
  aliasPrefix: webshop
  slack:
    people:
      - slackID: U0123ABCD
        user: you@example.com
```

`slackID` is in Slack: your profile, *⋮*, *Copy member ID*. It starts with `U` or `W`.

```bash
kubectl apply -f chat.yaml
```

- **Then:** six channels, `webshop-updates` to `webshop-alerts`, where you type `approve`.
- **What overrules it:** chat gives no new powers. A command runs as whoever typed it.
- The cluster needs a direct route to Slack: the connection reads no proxy.
- `aliasPrefix` can't change later. Unanswered after a restart? Send it again.

## Use Matrix instead

With a homeserver of yours, make a bot account, set `chat.homeserverURL` with Helm, and
store its token:

```bash
printf "The bot's access token: "; read -rs TOKEN; echo
printf '%s' "$TOKEN" | kubectl -n webshop create secret generic matrix-bot \
  --from-file=accessToken=/dev/stdin
unset TOKEN
```

Or let the chart run one:

```bash
# With a settings file, put these settings in it too, or your next upgrade drops them.
# The chart puts the bot's token in Secret matrix-bot of each project in gitea.projects.
# For another project, also: --set 'chat.homeserver.bot.namespaces={webshop}'
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values \
  --set chat.enabled=true --set chat.homeserver.enabled=true \
  --set chat.homeserver.serverName=thopus.internal \
  --set 'chat.homeserver.accounts={you}'
kubectl -n thopus-system get secret thopus-matrix-account-you \
  -o jsonpath='{.data.password}' | base64 -d; echo
kubectl -n thopus-system port-forward svc/thopus-matrix 8008
```

In a Matrix client such as [Element](https://element.io), choose `http://localhost:8008`
as the homeserver, sign in as `you` with that first password, and change it. Then accept
the invitation to the project's Space. A phone needs an Ingress of yours, with TLS, before
the Service `thopus-matrix`.

> [!CAUTION]
> You can't change `serverName` later. Chat stops for a moment while
> [`backup.sh`](../operate/backup.md) copies the homeserver.

```yaml {filename="chat-matrix.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Chat
metadata:
  name: webshop
  namespace: webshop
spec:
  credentialsSecretRef: {name: matrix-bot}
  people:
    - matrixID: "@you:thopus.internal"
      user: you@example.com
```

A project has one Chat, on one host.

**Each person adds their own entry:** nobody can add someone else. If your permissions
come from a group, list it under `groups`. A user or a group that starts with `system:`
is refused.

**People belong to the homeserver they were added on.** To change `homeserver`, take
everyone out of `people` in the same change. Then each person adds themselves again.

## Rooms and commands

| Room | What you type | Right you need |
| --- | --- | --- |
| `updates` | nothing: it is for reading | |
| `general` | `status`, `problem <idea>`, `prompt <app>: <text>`, `pause`, `resume` | create or patch `problems` |
| `triage` | your answer to a question | patch `tasks` |
| `specs`, `reviews` | `approve`, or `changes: <text>` | patch `tasks` |
| `reviews` | `approve <version>` for a deploy | patch `units` |
| `alerts` | `retry`, for a part that failed | patch `units` |

`help` in any room lists what you can type.

A thread in `specs` reads like this (example data):

```text
Spec of issue #12: Refund to the card
Waits for your approval of commit 1a2b3c4:
say approve in this thread,
or changes: <what to change>.

you: approve
```

## Give people the right

When the cluster refuses a command, someone who administers it binds a role. With
`ui.actions.enabled`, the chart makes one that covers the table:

```bash
kubectl -n webshop create rolebinding your-actions \
  --clusterrole=thopus-ui-actions --user=you@example.com
```

## When it doesn't work

`kubectl -n webshop get chat webshop -o yaml` shows why.

| What you see | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete` | Make the Secret with the keys above. |
| `ScopeMissing` | Add the scope it names, and install the Slack app again. |
| `HomeserverUnset` | Set `chat.homeserverURL`. |
| `CredentialRefused`, `Unreachable` | Make a new token, or check the address. |
| `AliasTaken`, `Duplicate` | Keep one Chat per project, with a free `aliasPrefix`. |
| `InviteRefused` | Correct the ID of the person it names. |
| "made for another server" | Take your entry out, apply, wait a minute, and add it again. |
| `Ready`, but no answer | Read `kubectl -n thopus-system logs deploy/thopus-chat`. |

Posts link to `http://localhost:8080` unless you set `chat.uiURL`. To turn chat off,
delete the Chat and its Secret. The rooms, and the chart homeserver's volume, stay.
