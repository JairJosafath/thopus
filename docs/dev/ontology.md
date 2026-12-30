# The ontology engine

`internal/ontology` reads a Problem's context, with its Units, as one graph and
answers questions about it. It is a library: no network, no storage, nothing of
thopus or Kubernetes ([../architecture.md](../architecture.md) has the rule).
Agents ask it through `thopus-agent context`, whose commands are
`internal/contextcli`. The operator checks and makes a
round's changes with it, and a person's, and says what a context lacks
([below](#in-the-operator)).

```sh
go run ./cmd/thopus-agent context -in FOLDER gaps
go run ./cmd/thopus-agent context plan     # what plan/changes.yaml and plan/context/ would do
go run ./cmd/thopus-agent context tasks    # a way to cut the work, and what no issue is about
go run ./cmd/thopus-agent context task UNIT NAME...  # what an issue about those would be told
go run ./cmd/thopus-agent context -h       # every command
go run ./cmd/thopus-agent context words    # every core, link, key and gap a file may name
```

## The files

The `.md` files directly in a folder, as in a Problem's `context/`. One that
says `core:` is typed, and every key in it is checked. Any other is a free note.

```markdown
---
kind: Step                  # any word
core: action                # goal, actor, action, thing, rule, fact, question or example
name: reserve-stock         # the file's own name
trigger: a customer opens the checkout
links:
  - {to: orders-api, as: performed by}
  - {to: stock, as: changes, effect: "free > reserved", when: "the item is in stock"}
---
Holds the items for 15 minutes, then lets them go.
```

- **A rule, fact, question or example** starts no links. Its `about:` lists the
  files, Units or links it is on, and a rule's `because:` the facts it rests on.
- **A fact** about law, medicine or money (`field`) has to say who of that
  profession looked at it: `professional: nobody yet`, until a person names one.
- **A rule that `decides`** is a choice ([../design.md](../design.md#how-it-is-built)).
  `Choices`, `Chosen` and `RestOn` in `choice.go` read them, and `Told` what the questions with
  `tells` say of the things a route rests on. `Says` is what a thing says to a choice that
  rests on it: when that stays, the choice does. What a plan may choose is
  `internal/model/choice.go`'s, where a Unit best runs `internal/model/route.go`'s, and what it has to
  show for software that exists `internal/model/software.go`'s.
- **A Unit has no file.** The caller gives the Units, and `performed by` and
  `kept by` go to them.
- **A link is named by its ends and its word,** as in `reserve-stock/changes/stock`.
  When a file has two of those, each also carries its `effect` or `verb`:
  `fire/changes/pot: dry > bisque`.
- **A note's links prove nothing** and carry no change, whatever their word.
  A typed file may link to a note with any word its core allows.

A name that isn't known is an error with its file and line, what is allowed
there and the nearest word. All errors come at once. `Open` refuses a context with
an error in it. `OpenPartly` gives the errors and a graph of the rest: a wrong link
is left out and a wrong file counts as a note, so one bad file stops nothing.

## The answers

- **Gaps** say what is missing, by a key such as `measure` or `state paid`. A gap
  closes in three ways: fill it in; ask, with a `question` about the file
  that names the key in `closes`; or say that it isn't ours. For all gaps of a
  file that is `origin: outside` with a `why` in it, and for one gap a question
  that has both and names it. An answer nobody filled in closes nothing. No open
  gap means that the shape is whole, not that the content is right.
- **Trace** tells what *may break* from what to *look at again*, with the
  condition of each way. It names a condition only when there is no way without
  one. Conditions are sentences: the reader judges them. The command stops after
  three links and says how many boxes lie beyond.
- **Slice** gives what is around a Unit, nearest first, in at most the bytes
  asked for, and opens with what it left out. The Unit's own work and data and the
  rules on them always stay; when those don't fit, the first line says so.
- **Compare** lists what differs between two versions, by name. A version is a
  hash of the content.

- **Cut** gives what one piece of work has to be told: a `Task` is a Unit and what it is
  `About`, and its `Cut` has the rules with their examples, the questions, and the parts
  whose exchange with it is written nowhere (`Unsaid`).
- **Tasks** proposes a cut of the whole graph, in an order that works, and **Uncut** lists
  what none of some tasks is about.
- **Touched** compares two versions for a list of tasks: which are touched, by what, and
  the names their files have now. What doesn't count, such as a source or a date, is in
  the table `cutting` of `schema.go`.

What was seen running is a `Sighting`, which the caller gives to `New`, or to `WithSeen`.
`seen.go` has the rest (#819): `ReadSeen` and `SeenFile` for the files in `seen/`, `Covers` for the
links that a check on a Unit's work shows, `Proved` for how one link stands, and `SeenText`.

## Changing a context

Only the operator writes a context. Everybody else says what should change, in the
form of [design.md](../design.md#changing-it), and the engine works out what
that does. It writes nothing itself.

- **`ParseProposals`** reads a list such as `plan/changes.yaml`, and says all its
  mistakes at once.
- **`Plan`** takes the files, the Units and an `Ask`: the changes, and the files
  that are new or written anew. The changes go first. Its `Outcome` has each file
  before and after, what that means, the rules it breaks, the gaps it opens and
  closes and what else it reaches. With a rule in `Broken` nothing can be made. What
  was wrong before is in `Already`, except in a file written whole.
- **`Apply`** plans once more, on the newest files, and refuses when the outcome is
  another than the one that was planned.
- **`Outcome.Carry`** is what was seen, after the change: it follows a rename and
  drops what is about a link that is gone, so a rewired link starts unseen.

- **`Outcome.Vouched`** lists what newly says that somebody looked at it: a
  `standing: checked`, a `professional`, or other words under one that was there.
  Whether somebody did is for the caller to know.

A change edits only the lines it is about, so comments and order stay. When a file
has two links with the same ends and word, `unlink` takes the key that tells
them apart (`effect` or `verb`) as well. `Stated` lists what the person said
themselves that would change: who may do that is for the caller to decide.

## In the operator

`internal/model/context_change.go` makes a round's changes and refuses what may not
be, and `context_reading.go` gives the engine the files and the Problem's Units, with
what they use of each other. What its answer means:

| Answer | What the operator does |
| --- | --- |
| a mistake in a file the round writes, or that the round causes in another | refuses the plan, with the file, the line and what is allowed |
| a mistake main had already, also in a file the round only changes in place | lists it in `gaps.md` and in the file's `wrong` in `status.context`. `Error.Same` tells whether it is the same one |
| a gap | lists it in `gaps.md` and in the file's `gaps` |

`person_change.go` holds a person's change (`spec.contextChanges`) to the same: it is
refused for a mistake it makes and not for one main had.

`issue_cut.go` turns a `Cut` into the text of an issue, and a `Touched` into its mark
([design.md](../design.md#small-tasks), #813). `internal/controller/problem_issue_cut.go`
writes the mark: each issue's `status.issues[].cut.compared` is the commit it was last
held against, so a restart or a Git host that is away loses none.

`seen.go` decides what a Unit's CI says of a commit (`LookAt`), what that has seen (`See`) and what a
change leaves of it (`CarrySeen`); `internal/controller/problem_seen.go` reads the Git host and writes `seen/`
([design.md](../design.md#what-was-seen-working), #819). A new source, such as live traffic, is a
`where` of its own beside `ci/<unit>`: only sightings of the same place replace each other.

`OpenTexts` is `OpenPartly` for files in memory. The slices the operator writes
(`context_slice.go`) are still by today's rule, whole files and not the engine's
**Slice**, as builders get no added facts (#804). No work kind may reach any of
this, and a test walks their calls (`TestWorkKindsReadNoProblemNorItsContext`).

## The passes over a round's context

`internal/model` decides them, and no agent does (#809;
[design.md](../design.md#wrong-or-missing)):

| File | Holds |
| --- | --- |
| `pass.go` | `NextPassStep`: which step comes next, or why it stops. `RoundGaps`, `QuestionsForPerson` |
| `pass_prompt.go` | What the planner is asked in the first and the last pass |
| `pass_lookup.go` | Which questions are looked up, and in which order the answers go in ; `expert.go` has which are worth it, and what counts as an answer (#810) |
| `pass_reader.go`, `reader.md` | What the fresh reader gets and is told, and how its findings are read |
| `pass_answers.go` | What the last pass answers, and what becomes of a finding nobody works in |

`internal/controller/problem_passes.go` carries them out, and
`internal/agentrunner/pass.go` is the run of one step: the reader works in an empty
folder, without the clone, and its program gets no `THOPUS_` variable.

After a change to `reader.md`, measure it again:
[hack/reader/README.md](../../hack/reader/README.md) says how, and what it costs.

## What the UI asks

`internal/explorer` turns a Problem's `status.context` back into files and asks the
engine (#818). The status has no text, so a placeholder stands where a file says something
the status leaves out. `TestTheStatusLosesNothing` holds that every trace is the one the files
themselves give: a key that a new check or trace reads has to go into the
status too (`ContextItem` in `internal/model/context_reading.go` and `ProblemContextItem`).
`status.contextSeen` holds at most 300 sightings, so with more the page never says of a link that
nobody saw it work. `vocabulary.go` gives the layers and link words of `schema.go` to a program that shows
them, so the UI has no list of its own.

## Changing the vocabulary

Every layer, link, kind of pin, key and check is an entry in the tables of
`schema.go`, and the rest of the package names none of them. Only `read.go` and
`page.go` know what a file looks like.

The tests hold the engine to the research: the gaps its prototype found in its
own examples ([testdata/README.md](../../internal/ontology/testdata/README.md)),
and the five domains of
[five-domains.md](../plans/done/ontology/five-domains.md).
