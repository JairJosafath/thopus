# Chat on Slack

When your team already lives in Slack, put a project's Chat there: six private
channels where thopus posts its news and its questions, and where you type
`approve`, `changes: use the existing table` or `retry`. Each command runs in the
cluster as the person who typed it. The channels and the commands are those of
[Chat on Matrix](guides/matrix.md#rooms-and-commands). This page has what is
different: the Slack app, its two tokens and the network.

> **Status:** tested against a fake Slack, not yet against a real workspace.
> [What the levels mean](reference/status.md)

## What you need

- **A factory that runs,** with a project (`webshop` here), and
  [its version](install/upgrade.md#know-your-two-versions) in `VERSION`.
- **Someone who may install an app** in your Slack workspace.
- **Your Kubernetes user name:** `kubectl auth whoami`.
- **A direct route from the cluster to Slack.** The commands arrive over a WebSocket,
  and that connection reads no proxy setting. A cluster that reaches Slack only
  through an HTTPS proxy gets the channels and the posts, but no commands.

A project has one Chat, on one host. To move one from Matrix, delete it and make a new
one: `host` can't change.

## 1. Make the Slack app

At [api.slack.com/apps](https://api.slack.com/apps), choose *Create New App → From
scratch*. Give it a name, which is the bot's, such as `thopus`, and pick the
workspace.

1. **Socket Mode.** Under *Settings → Socket Mode*, turn on *Enable Socket Mode*.
   Slack asks for an app-level token. Name it, and give it the one scope
   `connections:write`. Keep the token, which starts with `xapp-`: it is
   `appToken`.
2. **The bot's scopes.** Under *Features → OAuth & Permissions → Scopes → Bot Token
   Scopes*, add these five and no others:

   | Scope | What thopus does with it |
   | --- | --- |
   | `groups:write` | makes the private channels, sets their topics, invites people |
   | `groups:read` | finds its channels again, and who is in them |
   | `groups:history` | reads what is said in its channels |
   | `chat:write` | posts, and edits its own posts |
   | `reactions:write` | puts a check mark on a finished thread |

   thopus reads no public channel, no direct message and no e-mail address.
3. **The event.** Under *Features → Event Subscriptions*, turn on *Enable Events*, then
   add `message.groups` under *Subscribe to bot events*. With Socket Mode on, Slack
   asks for no request URL.
4. **Token rotation stays off,** under *OAuth & Permissions → Advanced token security*. A
   rotating token expires after twelve hours, and thopus doesn't refresh it.
5. **Install it.** Under *OAuth & Permissions*, choose *Install to Workspace*. Keep the
   *Bot User OAuth Token*, which starts with `xoxb-`: it is `botToken`. If you add a
   scope later, install the app again.

## 2. Make the Secret

One Secret with both tokens, in the project's namespace. No agent and no CI job sees
them:

```bash
printf 'Bot token (xoxb-): '; read -rs BOT_TOKEN; echo
printf 'App token (xapp-): '; read -rs APP_TOKEN; echo
printf 'botToken=%s\nappToken=%s\n' "$BOT_TOKEN" "$APP_TOKEN" |
  kubectl -n webshop create secret generic slack-bot --from-env-file=/dev/stdin
unset BOT_TOKEN APP_TOKEN
```

## 3. Turn chat on

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set chat.enabled=true
```

This is for a change at the installed version. If you keep a settings file, or installed
with `install.sh`, put this setting in the file and
[apply it](install/upgrade.md#change-a-setting) instead, or your next upgrade from the file
drops it. For GovSlack, set `chat.slack.apiURL` to its address too.

## 4. Make the project's Chat

`slackID` is your member ID, which starts with `U` or `W`: in Slack, open your profile and
choose *⋮ → Copy member ID*. `user` is what `kubectl auth whoami` says:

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
        user: ada@example.com
```

```bash
kubectl apply -f chat.yaml
```

`aliasPrefix` starts each channel's name: `webshop-updates`, `webshop-general` and so on.
It takes lowercase letters, digits, `-` and `_`, at most 70, and can't change later.
Without it, the prefix is `thopus-` and the namespace.

As on Matrix, [each person adds their own entry](guides/matrix.md#2-make-the-projects-chat),
and a user or group that starts with `system:` is refused. Every field is in the reference:
[Chat](../config/crd/bases/factory.thopus.io_chats.yaml).

## See that it worked

```bash
kubectl -n webshop get chat webshop
```

`READY` is `True` once the six channels exist. You are in them. Type `status` in
`webshop-general`, and the bot answers with what the project is doing. If it says that the
cluster refused a command, [give the person the right](guides/matrix.md#give-people-the-right).

## What is particular to Slack

- **A person is invited once.** On Slack an invitation puts you in the channel, so thopus
  doesn't pull back someone who left.
- **A channel's name stays.** A Slack Chat takes no `rooms`, `space`, `homeserver` or
  Matrix `people`; the cluster refuses them.
- **A restart catches up, with two exceptions.** When the connection drops or `thopus-chat`
  restarts, it reads what was said meanwhile, in each channel and in the threads of its last
  200 messages. Say these again: a reply in an older thread, and, after a restart, a message
  older than one that was answered already.
- **Keep the nodes' clocks right,** with NTP. thopus compares them with the times of Slack's
  messages when it starts to read. If they differ, it may miss a message of that moment, or
  answer it twice.
- **Nothing calls into the cluster,** so you need no Ingress. If the cluster restricts what
  goes out, let the operator and `thopus-chat` reach
  [the hosts that Slack lists](https://docs.slack.dev/admins/slack-domains-and-ips) for the
  Web API and Socket Mode.

## When it isn't Ready

```bash
kubectl -n webshop get chat webshop \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete` | Make the Secret with both keys, `botToken` and `appToken`. |
| `ScopeMissing` | Add the scope that the message names to *Bot Token Scopes*, and install the app again. thopus sees it within a minute. |
| `CredentialRefused` | Slack refused `botToken`. Copy it again, or install the app again. |
| `Unreachable` | Slack couldn't be reached, or failed. Check what may leave the cluster. thopus tries again. |
| `AliasTaken` | A channel of that name exists, and the bot isn't in it. Invite the bot, rename the other channel, or make the Chat again with another `aliasPrefix`. |
| `Duplicate` | The namespace has another Chat. Keep one. |
| `HostNotSupported` | This operator can't talk to Slack. Upgrade it. |
| `HomeserverUnset` | `chat.slack.apiURL` is empty. Set it. |
| `InviteRefused` | The message names each person that Slack wouldn't invite, and why, such as `user_not_found`. Correct their `slackID` or their account. Everyone else is in. |

If the Chat is `Ready` and the bot answers nothing, read
`kubectl -n thopus-system logs deploy/thopus-chat`. Check that the app has the event
`message.groups`, and that no proxy stands between the cluster and Slack.

## Turn it off

1. Delete the Chat and its Secret. The channels stay in Slack, with what was said:

   ```bash
   kubectl -n webshop delete chat webshop
   kubectl -n webshop delete secret slack-bot
   ```

2. In Slack, archive the channels, and delete the app, which ends its tokens.
3. When no project has a Chat, set `chat.enabled=false`, as in [step 3](#3-turn-chat-on).

## Next steps

- [Rooms and commands](guides/matrix.md#rooms-and-commands): what you can type in each
  channel, and what you must be allowed to do.
- [Turn alerts into issues](alerts.md): let a monitor file issues that show up in these
  channels.
