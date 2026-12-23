# Plan: Microsoft Teams, for requests and for chat

> **Decided against for now** (the owner, 2026-12-23). Teams waits until
> Microsoft's way to connect without a public address, Teams' socket mode, is
> out of preview.
>
> **Why.** The way in that Microsoft supports for production needs a public
> HTTPS endpoint. It would be the first path from the internet into
> `thopus-chat`, a process that acts as people.
>
> **What reopens it.** Socket mode leaving preview; Microsoft gives no date.
> The plan is then read again before anything is built: how messages come in
> changes (decision 1, and the endpoint, its checks and its chart parts that
> follow from it), and the limits listed under
> [How messages get in](#how-messages-get-in) are checked again. Until then
> the steps, #653 to #658, stay open as `status/waiting`.
>
> The rest of this page is the plan as it was proposed, before the decision.

Two rows of [docs/comparison.md](../comparison.md) that said "not yet"
(#46): Teams as a place requests come from, and as a chat host beside Matrix
and Slack ([requests-and-chat.md](done/requests-and-chat.md), #61, whose
decision 23 left Teams for when someone asks). Written 2026-12-23.

## The judgement first

**Teams costs more than Slack, and the extra is not code: it is a public
address.** Slack's Socket Mode lets `thopus-chat` dial out, so a factory with
no way in from the internet can use it. Teams has no such way that Microsoft
supports for production: messages reach a bot as HTTPS requests to an address
Microsoft's cloud can reach. That address would be the first way in from the
internet to `thopus-chat`, a process that acts as the people it hears from.

| | Slack, as built | Teams |
| --- | --- | --- |
| Messages in | `thopus-chat` dials out | a public HTTPS endpoint with a certificate |
| Who makes the app | whoever may install apps in the workspace | an Entra app, a bot registration and an app package, uploaded by a Teams admin, or by a user where the policy allows it |
| Rooms | the bot makes them | a person makes six channels, once |
| A command | `approve` | `@thopus approve` |
| Messages while it is down | read back after a restart | lost |
| Can be tried on a laptop | yes | only through a tunnel |

**We recommend the smaller version**, and the steps below build that and
nothing more: one more adapter behind the chat port, over the HTTPS endpoint,
off unless a user turns it on. Commands are text, by @mention. It asks for no
Microsoft Graph permission and no permission to read a team's messages, sends
no cards or buttons, and has no request source of its own, since the chat's
`general` room already takes requests (decision 2). One adapter closes both
rows.

**If the owner doesn't want a public endpoint into `thopus-chat`, don't build
this now** (what the owner chose). Write "decided against, until Teams' socket
mode is ready for production" in the comparison, which #46 allows, and look
again when it is. Only how messages come in would then differ (decision 1);
the rest of this plan would stand.

## Goal

A person in a Teams channel writes `@thopus problem customers can't find
their invoices`, and the factory takes it up as it does from Slack. The
factory posts its news, specs, reviews and alerts in the team's channels, and
`@thopus approve` in a thread approves, as that person and with that person's
rights. A user who doesn't turn Teams on gets no new listener, Service or
Ingress.

## What Teams offers today

Read on Microsoft's pages on 2026-12-23. What we could not verify is listed
under [What we could not verify](#what-we-could-not-verify).

### How messages get in

| Way | Public address? | Fits? |
| --- | --- | --- |
| [HTTPS endpoint](https://learn.microsoft.com/en-us/microsoftteams/platform/agents-in-teams/agent-connectivity) of a bot | yes; it answers within 25 seconds | **Yes.** The generally available way, and the one Microsoft names for production |
| [Socket mode](https://learn.microsoft.com/en-us/microsoftteams/platform/agents-in-teams/configure-delivery-methods-for-agents) | no, outbound only | Not yet. A public preview, "only to develop and test your agent"; only for newly made bots in the public cloud. It is a SignalR hub, with clients for JavaScript and .NET and none for Go, a socket in each of three regions, and no retry of a lost message |
| Polling [Microsoft Graph](https://learn.microsoft.com/en-us/graph/api/resources/teams-api-overview?view=graph-rest-1.0#polling-requirements) | no | No. An app may poll a Teams resource once a day; more often breaks the API's terms |
| Graph notifications through [Azure Event Hubs](https://learn.microsoft.com/en-us/graph/change-notifications-delivery-event-hubs) | no | No. Every user would run an Azure subscription and an event hub, and grant the right to read messages |
| [Outgoing webhook](https://learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/add-outgoing-webhook) | yes | No. It only answers a message that mentions it, so it posts no news, and it still needs the public address |

### The rest

- **Mentions.** A bot gets only the messages that @mention it, unless the app
  asks for the permission
  [`ChannelMessage.Read.Group`](https://learn.microsoft.com/en-us/microsoftteams/platform/bots/how-to/conversations/channel-messages-with-rsc),
  which a team's owner grants for that team when installing the app.
- **Threads.** Each post in a channel starts a
  [thread](https://learn.microsoft.com/en-us/microsoftteams/platform/bots/how-to/conversations/agent-chat-threads),
  and a reply names its root (`channelData.replyChain.id`). Posting, replying
  and editing are one REST call each. The page calls its newer threading
  calls a preview; the older route still works.
- **Channels.** A bot
  [can't post in a private channel](https://learn.microsoft.com/en-us/microsoftteams/platform/bots/how-to/conversations/channel-and-group-conversations).
  A name has at most 50 characters. Making one takes
  [Microsoft Graph](https://learn.microsoft.com/en-us/graph/api/channel-post)
  and `Channel.Create.Group`. A bot in a team can
  [list its channels and members](https://learn.microsoft.com/en-us/microsoftteams/platform/bots/how-to/get-teams-context)
  without a permission.
- **Buttons.** A card's
  [`Action.Execute`](https://learn.microsoft.com/en-us/microsoftteams/platform/task-modules-and-cards/cards/universal-actions-for-adaptive-cards/overview)
  comes in at the same endpoint as an `invoke`, answered in that call.
- **Who it is.** A message and a click both carry the sender as
  `from.aadObjectId`, their Entra object ID: fixed, and not chosen by the
  person, unlike a display name.
- **[Reactions](https://learn.microsoft.com/en-us/microsoftteams/platform/agents-in-teams/agent-reactions)**
  by a bot are generally available, two a second.
- **Registration.** Since 2025-07-31 a new bot belongs to
  [one tenant](https://learn.microsoft.com/en-us/azure/bot-service/bot-service-quickstart-registration),
  so there can be no thopus app every user installs: each user registers their
  own. The app package is
  [uploaded](https://learn.microsoft.com/en-us/microsoftteams/platform/concepts/deploy-and-publish/apps-upload)
  by a Teams admin, or by a user where the tenant's policy allows it. The
  smaller version asks for no Graph permission, so no tenant-wide consent; it
  still needs that upload and a team owner who installs the app. An upload is
  not possible in GCC High, DoD and 21Vianet tenants.
- **[Rate limits](https://learn.microsoft.com/en-us/microsoftteams/platform/bots/how-to/rate-limit).**
  In one conversation 7 messages a second, 60 in 30 seconds, 1800 an hour; 50
  requests a second per app and tenant. Above it: 429 with `Retry-After`.
  That is more than the factory posts. A message holds about 100 KB.
- **What Warp ships.** [Its guide](https://docs.warp.dev/factories/integrations/teams/)
  settles what the comparison could not verify: a mention in a standard or
  shared channel starts work and the answer comes in the thread. It names no
  buttons, private channels or direct messages, and asks for
  `ChannelMessage.Read.Group` and `ChannelSettings.Read.Group`, which this
  plan doesn't.

## What is true today

- `ports.ChatHost` (`internal/ports/chathost.go`) has one adapter for Matrix
  and one for Slack, each held to `contract.ChatHost`. The operator makes the
  rooms; `thopus-chat` posts, and reads with `Sync`.
- What differs per host is a row of `model.ChatSystem`
  (`internal/model/chat_system.go`): the Secret's keys, the markup, the field
  that lists people, the address flag.
- No host has buttons. A command is text (`model.ParseChatCommand`), sent to
  the API server as the person by impersonation, so the person's own rights
  decide. Who a sender is comes from the Chat's people list, and the admission
  policy lets a person add only themselves (`config/policy/chat_people_policy.yaml`).
- `thopus-chat` listens for nothing but its probes and has no Service.
- The operator already takes signed deliveries from the internet when a user
  asks for it: `internal/controller/git_events.go` and the chart's
  `alerts.ingress` ([docs/alerts.md](../alerts.md)).
- A Chat whose host the operator has no adapter for reads
  `HostNotSupported` and nothing is called.

### What is reused, and what the port lacks

Reused as it is: the rooms by purpose, threads and `ChatPost`, the commands
and impersonation, `Invited` and the retry of refused people, the retries on
429, the contract suite, and the shape of Slack's in-memory feed and its token
(`internal/adapters/slack/socket.go`).

The port lacks four things, all of which step 1 adds without a product's name:

1. A host that calls us. `Sync` assumes the adapter fetches.
2. A room only a person can make. `EnsureRoom` finds or makes.
3. A bot that is more than an address and a token: an app, a tenant, a team.
4. In the suite, a server whose rooms are made beside the port.

## Decisions, and why

1. **Messages come in over the bot's HTTPS endpoint.** It is the only way
   that is supported in production and lets the bot start a post. The adapter
   keeps receiving apart from the rest, so that socket mode can replace it
   later: both carry the same JSON.
2. **No request source for Teams.** `problem <idea>` in the `general` room is
   how a request comes from Slack and Matrix, and does the same here. An
   `IssueTracker` needs items with labels and a closed state, and a channel
   has neither. A request from Linear, Jira or GitHub is accepted or declined
   in the UI, whatever the chat host, and that stays.
3. **No cards or buttons.** They would be the first on any host, and need a
   change to the port, the bot and both other adapters. `approve` as text does
   the same thing. Warp's guide names none either. Should they come later, for
   every host, the click's `from.aadObjectId` is checked as a sender is.
4. **The app asks for no permission** beyond being in the team. It then sees
   only what mentions it, which is also the least a public endpoint can leak.
   The price is `@thopus` before each command; the adapter removes the mention
   by the message's `entities`, never by searching the text. A user who
   prefers commands without it adds `ChannelMessage.Read.Group` to their own
   app: the code is the same, and the guide says what it opens.
5. **A person makes the channels:** six standard channels in one team, named
   `<aliasPrefix>-<purpose>`. Making them would take Graph, a second kind of
   token and `Channel.Create.Group`, for something done once. The operator
   finds a channel by its recorded ID, then its name. One that is missing is
   `Ready=False`, reason `RoomMissing`, with the names to make. Bots can't
   post in private channels, so privacy comes from the team: the guide says to
   use a private team.
6. **Inviting is checking.** `Invite` looks the person up in the team's
   members. One who isn't there is a `ChatInviteRefusedError` with the code
   `NotInTeam`, which the `Invited` condition already shows and retries. Adding
   people to a team needs a permission we don't ask for.
7. **The API adds `host: teams` and a block `spec.teams`:**

   ```yaml
   spec:
     host: teams
     aliasPrefix: shop            # required here; at most 42 characters
     credentialsSecretRef: {name: teams-chat}
     teams:
       tenantID: 00000000-0000-0000-0000-000000000000
       appID: 00000000-0000-0000-0000-000000000000
       teamID: "19:…@thread.tacv2"
       people:
         - objectID: 00000000-0000-0000-0000-000000000000
           user: ada
   ```

   The IDs are not secrets, and a reader should see which bot and team a Chat
   is. 42 is Teams' 50 less `-general`. CEL keeps the hosts apart as it does
   for Slack: `teams` if and only if `host: teams`; with it no `homeserver`,
   `space`, `people` or `slack`, and every `rooms` name at its default.
   The three IDs are immutable, as `host` is: another team is another Chat.
   Everything is additive against the newest baseline in `test/compat`
   (v0.33.2): an enum value, an optional block, condition reasons. The compat
   test doesn't judge CEL, so each new rule must pass every Chat without
   `host: teams`, and a spec proves it.
8. **`spec.teams.people` joins the admission policy**, here and in the
   chart's copy. Without it, whoever may write a Chat could map their Teams
   account to someone else's user.
9. **One Secret with one key, `clientSecret`,** made by the user and named by
   `credentialsSecretRef`. The operator and `thopus-chat` read it, no agent or
   CI job does, and the chart renders none. A refused or expired one is
   `CredentialRefused`. Certificates and managed identity are left out: the
   second works only in Azure.
10. **`thopus-chat` takes the deliveries,** at one path, `/chat/teams`, on a
    port that is closed by default (`--chat-receiver-bind-address`, empty).
    Not the operator: it would have to pass each message on, and it holds
    more rights. One path, since a bot has one messaging endpoint and one bot
    may serve several teams, each with its Chat. With `host: teams` and no
    listener the factory could speak but never hear, so `thopus-chat` logs it
    and the guide makes the listener the first thing to check.
11. **The port gets an optional interface,** `ChatReceiver`, as `Events` is
    one of the Git host's: `Receive(ctx, header func(string) string, body
    []byte) error`. It imports no `net/http`. The listener offers a delivery to
    each receiver until one says it is theirs. What it takes goes in a buffer
    `Sync` reads, so the bot's loop doesn't change.
12. **A message is lost while `thopus-chat` is down.** It runs as one replica
    and Teams has no way to read back without `ChannelMessage.Read.Group`.
    A token from before a restart gets what the new process has received, never
    an error, and an activity's ID is taken once. A delivery is answered 200
    when it is buffered, so a crash in the next seconds loses it too. Every
    command gets an answer in its thread, so silence means "say it again", and
    the guide says so.
13. **Addresses are settings** whose defaults are the public cloud's: the
    messaging API (`--chat-teams-api-url`,
    `https://smba.trafficmanager.net/teams/`), the sign-in
    (`--chat-teams-login-url`, `https://login.microsoftonline.com`) and the
    signing keys' metadata (`--chat-teams-openid-url`,
    `https://login.botframework.com/v1/.well-known/openidconfiguration`).
    A US government cloud also differs in the token's scope and issuer; step 2
    makes those fields of the adapter's configuration, and no flag sets them
    until someone needs it. The bot's token goes to the configured API host
    only: a message's `serviceUrl` is used when it is https on that host, else
    the configured one.
14. **Posts are the HTML subset Teams documents**
    ([formatting](https://learn.microsoft.com/en-us/microsoftteams/platform/bots/how-to/format-your-bot-messages)),
    from a renderer of its own beside `HTML()` and `Mrkdwn()`, everything a
    person or an agent wrote escaped, so no text can mention a person or hide
    a link. A post is cut below 100 KB.
15. **An edit runs no command again,** as on the other hosts: `messageUpdate`
    with `editMessage` sets `Replaces`.

## Security

Whoever can make `thopus-chat` believe a message is Ada's can do what Ada
can. The endpoint is therefore the plan's main risk, and step 2's largest
part.

- **Every delivery is checked before its body is parsed,** as
  [Microsoft's page](https://learn.microsoft.com/en-us/azure/bot-service/rest-api/bot-framework-rest-connector-authentication?view=azure-bot-service-4.0)
  asks: a Bearer JWT; RS256 and no other algorithm; a signature by a key of
  the published set; the issuer `https://api.botframework.com`; the audience
  equal to the Chat's `appID`; the times, with five minutes' skew.
- **Then its body:** the token's `serviceUrl` claim equals the activity's; the
  key is endorsed for the activity's `channelId`, which is `msteams`; the
  tenant and team are the Chat's; the sender has an `aadObjectId`.
- **The token doesn't sign the body.** Unlike a Git host's HMAC, it says only
  that Microsoft's service is calling. Whatever ends TLS can change the text
  or the sender. So the Ingress takes TLS only, and the guide warns against
  ending it at a third party's tunnel or proxy.
- **No switch turns the checks off,** for tests either: the fake signs with a
  key of its own.
- **Little work for a stranger:** a body limit and header timeout as in
  `git_events.go`; the cheap checks before the signature; keys cached for up
  to 24 hours, and an unknown key ID fetches them again at most once in five
  minutes. A failure answers 401 or 403 with no reason; logs hold the reason
  and never a token or what a person wrote.
- **Only that path is exposed.** The Ingress routes `/chat/teams` alone, and
  the NetworkPolicy lets only the peers the user names reach the port.
- **The code stays in the standard library** (`crypto/rsa`), which
  `internal/adapters/github/github_app.go` already signs with: no new
  dependency.

## Tests, and what is left out

`internal/adapters/teams/teamstest` is a fake as `slacktest` is: the
messaging API, the token endpoint, the keys and their metadata, and people who
post by sending signed deliveries. The adapter runs the whole contract suite on
it. `Cannot` names, each with its reason, the subtests for Spaces, topics,
renaming and a taken alias: a person makes the channels. No test reaches
Microsoft.

Left out: buttons and cards, direct and group chats, shared channels, making
channels or adding members, Graph, socket mode, files, certificates and managed
identity, flags for the US government clouds, and one app for every user.

## Steps

One pull request each. Steps 3 to 6 ship in one release, so that none shows a
half-built feature (ROADMAP.md); steps 1 and 2 are wired to nothing and may
ship before. "Owner's session" marks a step that touches a protected path.

| Step | Needs | What | Done when | Tier | Change to docs/design.md |
| --- | --- | --- | --- | --- | --- |
| 1. The port takes a host that calls us (#653) | nothing | `ChatReceiver` and its errors; `ChatRoomMissingError` naming the room; app, tenant and team in `ChatConfig`, still comparable; the suite makes rooms beside the port where a host needs it, and has a subtest for a missing room; the operator answers it with reason `RoomMissing` | both adapters pass the suite unchanged; a fake host with a missing room makes a Chat `RoomMissing`, and `Ready` once the room is there; `msteams` is among the names the port may not say | 1, 4 | the ports table's ChatHost row; `RoomMissing` |
| 2. The Teams adapter, on a fake, wired to nothing (#654) | 1 | `internal/adapters/teams` and `teamstest`: tokens, posts, replies, edits, reactions, channels, members, `Receive` and its checks, the buffer; the markup and its renderer | the suite passes; a table refuses each bad delivery of *Security* one by one, each otherwise valid; a token never goes to another host; a restart's old sync token works; 429 is waited out | 1 | none: nothing runs it |
| 3. The Chat API takes Teams (#655), **owner's session** | nothing | `host: teams`, `spec.teams`, the CEL, the admission policy and the chart's copy, the sample, `test/invalid`; the adapter's line in `.golangci.yml` | envtest refuses each failing case and a person naming someone else; every Chat of the baseline still validates and `test/compat` passes; a Teams Chat reads `HostNotSupported` | 2, 4 | "Chat": the block and the policy's third list |
| 4. The operator and `thopus-chat` run a Teams Chat (#656) | 1, 2, 3 | the `model.ChatSystem` row, people by object ID, the wiring in both commands, the listener and the flags of decisions 10 and 13 | on `teamstest`, a signed `@thopus problem …` files a Problem as its sender; `approve` in a thread approves; a stranger is refused; a badly signed one does nothing and answers 401; no flag, no listener | 1, 4 | "Chat", the port's swappable hosts, and where the credential lives |
| 5. The UI shows a Teams Chat (#657) | 3 | the chat panel: the host's name, the team, people by object ID, `RoomMissing` with the channels to make | the UI's tests show a Teams Chat ready, one with rooms missing and one with a person not in the team; Matrix and Slack read as before | `make ui-test` | none |
| 6. The chart, the guide and the comparison (#658), **owner's session** | 4, 5 | the Service, the TLS-only Ingress and the NetworkPolicy, off by default, the values; `docs/chat-teams.md` with the app manifest, from registration to the first command; the comparison, README, ROADMAP and architecture; this plan moves to `done/` | the chart's default render is unchanged; it refuses an Ingress without a host, a certificate or a peer; `make validate-yaml` passes; no row of the comparison says "not yet" for Teams, and it says a public address is needed | 2 | none left: a read-through against what was built |

Step 3 can be built beside 1 and 2, and 5 beside 4.

## What only a person can check

No agent has a tenant, so none of these is filed as a step. When the steps
are built, the owner files them under #361, as #254 and #368 were for Slack. A
person needs a Microsoft 365 tenant with Teams, the right to register an app
and to upload one, and a factory reachable from the internet.

1. Follow the guide: register the app and bot for one tenant, make its
   secret, upload the package, have it approved, install it in a private team,
   make the six channels. Note whether an Azure subscription was needed.
2. A real delivery gets through the Ingress and passes every check, the
   endorsement included; the same request without its token gets 401.
3. The channel and member lists and the reaction work at the addresses the
   adapter uses, and a reply lands in its thread.
4. `@thopus approve` as a reply in a thread; a reply without the mention is not
   delivered; an edited command doesn't run again.
5. `aadObjectId` is there for a member, and what a guest of the team carries.
6. Each kind of post looks right on desktop and phone: links, code, lists, and
   text with `<`, `&` and `@`.
7. What Teams does with a message sent while the endpoint is down: whether it
   tries again, and what the person sees.

## What we could not verify

The pages were reachable; these are not on the ones we read. Step 2 is
written so that a wrong guess changes one place.

- The REST addresses for a team's channels, the paged members and reactions.
  The pages show them through Microsoft's SDK; the addresses are from its npm
  package `@microsoft/teams.api` 2.3.1.
- Whether a bot registered in the Teams Developer Portal does without an
  Azure subscription.
- Whether Teams retries a delivery that failed.
- Which `textFormat` the HTML subset needs, and how each client shows it.
- That the team ID in a team's link is always the one a delivery carries in
  `channelData.team.id`.
- When socket mode leaves preview: Microsoft gives no date.

## How we will know Teams is done

The six steps are merged, `docs/comparison.md` says "not yet" for nothing of
Teams, and the test of step 4 shows a request and an approval from a signed
Teams message. That is what #46 asks. Until a person has done the checks
above, the comparison and the guide say that it has not been tried on a real
tenant.
