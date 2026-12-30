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

A quality standard (a `Standard`) holds the linter, the checks and the agents' guides that new repositories start with.
thopus brings some along. [Write a template](template-authoring.md) shows how to make your own, and whoever runs the
cluster [adds it to the catalog](../advanced/templates.md#a-standard): there is no form in the UI yet.

Parts that exist keep their standard. When yours has a new version, [press *Bump the ref* on its
page](../concepts/scaffolding.md#standards-keep-following). Each repository on it gets a pull request with the difference. Your own edits stay, where the two don't touch the
same lines.

## Give agents an MCP server

Claude Code reads `.mcp.json` at the root of the repository. Agents can't change that file, so you add it by pull
request:

```json {filename=".mcp.json"}
{"mcpServers": {"docs": {"type": "http", "url": "https://mcp.example.com/docs"}}}
```

The server needs a public HTTPS address: the [fence](../concepts/fence.md#what-an-agent-can-reach) closes private
ones. Don't put a key in the file. **What overrules it:** `approach: lean` on the agent, which loads no MCP server. Codex doesn't read this file.

## Set preferences for new apps

Tell the planner what you like to build with, in your idea or under *Ask for a change*:

```text
Use TypeScript for anything with a UI, and keep dependencies few.
```

Only the planner reads these, when it chooses parts and tools. Preferences for every app of a project, and [a
licence](../advanced/templates.md#preferences-and-a-licence) for its new repositories, have no form yet.

## Teach agents your terms

A `Domain` is a guide to your field, in Markdown: your words, your practices, common mistakes. Each new repository of an
app that names it has it in `docs/agents/domain/`. A repository that exists doesn't get it.

thopus also learns your words by itself, in [*What thopus knows*](explorer.md). A guide that you wrote is [added with a
file](../advanced/templates.md#a-domain).

## When it doesn't work

| What you see | Change this |
| --- | --- |
| It built the wrong thing, and the review passed it | [The issue](write-issues.md): name the input and the result |
| It fails after three rounds | Split the issue, or use [a stronger model](models.md#send-some-issues-to-another-agent) |
| The checks pass, and the program doesn't work | Add [a verifier](models.md#have-each-change-tried-by-a-verifier) |

## Next steps

- [How agents are guided](../concepts/how-agents-are-guided.md): which instruction wins.
- [Measure your crew](benchmarks.md): see whether a rule helps.
