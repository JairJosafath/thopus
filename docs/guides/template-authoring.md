# Write a template

A template is a folder in a Git repository that thopus copies into a new repository. Write one when [the
catalog](../reference/templates.md) lacks your stack or your rules. After v0.33.2, [an agent can draft
one](shared-templates.md#when-nothing-installed-fits) when an app needs it.

![The layers of a new repository. From the bottom: Framework, Standard, Compute, Deployment, Connectors and Domain. The Framework and the Standard have another colour, because they come from your template.](../drawings/your-layer.svg)

| You want your own | Write a | Start from, in `templates/` |
| --- | --- | --- |
| kind of app | `Framework` | `python-fastapi`, `go-cli` |
| checks and coding rules | `Standard` | `python-standard` |
| size and runtime settings | `Compute` | `small` |
| way to ship | `Deployment` | `k8s-manifests` |
| data store for apps | `Connector` | `postgres` |
| guide to your field | `Domain` | `webshop-domain` |

## What you need

- A Git repository that thopus can fetch: a public one, or one on the project's own Git host.
- Go, and a clone of thopus at the tag of the release you run, to try the template.

## 1. Write the files

This made-up repository has a Framework for shell commands, and the Standard that checks them:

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

A file that ends in `.tmpl` is filled in. The others are copied.

```text {filename="shell-cli/README.md.tmpl"}
# {{ .DisplayName }}

`{{ .Unit }}` is a command of {{ .Project }}. Run `sh main.sh NAME`.
```

```text {filename="shell-cli/main.sh.tmpl"}
#!/bin/sh
# {{ .Unit }} greets the name it is given.
echo "{{ .Unit }}: hello, ${1:?give a name}"
```

```sh {filename="shell-cli/tests/main_test.sh"}
#!/bin/sh
sh main.sh Sam | grep -q "hello, Sam" || { echo "FAIL: no greeting"; exit 1; }
```

```text {filename="shell-standard/AGENTS.md.tmpl"}
# Working on {{ .Unit }}

- `make check` must pass before you push.
- Each change of `main.sh` comes with a case in `tests/main_test.sh`.
```

```make {filename="shell-standard/Makefile"}
.PHONY: check dist
check:
	sh -n main.sh
	sh tests/main_test.sh

dist:                     # the files of a release
	mkdir -p dist
	cp main.sh dist/
```

For the workflow, copy [the one of
`hello-standard`](../../templates/hello-standard/.thopus/ci/giteaActions/.gitea/workflows/check.yaml), and change its last
line to `run: make check`. Keep the job's name, `check`: a merge needs it.

## 2. Try it

In the clone of thopus, with `house-templates` in your home folder:

```console
$ go run ./hack/render -templates ~/house-templates -out /tmp/app \
    -unit greeter -display-name Greeter Framework=shell-cli Standard=shell-standard
Rendered 8 files from shell-cli@local, shell-standard@local into /tmp/app
$ cd /tmp/app && make check
sh -n main.sh
sh tests/main_test.sh
```

Planned apps often share a repository, so run it again with `-path greeter` and a new folder, `-out /tmp/shared`.
Most files then land in `greeter/`, and the Standard's CI files at the root.

To ship your Framework with the Deployment `k8s-manifests`, bring a `Dockerfile` whose app listens on port 8000 and
answers `GET /healthz`. Without one, `render` warns that no image is built, and the app says `NoDockerfile`.

### Prove it

A check that passes may still catch nothing. Say in `house-templates/proof.yaml` what the template builds and which
mistakes its check must catch, at least two:

```yaml {filename="proof.yaml"}
unit: {name: greeter, displayName: Greeter, type: cli}
layers:
  - {side: Framework, template: shell-cli}
  - {side: Standard, template: shell-standard}
build: make dist
produces: [dist/main.sh]
mistakes:
  - name: a wrong greeting
    file: main.sh                 # a file of the app, never of the Standard
    replace: "hello,"             # there once
    with: "goodbye,"
    expect: "FAIL: no greeting"   # what only the failing check prints
  - name: a script that doesn't parse
    file: main.sh
    replace: "echo "
    with: "if echo "
    expect: "yntax error"
forAPerson:                       # what no command here can show
  - {needs: device, what: The greeting reads well on a small screen.}
```

```console
$ go run ./hack/prove ~/house-templates
```

It renders the app, runs `make check` and the build, and plants each mistake, every time from nothing. The answer and
all output go to `proof/` beside the templates, with a list of what a person still has to look at. The commands run
with Docker, in the image CI uses, and get none of your files, variables or credentials.

| In `proof.yaml` | What it is for |
| --- | --- |
| `image` | Another pinned image to run in |
| `prepare` | A script that installs, in `$HOME`, what the image lacks |
| `layers` | A name with no folder here is taken from thopus's own `templates/` |

`-pass-env HTTPS_PROXY` gives the commands one variable of yours. `-on-host` runs them without a container: use it
only on a machine that holds nothing.

## 3. Install it

Tag the templates, so that thopus always copies the same files:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

Then name them in the catalog:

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
    path: shell-cli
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
  protectedPaths: [Makefile, AGENTS.md]   # Makefile: only in a change of its own; AGENTS.md: never by an agent
  template:
    url: https://git.example.com/you/house-templates
    ref: v0.1.0
    path: shell-standard
---
apiVersion: factory.thopus.io/v1beta1
kind: Bundle                              # names a set, to choose at once
metadata:
  name: shell-tool
  namespace: webshop
spec:
  displayName: Shell tool
  description: A command in POSIX shell with our rules.
  frameworkRef: {name: shell-cli}
  standardRef: {name: shell-standard}
  deploymentRef: {name: gitea-release}
```

```sh
kubectl apply -f catalog.yaml
```

The planner reads each `description`, and can now choose `shell-tool` for a new part. A repository that
exists keeps its files. Only a Standard's new `ref` [follows, by pull request](../concepts/scaffolding.md#standards-keep-following).

## What a template can use

Files are [Go templates](https://pkg.go.dev/text/template). An unknown variable is an error, and a file that
comes out empty is left out. These are used most:

| Variable | What it is |
| --- | --- |
| `.Project`, `.Problem`, `.Unit` | Names |
| `.DisplayName` | From the part's `spec`, or its name when it gives none |
| `.Description`, `.Type` | From the part's `spec`. The description may be empty |
| `.Path` | Its folder in a shared repository, or empty |
| `.Framework`, `.Standard`, `.Compute`, `.Deployment`, `.Bundle` | Names of the parts chosen |
| `.Connectors`, `.Domains` | Lists: `{{ if has .Connectors "postgres" }}` |
| `.Checks`, `.CI.Name`, `.CI.Dir`, `.CIImages.Base`, `.CIImages.Go` | For the CI files |
| `.GoModule`, `.NpmScope` | For package names |
| `.License.ID`, `.License.Holder`, `.License.Year` | The licence, or empty |

| Function | What it does |
| --- | --- |
| `fail "message"` | Stops, for a combination that you can't serve |
| `snake`, `upper`, `lower`, `trimPrefix` | Change a word |

| Path in the template | What happens |
| --- | --- |
| `.thopus/ci/<system>/` | Copied for that CI only: `giteaActions`, `githubActions`, `gitlabCI` |
| `.thopus/devcontainer.json`, `.thopus/compose.yaml` | Merged into the app's development container |
| The rest of `.thopus/` | Not copied |

## What does a plan still need?

In a clone of a Problem's repository, thopus keeps the catalog and the plan. This lists for each part what is
installed, what is missing and what to make:

```console
$ go run ./hack/parts ~/problem-shop
```

## When it doesn't work

| Reason, on the `Unit` | What to do |
| --- | --- |
| `UnpinnedRef` | Name a tag or a full commit in `ref` |
| `LayerConflict` | Two templates write one file: take it out of one |
| `UnsupportedCI` | Add a folder for your CI under `.thopus/ci/` |

## Next steps

- [Shared templates](shared-templates.md): use somebody else's, or share yours.
- [Your repositories](../concepts/scaffolding.md): what a new repository contains.
- [Your coding rules](better-results.md): what to put in a Standard.
