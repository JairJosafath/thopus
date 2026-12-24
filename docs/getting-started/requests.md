# Requests from GitHub, Linear and Jira

A request is an item in your users' tracker that thopus turns into work, and answers
on once it ships. It is off until you turn it on.

![A request from a user goes there and back. It is an item in GitHub, Linear or Jira. You accept it, the planner makes issues from it, agents build them, and thopus releases them. Then the same item says which release has it.](../drawings/there-and-back.svg)

Requests are [Tested against fakes](../reference/status.md).

## How an item becomes work

| Stage | What happens | What the item says |
| --- | --- | --- |
| `Waiting` | It waits for you. You see its title and author, none of its text | |
| `Accepted`, `Planning` | The planner reads the title and up to 4,000 characters of the text, as data | |
| `Planned` | It is now issues | `Planned as "Add a dark theme", in release v0.3.0.` |
| `Released` | The work is out, and the item is closed | where it shipped |
| `Skipped`, `Declined` | The planner or you said no, and the item is closed | why |

The mode decides the first step. `Ask` waits for you, `On` sends each request straight
to the planner, and `Off` reads nothing. Use `On` only if every possible sender may
give your factory work. You need a planned app, here `webshop`.

## Let your users ask in Linear

In Linear, make an account for the factory, an API key with read and write, and a label
such as `factory`. Store the key:

```bash
printf 'Linear key: '; read -rs LINEAR_KEY; echo
printf 'token=%s\n' "$LINEAR_KEY" |
  kubectl -n webshop create secret generic product-linear --from-env-file=/dev/stdin
unset LINEAR_KEY
```

```yaml {filename="requests.yaml"}
spec:
  requestSources:
    - name: product
      linear: {team: ENG, label: factory}
      credentialsSecretRef: {name: product-linear}
      mode: Ask
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file requests.yaml
```

- **Then:** a labelled item waits for your yes.
- **What overrules it:** `mode: On` skips your yes.
- **Take it back:** remove the label.

> [!WARNING]
> Whoever may label an item can send a request; in Jira, whoever may edit it. The patch
> replaces all sources.

## From Jira

Jira Cloud only. Make an account that may browse, comment and move items, and give it
an API token **with scopes** `read:jira-work`, `write:jira-work` and `read:jira-user`.
Your site's cloud ID is at `https://<your-site>.atlassian.net/_edge/tenant_info`.

```bash
printf "The account's e-mail address: "; read -r JIRA_EMAIL
printf 'API token: '; read -rs JIRA_TOKEN; echo
printf 'email=%s\ntoken=%s\n' "$JIRA_EMAIL" "$JIRA_TOKEN" |
  kubectl -n webshop create secret generic acme-jira --from-env-file=/dev/stdin
unset JIRA_EMAIL JIRA_TOKEN
```

```yaml {filename="jira.yaml"}
spec:
  requestSources:
    - name: support
      jira:
        site: https://your-site.atlassian.net
        cloudID: 00000000-0000-4000-8000-000000000000
        project: SHOP
        label: factory
      credentialsSecretRef: {name: acme-jira}
```

**Applied the same way, this removes the Linear source:** to keep both, list both. The
token expires: make a new one in time.

### If your Jira workflow differs

Name the states that close an item:

```yaml
spec:
  requestSources:
    - name: support
      jira:
        site: https://your-site.atlassian.net
        cloudID: 00000000-0000-4000-8000-000000000000
        project: SHOP
        label: factory
        close:
          completed: {status: Resolved, resolution: Fixed}
          notPlanned: {resolution: "Won't Fix"}
      credentialsSecretRef: {name: acme-jira}
```

A team-managed project takes `status` only.

## From GitHub issues

GitHub issues go through `spec.releases`, the entry that [publishes
releases](deploys.md#publish-releases-on-github): give its token *Issues: read and
write*, and add `requests` to it:

```yaml {filename="github-requests.yaml"}
spec:
  releases:
    - unit: orders-api
      github:
        repository: your-name/orders-api
        tokenSecretRef: {name: orders-api-github}
      requests:
        mode: Ask
        authors: [your-customer]
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file github-requests.yaml
```

**This replaces the whole `releases` list.** Only those authors, or the members of
`teams` (which needs *Members: read*), reach the planner. One of the two must name someone.

## Answer a request

In the UI, open *Decisions* and filter on *Requests*
([turn on actions](../guides/ui.md#turn-on-more-actions) first). Or add the item's
number to `accepted` or `declined` beside `mode`:

```yaml
mode: Ask
accepted: [12]
declined: [13]
```

Read each stage:

```bash
kubectl -n webshop get problem webshop -o jsonpath='{.status.requests}'
```

## Turn it off

Set `mode: Off` or remove the source. What a round already took goes on, but its item
isn't answered. Then revoke the key. thopus ends each comment with a line `<!-- … -->`. Leave it: it finds its comments by it.

## When it doesn't work

The app's `Requests` condition gives the reason. The common ones:

| Reason | What to do |
| --- | --- |
| `Unauthorized` | The key or token was refused. Make a new one. |
| `TokenLacksIssues` | Give it the right to read and write issues. |
| `CannotClose` | [Name your Jira workflow's states](#if-your-jira-workflow-differs). |
