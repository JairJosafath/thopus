# Shared templates

A shared template is one that somebody else wrote and put on a public list. Tests prove each version, and you
read what it tells your agents before you install it. thopus also looks there by itself [when nothing installed
fits](#when-nothing-installed-fits).

> **Status:** [`after v0.33.2`](../reference/status.md), tested against fakes. The list has one template, a browser game.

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

| Value | What `add`, `used` and thopus itself read |
| --- | --- |
| not set | the public list, in thopus's own repository |
| an `https` address | your list. It is read without a password |
| a path, such as `lists/ours.yaml` | a file on your machine, for a private list. thopus itself can't read it |
| `none` | nothing |

`-list` on the command overrules the project's setting. Before you have a project file, `thopus templates` alone
shows the public list.

## When nothing installed fits

You ask for something that no installed template can build. thopus then finds a template or has one written, and
always asks you before it is installed:

![What happens when no installed template can build a part. thopus first looks in your shared list. If nothing there fits, an agent drafts one, in at most three tries. Either way thopus proves it in a sandbox with no agent: it builds, and its check catches planted mistakes. Then you read what it tells agents and say yes or no. Only after your yes it is installed.](../drawings/missing-template.svg)

*Decisions* then shows *Read a drafted template*, or *a shared* one:

1. In the app's own repository, `problem-webshop` for the webshop, open the branch it names and read
   `plan/template-review.txt`. It has all that the template would tell your agents, and what a proof can't show.
2. Answer as yourself, with `kubectl`. `Yes` installs it and the next round starts; `No` installs nothing:

   ```bash
   digest=$(kubectl -n webshop get problem webshop -o jsonpath='{.status.draft.digest}')
   kubectl -n webshop patch problem webshop --type merge \
     -p "{\"spec\":{\"templateAnswer\":{\"digest\":\"$digest\",\"answer\":\"Yes\"}}}"
   ```

The yes is for exactly those files. The cluster refuses it from an agent, a ServiceAccount or the UI's own account.

> [!WARNING]
> The proof says that a template works by its own rules. An agent wrote those rules too, so a weak check can pass.

A draft costs up to three tries of the planner and its proofs, within the app's [daily
budget](../operate/cost.md#limit-the-cost-of-a-day). To have none drafted, and be asked instead:

```sh
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"templateDrafts":"Off"}}'
```

After a no the same one isn't offered again. To have another drafted, take the answer away and add a prompt.

## Share yours

If an agent drafted a template for you, `proof/SHARE.md` in its repository has the entry and the steps. thopus
sends it nowhere. For one of your own, [write it](template-authoring.md) and prove it, then add it to
[the list](../../shared-templates/README.md) with a pull request.
