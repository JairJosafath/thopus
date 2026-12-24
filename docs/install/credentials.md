# Give the agents a model credential

The agents `planner`, `designer`, `implementer` and `reviewer` run Claude Code.
They do nothing until Secret `claude-credentials` in namespace `thopus-system`
holds a Claude token or an Anthropic API key. One Secret serves every project, and
the agents never see what is in it: thopus's model proxy adds it to their requests.

## What you need

- thopus [installed](../getting-started.md), and `kubectl` on its cluster.
- A Claude subscription and the `claude` command, or an Anthropic API key. The
  agents' work is billed to it, and has
  [no limit in money](../operate/cost.md) until you set one.

For a factory that the [quickstart](../getting-started/quickstart.md) made, first run
`export KUBECONFIG=~/.thopus/kubeconfig`.

> [!NOTE]
> On a [production install](../getting-started/dedicated.md) people can set the
> credential in the UI, so it never passes through whoever runs the cluster:
> [Set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

## Store the Claude token or API key

1. Make a long-lived token. Run this on its own, and copy what it prints:

   ```bash
   claude setup-token
   ```

2. Paste it at this prompt. It isn't shown, and stays out of your shell's
   history:

   ```bash
   printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
   [ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
     --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
   unset CLAUDE_TOKEN
   ```

   With an API key, write `ANTHROPIC_API_KEY` in place of
   `CLAUDE_CODE_OAUTH_TOKEN`. If the Secret has both, the token is used.

There is nothing to restart. To give the Secret another name, set
`agents.credentialsSecret`, and list that name in `ui.credentials` if people set
the key in the UI.

## See that it worked

**It is stored.** This prints the length of what is stored, never the credential:

```bash
kubectl -n thopus-system get secret claude-credentials \
  -o go-template='{{range $k, $v := .data}}{{$k}} {{len $v}}{{"\n"}}{{end}}'
```

A length of `0`, or an error, means that the paste didn't arrive. Pasting both
blocks at once does that. Delete the Secret (`kubectl -n thopus-system delete
secret claude-credentials`) and do step 2 again.

**The model proxy uses it,** within a minute or so. It has two pods, and each logs
a line like this (example output):

```console
$ kubectl -n thopus-system logs -l app.kubernetes.io/name=c4-model-proxy --tail=20
time=2026-12-24T02:59:20.928Z level=INFO msg="Using the credential" key=CLAUDE_CODE_OAUTH_TOKEN dir=/etc/model-proxy/credentials
```

Until then it answers every request with 503, `The model proxy has no
credential yet.` That is expected: the install doesn't wait for a credential.

**Claude accepts it.** That shows only when an agent runs. To find out on a small
job, give the agents a greeting program to build, from the clone that you
installed from. It uses real models. On v0.33.0 to v0.33.2, [give each Unit a
repository of its own](../getting-started/problems.md#on-v0332-or-older) first, or a
Unit in TypeScript, Python or on AWS fails its first check:

```bash
kubectl apply -f config/samples/problem/first-run.yaml
kubectl -n webshop get problem first-run --watch
```

`Planned`, after 10 to 30 minutes, means that Claude answered. If Claude refuses the
credential, the planner's Task waits with the reason `AgentUnavailable`, and tries
again later:

```bash
kubectl -n webshop get tasks \
  -o custom-columns='TASK:.metadata.name,PHASE:.status.phase,WAITS:.status.conditions[?(@.type=="Progressing")].reason'
```

[Replace the credential](#replace-it) then, and the Task goes on by itself. To stop
the trial, delete the Problem: `kubectl -n webshop delete problem first-run`.

## Replace it

Store the new one over the old one. Every project uses it within a minute or
so, with no restart.

> [!WARNING]
> This replaces the whole Secret. A key that you added to it for
> [another model](../guides/models.md), such as OpenAI's, is lost unless
> you give it again.

```bash
printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin --dry-run=client -o yaml | kubectl replace -f -
unset CLAUDE_TOKEN
```

## Give one project its own credential

Do this when one project's agents should run on another account. It is weaker than
the shared Secret: every key of this one becomes an environment variable in the
agent's sandbox, so the code that the agent runs can read it.

1. Make a Secret in the project's namespace, under **another name** than
   `claude-credentials`:

   ```bash
   printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
   [ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n webshop create secret generic webshop-claude \
     --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
   unset CLAUDE_TOKEN
   ```

2. Name it in an Agent of your own, in that namespace, in
   [`spec.credentialsSecretRef`](../../config/crd/bases/factory.thopus.io_agents.yaml#spec-credentialssecretref):
   `{name: webshop-claude}`. Name that Agent in the project's Crews and Problems.
   Don't change the chart's own Agents: the next upgrade sets them back.

A Secret named `claude-credentials` in a project's namespace does nothing.
Agents that name `claude-credentials` always go through the model proxy, which
reads the one in the release's namespace.

## Remove it

The agents then get no answer from the model until you store another one:

```bash
kubectl -n thopus-system delete secret claude-credentials
```

Revoke the token or the key with Anthropic too; deleting the Secret doesn't.

## When it doesn't work

[Agents and models](../getting-started/troubleshooting.md#agents-and-models) in
Troubleshooting has what a missing, a refused and a used-up credential look like.

## Next steps

- [Build your first app](../getting-started/problems.md): describe it in a few
  sentences, and the agents plan and build it.
- [Choose models and providers](../guides/models.md) to set which model does which
  job, or to use Codex or a model you host.
- [Control cost](../operate/cost.md) before you give the agents much to do.
