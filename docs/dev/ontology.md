# The ontology engine

`internal/ontology` reads an ontology from files and answers questions about
it. It is a library: no network, no storage, nothing of thopus or Kubernetes
([../architecture.md](../architecture.md) has the rule). `cmd/onto` gives an
agent the same calls as text. Nothing of thopus uses it yet, and it only reads:
changing an ontology is #808.

```sh
go run ./cmd/onto -in internal/ontology/testdata/examples/blood-bank.json gaps
go run ./cmd/onto -h       # every command
go run ./cmd/onto words    # every plane, kind, field and gap a file may name
```

## The files

An ontology is a YAML or JSON file, or a folder of them. Each file may hold any
of these, and how they are spread over files makes no difference:

```yaml
title: Shop
idea: Sell bread at the door.
scopes: [{id: s, name: Selling}]
nodes:                          # boxes, each on one plane
  - {id: sell, plane: happens, name: Sell a loaf, trigger: someone pays, scope: s}
  - {id: loaf, plane: exists, name: Loaf, states: [baked, paid]}
links:
  - {id: l4, kind: changes, from: sell, to: loaf, effect: baked > paid, when: the till is open}
pins:                           # rules, questions, and what comes from outside
  - {id: r, kind: rule, about: [sell], text: No bread on credit, ok: paid in cash, no: pays tomorrow}
facts:                          # what was seen, where and when
  - {about: l4, where: test, at: 2026-12-25, seen: confirmed}
```

The file is strict. A name that isn't known is an error with its line, what is
allowed there and the nearest word, and all errors come at once. An item that
gives no `standing` is `assumed`.

## The answers

- **Gaps** say what is missing, by a key such as `measure` or `state paid`. A gap
  is closed in three ways: fill it in; ask, with a `question` pin about the
  item that names the key in `closes`; or say where it comes from, with an
  `outside` pin that does. With `origin: outside` a box says that of all its
  own gaps. A question that asks something else closes nothing, and neither does an answer
  nobody filled in. No open gap means that the shape is whole, not that the
  ontology is right.
- **Trace** tells what *may break* from what to *look at again*, and gives the
  condition of each way. It names a condition only when there is no way without
  one. Conditions are sentences: the reader judges them.
- **Slice** gives what is around a box, nearest first, in at most the bytes
  asked for, and names what it left out. The box's own work and data and the
  rules on them always stay; when those don't fit, the first line says so.
- **Compare** lists what differs between two versions, by id. A version is a
  hash of the content.

## Changing the vocabulary

Every layer, kind of link, kind of pin, field and check is an entry in the
tables of `schema.go`; the rest of the package names none of them. What a file
looks like is known only to `read.go`.

The tests hold the engine to the gaps the research's prototype found in its own
examples ([testdata/README.md](../../internal/ontology/testdata/README.md)).
