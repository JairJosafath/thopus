# Slack and Matrix

Connect a chat, and a project gets six channels, rooms on Matrix. thopus posts news and questions there, and you answer
`approve` from your phone.

![Approving from your phone. A change or a release waits. You answer approve in Slack or Matrix, or in the signed-in browser. Either way the cluster asks what your own user may do, and only then does thopus go on.](../drawings/approve-in-slack.svg)

Slack and Matrix are [Tested against fakes](../reference/status.md). The rooms are private, but not end-to-end
encrypted. The forms are there [`after v0.34.1`](../reference/status.md).

## Approve in Slack

1. At [api.slack.com/apps](https://api.slack.com/apps), make an app with *Socket Mode* on. It gives an app token with
   `connections:write`.
2. Give the bot the scopes `groups:write`, `groups:read`, `groups:history`, `chat:write` and `reactions:write`, subscribe
   it to `message.groups`, leave token rotation off, and install it.
3. In thopus, go to **Settings**, **Chat**, and press *Connect a chat*:

| Field | What to give |
| --- | --- |
| *Which one* | Slack |
| *Bot token*, *App token* | The two from Slack |
| *Start of the channels' names* | Such as `webshop`: thopus makes `webshop-updates` to `webshop-alerts`. It can't change later |
| *Your member ID* | In Slack: your profile, *⋮*, *Copy member ID* |

thopus makes the channels and invites you. Type `approve` in a thread that asks for it.

## Use Matrix instead

Choose *Matrix* in the same form:

| Field | What to give |
| --- | --- |
| *Homeserver* | Its address, such as `https://matrix.example.com` |
| *The bot's access token* | Of an account you made for thopus there |
| *Your Matrix ID* | The whole one, such as `@you:example.com` |

Accept the invitation to the project's Space in a Matrix client such as [Element](https://element.io).

No homeserver? thopus can bring one along. Whoever runs the cluster [turns it on](../advanced/chat.md#a-homeserver-of-its-own).

## Let others in

Each person adds themselves: **Settings**, **Chat**, *Add me*. Nobody can add someone else, because what a person writes
in chat is done as them. **What overrules it:** chat gives no new powers. A command that you may not do in the UI, you may
not do here either. [Who may do what](../operate/access.md#who-can-do-what).

## Rooms and commands

| Room | What you type |
| --- | --- |
| `updates` | nothing: it is for reading |
| `general` | `status`, `problem <idea>`, `prompt <app>: <text>`, `pause`, `resume` |
| `triage` | your answer to a question |
| `specs`, `reviews` | `approve`, or `changes: <text>` |
| `reviews` | `approve <version>` for a deploy |
| `alerts` | `retry`, for a part that failed |

`help` in any room lists what you can type.

A thread in `specs` reads like this (example data):

```text
Spec of issue #12: Refund to the card
Waits for your approval of commit 1a2b3c4:
say approve in this thread,
or changes: <what to change>.

you: approve
```

## Get less news

Press *How often news comes*. thopus gathers the news of `updates` for so many minutes, 10 unless you change it, and posts
it as one message. With 0, each comes by itself.

## When it doesn't work

**Settings**, **Chat** says in words what is wrong:

| What you see | What to do |
| --- | --- |
| `ScopeMissing` | Add the scope it names, and install the Slack app again |
| `CredentialRefused`, `SecretMissing`, `SecretIncomplete` | *Replace the token* |
| `Unreachable` | Check the address. Slack needs a direct way out of the cluster: the connection reads no proxy |
| `AliasTaken` | Someone has these names there: connect it again with another start |
| `Duplicate` | A project has one chat, on one host |
| `InviteRefused` | Correct the ID of the person it names |
| `AddedElsewhere`, or "made for another server" in a room | *Change my entry*, empty the field and save. A minute later, *Add me* |
| It says that it works, and nobody answers | Whoever runs the cluster [looks further](../advanced/chat.md#when-it-doesnt-work) |

A command without an answer after a restart: send it again.

## Move, or stop

Press *Disconnect* in **Settings**, **Chat**. The page says what stops and what stays. To move to another server, then press
*Connect a chat*. Each person adds themselves again, and thopus asks there what still waits for a person.
