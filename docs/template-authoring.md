# Write a template of your own

thopus starts an app from a catalog of templates. When none has your stack or your house rules,
write one: any Git repository, or a folder in one, can be a part of the catalog. Below is a small
template that works, how to try it on your machine, and how to install it.

## What you need

- A Git repository that the operator can reach. It fetches a public one without a login. It uses
  the project's Git credentials only for the Git host of the project's own GitProvider, so a private
  template must be there.
- Go, and a clone of thopus at your release's tag, to try the template on your machine.
- `kubectl` access to the project, to install it.

## Choose what to write

| You want your own | Write a | It holds | Start from, in `templates/` |
| --- | --- | --- | --- |
| kind of app | **Framework** | The code, the build and the README | `hello`, then `python-fastapi` or `go-cli` |
| rules for code | **Standard** | `make check`, linters, `AGENTS.md`, the CI that runs the check | `hello-standard`, then `python-standard` |
| size and runtime settings | **Compute** | Those settings | `small` |
| way to ship | **Deployment** | What a release builds and where it goes | `k8s-manifests`, `gitea-release` |
| data store for apps | **Connector** | Its settings in the app, and a service for development | `postgres` |
| knowledge of your field | **Domain** | Markdown for the agents: words, practices, mistakes | `webshop-domain` |

[Templates](templates.md) describes and scores the ones that come with thopus.

## A small template that works

This repository has a Framework for shell commands and the Standard that checks them:

```text
house-templates/
├── shell-cli/                      the Framework
│   ├── README.md.tmpl
│   ├── main.sh.tmpl
│   └── tests/main_test.sh
└── shell-standard/                 the Standard
    ├── AGENTS.md.tmpl
    ├── Makefile
    └── .thopus/ci/giteaActions/.gitea/workflows/check.yaml
```

A file that ends in `.tmpl` is filled in and loses that ending. The others are copied as they are,
and a file that can be executed stays so.

```text {filename="shell-cli/README.md.tmpl"}
# {{ .DisplayName }}

`{{ .Unit }}` is a command of {{ .Project }}. Run `sh main.sh NAME`.
```

```text {filename="shell-cli/main.sh.tmpl"}
#!/bin/sh
# {{ .Unit }} greets the name it is given.
echo "{{ .Unit }}: hello, ${1:?give a name}"
```

```bash {filename="shell-cli/tests/main_test.sh"}
#!/bin/sh
sh main.sh Ada | grep -q 'hello, Ada'
```

```text {filename="shell-standard/AGENTS.md.tmpl"}
# Working on {{ .Unit }}

- `make check` must pass before you push.
- Each change of `main.sh` comes with a case in `tests/main_test.sh`.
```

```make {filename="shell-standard/Makefile"}
.PHONY: check
check:
	sh -n main.sh
	sh tests/main_test.sh
```

The workflow runs `make check` on each pull request and on `main`. Its job is named `check`, because
that is the check `main` requires. Copy [the one of
`hello-standard`](../templates/hello-standard/.thopus/ci/giteaActions/.gitea/workflows/check.yaml),
and change its last line to `run: make check`.

## Try it before you tag it

`hack/render` puts templates together as the operator does. In the clone of thopus, with
`house-templates` in your home folder:

```console
$ go run ./hack/render -templates ~/house-templates -out /tmp/app \
    -unit orders-cli -display-name "Orders CLI" Framework=shell-cli Standard=shell-standard
Rendered 8 files from shell-cli@local, shell-standard@local into /tmp/app
$ cd /tmp/app && make check
sh -n main.sh
sh tests/main_test.sh
$ cat README.md
# Orders CLI

`orders-cli` is a command of webshop. Run `sh main.sh NAME`.
```

This is what it prints for the files above. The two files that you did not write are the operator's:
`.thopus.yaml` and `.devcontainer/devcontainer.json`.

- To mix yours with thopus's own templates, link both into one folder. A Domain's folder is named
  `<name>-domain`.
- **Try a Standard in a shared repository too,** where a planned app often lives. Add
  `-path orders -unit orders`, and run it again with the same `-out` and another `-path`. Most of the
  Standard then lands in each app's folder. Its CI files, `.claude/`, `CLAUDE.md` and `.mcp.json` land
  at the root, from the first app, so they may not depend on the Framework.
- `-type` is the kind of app (`cli` by default), `-ci` the CI system, and `-h` lists the rest.

## Install it

1. Tag the commit and push the tag:

   ```bash
   git tag v0.1.0 && git push origin v0.1.0
   ```

2. Describe the templates to the project. Each project has a catalog of its own:

   ```yaml {filename="catalog.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: Framework
   metadata:
     name: shell-cli
     namespace: webshop
   spec:
     displayName: Shell command
     description: A command in POSIX shell, with one test file.
     supportedTypes: [cli]
     template:
       url: https://git.example.com/you/house-templates
       ref: v0.1.0          # a tag or a full commit, never a branch
       path: shell-cli      # leave it out for a template at the repository's root
   ---
   apiVersion: factory.thopus.io/v1beta1
   kind: Standard
   metadata:
     name: shell-standard
     namespace: webshop
   spec:
     displayName: Shell rules
     supportedTypes: [cli]
     supportedFrameworks: [shell-cli]
     protectedPaths: [Makefile]
     template:
       url: https://git.example.com/you/house-templates
       ref: v0.1.0
       path: shell-standard
   ```

   ```bash
   kubectl apply -f catalog.yaml
   ```

