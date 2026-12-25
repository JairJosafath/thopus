# 5. The read and write interface

Marks: [read] page opened and says this; [measured] run here today; [repo] thopus's own files; [inference] mine.
Signatures below compile: Go `vet` and `tsc --strict` pass [measured]. No engine was built.

## What we should take (ranked)

1. **A version is a value.** `At(rev)` returns an immutable graph; every question is a pure method on it. Datomic's `with` is the model: a pure function from a database value plus changes to a new value.
2. **Planning is a read. Only `Apply` is a write.** Anyone may ask "what would happen if"; one holder may make it happen. So: two interfaces, `Reader` and `Steerer`, over one file contract.
3. **Writes are named actions, not field edits.** The change file records the action, its parameters, who and why. Raw `edit` exists as one built-in action, so its use is visible.
4. **`Plan` returns everything a decision needs:** exact before/after, broken rules, conflicts, what is affected, who must say yes, and a digest that an approval signs.
5. **Never merge the graph as text.** A stale change is planned again on the newest version, compared property by property, all rules rechecked, then swapped in only if the head has not moved.
6. **The file format is the real API.** Library, command line and browser are three ways to it. JSON Schema plus a version rule like Terraform's.
7. **Two questions deserve names, `why` and `breaks`;** and one deserves a budget, `slice`, which must list what it left out.
8. **Reacting = "wake me when the version changed", then diff.** No event stream, no payloads.
9. **One implementation, in Go, compiled twice:** native for the operator and the command line, WebAssembly for the browser. No second engine in TypeScript.
10. **Rules that decide are data in the repository,** never host code. Otherwise the sandbox, browser and operator disagree.

## What to avoid

- **A graph database in the core.** Kuzu shows the vendor risk; our graphs fit in memory.
- **A query language of our own, SPARQL or Cypher** in the contract. Typed query as plain JSON, plus one CEL expression for `where`.
- **Trusting checks inside an agent's sandbox.** An agent can write files without the library. The check that counts runs where the write credential is.
- **Relying on Git merge drivers or go-git merges** (evidence below).
- **CRDTs as the store.** They settle conflicts silently or keep both; we want a decision.
- **Daemons.** Beads had one, then a database server, then HTTP.

## Open questions

1. **How does a change made in the UI reach the operator?** Today the UI may write little beyond Problem prompts [repo]. The change file needs a carrier there. This is thopus's transport, not the engine's.
2. **CEL or not?** It is the biggest dependency (numbers below) and breaks today's import rule for business rules (standard library, `text/template`, YAML) [repo]; that row of `architecture.md` would have to change.
3. **One file per link?** It avoids most collisions and fits first-class edges, but 10,000 things with 4 links each means 50,000 files. Probably needs a cached snapshot. Belongs to the storage topic.
4. **Where may observed edge data live?** The interface accepts it per view and never commits it. Its store is undecided.
5. **Name and place.** `internal/engine` is already the Crew and Task loops, and Go's `internal/` can't be imported from other modules, so "others can plug in" needs a public package, e.g. `ontology/`.

## Evidence

### How others shape it

