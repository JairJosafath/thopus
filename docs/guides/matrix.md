# Chat on Matrix

This guide gives a project a set of Matrix rooms. The factory posts its news
there and asks its questions, and you answer from your phone: approve a spec,
let a release into production, ask for a change. Each command runs as the
person who typed it, so your cluster's permissions still decide.

To use Slack instead, see [Chat on Slack](../chat-slack.md). A project has one
chat.

> [!IMPORTANT]
> The rooms are private and by invitation, but they are not end-to-end
> encrypted. Whoever runs the homeserver can read them.

## What you need

- A factory that runs, with a project (`webshop` here), and its version in
  `VERSION`.
- A Matrix homeserver: the one the chart can install, or yours.
- A Matrix client, such as [Element](https://element.io).
- Your Kubernetes user name: `kubectl auth whoami`. What you may do in chat is
  what this user may do in the cluster.

## 1. Turn chat on

Pick one of the two.

If you keep a settings file, or installed with `install.sh`, put these settings
in the file and [apply it](../install/upgrade.md#change-a-setting) instead.
Otherwise your next upgrade from the file drops them.

### With the chart's own homeserver

It stays inside the cluster, takes no registrations and doesn't talk to other
homeservers. `accounts` lists the people who get an account.

> [!IMPORTANT]
> `backup.sh` and `restore.sh` stop at an install that runs this homeserver,
> because they don't copy its rooms ([Back up and
> restore](../operate/backup.md)). For an install that you must be able to
> restore, use a homeserver of yours.

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values \
  --set chat.enabled=true --set chat.homeserver.enabled=true \
  --set chat.homeserver.serverName=thopus.internal \
  --set 'chat.homeserver.accounts={ada}'
```

> [!CAUTION]
> Choose `serverName` well: it is part of every name in chat, and you can't
> change it without losing the homeserver's data.

A Job makes the bot, `@thopus:thopus.internal`, and puts its token in the
Secret `matrix-bot` of each project in `gitea.projects`. For a project that
isn't in that list, add its namespace to `chat.homeserver.bot.namespaces`.

The Job also makes Ada's account, with a first password. Read it and hand it
over:

```bash
kubectl -n thopus-system get secret thopus-matrix-account-ada \
  -o jsonpath='{.data.password}' | base64 -d; echo
```

Ada connects through a port-forward, signs in at the homeserver
`http://localhost:8008`, and changes the password in the client:

```bash
kubectl -n thopus-system port-forward svc/thopus-matrix 8008
```

A phone can't use a port-forward. For that, put an Ingress of your own, with
TLS, in front of the Service `thopus-matrix`.

### With a homeserver of yours

1. Make an ordinary account there for the bot, and copy its access token from
   its client's settings.
2. Tell the factory the address:

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system --reuse-values \
     --set chat.enabled=true --set chat.homeserverURL=https://matrix.example.com
   ```

3. Make the Secret in the project's namespace:

   ```bash
   read -rs TOKEN
   printf '%s' "$TOKEN" | kubectl -n webshop create secret generic matrix-bot \
     --from-file=accessToken=/dev/stdin
   unset TOKEN
   ```

## 2. Make the project's Chat

`matrixID` is your name on the homeserver, and `user` is what
`kubectl auth whoami` says. If your permissions come from a group, list it
under `groups`. A user or a group that starts with `system:` is refused: give
your own user a role instead ([below](#see-that-it-worked)).

Every field is in the reference:
[Chat](../../config/crd/bases/factory.thopus.io_chats.yaml).

```yaml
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

Save it as `chat.yaml` and apply it:

```bash
kubectl apply -f chat.yaml
```

**Each person adds their own entry.** The cluster takes an entry only from the
user it names, with groups that user is in. So an admin can't add someone
else, and nobody can act as another person from chat.

## 3. Join and try it

Your client shows an invitation to a Space named after the project, with six
rooms:

| Room | What happens there | What you can type |
| --- | --- | --- |
| `updates` | news, collected every 10 minutes | nothing, it is for reading |
| `general` | commands | `status`, `help`, `problem <idea>`, `prompt <problem>: <text>`, `pause <problem>`, `resume <problem>` |
| `triage` | the factory's questions, a thread for each | your answer, in the thread |
| `specs` | specs to approve | `approve`, or `changes: <text>`, in the thread |
| `reviews` | changes and deploys that wait for a person | `approve` or `changes: <text>` for a change, `approve <version>` for a deploy, in the thread |
| `alerts` | what failed | `retry`, in the thread of a Unit that failed |

`problem <idea>` starts a new app, and `prompt` asks for a change to one.

## See that it worked

```bash
kubectl -n webshop get chat webshop \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

`Ready` and `Invited` are True. Then type `status` in `general`: the bot
answers with what the project is doing.

If it refuses a command, your user isn't allowed to do it in the cluster.
Someone who administers the cluster can give the user a role; with
`ui.actions.enabled`, the chart makes the ClusterRole `thopus-ui-actions`,
which covers what chat does. Bind it in the project's namespace:

```bash
kubectl -n webshop create rolebinding ada-actions \
  --clusterrole=thopus-ui-actions --user=ada@example.com
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete` | Make the Secret with the key `accessToken`. |
| `HomeserverUnset` | Set `chat.homeserverURL`, or `spec.homeserver` in the Chat. |
| `CredentialRefused` | The homeserver refused the token. Make a new one. |
| `Unreachable` | The operator can't reach the homeserver. Check the address. |
| `AliasTaken` | Another room has this address. Delete this Chat, and make it again with another `aliasPrefix`. |
| `Duplicate` | The namespace has another Chat. Keep one. |
| `InviteRefused` | The message names the person. Check their `matrixID`. |

## Open the links from a phone

Posts link to the UI, at `http://localhost:8080` when the UI has no address of
its own. That works only on the computer with the port-forward. If your UI has
an address, give it:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set chat.uiURL=https://thopus.example.com
```

## What has not been tried

The tests run against a fake homeserver. No test runs against a real one, or
with a real client.

## What next

- Change how often `updates` posts with `spec.digestMinutes`, or a room's name
  with `spec.rooms`.
- [Alerts from your apps](../alerts.md) file issues that show up here.
