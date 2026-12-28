# Contributing: from an issue to a merge

You want to fix or add something in thopus itself. This page takes you from an issue to a merged pull
request. People and agents follow the same rules, and everyone follows the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Ask for something or report a problem

[Open an issue](https://github.com/JairJosafath/thopus/issues/new/choose) with the form that fits: a
report from your install, a bug, a feature or a template. A question goes in the first of these; [Get
help](docs/help/support.md) says what to send with it. Say what you want and why. How to build it is
our job, and you are asked again only when what you want is unclear.

A vulnerability never goes into an issue: [SECURITY.md](SECURITY.md) says how to report one.

## What you need

- Linux, WSL or macOS with [Homebrew](https://brew.sh), and git. No Docker and no cluster.
- An issue, so that the design is agreed before you write code. A typo or a broken link needs none.

A bug you can reproduce, a page of these docs that is wrong, or a missing check in a template makes a
good first change. The label `status/ready` means that an issue is decided; `status/proposed` means
that it isn't yet, so ask there before you build it.

## Change something

1. **Fork, clone and set up.** This downloads Go, Node and the other tools into `.dev/`, inside the
   checkout ([Development environment](docs/dev/development.md)):

   ```sh
   ./dev setup --lite
   ```

2. **Read the rules** in [AGENTS.md](AGENTS.md). They are short and hold for people too: which files
   are generated, which package may import what, and that [docs/design.md](docs/design.md) is the
   spec. [Project structure](docs/dev/structure.md) says where code goes, and [API types, controllers
   and logging](docs/dev/api-and-controllers.md) how to change a kind or a reconciler.
   - A change in behaviour changes the design in the same pull request.
   - Work that spans more than one package starts with a short plan in `docs/plans/`.
3. **Branch** from an up-to-date main as `<type>/<N>-<slug>`, such as `fix/123-crew-stalls`.
4. **Commit** as [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), with the
   issue: `fix(#123): a Crew with no reviewer says so`. The types are `feat`, `fix`, `docs`, `test`,
   `chore`, `style` and `refactor`. A `feat` makes the next release a minor one, a `fix` a patch.
   `git commit -s` adds your [sign-off](#license).
5. **Check it** before you push:

   ```sh
   ./dev run make check
   ```

   It runs only the steps that your change can have broken, and ends by saying what ran, what was
   skipped and why. This is the end of a real run on a change to the docs and
   their site. It was asked for every step but `test-hack`, and is cut here to four of them:

   ```console
   make check: passed. 278 files changed since origin/main (db2a8f24a922); [...]
     lint                skipped  gta finds no Go package the change affects, and no linter configuration changed
     doc-links           ran      2s; CONTRIBUTING.md changed, and 13 more of its inputs
     ui-test             skipped  none of its inputs changed: ui/ and the CRDs
     test                ran      37s; 2 of 55 packages, those the change since origin/main [...]
   ```

   For a change to the docs, also run `./dev run go -C docs/site run . check`: it finds a broken link
   and a page that [the menu](docs/site/README.md) lacks. [Writing
   style](docs/dev/writing.md) has the rules for the text.
6. **Open one small pull request to main per issue.** The template asks for `Closes #N`, what
   changed, the end of `make check`'s output and what you didn't test. A failed check or a skipped
   step goes in there too. A picture goes in its text and not in the repository
   ([Evidence](docs/dev/evidence.md)).

## What happens to a pull request

- **Checks run:** those in [.github/required-checks](.github/required-checks), each partial against
  main. Only a release runs everything. A maintainer has to let the first run from a fork start.
- **The owner reviews it.** We aim for a first answer within 5 business days: approved, changes asked
  for, or declined, each with the reason. A change to what agents can reach and change, which
  [CODEOWNERS](.github/CODEOWNERS) lists path by path, takes longer.
- **It merges** with a merge commit once the checks pass and it is approved. A fix ships as a patch
  release soon after ([Releases](docs/dev/releases.md)).
- **Its branch is deleted.** [Branch hygiene](.github/workflows/branch-hygiene.yml) says in its first
  lines which branches stay, and its log has the command that brings one back.

## Tests and warnings

- New behaviour comes with tests. A fixed bug comes with the test that would have caught it, naming the
  issue (`#123`). Test each rule at the lowest tier that can see it ([Tests](docs/dev/testenv.md)).
- `make check` fails on a warning, so fix the warning instead of silencing it. A `//nolint` says why on
  the same line.
- Nobody is asked for a cluster. `make e2e` is a maintainer's tool.
- [docs/dev/openssf.md](docs/dev/openssf.md) checks the project against the OpenSSF Best Practices passing
  criteria.

## Agents

An agent that works an issue, in the factory's own Crew or in a session a person starts, follows this
page and [AGENTS.md](AGENTS.md). Its commits say in a trailer which agent wrote them. It never merges
its own work on its own word, never touches a cluster, and never changes the paths that CODEOWNERS
marks as the fence.

## License

thopus is under the [Apache License 2.0](LICENSE), and what you contribute comes in under the same
license, as its section 5 says. There is no contributor agreement. Your sign-off says that you have
the right to contribute the change, by the
[Developer Certificate of Origin](https://developercertificate.org/).

Every new Go file starts with the header in `hack/boilerplate.go.txt`, with the year for `YEAR`; `make
check` fails without it. The files under `templates/` become other people's apps and carry the license
their Project chooses.

## Next steps

- [Development environment](docs/dev/development.md): the `./dev` commands, worktrees and what lives where.
- [Tests](docs/dev/testenv.md): which tier sees which mistake, and how to run one.
- [Governance](GOVERNANCE.md): who decides what.
- [How the design grew](docs/dev/design-history.md): thopus began as C4 Factory. Most issue numbers in
  docs from before November 2026 belong to that project's private archive, so they are not links.
