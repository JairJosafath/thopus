# The ontology engine

`internal/ontology` reads a Problem's context, with its Units, as one graph and
answers questions about it. It is a library: no network, no storage, nothing of
thopus or Kubernetes ([../architecture.md](../architecture.md) has the rule).
Agents ask it through `thopus-agent context`, and the operator uses it to check a
plan and to say what a context lacks ([below](#in-the-operator)). It only reads:
changing a context is #808.

```sh
go run ./cmd/thopus-agent context -in FOLDER gaps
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

What was seen running is a `Sighting`, which the caller gives to `New`. The files
in `seen/` that will hold them come with #819.

## In the operator

`internal/model/context_reading.go` gives the engine the files and the Problem's
Units, with what they use of each other, and decides what its answer means:

| Answer | What the operator does |
| --- | --- |
| a mistake in a file the round writes, or that the round causes in another | refuses the plan, with the file, the line and what is allowed |
| a mistake main had already | lists it in `gaps.md` and in the file's `wrong` in `status.context`. `Error.Same` tells whether it is the same one |
| a gap | lists it in `gaps.md` and in the file's `gaps` |

`OpenTexts` is `OpenPartly` for files in memory. The slices the operator writes
(`context_slice.go`) are still by today's rule, whole files and not the engine's
**Slice**: what the graph finds besides waits for #804. No work kind may reach any of
this, and a test walks their calls (`TestWorkKindsReadNoProblemNorItsContext`).

## Changing the vocabulary

Every layer, link, kind of pin, key and check is an entry in the tables of
`schema.go`, and the rest of the package names none of them. Only `read.go` knows
what a file looks like.

The tests hold the engine to the research: the gaps its prototype found in its
own examples ([testdata/README.md](../../internal/ontology/testdata/README.md)),
and the five domains of
[../plans/ontology/five-domains.md](../plans/ontology/five-domains.md).
