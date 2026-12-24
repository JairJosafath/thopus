# Scaffolding, templates and Standards

To scaffold a Unit is to write its first files. thopus does this once. After
that the repository is yours and your agents', and only the files of its
Standard keep following updates. This page explains what is written, what stays
current, and why the rest does not.

## Layers

The files come from **templates**. A template is a folder of files in a Git
repository, with gaps for names such as the Unit's. Each choice of the Unit is
one template, and so one **layer** of files. For the webshop's `orders-api`:

| Order | Layer | Template | Some of its files |
| --- | --- | --- | --- |
| 1 | Framework | `python-fastapi` | `app/main.py`, `tests/`, `pyproject.toml` |
| 2 | Standard | `python-standard` | `Makefile`, `ruff.toml`, `AGENTS.md`, the check that CI runs |
| 3 | Compute | `small` | `deploy/k8s/compute.yaml` |
| 4 | Deployment | `k8s-manifests` | `Dockerfile`, `deploy/k8s/deployment.yaml` |
| 5 | Connector | `postgres` | `deploy/k8s/connector-postgres.yaml`, `.env.example` |
| 6 | Domain | `webshop` | `docs/agents/domain/webshop/` |

A Unit with more Connectors or Domains has more layers. The operator then adds
files of its own: `.thopus.yaml`, which says which Unit this is, a development
container, and a `LICENSE` if you named a license.

`orders-api` shares a repository, so these files are in its folder,
`orders-api/`. Files that must be at the root of a repository, such as the CI
workflows and `.claude/`, are there.

**Every file belongs to one layer.** If two layers write the same path, thopus
does not choose between them: the Unit fails, and the message names the path.
So you always know which template a file came from.

## Once

```mermaid
flowchart TD
  accTitle: Scaffolding a Unit in a new repository. The operator checks the choices, creates the repository, renders the layers, pushes one commit and protects main. Then the Unit is Ready.
  check["Check that the choices fit together"] --> repo["Create the repository"]
  repo --> render["Render the layers"]
  render --> push["Push one commit"]
  push --> protect["Protect main: changes only by pull request, with green checks"]
  protect --> ready["The Unit is Ready"]
```

This is the first Unit of a repository. A later one that shares it arrives as a
pull request with its own folder, which the operator opens and merges at once.
When a step fails, the Unit says `Failed` and why; it tries again once you
repair what it names.

After that, thopus does not scaffold the Unit again. From the first commit on,
people and agents change the files, and writing the templates over them would
undo that work. The consequences are worth knowing:

- **A Connector you add later is not applied.** The Unit says so: its condition
  `Applied` is `False`, with the reason `AddedAfterScaffold`. File an issue,
  and an agent writes the code.
- **A newer Framework, Deployment or Domain does not reach the Unit.** It
  counts for Units you make from then on.
- **Deleting a file is final.** Nothing puts it back by itself. If a later
  update of the Standard changes a file you deleted, thopus asks what you want.

The Standard is the exception, as the rest of this page shows. (Units on AWS
have a second, small one: [their promises about
operations](../design.md#scaffolding-a-unit).)

## Pinned versions

A catalog entry names its template by an address and a `ref`:

```yaml
template:
  url: http://gitea.gitea.svc.cluster.local:3000/templates/python-standard
  ref: v1.17.0
```

The `ref` is a tag or a full commit, never a branch. A branch changes under
you: two Units made a day apart would differ, and nobody would have decided
that. A Unit whose entry names a branch fails with the reason `UnpinnedRef`.

Each Unit records what it was made from in `status.scaffoldedFrom`, such as
`python-standard@v1.17.0`.

## Standards keep following

A **Standard** is how code is written and checked in your project: the settings
of the linters, the command `make check`, the check that CI runs, and the
guides that tell agents how to work here. You want these to stay the same in
every repository, and to improve in all of them together. So a Standard's files
do follow its version.

You change one line, the `ref` of the Standard. For every Unit on it, thopus
then does this:

```mermaid
flowchart TD
  accTitle: A Standard's update. The operator compares the old and new version and opens a pull request in each repository. Green checks merge it; red checks file an issue for the Crew.
  bump["You raise the Standard's ref"] --> diff["The operator compares the old version with the new"]
  diff --> pr["It opens a pull request in each repository"]
  pr --> ci{"Do the checks pass?"}
  ci -->|yes| merge["The operator merges it"]
  ci -->|no| issue["It files an issue"]
  issue --> crew["The Unit's Crew fixes the code, with a pull request of its own"]
  crew --> ci
```

No agent and no person has to take part when the checks pass.

**When you changed one of the files yourself,** thopus combines your change
with the update if they touch different lines. If they overlap, it leaves the
file as you have it, updates the rest, and lists the file under
`status.standard.behind`. The Unit then says `FilesBehind` until you choose:
take the Standard's version, or keep yours, on the Unit's page in the UI or
with an annotation.

A Standard can also list **protected paths**: files that agents must not change
on the side, such as the linters' settings, so that an agent fixes its code and
not the rule. [The fence](fence.md#what-an-agent-can-change) says how that is
enforced.

## A repository you already have

A Unit with `adopt: true` takes over a repository that exists. Nothing is
scaffolded, and adopting writes nothing to its `main`. It can do without a
Framework and a Standard, and then names the repository's own check command. If
you give it a Standard later, the files arrive as a pull request that you read
and merge. [Adopt a repository](../adopt.md) walks through it.

## Your own templates

The catalog that thopus installs is a start. A template can be any folder of a
Git repository that thopus can read, at a tag or a commit, so a team can keep
its own Standard, and each Project can have a catalog entry for it.

- [Write a template](../template-authoring.md) says how.
- [Templates](../templates.md) lists the ones that come with thopus.
- [Scaffolding a Unit](../design.md#scaffolding-a-unit) in the design is the
  full rule, with every failure and its reason.
