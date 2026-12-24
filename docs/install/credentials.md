# Give the agents a model credential

The agents run Claude Code, which needs a Claude token or an Anthropic API
key. This page stores it, checks it, replaces it, and gives one project a
credential of its own. To see the factory work first without any credential,
follow the [quickstart](../getting-started/quickstart.md).

You need thopus [installed](../getting-started.md), and a Claude subscription
with the `claude` command, or an API key.

> [!NOTE]
> On a [production install](../getting-started/dedicated.md) you can let
> people set the credential in the UI instead, so it never passes through
> whoever runs the cluster:
> [Set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

## Store the Claude token or API key

1. Make a long-lived token. Run this on its own, and copy what it prints:

   ```bash
   claude setup-token
   ```

2. Store it in Secret `claude-credentials` in the release's namespace. Paste
   the token at the prompt. It isn't shown, and stays out of your shell's
   history:

   ```bash
   printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
   [ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
     --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
   unset CLAUDE_TOKEN
   ```

   With an API key, write `ANTHROPIC_API_KEY` in place of
   `CLAUDE_CODE_OAUTH_TOKEN`. If the Secret has both, the token is used.

There is nothing to restart. One Secret serves every project. To give it another
name, set `agents.credentialsSecret`, and list that name in `ui.credentials` if
people set the key in the UI.

## See that it worked

This prints the length of what is stored, never the credential:

```bash
kubectl -n thopus-system get secret claude-credentials \
  -o go-template='{{range $k, $v := .data}}{{$k}} {{len $v}}{{"\n"}}{{end}}'
```

A length of `0`, or an error, means that the paste didn't arrive. Pasting both
blocks at once does that. Delete the Secret (`kubectl -n thopus-system delete
secret claude-credentials`) and do step 2 again.

Within a minute or so the model proxy says that it uses the credential:

```bash
kubectl -n thopus-system logs -l app.kubernetes.io/name=c4-model-proxy --tail=20
```

Until then it answers every request with 503, `The model proxy has no
credential yet.` That is expected: the install doesn't wait for a credential.

Whether Claude accepts the credential shows when an agent first runs.
[Troubleshooting](../getting-started/troubleshooting.md#agents-and-models) has what a
refused one looks like.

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

Use this when one project's agents should run on another account.

> [!WARNING]
> Every key of this Secret becomes an environment variable in the agent's
> sandbox, so the code the agent runs can read it. The shared credential above
> doesn't have that weakness.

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

## Next

- [Your first app](../getting-started/first-app.md), or a
  [Problem](../getting-started/problems.md) in plain words.
- [Choose models and providers](../guides/models.md): other models, and Codex.
