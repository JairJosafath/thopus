# Requests from files

For people who know Kubernetes, at your own risk. [Requests](../guides/requests.md) says how an item becomes work, and how you answer in
*Decisions*. Connecting Linear or Jira has no form in the UI yet.

## From Linear

Store [the key you made](../guides/requests.md#from-linear-or-jira):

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

The patch replaces all sources. **What overrules `Ask`:** `mode: On` skips your yes. Use it only if every possible sender
may give your factory work.

## From Jira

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
releases](deploys.md#publish-releases-on-github). Add `requests` to it:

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

## Answer from a file

Add the item's number to `accepted` or `declined` beside `mode`:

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

Set `mode: Off`, or remove the source from the list.
