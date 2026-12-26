# Share templates: a list, trusted by tests

GitHub issue #816, part of #799. Started 2026-12-25. Follows
[template-agent.md](template-agent.md).

**Status (2026-12-26): done.** All six steps are built, the CI job ran on
pull requests and on main, and the list has one entry, the browser game. A
round that takes a listed template on a real cluster is a check for a person (#361).

## Goal

Somebody takes a stranger's template knowing that its tests ran, which commit
they ran on and what it tells agents; and hears when it is withdrawn.

## Steps

1. The format, its rules and the reading side: `internal/templatelist`.
2. The proof of an entry: `go run ./shared-templates`, on top of `hack/prove`.
3. `thopus templates`, `add` and `used`.
4. The operator holds an entry to the yes it has: `GuidesNotAccepted`.
5. The proof in CI: see "The CI job".
6. A round looks here before it drafts, and offers a proven draft back. The
   rules are in `internal/templatelist`: `For`, `ListedDraft` and `Offer`; the
   operator calls them in `internal/controller/problem_shared.go`.

## Decisions, and why

1. **The list is one file in this repository,**
   `shared-templates/list.yaml`, changed by pull request. A pull request has
   the review, the history and the CI a list needs. A registry or a second
   repository would need an account, a name and a second set of rules, and
   gives nothing more until the list is long.
2. **Which list a project reads is an annotation on its Project,**
   `factory.thopus.io/template-list`: an address, a file or `none`. Only the
   `thopus` command read it at first, so a spec field would have
   promised more than there was; the operator reads it since step 6. A field would also change the chart's copy of
   the CRD, which is the owner's.
3. **An install takes the commit that was proven, not the tag.** A tag can
   move. A moved one also fails the next proof, which compares the commit.
4. **The author writes the result, and the run checks it.** `go run
   ./shared-templates` prints the `proof` block to paste and fails when the
   list says something else. So the CI job needs no right to write, and a
   result that somebody made up doesn't pass it.
5. **A failed proof may be listed; it can't be installed.** The list then says
   `FAILED` and at which step, instead of nothing.
6. **A version is marked, never removed.** `used` can say why only while the
   entry is there. One that is gone from the list is reported too.
7. **The template says what it brings, in `catalog.yaml`.** Only catalog kinds,
   and only folders that the proof rendered: otherwise an entry could bring a
   layer that nothing proved.
8. **The yes is a digest on the entry, and the operator checks it.**
   `add` shows the guides and takes the template's name, typed at a terminal;
   no flag skips it and `thopus mcp` has no tool for it. It writes
   `factory.thopus.io/guides-accepted`. Before the operator scaffolds from
   such an entry, or updates a Standard, it computes the digest of what it
   fetched and stops when it differs. So a `ref` changed by hand can't bring
   instructions that nobody read. The catalog's own texts, which the planner
   reads, and a Standard's schedules are shown and asked for as well.
9. **What the yes is worth.** As much as the right to write the catalog. No
   agent of the factory has that right. An agent that drives a person's own
   terminal with that person's kubeconfig acts as that person, and nothing
   here can tell them apart. The user page says so.
10. **Entries without these annotations are the project's own** and work as
    before: nobody has to accept the templates that thopus ships.
11. **What a template prints is quoted.** Control characters are escaped and
    each line gets a prefix, so it can neither hide text in a terminal nor
    give CI a command.
12. **The browser game's two files are in `templates/`,** beside the folders
    they name, since an entry is one folder that holds all it brings. They
    name `godot-web` and `godot-standard` alone. A second template of this
    repository on the list needs a folder of its own.
13. **A commit is fetched without the rest of its repository.** Every entry is
    installed at a commit, and fetching one cloned the whole history: 2.1 GB
    of memory for this repository, where the operator may use 256 MiB. Now the
    host sends the commits, then the commit's folders, then the files of the
    template's folder: 30 MB. The commits come first because GitHub hands out
    a commit of somebody's fork under the original's address too; one that no
    branch or tag reaches is still refused. A host that can't send a part is
    cloned, as before.
14. **The list's own words decide what fits a part.** An entry says which types
    of app it makes (`types`, checked against its `catalog.yaml`) and the words
    a plan uses for one (`about`). `For` compares them with the part, and says
    for each other template why not. Matching names is crude, but no agent reads
    a stranger's text before a person did, nothing is fetched to find out, and
    a wrong match costs one look: a person says yes to the instructions anyway.
    A list of another language's words simply doesn't match, and a draft
    follows, as without a list.
15. **The operator looks, and a listed template is a draft that nobody wrote
    here.** It takes the same road from the proof on: the sandbox, the digest, the
    review and the person's yes are #814's. The operator fetches templates already,
    so no agent gets a new reach. It is proven again because the list's proof ran on
    another machine, with another network.
16. **A draft is offered back as a page, not as a request.** `Offer` writes the
    entry and a person's steps: read it, publish it, choose a licence, prove
    it, open the pull request. The factory sends it nowhere, because a draft
    may hold what is private to a project and only a person can judge that. A
    project whose list is `none` gets no page.
    The page is in the draft's own repository, as `proof/SHARE.md`: beside the
    record it speaks of, and outside the files that the yes was to.
17. **An agent never mends a listed template.** When its proof fails here, the
    next try starts from the plan alone. To mend it an agent would have to read
    a stranger's instructions before a person did.
18. **It is installed from its author's repository,** at the proven commit, as
    after `add`. A copy would hide a later withdrawal from `used`.

## The CI job

`.github/workflows/shared-templates.yml` proves what a change adds to the list,
on pull requests and on main, and every version once a week. A template is a
stranger's code, so the job always runs on GitHub's own runner, with
`contents: read`, no secret, no token left in the clone, no cache and no
`pull_request_target`. `hack/check-workflows.sh` refuses the job when one of
its rights, secrets or steps changes.

If a ruleset on main requires checks by name, the owner adds *Shared templates*
to it. That is a repository setting.

The first entry is the browser game of #815, proven at the commit of main that
brought its two files ([the run](../../screenshots/816-browser-game.txt)).

## Done when

- The tests of `internal/templatelist`, `shared-templates`, `cmd/thopus`,
  `internal/modelfacts` and `internal/controller` pass, an entry whose proof
  fails says so, and a whole run is kept in
  [docs/screenshots](../../screenshots/816-shared-templates.txt).
- The owner's patch is applied and an entry's proof ran in CI.
- A round that lacks a Framework looks at the list before an agent drafts, and
  an accepted draft has the page that offers it back.
