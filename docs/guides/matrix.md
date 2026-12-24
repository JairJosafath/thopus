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

```bash
kubectl apply -f chat.yaml
```

**Then:** six channels, `webshop-updates` to `webshop-alerts`, where you type `approve`
or `changes: refund to the card`. **What overrules it:** chat gives no new powers. A
command runs as whoever typed it, and each person adds only their own entry. The
cluster needs a direct route to Slack: the connection reads no proxy.

## Use Matrix instead

| Homeserver | What to do |
| --- | --- |
| Yours | Make a bot account, set `chat.homeserverURL` with Helm, and put its token in Secret `matrix-bot` as `accessToken` |
| The chart's | `--set chat.homeserver.enabled=true --set chat.homeserver.serverName=thopus.internal`, with the people in `chat.homeserver.accounts`. You can't change the server name later, and the backup scripts don't cover it |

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

![A spec that waits for approval, with a summary, links to its pull request and issue, and the buttons Approve spec and Ask for changes](images/crop-decision-spec.webp "The same decision in the UI. Demo data.")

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
| `Ready`, but no answer | Read `kubectl -n thopus-system logs deploy/thopus-chat`. |

To turn it off, delete the Chat and its Secret.
