# Take requests from your users

Your users ask for things where they already are: in GitHub issues, in Linear
or in Jira. When a Problem (the UI calls it an *app*) takes requests, thopus
reads those items, asks you which ones to take, plans them into work for its
agents, and says on each item what became of it, up to the release that has it.
It is off until you turn it on.

> **Status:** tested against fakes of GitHub, Linear and Jira, not yet against
> the real services. [What the levels mean](../reference/status.md)

## Choose where they come from

| Question | GitHub issues | Linear | Jira |
| --- | --- | --- | --- |
| When do you choose it? | users file issues on the repository where you publish releases | your team sorts requests in a Linear team | your team or service desk works in a Jira Cloud project |
| What makes an item a request? | its author is a person or in a team that you name | it carries a label that you choose | it carries a label that you choose |
| Where do you set it? | `spec.releases[].requests` | `spec.requestSources[].linear` | `spec.requestSources[].jira` |
| What is it when you add it? | off | in `Ask` | in `Ask` |
| How do you set it up? | [on this page](#turn-it-on-for-github) | [Take requests from Linear](../requests-linear.md) | [Take requests from Jira](../requests-jira.md) |

One Problem can use all three, wherever its code is: on Gitea, GitHub or GitLab.

## What you need

- **A Problem that thopus planned**, such as `webshop` in project `webshop`:
  [Build your first app](problems.md).
- **For GitHub,** an entry in its `spec.releases`, which publishes the app's
  releases to a GitHub repository: [Release an app](releases.md).
- **For Linear or Jira,** an account there for the factory.

## How an item becomes work

thopus looks every ten minutes, and at once when you change the setting. An open
item that is a request then goes through these stages:

| Stage | What happened | What thopus writes on the item |
| --- | --- | --- |
| `Waiting` | in `Ask`: it waits for you to accept or decline | nothing |
| `Accepted` | it is let through, and waits for a planning round | nothing |
| `Planning` | the planner Agent reads it, like a prompt | nothing |
| `Planned` | it became one or more issues for the agents | `Planned as "Add a dark theme", in release v0.3.0.`, with links |
| `Released` | those issues are merged and released | where it shipped and the pull requests; the item is closed as done |
| `Skipped` | the planner didn't take it | `Not planned:` and why; the item is closed as not planned |
| `Declined` | you turned it down | `Not taken by the app's owners.`; the item is closed as not planned |

The planner gets the title and the text, cut at 4,000 characters, as data and not
as instructions. It doesn't get the comments. Each issue that comes out of it
links back to the item.

## Who can reach the planner

A request is text from someone else that an AI agent will read, so choose who
may send one.

| Mode | What it does |
| --- | --- |
| `Ask` | each request waits for a person. Until you accept it, you see its title and author, and none of its text goes to an agent |
| `On` | each request goes to the planner when thopus first sees it |
| `Off` | thopus reads nothing |

Use `On` only where you would let every possible sender give the factory work
directly. Who that is depends on the place:

- **On GitHub** it is the people in `authors` and the members of `teams`. An
  issue by anyone else is left alone: no comment, no label, and no agent sees it.
- **On Linear and Jira** it is whoever may put the label on an item. There is no
  list of authors.

## Turn it on for GitHub

1. **Give the token the right.** thopus uses the token or the GitHub App of the
   entry in `spec.releases`, so there is no new Secret. On GitHub, add to it:

   - *Repository permissions → Issues: Read and write*;
   - *Organization permissions → Members: Read*, only if you name `teams`.

   For a GitHub App, accept the new permissions on its installation too.

2. **Turn it on** in the entry. With `kubectl -n webshop edit problem webshop`,
   add `requests`:

   ```yaml
   spec:
     releases:
     - unit: orders-api
       github:
         repository: webshop-co/orders-api
         tokenSecretRef: {name: orders-api-github}
       requests:
         mode: Ask
         authors: [kim-shop]               # GitHub logins
         teams: [webshop-co/support]       # optional: org/slug
   ```

   With [the UI's actions](../guides/ui.md#turn-on-more-actions) on, *Settings* on
   the app's page sets the same. Every field is
   [in the reference](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-releases-requests).

`authors` or `teams` must name someone unless `mode` is `Off`. Otherwise the
cluster refuses the change: `requests need authors or teams unless mode is Off`.
If two entries publish to the same repository, only one of them may take
requests.

## Answer a request

In the UI, a waiting request is in *Decisions*, under the filter *Requests*, and in
the box *Needs you* on the app's own page. With the UI's actions on, press *Accept*
or *Decline*.

With `kubectl`, add the item's number to `accepted` or `declined`, beside `mode`:
on the entry's `requests` for GitHub, on the source for Linear and Jira. A number
can't be in both.

```yaml
requests:
  mode: Ask
  authors: [kim-shop]
  accepted: [12]
  declined: [13]
```

An accepted request starts a planning round, like a new prompt does.

## See how far each got

The app's page lists the open requests with their stage. With `kubectl`, this is
the UI's demo data:

```console
$ kubectl -n webshop get problem webshop \
    -o jsonpath='{range .status.requests[*]}{.repository}#{.number} {.stage}: {.title}{"\n"}{end}'
webshop-co/orders-api#7 Released: Let me order again what I bought last time
```

For Linear and Jira, print `{.source}:{.key}` in place of
`{.repository}#{.number}`.

Whether thopus can read the items is in the condition `Requests`. It is `True`,
`Reading` when all is well, and names what it reads:

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

## When it doesn't work

These are the reasons of `Requests` for GitHub. There is a table for
[Linear](../requests-linear.md#when-requests-cant-be-read) and one for
[Jira](../requests-jira.md#when-requests-cant-be-read). Releases still publish
while requests can't be read.

| Reason | What to do |
| --- | --- |
| `TokenLacksIssues` | Give the token *Issues: Read and write*. |
| `TokenLacksMembers` | Give it *Organization permissions → Members: Read*, or remove `teams`. |
| `SecretMissing`, `SecretUnreadable` | Make the Secret that the entry names, in the Problem's namespace, with the key `token` or the App's `appId`, `installationId` and `privateKey`. |
| `Unauthorized` | GitHub refused the token: it expired or was revoked. For an App, check its ID, its key and that it is still installed. |
| `TrackerNotFound` | There is no such repository, or the token can't see it: check `repository` and the token's *Repository access*. |
| `IssuesDisabled` | Turn issues on in the repository's settings. |
| `TrackerUnavailable` | A rate limit, or GitHub couldn't be reached. thopus tries again within ten minutes. |
| `TrackerError` | GitHub answered something unexpected; the message says what. thopus tries again within ten minutes. |

If the condition is `True` and an issue doesn't show up, check that its author is
in `authors` or `teams`, or that the item has the label.

## Limits

| What | At most |
| --- | --- |
| `authors` and `teams` of an entry | 50 and 20 |
| Numbers in `accepted`, and in `declined` | 200 each |
| Linear and Jira sources of a Problem | 10 |
| Open requests listed in `status.requests` | 50; `status.requestsWaiting` counts all |

The operator never changes `accepted` and `declined`. Once an item is closed and
done with, its number does nothing more, and you can take it out. *Accept* and
*Decline* in the UI do that for you. With `kubectl`, these are the numbers that can
go:

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{.status.requestsSettled}{.status.requestSourcesSettled}{"\n"}'
```

If someone reopens an item whose number you took out, it is a new request, and
`Ask` asks you again.

## Turn it off

Set `mode: Off`, or remove `requests` or the source. thopus then reads nothing
there. What a round already took goes on as work, but its item isn't answered or
closed when that work ships. Then take the permissions off the token, or revoke
the account's key.

## Next steps

- [Take requests from Linear](../requests-linear.md) or
  [from Jira](../requests-jira.md): the account, its key and the label.
- [Steer an app](steer.md): the other ways to tell thopus what to build next.
- [Release an app](releases.md): what `Released` waits for.
