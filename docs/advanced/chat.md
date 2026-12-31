# Chat by hand

For people who know Kubernetes, at your own risk. [Slack and Matrix](../guides/matrix.md) is the way through the UI: it connects a chat, and
each person adds themselves. A chat is a `Chat` object with a Secret.

## Turn chat on

The quickstart and `install.sh` have done it ([`after v0.34.1`](../reference/status.md)). With Helm, set your version in
`VERSION`:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set chat.enabled=true
```

If you keep a settings file, [put the setting there](../install/upgrade.md#change-a-setting) instead, or your next upgrade
drops it.

## A homeserver of its own

Let the chart run one:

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

## Slack from a file

With [the app you made in Slack](../guides/matrix.md#approve-in-slack), store both tokens and apply your Chat:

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

`aliasPrefix` can't change later.

## Matrix from a file

With a homeserver of yours, make a bot account, set `chat.homeserverURL` with Helm, and
store its token:

```bash
printf "The bot's access token: "; read -rs TOKEN; echo
printf '%s' "$TOKEN" | kubectl -n webshop create secret generic matrix-bot \
  --from-file=accessToken=/dev/stdin
unset TOKEN
```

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

## Move to another homeserver

**People belong to the homeserver they were added on,** and on Slack to the workspace. The same ID elsewhere may be
somebody else. To change `homeserver`, take everyone out of `people` in the same change. Then each person adds
themselves again. After another `chat.homeserverURL`, or a bot of another Slack workspace, nobody is invited
until they do so.

Say in the Secret which homeserver its token is for ([`after v0.34.1`](../reference/status.md)). Then the token goes to no
other:

```bash
printf "The new bot's access token: "; read -rs TOKEN; echo
printf 'accessToken=%s\nhomeserver=%s\n' "$TOKEN" https://matrix.example.com |
  kubectl -n webshop create secret generic matrix-bot --from-env-file=/dev/stdin --dry-run=client -o yaml |
  kubectl apply -f -
unset TOKEN
```

Then change the address, in the Chat or with Helm. Until both are the same, the Chat says `SecretForAnotherServer`.

## Give people the right

A command needs a right in the cluster:

| Command | Right |
| --- | --- |
| `problem`, `prompt`, `pause`, `resume` | create or patch `problems` |
| an answer, `approve`, `changes:` | patch `tasks` |
| `approve <version>`, `retry` | patch `units` |

When the cluster refuses one, bind a role. With `ui.actions.enabled`, the chart makes one that covers the table:

```bash
kubectl -n webshop create rolebinding your-actions \
  --clusterrole=thopus-ui-actions --user=you@example.com
```

## When it doesn't work

`kubectl -n webshop get chat webshop -o yaml` shows why. The reasons are in [Slack and
Matrix](../guides/matrix.md#when-it-doesnt-work), and two more here:

| What you see | What to do |
| --- | --- |
| `HomeserverUnset` | Set `chat.homeserverURL` |
| `Ready`, but no answer | Read `kubectl -n thopus-system logs deploy/thopus-chat` |

Posts link to `http://localhost:8080` unless you set `chat.uiURL`.

## Take it away

Delete the Chat and its Secret. The rooms, and the chart homeserver's volume, stay.
