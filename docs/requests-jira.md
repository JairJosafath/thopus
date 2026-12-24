# Take requests from Jira

When your team or service desk works in Jira Cloud, a label is enough to hand an
item to thopus: put `factory` on `SHOP-88`, accept it, and the item gets a comment
with the issues it became, then one with the release that has it, and is closed
in your own workflow. This page makes the account, its token and the setting.
[Take requests from your users](getting-started/requests.md) has what is the same
for GitHub, Linear and Jira: the stages, `Ask`, `On` and `Off`, and the limits.

> **Status:** tested against a fake Jira, not yet against a real site.
> [What the levels mean](reference/status.md)

It works with Jira Cloud only, not with Jira Data Center.

## What you need

- **A Problem that thopus planned.** The examples use `product-feedback` in project
  `webshop`, and a Jira project with the key `SHOP`.
- **Someone who may add a user to your Jira site,** for the factory's account.
- **A label** that means "the factory may take this", such as `factory`: one word,
  since a Jira label has no spaces.

## 1. Make the account and its token

1. Make an Atlassian account for the factory. What thopus writes shows under its
   name. Give it these permissions on the project: *Browse Projects*, *Add
   Comments*, *Transition Issues*, and *Resolve Issues* if closing an item sets a
   resolution.
2. Signed in as it, open
   [id.atlassian.com → Security → API tokens](https://id.atlassian.com/manage-profile/security/api-tokens),
   choose *Create API token with scopes*, pick Jira, and select these:

   | Scope | What thopus does with it |
   | --- | --- |
   | `read:jira-work` | finds the items, reads one, its comments and the ways to close it |
   | `write:jira-work` | writes a comment, closes the item |
   | `read:jira-user` | reads its own account's ID, to know its own comments |

Don't make a token without scopes: it can do all that the account can, and
thopus isn't built for one. A token with scopes has an expiry date. Make a new one
before it, or requests stop with `Unauthorized`.

## 2. Find the site's cloud ID

Signed in to the site, open `https://<your-site>.atlassian.net/_edge/tenant_info`
in a browser. It answers `{"cloudId": "…"}`. Atlassian's page
[*Retrieve my Atlassian site's Cloud ID*](https://support.atlassian.com/jira/kb/retrieve-my-atlassian-sites-cloud-id/)
has another way, for an administrator.

You need the ID beside the address, because a token with scopes works only
through Atlassian's gateway, `https://api.atlassian.com`, which knows a site by
its ID.

## 3. Make the Secret

In the Problem's namespace, with the keys `email` and `token`. Only the operator
reads it, never an agent or CI:

```bash
printf "The account's e-mail address: "; read -r JIRA_EMAIL
printf 'API token: '; read -rs JIRA_TOKEN; echo
printf 'email=%s\ntoken=%s\n' "$JIRA_EMAIL" "$JIRA_TOKEN" |
  kubectl -n webshop create secret generic acme-jira --from-env-file=/dev/stdin
unset JIRA_EMAIL JIRA_TOKEN
```

## 4. Name the project and the label

With `kubectl -n webshop edit problem product-feedback`, add the source:

```yaml
spec:
  requestSources:
  - name: support                 # its requests read support:SHOP-88
    jira:
      site: https://acme.atlassian.net
      cloudID: 00000000-0000-4000-8000-000000000000
      project: SHOP               # the project's key
      label: factory
    credentialsSecretRef: {name: acme-jira}
    mode: Ask                     # Off, Ask (the default) or On
```

A project of a site can be in one source of a Problem only. A sample with a Linear
source beside it is
[request-sources.yaml](../config/samples/problem/request-sources.yaml), and every
field is [in the reference](../config/crd/bases/factory.thopus.io_problems.yaml#spec-requestsources).

## 5. Say how an item is closed, if your workflow differs

Your site decides the names of its statuses and resolutions. Without a setting,
thopus takes:

- **the status:** the first one of the category Done that the item can move to;
- **the resolution:** `Done` for a released item and `Won't Do` for a skipped or
  declined one, only when Jira's screen asks for a resolution.

If your site has other names, set either or both for each way to close. A
team-managed project has no resolutions, so give only the status there:

```yaml
    jira:
      # ...
      close:
        completed: {status: Resolved, resolution: Fixed}
        notPlanned: {resolution: "Won't Fix"}
```

## See that it worked

Put the label on an item. Within ten minutes this lists it, as
`support:SHOP-88 Waiting:` and its title:

```bash
kubectl -n webshop get problem product-feedback \
  -o jsonpath='{range .status.requests[*]}{.source}:{.key} {.stage}: {.title}{"\n"}{end}'
```

Accept it in the UI, or add its number to the source: `accepted: [88]`.
[Answer a request](getting-started/requests.md#answer-a-request) has both ways. Once
a round has planned it, the item in Jira has a comment that links its issues.

## What is particular to Jira

- **Whoever may edit an item can send a request,** because a Jira label is free
  text. Items can also come in by e-mail or through a service desk. Use `On` only
  for a project whose items only people you trust can edit.
- **Open** is every item whose status isn't of the category Done. An item that is
  already Done isn't closed again, so your automations don't run twice.
- **Taking the label off** takes the request back. thopus writes nothing more on
  the item and doesn't close it, but the issues that it became go on. Put the
  label back, and it is a new request.
- **Moving the item to another project** ends it for this source, in the same way.
- **Jira's search is sometimes minutes behind.** thopus reads each item itself
  before it takes it, so a closed item doesn't come back. An item that thopus
  closed and you reopen can take up to ten minutes to be a request again.
- **Each comment ends with a line `<!-- … -->`,** which Jira shows as text. By it
  thopus finds what it said before, so leave it there.

If the cluster reaches Atlassian through a proxy of yours, set the chart's
`requests.jira.apiURL`, by default `https://api.atlassian.com`. It must be an
`https` address.

## When requests can't be read

The Problem's `Requests` condition says why, and names the source as
`request source support`. Releases still publish meanwhile.

```bash
kubectl -n webshop get problem product-feedback \
  -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretUnreadable` | Make the Secret with the keys `email` and `token`, in the Problem's namespace. |
| `Unauthorized` | Atlassian refused the e-mail address and token: a typo, a token that expired or was revoked, or the `cloudID` of another site. |
| `TokenLacksIssues` | The token lacks a scope: make one with the three above. |
| `TrackerNotFound` | There is no such project, or the account may not browse it. |
| `CannotClose` | The item can't be closed that way. The message has the names your site offers: set `close` ([step 5](#5-say-how-an-item-is-closed-if-your-workflow-differs)), or ask your Jira administrator for a way into Done that the account may use and that needs no other field. The comment is there already, and thopus tries to close again within ten minutes. |
| `TrackerUnavailable` | A rate limit, or Atlassian couldn't be reached. thopus tries again within ten minutes. |
| `TrackerError` | Jira answered something unexpected; the message says what. |

## Turn it off

Set `mode: Off` or remove the source, as
[for every request](getting-started/requests.md#turn-it-off). Then delete Secret
`acme-jira`, and revoke the token at Atlassian.

## Next steps

- [Take requests from your users](getting-started/requests.md#how-an-item-becomes-work):
  the stages an item goes through, and what thopus writes at each.
- [Take requests from Linear](requests-linear.md): the same for a Linear team, also
  beside this one.
