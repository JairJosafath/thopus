# Development environment

You change thopus on Linux, WSL or macOS, without a dev container. `./dev` downloads every tool into
`.dev/`, inside the checkout: delete the folder and the project is gone from your machine.

## What you need

| System | Status |
| --- | --- |
| Linux, `amd64` or `arm64` | Supported; what the owner's machines and CI run. |
| WSL 2 on Windows | Supported, as Linux. |
| macOS, Apple silicon or Intel | Supported with Homebrew; see [On macOS](#on-macos). |
| Windows without WSL | Not supported. |

- **git, curl, zsh, make and a C compiler.** On Linux, `./dev setup` asks for your sudo password and
  installs what is missing with `apt`. Without `apt`, it names what you have to install.
- **Docker**, only for Kind and for building images. No change needs it: skip it with `--lite`, below.
- **The GitHub CLI (`gh`)**, only for the scripts that work on issues, and **VS Code**, if you like it:
  it sets the environment up when you open the folder.

## Getting started

Clone the repository, or your fork, and set it up. The first run takes a few minutes; after that it
only checks, in seconds:

```sh
git clone https://github.com/JairJosafath/thopus.git
cd thopus
./dev setup --lite
```

Then run the check that every change has to pass:

```sh
./dev run make check
```

It ends with `make check: passed.` and a line for each step, with the reason it ran or was skipped.

Git needs an identity, or you can't commit, and `./dev setup` says so when it is missing. Set it with
`git config --global`, in `~/.gitconfig`. A file under `~/.config/git/` isn't read here, because the
project moves `XDG_CONFIG_HOME` into `.dev/`.

**In VS Code**, open the folder with `code .`. If it asks whether to allow automatic tasks, choose
**Allow**. The task *Dev: open* then runs `./dev setup`, and a new terminal starts in the project shell.

**To work on issues with the project's scripts**, log in once per machine with `gh auth login` and `gh
auth setup-git`: `hack/lib/github.sh` takes its token from git's credential helper. To use Claude Code,
run `claude` in the project shell; that login is kept in `.dev/claude`, for this project only.

## The `dev` script

| Command | What it does |
| --- | --- |
| `./dev setup` | Downloads what is missing into `.dev/`. Safe to run again. |
| `./dev setup --lite` | The same without Kind, kubectl, Helm and Docker. The choice is remembered. |
| `./dev setup --full` | Switches back from `--lite`. |
| `./dev setup --upgrade` | Downloads the newest version of every tool again. |
| `./dev shell` | Opens the project shell, outside VS Code too. |
| `./dev run CMD` | Runs one command with the project's tools, such as `./dev run go test ./...`. |
| `./dev clean` | Deletes old Makefile tools from each checkout's `bin/`. They are in `.dev/make/bin/` now. |
| `./dev nuke` | Deletes this project's Kind clusters and all of `.dev/`, after asking. In a worktree, only that worktree's own `.dev/` or its link. |

VS Code has most of them as tasks: **Terminal → Run Task → Dev: …**.

A `--lite` setup runs every test that a change needs: `make check`, and `make test-gitea` and `make
seed-local` against a [local Gitea](docs/dev/testenv.md#local-gitea) without Kubernetes. Kind runs only
when a person asks for it, and what only a real node shows isn't tested before a release.
[Test tiers](docs/dev/testenv.md#test-tiers) has the whole list.

## On macOS

`./dev setup` needs Apple's command line tools (`xcode-select --install`) and
[Homebrew](https://brew.sh). It installs what macOS lacks and the scripts need, without sudo: bash 4 or
later, GNU make 4, the GNU versions of `sed`, `grep`, `find`, `tar`, `awk` and the like, and `flock`.
They come first on `PATH` only in the project shell and under `./dev run`, so run `make` there. Your
own shell keeps macOS's tools.

- **Doesn't run:** `make gitea-local`, and with it `make test-gitea` and `make seed-local`. The Gitea
  they download is Linux's.
- **Needs Docker Desktop or Colima:** Kind, and whatever builds a Linux image.
- **How it is tested:** each week GitHub's hosted Mac runs `./dev setup --lite` and `make check` for the
  week's changes. It has no Docker, so nobody has recorded Kind on a Mac. Have one? `hack/manual.sh run
  machine` [does it for you](docs/dev/manual-checks.md).

## What lives where

| Path | Contents |
| --- | --- |
| `.dev/tools/` | Go (newest 1.27.x) and Node.js (newest LTS) |
| `.dev/bin/` | kubebuilder, Kind, kubectl, Helm, uv, jq, fzf |
| `.dev/make/bin/` | Tools the Makefile downloads: controller-gen, golangci-lint, kustomize, setup-envtest and envtest's binaries |
| `.dev/npm/` | Claude Code and the Dev Container CLI |
| `.dev/go/`, `.dev/cache/` | Go's workspace, and the caches of modules, builds, gopls, uv and npm |
| `.dev/kube/config` | Contexts of the Kind clusters made from this folder |
| `.dev/zsh/` | oh-my-zsh, its plugins and the shell's history |
| `.dev/claude/` | Claude Code's login, settings and history for this project |
| `.dev/secrets/claude-token` | The agents' Claude token, mode 0600, for a Kind cluster of yours ([how it is used](docs/dev/devices.md#the-agents-claude-token)) |
| `.dev/gnubin/` | macOS only: `awk` as GNU awk |
| `bin/` | What `make build` writes: `bin/manager` |

`hack/dev/env.sh` points every tool at `.dev/`, and `hack/dev/zshrc` configures the shell. Both are in
git; `.dev/` is not.

## Worktrees

A git worktree needs no setup. `./dev run`, `./dev shell`, the project shell and the Makefile all find
the main checkout's `.dev/`, so tools and caches exist once per machine. Several worktrees can install
a tool at once: each installs under a lock.

Run `./dev setup` in a worktree only for VS Code, whose settings name the folder's own `.dev/`: it links
the main checkout's there. If the worktree already has a `.dev/` of its own, it says so and leaves it.
Delete that one with `./dev nuke`, which touches neither the main checkout's nor a cluster, and run
`./dev setup` again.

## When it doesn't work

- **The Go extension can't find Go.** Check that `.dev/tools/go/bin/go` exists, or run the task
  *Dev: set up environment*, then reload the window. If it still fails, set `go.alternateTools` in
  `.vscode/settings.json` to the absolute path.
- **The Kubernetes panel shows no clusters.** Run **Kubernetes: Set Kubeconfig** and choose
  `.dev/kube/config`.
- **Tasks don't start when the folder opens.** Set `"task.allowAutomaticTasks": "on"` in your user
  settings, or run *Dev: open* by hand.
- **`./dev: Permission denied`.** Run `chmod +x dev` once.
- **CI runs wait in the queue.** The owner can let the workflows run on machines of the project, and a
  run waits while those are off. On such a machine, `make gh-runner-status` says what is down and how to
  start it: usually Docker Desktop, with WSL integration on for the distro. [Self-hosted
  runners](docs/dev/devices.md#github-actions-on-self-hosted-runners) has the rest. A pull request from
  a fork never waits for them: its jobs run on GitHub's own machines, so a stranger's code never runs
  on ours.

## Removing the project

Run `./dev nuke` first if you made Kind clusters, since they live in Docker. Then delete the folder:
every tool, cache, login and the shell's history go with it, from Windows Explorer too.

What lives outside the folder belongs to your machine: Docker, the GitHub CLI, VS Code's extensions
(`~/.vscode-server`), the system packages, and on macOS the Homebrew formulae that `./dev setup`
installed (`BREW_FORMULAE` in `dev`).

## Next steps

- [From an issue to a merge](CONTRIBUTING.md): what a change goes through.
- [Project structure](docs/dev/structure.md): what each folder of the repository holds.
- [Tests](docs/dev/testenv.md): every `make` target and what it checks.