3. Name them in a new Unit, as `frameworkRef` and `standardRef`. A planner sees them in the catalog
   too, and may pick them: it reads the `description`.

## See that it worked

The Unit goes `Ready`, and names what it was made from:

```bash
kubectl -n webshop get unit orders-cli -o jsonpath='{.status.scaffoldedFrom}{"\n"}'
```

It lists `shell-cli@v0.1.0` and `shell-standard@v0.1.0`.

**To change a template,** tag a new version and change `ref`. New Units get it. A Unit that exists
keeps its files, except those of its Standard, which [follow in a pull
request](concepts/scaffolding.md#standards-keep-following). **To take it back,** delete the catalog
objects. The repositories made from them stay as they are.

## What a template can use

A `.tmpl` file is a Go [`text/template`](https://pkg.go.dev/text/template). These are its variables:

| Variable | What it is |
| --- | --- |
| `.Project`, `.Problem`, `.Unit` | The names of the project, the Problem and the Unit |
| `.DisplayName`, `.Description` | What the Unit's spec says; both may be empty |
| `.Type` | The kind of app, such as `service`, `cli` or `static-site` |
| `.Path` | The Unit's folder in a shared repository; empty at the root |
| `.Framework`, `.Standard`, `.Compute`, `.Deployment` | The names of the parts chosen; empty when there is none |
| `.Bundle` | The Bundle they came from, or empty |
| `.Connectors`, `.Domains` | Lists of names, sorted |
| `.FrameworkFiles` | The paths that the Framework wrote, for the parts after it |
| `.Checks` | `EveryChange` or `BeforeRelease`: when CI runs the full check |
| `.CI.Name`, `.CI.Dir` | The CI system, and its folder, such as `.gitea/` |
| `.CIImages.Go`, `.CIImages.Base` | The images with tools for a CI job |
| `.NpmScope` | The scope of npm packages, `@thopus` unless you set another |
| `.GoModule` | The path of the Go module |
| `.Operations` | How long backups are kept, recovery times, and who alarms tell |
| `.License.ID`, `.License.Holder`, `.License.Year` | The license, or empty |

And its functions, besides Go's own:

| Function | What it does |
| --- | --- |
| `has .Connectors "postgres"` | True when the list has it |
| `fail "message"` | Stops the scaffold with your message, for a combination that you can't serve |
| `snake`, `upper`, `lower` | Change a word: `snake` turns `-` into `_` |
| `trimPrefix "@" .NpmScope` | Takes a beginning off; the beginning comes first |
| `ts`, `dart` | Write a text as a TypeScript or Dart string |
| `buildsImage .Deployment .Framework .Type` | True when a release builds an image |

A variable that doesn't exist is an error. A file that comes out empty is left out, so
`{{ if ... }}` around a whole file can drop it.

### Files with a meaning

| Path in the template | What happens |
| --- | --- |
| `.thopus/ci/<system>/` | Goes to the root for that CI system only: `giteaActions`, `githubActions` or `gitlabCI`. For GitLab write only `.gitlab/workflows/*.yaml`; thopus writes `.gitlab-ci.yml`. |
| `.thopus/devcontainer.json` | Merged into the app's development container |
| `.thopus/compose.yaml` | Adds services to it, such as a database |
| anything else in `.thopus/` | For you, such as a `README.md`. It is not copied. |

### What each kind adds

- **Standard:** `supportedFrameworks` is required. Agents can't change the files in
  `protectedPaths`. `checksBeforeRelease` says that the Standard can run its full check before a
  release only. `schedules` proposes recurring work, which starts when a person adds it to a Crew.
- **Connector:** `wiredBy` lists the Frameworks that know how to use it. Another Framework then
  refuses it, with `NotWired`. Leave it out when the Connector's files stand alone.
- **Domain:** has no `supportedTypes`. It holds only Markdown, with a `README.md`, and lands in
  `docs/agents/domain/<name>/` of each app whose Problem names it in `domainRefs`, five at most. It
  is written once, at the scaffold.
- **Bundle:** no template. It names a Framework, a Standard, a Compute and a Deployment, so that a
  Unit chooses them with one `bundleRef` ([example](../config/samples/webshop/bundle.yaml)).

## When it doesn't work

A Unit that can't be scaffolded is `Failed`, with one of these reasons:

| Reason | What to do |
| --- | --- |
| `UnpinnedRef` | `ref` is a branch, or the repository doesn't have it. Name a tag or a full commit. |
| `TemplatePathNotFound` | The repository has no folder `path` at that `ref`. |
| `LayerConflict` | Two parts write the same file, as in `shell-cli and shell-standard both write Makefile`. Each file belongs to one part. `.thopus.yaml` and `.devcontainer/` are the operator's. |
| `UnsupportedCI` | The template has CI files, but none for this Git host. Add its folder under `.thopus/ci/`. |
| `NotWired` | The Unit's Framework is not in the Connector's `wiredBy`. |
| `DomainNotMarkdown`, `DomainNoReadme` | The Domain holds another kind of file, or has no `README.md`. |

`hack/render` stops with the same message for `LayerConflict`, `UnsupportedCI` and the two Domain
reasons, so you find those before you tag.

## Next steps

- [Scaffolding and Standards](concepts/scaffolding.md), for what follows a template after the first
  commit and what never does.
- [Templates](templates.md), to see how the ones that come with thopus are scored.
- [Write a Problem](getting-started/problems.md), and let a planner use your templates.
