# Shared templates

A shared template is one that somebody else wrote and put on a public list. Tests prove each version, and you
read what it tells your agents before you install it.

| The list promises | It doesn't promise |
| --- | --- |
| The version renders, builds and passes its own check | That the code is good, or safe |
| Its check catches at least two planted mistakes | That a real deploy works |
| You get the exact commit that was proven | That its author maintains it |

## What you need

- `kubectl` as yourself, not as a ServiceAccount.
- The `thopus` command, from the release you run:

```sh
go install github.com/JairJosafath/thopus/cmd/thopus@<tag>
```

## See what there is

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

## Install one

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

## Take a new version

Save `cluster.yaml` again and repeat the steps. You are asked again only when the instructions changed.
If a version's instructions differ from those you agreed to, thopus copies nothing, and the `Unit` says so:

| Reason, on the `Unit` | What to do |
| --- | --- |
| `GuidesNotAccepted` | Run `thopus templates add`, read, and apply what it wrote |

**Keep the yes with a person.** It counts for as much as the right to change your catalog. An agent that uses your
terminal and your `kubectl` acts as you.

## Check what you use

```sh
thopus templates used -f cluster.yaml
```

```text
Framework shell-cli      shell-tool@v0.1.0  WITHDRAWN: Its check misses a broken pipe.
Standard shell-standard  shell-tool@v0.1.0  WITHDRAWN: Its check misses a broken pipe.
```

It ends with exit code 1 when a template was withdrawn, no longer passes, or was changed by hand. Repositories that you have keep their files. Choose another template for new parts.

## Use your own list, or none

```sh
kubectl -n webshop annotate project webshop factory.thopus.io/template-list=https://git.example.com/you/list.yaml
```

| Value | What `add`, `used` and the factory read |
| --- | --- |
| not set | the public list, in thopus's own repository |
| an `https` address | your list. It is read without a password |
| a path, such as `lists/ours.yaml` | a file on your machine, for a private list. The factory can't read it |
| `none` | nothing |

`-list` on the command overrules the project's setting. Before you have a project file, `thopus templates` alone
shows the public list.

## The factory looks here too

When a plan needs a kind of app that nothing installed makes, the factory first looks for it in your list. If one
fits, it proves that version again in your cluster and asks you, as it does for one that an agent drafted. Nothing is
installed before your yes. Read `plan/template-review.txt` first: it holds all that the template tells your agents.

Say no and it isn't offered again. To have another one drafted, take the answer away and add a prompt.

## Share yours

Did an agent draft a template for you? Then `proof/SHARE.md` in its repository has the entry and the steps. The
factory sends it nowhere.


[Write a template](template-authoring.md) and prove it. Then add it to [the list](../shared-templates/README.md) with a
pull request.
