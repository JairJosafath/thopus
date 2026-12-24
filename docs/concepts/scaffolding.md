# Scaffolding, templates and Standards

Say you have twenty Python services, and from today on their linter must refuse
one more kind of mistake. You change one line, the version of the Standard they
share:

```yaml
spec:
  template:
    url: http://gitea.gitea.svc.cluster.local:3000/templates/python-standard
    ref: v1.17.0       # was v1.16.0
```

thopus then opens a pull request in each of their repositories, titled *Update
the Standard python-standard to v1.17.0*, and merges each one whose checks pass.
Where they fail, the agents of that service get an issue to fix its code.

Only a Standard's files follow a version like that. All other files are written
once, when a Unit (one application) is made, and are yours from then on. That
first writing is called **scaffolding**. There is one exception: when you change
`operations` on a Unit built for AWS, such as how long its backups are kept, thopus
brings that to its `infra/operations.ts` with a pull request too.

## What a new repository contains

The files come from **templates**: folders of files in a Git repository, with
gaps for names such as the Unit's. Each choice of the Unit is one template, and
so one **layer** of files. This is what the webshop's `orders-api` starts with
(shortened; the layer is on the right):

```text
orders-api/
  app/main.py, app/db.py, app/auth.py ...     Framework    python-fastapi
  tests/test_main.py, pyproject.toml          Framework
  Makefile, ruff.toml, mypy.ini, AGENTS.md    Standard     python-standard
  docs/style/, docs/agents/                   Standard
  deploy/k8s/compute.yaml                     Compute      small
  Dockerfile, deploy/k8s/deployment.yaml ...  Deployment   k8s-manifests
  deploy/k8s/connector-postgres.yaml          Connector    postgres
  .env.example                                Connector
  docs/agents/domain/webshop/                 Domain       webshop
  .thopus.yaml                                thopus: which Unit this is
.gitea/workflows/check.yaml                   Standard: the check that CI runs
.gitea/workflows/image.yaml                   Deployment: builds the image
.claude/agents/                               Standard: helpers for the agents
.devcontainer/                                thopus: a development container
AGENTS.md, GNUmakefile                        thopus: they point to the folders
```

`orders-api` shares its repository, so its files are in a folder of its own.
Files that must be at the root of a repository are there. In a repository of its
own, everything is at the root. If you named a license, thopus adds the
`LICENSE`. A Unit with more Connectors or Domains has more layers.

**Every file belongs to one layer.** If two layers write the same path, thopus
does not choose between them: the Unit fails with the reason `LayerConflict`,
and the message names the path. So you always know which template a file came
from.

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
pull request with its own folder, which the operator (thopus' own program)
opens and merges at once. When a step fails, the Unit says `Failed` and why. It
tries again when you correct the Unit or an object it uses. After a repair
elsewhere, such as on the Git host, [ask it to
retry](../getting-started/troubleshooting.md#a-unit).

After that, thopus does not scaffold the Unit again. People and agents change
the files from the first commit on, and writing the templates over them would
undo that work. The consequences are worth knowing:

- **A Connector you add later is not applied.** The Unit says so: its condition
  `Applied` is `False`, with the reason `AddedAfterScaffold`. File an issue,
  and an agent writes the code.
- **A newer Framework, Deployment or Domain does not reach the Unit.** It
  counts for Units you make from then on.
- **Deleting a file is final.** Nothing puts it back by itself. If a later
  update of the Standard changes a file you deleted, thopus asks what you want.

## Pinned versions

The `ref` of a template is a tag or a full commit, never a branch. A branch
changes under you: two Units made a day apart would differ, and nobody would
have decided that. A Unit whose entry names a branch fails with the reason
`UnpinnedRef`.

Each Unit records what it was made from in `status.scaffoldedFrom`, such as
`python-standard@v1.17.0`.

## Standards keep following

A **Standard** is how code is written and checked in your project: the settings
of the linters, the command `make check`, the check that CI runs, and the
guides that tell agents how to work here. You want these to be the same in
every repository, and to improve in all of them together. So for every Unit on
the Standard, a new `ref` does this:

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

The pull request says what it brings and lists each file:

> The operator opened this pull request to bring the files of the Standard
> `python-standard` from `v1.16.0` to `v1.17.0`.

No agent and no person has to take part when the checks pass. To drop an
update, close its pull request.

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
and merge.

## Next steps

- [Write a template](../template-authoring.md): a folder in any Git repository
  that thopus can read, so a team can keep a Standard of its own.
- [Templates](../templates.md): the ones that come with thopus.
- [Adopt a repository](../adopt.md): start with code you have.
- [How a change gets built](change.md): what happens after the first commit.