| System | What it says | What it means for us [inference] |
| --- | --- | --- |
| SQLite | "Two objects and eight methods" are the essential interface, of 225+ APIs [read](https://www.sqlite.org/cintro.html) | Ten operations is realistic; the rest goes in helpers |
| Datomic | `with` is pure and returns `db-before`, `db-after`, `tx-data`; `as-of`, `since`, `history` give past views [read](https://docs.datomic.com/clojure/index.html) | Dry run and time travel come free from values |
| controller-runtime | `Client` embeds `Reader`, `Writer`, `StatusClient` [read](https://raw.githubusercontent.com/kubernetes-sigs/controller-runtime/main/pkg/client/interfaces.go) | The Go operator's authors already know this split |
| Palantir TypeScript SDK | An object set has `where`, `union`, `intersect`, `subtract`, `pivotTo`, `aggregate` [read](https://cdn.jsdelivr.net/npm/@osdk/api@latest/build/esm/objectSet/ObjectSet.d.ts) | Typed sets, not a language |
| Palantir actions | Options are `$validateOnly` or `$returnEdits`, never both [read](https://cdn.jsdelivr.net/npm/@osdk/api@latest/build/esm/actions/Actions.d.ts) | A gap to beat: we want verdict AND exact edits before commit |
| Terraform | A saved plan is applied without a prompt [read](https://developer.hashicorp.com/terraform/cli/commands/apply); exit code 2 means "changes present" [read](https://developer.hashicorp.com/terraform/cli/commands/plan) | Plan as a file; exit codes agents can branch on |
| Terraform JSON | Minor version: ignore unknown fields. Major: reject [read](https://developer.hashicorp.com/terraform/internals/json-format) | Copy this rule word for word |
| SQLite sessions | A changeset stores original and new values, detects conflicts, and can be inverted to undo [read](https://www.sqlite.org/sessionintro.html) | Edits always carry `before`; undo is computed |
| Jena RDF Patch | A patch header can hold its id and the previous patch's id, making a log [read](https://jena.apache.org/documentation/rdf-patch/) | Changes carry an id and a base |
| RDF4J | SHACL validates at `commit()` and throws with a report [read](https://rdf4j.org/documentation/programming/shacl/) | Good report, too late: we give it at plan time |
| LSP | The server is a separate process; an open document's truth is in the tool's memory, not on disk [read](https://microsoft.github.io/language-server-protocol/overviews/lsp/overview/) | Take versioned edits, not the stateful session |

### The strongest warning: Beads

Beads is a graph for coding agents, very close to our case. In v0.20.1 the truth was a JSONL file committed to Git, with "No server, no daemon required", though the same README documents a background daemon per workspace [read](https://raw.githubusercontent.com/steveyegge/beads/v0.20.1/README.md). In 1.4.0 the truth is a Dolt database; the JSONL is "not the source of truth"; embedded mode has a single writer, several writers need a server, and there is an experimental HTTP backend [read](https://raw.githubusercontent.com/steveyegge/beads/main/README.md). Its stated reasons include cell-level merge and multi-writer support [read](https://raw.githubusercontent.com/gastownhall/beads/main/docs/architecture/index.md). DuckDB took the same road: 2.0 supports writes from several processes through a protocol that "turns DuckDB into a client-server database" [read](https://duckdb.org/docs/2.0/connect/concurrency.html).

**Lesson [inference]: concurrent writers turn a library into a server.** We escape only while there is one writer (the operator) and everyone else hands in change files. If agents must update the live graph many times a minute, this design is wrong.

### Conflicts and merging

- go-git's merge is fast-forward only [read](https://raw.githubusercontent.com/go-git/go-git/main/COMPATIBILITY.md). thopus uses it (v5.19.5) [repo], so the merge logic must be ours.
- A custom merge driver is defined in Git's config, not in the repository's attributes file [read](https://git-scm.com/docs/gitattributes). So each clone and host must be set up for it [inference]. I did not confirm what Gitea does.
- `git update-ref` changes a ref only if its current value matches the one given [read](https://git-scm.com/docs/git-update-ref). That is all the locking we need [inference]. Through a remote, the equivalent is a push that is refused if not a fast-forward.
- Palantir's default fails when two actions write the same object, even different properties, and does not detect "write skew": two actions each valid alone, wrong together [read](https://www.palantir.com/docs/foundry/action-types/consistency-guarantees). Replanning on the newest version and rechecking every rule catches that case for anything written as a rule [inference].
- Sequential IDs collided in Beads across branches; hash IDs fixed it [read](https://raw.githubusercontent.com/steveyegge/beads/v0.20.1/README.md).
- Automerge picks an arbitrary, deterministic winner for the same property, and keeps the loser readable [read](https://automerge.org/docs/reference/documents/conflicts/). Useful for live co-editing of a draft, wrong for the agreed truth [inference].

### Reacting

- Kubernetes reconciliation is level-based: it acts on the state read, not on the event [read](https://raw.githubusercontent.com/kubernetes-sigs/controller-runtime/main/pkg/reconcile/reconcile.go). A missed wake-up then costs time, not correctness.
- File watching is fragile: fsnotify is not recursive, does not work on NFS, SMB or FUSE, and loses a single file that an editor replaces [read](https://raw.githubusercontent.com/fsnotify/fsnotify/main/README.md). So `Wait` polls the head; a watcher may only shorten the delay.

### Agents: command line or MCP?

Scale (July 2026) ran 50 tasks with identical tools behind both. Latest models did about equally well; command line took more turns and 20 to 40% more time; cost went either way depending on the harness. Given both, models did not choose sensibly [read](https://labs.scale.com/blog/mcp-vs-cli). So give one, and choose on simplicity: the command line, as our agents already have files and a shell [inference]. thopus also already writes each Unit's slice to a file and clips it at 16 KiB in the prompt [repo]; that stays the main road, with commands for follow-up questions. For the budget idea: Aider ranks a dependency graph and fits the best parts into a token budget, 1k by default [read](https://aider.chat/docs/repomap.html).

### Which plug-in route is a service in disguise? [inference unless marked]

| Route | Verdict |
| --- | --- |
| Files, Go library, command line with JSON | No. This is the contract |
| WebAssembly build | No, it is the library |
| MCP over stdio | No port, but still a protocol to a separate process: its spec says the wire format works unchanged over TCP [read](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio). Fine as a thin outside wrapper; never the contract |
| Terraform-style plug-ins | Yes, mildly: Protocol Buffers and gRPC [read](https://developer.hashicorp.com/terraform/plugin/terraform-plugin-protocol). Refuse |
| LSP | Yes in shape: long-lived process owning state |
| Beads `serve`, DuckDB Quack, OPA's REST mode | Yes, openly |

### One engine for Go and TypeScript

| | For | Against |
| --- | --- | --- |
| **Go compiled to WebAssembly (choose)** | One set of answers | Size and start time |
| Two implementations plus shared tests | Small, native feel | Every rule twice. CEL needs a whole conformance suite for this [read](https://raw.githubusercontent.com/cel-expr/cel-conformance/main/README.md), and Buf's JavaScript CEL is still beta [read](https://raw.githubusercontent.com/bufbuild/cel-es/main/README.md) |
| UI server runs the command | Simplest, works on day one | A round trip per question |

Measured (Go 1.27.5, stripped, minimal programs):

| WebAssembly contents | Raw | Brotli |
| --- | --- | --- |
| JSON | 4.4 MB | 0.9 MB |
| + YAML | 5.4 MB | 1.1 MB |
| + CEL | 24.0 MB | 3.1 MB |

The CEL build took 0.4 to 0.7 s per run in Node (Node alone 0.04 s); the native one 0.012 s. OPA avoids shipping its engine: it compiles each policy to WebAssembly instead, but some built-ins such as `http.send` are then missing [read](https://www.openpolicyagent.org/docs/wasm).

So: day one, the UI loads the graph as one JSON file, draws and cross-filters it in plain TypeScript, and the UI's server runs the command for `trace`, `slice` and `plan`. Then load the WebAssembly build in a worker, on first use. Shared test cases are still written, to hold both builds and anyone else's port to one behaviour.

### Do we need a database?

| Toy graph, one YAML file per thing [measured] | 1,000 things, 4,000 links | 10,000 things, 40,000 links |
| --- | --- | --- |
| Read all YAML files | 108 ms | 866 ms |
| Read one JSON snapshot | 18 ms | 44 ms (2.6 MB) |
| Walk everything backwards | 0.4 ms | 4.5 ms |

No, at this size; a cached snapshot per version is enough. Kuzu, the obvious embedded graph database, was abandoned in October 2025, soon after a file format change [read](https://www.theregister.com/2025/10/14/kuzudb_abandoned/). Its successor Ladybug is active: npm 0.24.1 [read](https://registry.npmjs.org/@ladybugdb/core/latest), Go binding 0.17.0 of May 2026 [read](https://proxy.golang.org/github.com/!ladybug!d!b/go-ladybug/@latest). If graphs outgrow memory, it could be an index built from the files, never the truth.

## THE PROPOSAL: ten operations

**One contract, two interfaces.** `Reader` (with the `Graph` it returns) goes to everyone. `Steerer` has one method and goes only to whoever holds the repository's write credential: the operator.

```go
type Reader interface {
	At(ctx context.Context, v View) (Graph, error)                              // 1 one version, in one context
	Log(ctx context.Context, about ID, before Rev) iter.Seq2[Applied, error]    // 2 who changed this, and why
	Wait(ctx context.Context, since Rev) (Rev, error)                           // 3 returns when the version moved
}
type Graph interface { // immutable; no I/O; same question, same answer
	Rev() Rev
	Get(ids ...ID) []Item                                                       // 4
	Find(Query) (Set, error)                                                    // 5 typed query, counted, paged
	Trace(from []ID, dir Direction, depth int) ([]Path, error)                  // 6 Why | Breaks
	Slice(Scope) (Slice, error)                                                 // 7 fits a budget, lists what it omitted
	Diff(older Graph) []Edit                                                    // 8
	Plan(Change) (Plan, error)                                                  // 9 dry run
}
type Steerer interface {
	Apply(ctx context.Context, p Plan, ok []Approval) (Applied, error)          // 10
}

type Item struct { // a thing, or a link when From and To are set: edges are first-class
	ID ID; Kind, Layer string; From, To ID
	Props    Props // stated, in Git
	Observed Props // measured, given by the host for this view, never in Git
}
type View struct { Rev Rev; Given map[string]any; Observed map[ID]Props }
type Query struct { Kinds, Layers []string; Where string; Via []Hop; After string; Limit int }
type Scope struct { Around []ID; For string; Budget int } // For: a recipe, e.g. "builder"
type Path  struct { Links []ID; End ID; Holds string }    // conditions hold: yes | no | unknown
type Slice struct { Rev Rev; Items []Item; Omitted []ID; Text []byte }
type Change struct { ID string; Base Rev; By, Reason string; Do []Call }
type Call   struct { Action string; With Props }          // built-ins: "edit", "revert"
type Edit   struct { ID ID; Prop string; Before, After json.RawMessage }
type Plan struct {
	Change Change; Against Rev; Edits []Edit; Findings []Finding
	Conflicts []Edit; Needs []string; Affected []ID; Digest string
}
type Storage interface { // the one adapter: Git, a folder, memory
	Head(ctx context.Context) (Rev, error)
	Files(ctx context.Context, r Rev) (fs.FS, error)
	Swap(ctx context.Context, old Rev, files map[string][]byte, message string) (Rev, error)
}
```

```ts
interface Reader {
  at(v?: View): Promise<Graph>
  log(about?: ID, before?: Rev): AsyncIterable<Applied>
  wait(since: Rev, signal?: AbortSignal): Promise<Rev>
}
interface Graph {
  readonly rev: Rev
  get(...ids: ID[]): Item[]
  find(q: Query): Set
  trace(from: ID[], dir: 'why' | 'breaks', depth?: number): Path[]
  slice(s: Scope): Slice
  diff(older: Graph): Edit[]
  plan(c: Change): Plan
}
interface Steerer { apply(p: Plan, approvals?: Approval[]): Promise<Applied> }
```

The command line has the same ten verbs, takes and prints the same JSON; `plan` exits 0 (no change), 2 (changes), 1 (error), plus 3 for "blocked". Full files: `engine/api-bench/onto/onto.go`, `engine/api-bench/ts/onto.ts`.

**Rules behind the signatures**
- **The schema is in the graph.** Kinds, link kinds, layers, actions, rules and slice recipes are items too. No schema API; a new domain is new files.
- **`Trace` needs no guessing:** each link kind declares which way dependency and purpose run. A link whose condition can't be decided says `unknown`.
- **`Apply` plans again on the current head.** Same digest: commit. Different: refuse with the new plan. The digest covers the edits and the needed approvals, not the version, so unrelated changes don't void an approval.
- **Applying twice is safe.** The change's ID is a file in the tree (`changes/<id>.json`), so it survives squash merges; the second call returns `Again: true`.
- **Undo** is the built-in action `revert` with a change's ID: planned and approved like any other.
- **A proposal needs no operation.** It is a change file on the agent's branch.
- **Direct file edits stay possible.** `Diff` turns them into an `edit` change that goes through the same plan. Skipping this makes the gate decorative.

### Four examples

Read a slice (operator writes it for a builder; an agent runs `onto slice part/orders-api --for builder --budget 16384`):
```go
g, _ := r.At(ctx, View{Given: map[string]any{"env": "prod"}})
s, _ := g.Slice(Scope{Around: []ID{"part/orders-api"}, For: "builder", Budget: 16 << 10})
```
Ask impact (UI):
```ts
const hit = g.trace(['thing/stock'], 'breaks').filter(p => p.holds !== 'no')
```
Propose and apply (planner proposes; operator applies after a yes):
```go
p, _ := g.Plan(Change{ID: "chg-91", Base: g.Rev(), By: "agent/planner", Reason: "stock runs out mid-checkout",
	Do: []Call{{Action: "add-reservation", With: Props{"thing": raw("thing/stock"), "minutes": raw(15)}}}})
done, err := steer.Apply(ctx, p, approvals) // approvals sign p.Digest
```
React (safe to restart from the last version handled):
```go
rev, _ := r.Wait(ctx, old.Rev())
now, _ := r.At(ctx, View{Rev: rev})
reconcile(now.Diff(old))
```

### Extension points, only four
1. **Files in the graph:** kinds, layers, actions, rules, slice recipes. Covers most needs, and works the same everywhere.
2. **`Storage`:** three methods.
3. **Importers and exporters:** ordinary programs. An importer prints a change file; an exporter reads JSON. No registry.
4. **`Observed`:** the host passes live measurements in. They colour a view and never decide a plan.

### What I would refuse to add
A query language; `create/update/delete` methods; a merge method; event streams or webhooks; hooks that run inside `Apply`; plug-ins loaded in-process; login or role lists (the host says who `By` is, the graph's rules say who must agree); embeddings search; an async or batch variant of anything; a "force" flag.
