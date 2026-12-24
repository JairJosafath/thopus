# Roadmap

What comes next in thopus, and what has to be true before it is called 1.0. There are no dates. Last
reviewed on 2026-12-24, at 0.33.2.

## Now: show that it works outside the tests

The whole loop is built, from an idea to a deploy. Most of it has run only with stand-in agents, or
against fakes of the services it talks to. [Feature status](docs/reference/status.md) says which.

- **A real app, by real models.** The [webshop](docs/getting-started/first-app.md#choose-the-stack-for-the-shop), four Units with a
  Postgres database, built and deployed from a published release.
- **The real services.** A run against a GitHub organization, GitLab's pipelines, Slack, Linear, Jira
  and an AWS account, and a recorded run with OpenAI's Codex.
- **Apps that share a repository.** On 0.33.0 to 0.33.2, a Unit in TypeScript, Python or on
  AWS fails its own checks when it shares a repository. That is fixed on main, for the release after
  0.33.2.

The first two need an account or a person at a cluster. If you have run one,
[tell us](https://github.com/JairJosafath/thopus/issues/new?template=user-report.yml): that helps more
than code.

## Next

- **Numbers with every release:** how many changes the project's own agents merged, how many without a
  person's commit, and what they cost. The [command](docs/reference/commands/thopus-session.md) that
  makes the report exists; the first report doesn't.
- **OpenCode and the Gemini CLI** as agents, beside Claude Code and Codex. Each waits for a recorded run
  to build against.

## Later

Wanted, and not planned in detail:

- the health of your running apps, beyond what a deploy tool reports and what your monitoring sends as
  [alerts](docs/alerts.md);
- short-lived tokens for [Sessions](docs/concepts/glossary.md#session), a person or agent at work in a
  devcontainer;
- a Unit whose parts don't fit together refused when you create it, not reported afterwards;
- Microsoft Teams, once its way to connect without a public address is out of preview.

## What 1.0 means

A promise: what your install builds keeps working when you upgrade. It needs all of these.

| Needed | Today |
| --- | --- |
| A stable API, with [written rules](docs/design.md#compatibility) for changing it | Met: every kind is served at `v1beta1` |
| The shared model key never enters an agent's sandbox | Met |
| Every release is checked by upgrading to it from the one before | Each minor release is, on a Kind cluster, unless it breaks the API as 0.33.0 did; a patch release only on request |
| The [OpenSSF Best Practices](docs/openssf.md) passing criteria | What is left is for the owner to do |
| An idea becomes a released app with nothing but the published release and [the guide](docs/getting-started.md) | Each minor release does it with stand-in agents; not yet recorded with real models on a current version |

## Releases

Releases are small and frequent. Before 1.0 a new feature raises the minor version, and a release with
only fixes the patch ([the rules](docs/dev/releases.md)). The
[release notes](https://github.com/JairJosafath/thopus/releases) say what changed.

To ask for something that isn't here, [open an
issue](https://github.com/JairJosafath/thopus/issues/new?template=feature.yml).
