# Take requests from GitHub issues

When an app publishes its releases to a GitHub repository, its Problem can read
the issues there. An open issue by a person you name then becomes a request,
which the planner takes up like a prompt.

It is off until you turn it on. An issue by anyone else is left alone: no
comment, no label, and its text never reaches an agent.

You need a Problem that publishes to GitHub, with an entry in `spec.releases`
([Release an app](releases.md)). The commands name the Problem and the
project `cel-lens`; put yours in their place.

## Turn it on

1. **The token's permissions.** Edit the entry's fine-grained token on GitHub
   (*Settings → Developer settings → Fine-grained tokens*) and tick, beside
   *Contents: Read and write*: *Repository permissions → Issues: Read and
   write*, and only if you name `teams`, *Organization permissions → Members:
   Read*. No new Secret: the entry's is used. For a GitHub App, give the App
   *Issues: Read and write* (and *Members: Read* for `teams`) and accept the
   new permissions on its installation.
2. **Turn it on** in the entry ([every
   field](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-releases-requests)):

   ```yaml
   spec:
     releases:
     - unit: linter
       github:
         repository: your-name/cel-lens
         tokenSecretRef: {name: cel-lens-github}
       requests:
         mode: Ask                  # Off (the default), Ask or On
         authors: [your-name]       # GitHub logins whose issues are requests
         teams: [your-org/maintainers]   # optional: org/slug
   ```

   With [the UI's actions](../guides/ui.md#turn-on-more-actions) on,
   *Settings* on the app's page sets the same.

   `authors` or `teams` must name someone unless `mode` is `Off`, and only
   one entry per repository may take requests.

## Answer a request

In `Ask`, each new request waits until you accept or decline it. With the UI's
actions on, press *Accept* or *Decline* on the app's page. With `kubectl`, add
the issue's number to `requests.accepted` or `requests.declined`.
`On` lets every request through when first seen. A request declined before a
round takes it gets a comment saying it isn't taken and is closed.

## What happens to it

The Problem reads the issues every ten minutes, and at once when the entry
changes. A request let through starts a round, like a new prompt. The round
takes it or skips it, and the Problem says on the issue what it became (the
issues and their release) or why it was skipped. It closes a skipped one.

## Keep the lists short

`requests.accepted` and `requests.declined` hold at most 200 numbers each,
and the operator never changes them. Once an issue is closed and done with,
its number does nothing more: the Problem lists those numbers per repository in
`status.requestsSettled`, and *Accept* and *Decline* drop them from both
lists with each answer. With kubectl, remove them yourself when a list nears
200; the API server refuses the 201st. A dropped number whose issue is
reopened is a new request, asked again in `Ask`:

```bash
kubectl -n cel-lens get problem cel-lens -o jsonpath='{.status.requestsSettled}'
```

## See how far each got

The app's page lists the open requests with how far each got
(`status.requests`), and the condition `Requests` says whether the issues can
be read:

```bash
kubectl -n cel-lens get problem cel-lens -o jsonpath='{range .status.requests[*]}{.repository}#{.number} {.stage}: {.title}{"\n"}{end}'
kubectl -n cel-lens get problem cel-lens -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `TokenLacksIssues` | Tick *Issues: Read and write* on the token. |
| `TokenLacksMembers` | Tick *Organization permissions → Members: Read*, or remove `teams`. |
| `SecretMissing`, `SecretUnreadable`, `Unauthorized` | As for publishing: [Publish releases to GitHub](deploys.md#publish-releases-to-github) lists them. |
| `TrackerNotFound` | No such repository, or the token can't see it: check `repository` and the token's *Repository access*. |
| `IssuesDisabled` | Turn issues on in the repository's settings. |
| `TrackerUnavailable` | A rate limit, or GitHub failed or couldn't be reached; it reads again on the next ten minutes. |
| `TrackerError` | GitHub answered something the factory doesn't expect; the message says what. It reads again on the next ten minutes. |

Releases still publish while requests can't be read.

## From Linear or Jira

A Problem can also take requests from a Linear team or a Jira Cloud project, in
`spec.requestSources`: an open item that carries a label you choose is a
request, `Ask` by default, and the factory answers on the item and closes it.
[Linear](../requests-linear.md) and [Jira](../requests-jira.md) each say how to
make the account and its token, and what the factory writes.
