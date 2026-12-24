# Your coding rules

Your coding rules tell agents how you want the code written. Where you write a rule decides who follows it.

![Four places for a rule, and who follows it. The planner reads your preferences. Every agent in the repository reads AGENTS.md. The checks run the linter's rules. The reviewer reads its own guide.](../drawings/where-to-say-it.svg)

| A rule for | Write it in | Counts from |
| --- | --- | --- |
| every agent in a repository | `AGENTS.md` | the next run |
| one job | `docs/agents/reviewer.md`, `implementer.md` and others | the next run |
| what a machine can check | the linter's settings | the merge |
| several repositories | a Standard that they share | the Standard's update |
| the choice of parts and tools | `preferences` | the planner's next round |

## Tell the agents how you work

Write rules that can be checked, and add them by pull request:

```md {filename="orders-api/AGENTS.md"}
- Money is in whole cents, never a float.
- Each endpoint has a test for a wrong input.
```

In a shared repository each part's folder has its own `AGENTS.md` and `docs/agents/`. In a repository that v0.33.2
or older made, agents read only the ones at the root: write your rules there.

With one of thopus's Standards, agents can't change these files. You can, and on the built-in Gitea an administrator merges it.

## Share rules between repositories

A `Standard` holds the linter, the checks and the agents' guides that new repositories start with. [Write a
template](../template-authoring.md) shows how to make one:

```yaml {filename="our-standard.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Standard
metadata:
  name: our-python-standard
  namespace: webshop
spec:
  displayName: Our Python rules
  description: Our linter, our agent guides and our make check.
  supportedTypes: [service]
  supportedFrameworks: [python-fastapi]
  protectedPaths: [AGENTS.md, Makefile, ruff.toml, docs/agents/, .claude/, CLAUDE.md, .mcp.json]
  template:
    url: https://git.example.com/you/house-templates
    ref: v1.0.0
    path: our-python-standard
```

```sh
kubectl apply -f our-standard.yaml
```

A new part follows it when its `standardRef` or its Bundle names it. Parts that exist keep their Standard.
Change `ref` to a new tag, and each repository on this Standard gets a pull request with the difference.
Your own edits stay, where the two don't touch the same lines.

## Give agents an MCP server

Claude Code reads `.mcp.json` at the root of the repository. Agents can't change that file, so you add it by pull
request:

```json {filename=".mcp.json"}
{"mcpServers": {"docs": {"type": "http", "url": "https://mcp.example.com/docs"}}}
```

The server needs a public HTTPS address: the [fence](../concepts/fence.md#what-an-agent-can-reach) closes private
ones. Don't put a key in the file. **What overrules it:** `approach: lean` on the agent, which loads no MCP server. Codex doesn't read this file.

## Set preferences for new apps

Tell the planner what you like to build with:

```yaml {filename="preferences.yaml"}
spec:
  preferences:
    - TypeScript for anything with a UI
    - Keep dependencies few
```

```sh
kubectl patch project webshop -n webshop --type merge --patch-file preferences.yaml
```

Only the planner reads these, when it chooses parts and tools. **What overrules it:** an app with preferences of its own. Its list replaces this one.

## Teach agents your terms

A `Domain` is a guide to your field, in Markdown: your words, your practices, common mistakes.

```yaml {filename="domain.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Domain
metadata:
  name: home-goods
  namespace: webshop
spec:
  displayName: Home goods retail
  description: Refunds, stock and seasons, in our own words.
  template:
    url: https://git.example.com/you/house-templates
    ref: v1.0.0
    path: home-goods-domain
```

The folder holds only Markdown files, and one of them is `README.md`. Otherwise the new part fails.

Name it in an app's `domainRefs: [home-goods]`. Each new repository then has it in `docs/agents/domain/`. A repository that
exists doesn't get it.

## Set a licence

Put every new repository of a project under the MIT licence:

```yaml {filename="license.yaml"}
spec:
  license: MIT
```

```sh
kubectl patch project webshop -n webshop --type merge --patch-file license.yaml
```

Each new repository gets a `LICENSE`. **What overrules it:** the `license` of a part. Repositories that exist stay
as they are.

## When it doesn't work

| What you see | Change this |
| --- | --- |
| It built the wrong thing, and the review passed it | [The issue](write-issues.md): name the input and the result |
| It fails after three rounds | Split the issue, or use [a stronger model](models.md#send-some-issues-to-another-agent) |
| The checks pass, and the program doesn't work | Add [a verifier](models.md#have-each-change-tried-by-a-verifier) |

## Next steps

- [How agents are guided](../concepts/how-agents-are-guided.md): which instruction wins.
- [Measure your crew](benchmarks.md): see whether a rule helps.
