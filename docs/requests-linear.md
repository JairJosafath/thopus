# Take requests from Linear

When your team sorts what users ask for in Linear, a label is enough to hand an
item to thopus: put `factory` on `ENG-412`, accept it, and the item gets a
comment with the issues it became, then one with the release that has it, and is
closed. This page makes the account, its key and the setting.
[Take requests from your users](getting-started/requests.md) has what is the same
for GitHub, Linear and Jira: the stages, `Ask`, `On` and `Off`, and the limits.

> **Status:** tested against a fake Linear, not yet against a real workspace.
> [What the levels mean](reference/status.md)

## What you need

- **A Problem that thopus planned.** The examples use the UI's demo data:
  Problem `product-feedback` in project `webshop`.
- **Someone who may add a member to your Linear workspace,** for the factory's
  account.
- **A label** in the team that means "the factory may take this", such as
  `factory`. thopus makes none.

## 1. Make the account and its key

1. Make a Linear account for the factory, a member of your workspace that sees
   the team. What thopus writes shows under its name.
2. Signed in as it, make a key: *Settings → Account → Security & access →
   Personal API keys → New API key*. Give it read and write and, where Linear
   offers it, access to that team alone.

With the key, thopus reads the team's items, their comments and states, writes
comments, and moves an item to another state. It makes no item, label or team.

## 2. Make the Secret

In the Problem's namespace, with the key `token`. Only the operator reads it,
never an agent or CI:

```bash
printf 'Linear key: '; read -rs LINEAR_KEY; echo
printf 'token=%s\n' "$LINEAR_KEY" |
  kubectl -n webshop create secret generic product-linear --from-env-file=/dev/stdin
unset LINEAR_KEY
```

## 3. Name the team and the label

With `kubectl -n webshop edit problem product-feedback`, add the source:

```yaml
spec:
  requestSources:
  - name: product                 # its requests read product:ENG-412
    linear: {team: ENG, label: factory}
    credentialsSecretRef: {name: product-linear}
    mode: Ask                     # Off, Ask (the default) or On
```

`team` is the team's key, the letters before an item's number. A team can be in
one source of a Problem only. A sample with a Jira source beside it is
[request-sources.yaml](../config/samples/problem/request-sources.yaml), and every
field is [in the reference](../config/crd/bases/factory.thopus.io_problems.yaml#spec-requestsources).

## See that it worked

Put the label on an item. Within ten minutes it is in the list. This is the
demo's:

```console
$ kubectl -n webshop get problem product-feedback \
    -o jsonpath='{range .status.requests[*]}{.source}:{.key} {.stage}: {.title}{"\n"}{end}'
product:ENG-409 Planned: Show the stock left on the product page
product:ENG-412 Waiting: Add a dark mode to the storefront
product:ENG-418 Waiting: Let customers export their order history
```

`Waiting` means that it waits for you. Accept it in the UI, or add its number to
the source: `accepted: [412]`. [Answer a
request](getting-started/requests.md#answer-a-request) has both ways. Once a round
has planned it, the item in Linear has a comment that links its issues.

## What is particular to Linear

- **Whoever may label an item can send a request.** In Linear that is anyone who
  may edit the team's items. Use `On` only for a team whose members you would
  let give the factory work directly.
- **Open** is every item whose state isn't of type `completed`, `canceled` or
  `duplicate`. An item in triage or in the backlog counts.
- **Closing** moves the item to the team's first state of type `completed` when it
  is released, or of type `canceled` when it is skipped or declined. An item that
  is in a state of that type stays where it is.
- **Taking the label off** takes the request back. thopus writes nothing more on
  the item and doesn't close it, but the issues that it became go on. Put the
  label back, and it is a new request.
- **Moving the item to another team** ends it for this source, in the same way.
- **Each comment ends with a line `<!-- … -->`,** which Linear shows as text. By
  it thopus finds what it said before, so leave it there. Whether Linear always
  keeps that line is not checked on a real workspace. If one drops it, thopus
  may comment on an item twice.

If the cluster reaches Linear through a proxy of yours, set the chart's
`requests.linear.apiURL`, by default `https://api.linear.app/graphql`.

## When requests can't be read

The Problem's `Requests` condition says why, and names the source as
`request source product`. Releases still publish meanwhile.

```bash
kubectl -n webshop get problem product-feedback \
  -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretUnreadable` | Make the Secret with the key `token`, in the Problem's namespace. |
| `Unauthorized` | Linear refused the key: make a new one. |
| `TokenLacksIssues` | The key lacks a right: give it read and write, and the team. |
| `TrackerNotFound` | There is no team of that key, or the account can't see it. |
| `TrackerUnavailable` | A rate limit, or Linear couldn't be reached. thopus tries again within ten minutes. |
| `TrackerError` | Linear answered something unexpected, or the team has no state of the type to close into; the message says which. |

## Turn it off

Set `mode: Off` or remove the source, as
[for every request](getting-started/requests.md#turn-it-off). Then delete Secret
`product-linear`, and revoke the key in Linear.

## Next steps

- [Take requests from your users](getting-started/requests.md#how-an-item-becomes-work):
  the stages an item goes through, and what thopus writes at each.
- [Take requests from Jira](requests-jira.md): the same for a Jira project, also
  beside this one.
