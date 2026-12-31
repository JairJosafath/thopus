# Templates and rules from files

For people who know Kubernetes, at your own risk. The planner uses the templates in your project's catalog. thopus fills it, and
[finds a missing one](../guides/shared-templates.md#when-nothing-installed-fits). Adding to it yourself has no form in the
UI yet.

## Install your own template

[Write it, prove it and push a tag](../guides/template-authoring.md). Then name it, here a tech stack, a quality
standard and a Bundle that names both:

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

## A Standard

A `Standard` for a tech stack that is there already:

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

A new part follows it when its `standardRef` or its Bundle names it. Change `ref` to a new tag, and each repository on it
[gets a pull request](../concepts/scaffolding.md#standards-keep-following). Push the tag first. Whoever may act can change
`ref`; the rest of a Standard takes the right to make one, or to [change settings](../operate/access.md)
([`after v0.34.1`](../reference/status.md)).

## A Domain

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

## Preferences and a licence

For every new app of a project:

```yaml {filename="preferences.yaml"}
spec:
  preferences:
    - TypeScript for anything with a UI
    - Keep dependencies few
```

```sh
kubectl patch project webshop -n webshop --type merge --patch-file preferences.yaml
```

**What overrules it:** an app with preferences of its own. Its list replaces this one.

```yaml {filename="license.yaml"}
spec:
  license: MIT
```

```sh
kubectl patch project webshop -n webshop --type merge --patch-file license.yaml
```

Each new repository gets a `LICENSE`. **What overrules it:** the `license` of a part. Repositories that exist stay
as they are.

## Install from the list

You need the `thopus` command, from the release you run:

```sh
go install github.com/JairJosafath/thopus/cmd/thopus@<tag>
```

```sh
thopus templates
```

The examples here use a made-up template, `shell-tool`:

```text
shell-tool: Commands in POSIX shell, with their rules.
  from https://git.example.com/you/house-templates, licence Apache-2.0
  makes: cli, about shell, script
  needs: nothing more than thopus
  v0.1.0  2026-12-25  proven
  v0.2.0  2026-12-28  FAILED: check
```

`makes` is the type of app and what it is about. `needs` is what you have to bring yourself, such as an account. A version that isn't proven can't be installed.

1. Save what your project has now. thopus reads this file, and never your cluster:

   ```sh
   g=factory.thopus.io
   kubectl -n webshop get -o yaml projects.$g,frameworks.$g,standards.$g,computes.$g,deployments.$g,connectors.$g,domains.$g,bundles.$g > cluster.yaml
   ```

2. Ask for the template:

   ```sh
   thopus templates add -f cluster.yaml -o shell-tool.yaml shell-tool
   ```

3. Read what it prints: the text that your planner reads, and every instruction that your agents will follow.
   If you agree, type the template's name:

   ```text
   -- AGENTS.md.tmpl
   # Working on {{ .Unit }}

   - `make check` must pass before you push.

   Agents will follow the instructions above. If you read them and agree, type shell-tool:
   ```

4. Install it:

   ```sh
   kubectl apply -f shell-tool.yaml
   ```

The planner can now choose it. Leave out the version, as here, to get the newest one that is proven.

### Take a new version

Save `cluster.yaml` again and repeat the steps. You are asked again only when the instructions changed.
If a version's instructions differ from those you agreed to, thopus copies nothing, and the `Unit` says so:

| Reason, on the `Unit` | What to do |
| --- | --- |
| `GuidesNotAccepted` | Run `thopus templates add`, read, and apply what it wrote |

**Keep the yes with a person.** It counts for as much as the right to change your catalog. An agent that uses your
terminal and your `kubectl` acts as you.

### Check what you use

```sh
thopus templates used -f cluster.yaml
```

```text
Framework shell-cli      shell-tool@v0.1.0  WITHDRAWN: Its check misses a broken pipe.
Standard shell-standard  shell-tool@v0.1.0  WITHDRAWN: Its check misses a broken pipe.
```

It ends with exit code 1 when a template was withdrawn, no longer passes, or was changed by hand. Repositories that you have keep their files. Choose another template for new parts.

### Use your own list, or none

```sh
kubectl -n webshop annotate project webshop factory.thopus.io/template-list=https://git.example.com/you/list.yaml
```

| Value | What `add`, `used` and thopus itself read |
| --- | --- |
| not set | the public list, in thopus's own repository |
| an `https` address | your list. It is read without a password |
| a path, such as `lists/ours.yaml` | a file on your machine, for a private list. thopus itself can't read it |
| `none` | nothing |

`-list` on the command overrules the project's setting. Before you have a project file, `thopus templates` alone
shows the public list.

## Answer a drafted template

*Decisions* does this in the UI. `Yes` installs it, `No` installs nothing:

```bash
digest=$(kubectl -n webshop get problem webshop -o jsonpath='{.status.draft.digest}')
kubectl -n webshop patch problem webshop --type merge \
  -p "{\"spec\":{\"templateAnswer\":{\"digest\":\"$digest\",\"answer\":\"Yes\"}}}"
```

To take a no away, so that another one is drafted, and then add a prompt:

```bash
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"templateAnswer":null}}'
```

## Turn drafts off

```sh
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"templateDrafts":"Off"}}'
```
