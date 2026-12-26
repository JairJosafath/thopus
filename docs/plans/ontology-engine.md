# The ontology engine

Written 2026-12-25 for #801, part of #799. The rules are in
[design.md](../design.md#the-ontology-engine); this page holds the steps, what
the code said, and what each choice was chosen over.

**Status (2026-12-26): every step is built, and the plan isn't done.** The issues of
all steps are closed. What they found is in [done/ontology/](done/ontology/). #803 chose our own core, with
ideas borrowed from OpenSysML ([opensysml.md](done/ontology/opensysml.md)). #804 dropped a
part: builders get no more facts than before
([facts-for-builders.md](done/ontology/facts-for-builders.md)).

**Measured** ([the runs](../../hack/baseline/README.md)): the ten ideas went from 52% to 71% of their
checklists, on average. That is one run of each, and the mean of two for vulnerability response, the
greenhouse and the blood bank. For the first two a gain isn't shown. Wrong facts and cost have not
been measured since the last fixes (#864); before them it was 1 wrong fact in the three large plans, at $4.16 a plan.

**Still open:**

- #818 on a real phone. Nobody has tried it; the check is for a person (#361).
- The tiny idea didn't grow in the run of all ideas, but had one issue more in the run after it.
- A game with online scores gets the right route. It started from an installed template without saying why
  not from the proven one for games. #864 asks the planner for that reason, and no run has shown it yet.
- The other boxes of #799 that nobody has ticked: one idea from a sentence to small tasks in
  three rounds, and the owner who sees, follows and changes the ontology in the UI.

## Goal

From one idea to small tasks, on an understanding that is checked, that a person
can see and correct, and that never makes a small idea bigger.

**Done when** the boxes under *Done when* in #799 are ticked, and #820 shows the
ten ideas clearly above today's 37% in the notes and 54% anywhere in the plan,
with the tiny idea no larger.

## Order

```mermaid
flowchart LR
  807[#807 read] --> 808[#808 change]
  808 --> 809[#809 three passes]
  808 --> 810[#810 experts]
  809 --> 820[#820 rerun the ten ideas]
  807 --> 811[#811 diagrams]
  809 --> 812[#812 choose the build]
  811 --> 812
  812 --> 813[#813 small tasks] --> 819[#819 test results]
  812 --> 814[#814 template agent] --> 816[#816 share]
  812 --> 817[#817 cluster and AWS]
  808 --> 818[#818 explorer]
  811 --> 818
  806[#806 no image] --> 815[#815 Godot]
```

Each step is one pull request, two where the table says so. Each rewrites the
rule it replaces in `design.md`, and the page
[The ontology](../concepts/how-thopus-understands.md) once people can see it.

| Step | Builds | Done when |
| --- | --- | --- |
| #806 | A Unit's condition says that no image is built | its table case failed before |
| #807a | `internal/ontology`: load, get, find, trace, slice, compare, gaps; its row in [architecture.md](../architecture.md); the subcommand of `thopus-agent` | the six examples and the deposit example give the prototype's gaps; the cases that fooled it are tests; the five domains load without a refused link |
| #807b | The operator uses it: `core` in a plan, `gaps.md`, the slice's budget, the new keys of `status.context` | a Problem with free notes only gives the same slices, byte for byte, up to the budget's own lines |
| #808a | `plan` and `apply`; `plan/changes.yaml` | an outdated change, an unsaid removal and a rewired link each have a failing case |
| #808b | `spec.contextChanges`, its status and the UI server's action | a test shows that only the operator writes `context/` |
| #809 | The passes, the fresh reader, `Question` under `needsYou`. Each pass is the planner's cost, so the daily budget counts it | an agent that always finds something stops after pass 3 |
| #820 | The ten ideas and a tiny one, in one command that says its price first | it ran once on main before #809, and after it |
| #810 | Experts: `fact` files, opened by a second agent ([the trial](done/ontology/experts.md)) | a question without a good source comes back unknown |
| #811 | Diagrams as text, by script | the same data gives the same bytes; a broken rule is refused |
| #812 | Choices as `rule` files, `because` of facts; Kubernetes or AWS for each Unit, so an app can have both | one idea with one other fact takes another route |
| #813 | Issues cut from the graph, each naming the commit it was cut from | a fresh agent starts each without a question that blocks it |
| #814 | The template agent, the proof, `Template` under `needsYou`, the operator's `create` on catalog kinds | a draft without its proof, or with guides and no yes, never becomes an entry |
| #815 | Godot in the browser | a new game starts in a real browser |
| #816 | A list of templates with test results ([plan](done/share-templates.md)) | an entry whose proof fails says so |
| #817 | A cluster Unit calls one on AWS | no long-lived key in a Secret |
| #818 | The explorer on the Problem page | tried on a real phone |
| #819 | `seen/`, from CI | a changed link loses its "seen", and no agent can set one |

## What waits, and what happens then

#804 gave 13.3 points, under the 15 set beforehand
([facts-for-builders.md](done/ontology/facts-for-builders.md)). So #807b puts no added
facts in the slice. #813 still cuts issues, but an issue holds its scope and
criteria and no added facts. #810 is called only when the answer changes a Unit, a
route or a question. What still waits:

| Result | The steps |
| --- | --- |
| #805 breaks somewhere | what broke goes to the step that owns it. Done in #812: what parts send each other, drawings that follow a choice, asking about an account before it costs something. The rest is #814's |

#806, #815 and the first run of #820 wait for none of these.

## What the code said

The notes were held against main at d863c74.

| The note or the issue | The code |
| --- | --- |
| A slice is verbatim | The file is. The prompt isn't: the runner quotes 16 KiB (`maxSliceInPrompt`), and 4 KiB to a reviewer, verifier or scorer on `lean`. It cuts in mid-file and doesn't say what is gone. So a budget takes nothing away that an agent sees now |
| A round removes none | It removes no *file*. A rewrite may already drop links and text, and nobody is told |
| The operator checks form only | True of kinds. It also checks that links and `units` lead somewhere, over the whole context, and that no file is named like a Unit |
| A work kind never reads a Problem | It does for three things, named in `workkinds_unit_test.go`: its planner's run, its pause and its daily budget. What holds is: never its context |
| The architecture keeps CEL out of business rules | Only its table does. `depguard` doesn't refuse cel-go, which is in `go.mod` as an indirect dependency |
| One strict YAML file for each item | `ParseContextDir` refuses any file in `context/` that isn't `.md`, and skips folders in it. Markdown with front matter stays |
| There should be one writer | There is: main of `problem-<name>` is protected and only the operator pushes. The planner's bot pushes plan branches |
| The status carries the graph | The first 100 files, and 20 links of each. 300 boxes would be cut |
| A tool installs an entry | The chart's Jobs do. The operator couldn't: #814 gave its role `create` on Frameworks and Standards, for a drafted template a person said yes to |

Tried: `ParseContextFile` of main reads the typed file in `design.md` as a note,
and skips `core`, `standing`, `trigger`, `effect` and `when`.

## Reserved to the owner

The factory-self Standard protects these paths, so a builder's agent can't change
them. The steps are cut so that none has to, except where the table says so.

| Path | Instead |
| --- | --- |
| `.golangci.yml` | Nothing: #807a adds the rule for the engine's imports. The owner allowed it for this work on 2026-12-25 |
| `internal/agentrunner/` | The operator keeps the slice within the runner's own 16 KiB, so the runner stays as it is |
| `hack/agent/` | The command is a subcommand of `thopus-agent`, which the image has |
| `dist/chart/` | The UI needs no new right, as it reads and patches Problems already. **#814 needs the owner:** the operator's new right reaches the chart's copy of its role. So does any step that changes a CRD, by its generated copy |

## Chosen over

| Chosen | Over | Because |
| --- | --- | --- |
| Our own core | OpenSysML | slice, conditions, "look at it again" and refusing a wrong link are the heart of the engine, and it lacks them. It gave two wrong answers without an error, and weighs 63 MB. Look again at its 1.0 |
| The gap checks in the package | a file that each Domain brings | no Domain needs one yet, and its format would be one more promise |
| `core:` beside `kind:` | a fixed list for `kind` | `PLANNER.md` itself suggests `Actor`, so files with it exist and would suddenly be refused |
| | `type:` | front matter is open, so a planner may have written `type:` already. We found no `core:` anywhere |
| | a second folder | a link would have to say which folder it means |
| No type for a part | a `part` tied to a Unit | two accounts of what we build is what "the CRDs are the truth" forbids |
| A link known by its two ends and its word | an id that agents make up | a rewired link loses its "seen" by itself, with nothing to forget |
| #802's words, written from the file they start from | hyphens, or `done-by` from the action | one set of words in the research, the files and the engine. `as` already takes a few words |
| `about:` as a key of its own | a link called `about` | a rule can be on a link, as in four of the five domains, and an operator from before the engine refuses a link that ends on a link |
| "What breaks" stops after three steps | no limit, or stopping at a person who is only told | past the third step #802 found only people who are told. One number is easier to explain |
| Gaps never refuse | refuse until none is left | in the prototype agents invented links to pass |
| `internal/ontology` | a public package, or a repository | nobody outside imports it, and a public path is a promise. Moving it later is a rename |
| | `internal/engine` | that is the Crew and Task loops |
| Conditions as sentences | CEL now | nothing decides a condition yet. When #811 or #819 has to, a key beside `when` holds the expression, and cel-go is allowed in `internal/ontology` alone |
| Changes as text in the Problem's `spec` | typed fields | `v1beta1` would freeze a format that nobody has used yet |
| | a prompt | it costs a planner's run, and the planner may read it differently |
| | a kind of its own | one more object to own and clean up, for a list of at most 20 |
| The graph in `status.context` | a ConfigMap | the UI would need a new right in the chart, for a second copy |
| *Pass* | *round* | a Problem's round is already the planner's |

## What #807b chose

| Chosen | Over | Because |
| --- | --- | --- |
| A mistake is known by its file and its text without the line and the advice | the whole text | the names it could have been change with every file that is added, and then an old mistake would refuse a new plan |
| A file the round writes has to be right, also where main had the same mistake | refusing new mistakes only | the planner has that very file in hand, and it is the one moment to put it right |
| `gaps.md` is also written when a round starts | with the plan only | a Unit deleted by hand and a stricter release would only show a round late |
| `gaps.md` only when it has something to say | always | a small idea would get a file about nothing |
| Rules first when a slice is full, then small files | by name | #804's first half: builders kept 72 of 72 rules the plan held, and 3 of 18 it lacked or had wrong |
| The planner is told to write each deciding rule as a `core: rule` with an example that passes and one that fails | the whole vocabulary in its guide | the same finding. The other words are one command away, `thopus-agent context words` |
| The planner is told to read its issues against the rules before it finishes | a check by the operator | #804's builders picked a side when two files differed and said nothing. The operator refuses what a typed file says against itself; two sentences it can't judge |
| `gaps` and `wrong` on each file of `status.context`, and one count | a second list | the UI shows them where the file is, and `gaps.md` has them all |

## What #813 chose

| Chosen | Over | Because |
| --- | --- | --- |
| The planner writes the issues and the engine proposes the cut | the operator files what the graph gives | the graph knows what belongs together and in which order, and not how much is one sitting. In #804 a plan's own words were what builders followed |
| The operator adds the rules to an issue | the planner copies them | a copy is where a rule gets lost or changed, and 72 of 72 rules in the text were kept (#804) |
| No facts, and no answer that was looked up | everything around the task | #804 |
| `about` and `check` go together, and are optional | required | a small idea has no context to be about (#820) |
| What two parts send each other is a `rule` on their link | a file kind of its own | it has a right and a wrong example like any rule, and #812's choices are rules too |
| Unwritten, it is named in the issue as an assumption | refuse the plan | gaps never refuse; agents invented links to pass |
| An issue says which text wins, and that the builder chooses the rest and says so | leave it out | in [the trial](done/ontology/small-tasks.md) it took the last blocked issues away |
| The mark is a label, a text and a status | reopen the issue, or stop its Task | whether a change matters to work that is done is a judgement. The next planner makes it |
| Each issue keeps the commit it was last compared with | one for the Problem | an issue on a Git host that is away is caught up later, and the others aren't held up |
| A source, a date, `standing` and a new name touch nothing | any difference | a mark that is mostly noise gets ignored |

## What #819 chose

| Chosen | Over | Because |
| --- | --- | --- |
| Which links a check covers comes from the issue's `about` | a marker in the test, a coverage file, the test's name | a builder writes those, and would mark its own work. The operator took `about` from the plan before anybody built |
| A run that passed, on a commit of main | the commit's green status | an agent's Git token can write a status |
| Files in `seen/`, one a Unit, and a copy in the status | the status only | it has to be there as text (R5), for an agent with a clone too |
| | a key in the context files | one writer a file: a plan that rewrites a file would drop or forge it |
| The failed jobs run again once | count every failure, or wait for two commits | one flaky run would ask a person, and a quiet repository has no second commit for weeks |
| One question a Unit | one a link | a check fails as a whole, and twenty questions say the same |
| A merged issue that no round filed is what nobody planned | comparing the code with the plan | it is known for sure and costs no model |
| Only the last time it worked, and since when it fails | every run | Git has the history of the file, and a commit a run would bury it |
| Up to six failing links have their word at rest | a mark on every link | simple stays simple (R1) |

## What #818 chose

| Chosen | Over | Because |
| --- | --- | --- |
| The engine as a small Go program that the UI's server runs for each question | the engine as WebAssembly in the browser | the page's content security policy would have to allow `wasm-unsafe-eval`, and a phone would download megabytes |
| | the operator writing every trace in the status | a trace per box is far more than the status holds, and a change can't be tried |
| | a second engine in TypeScript | the issue rules it out: the two would differ one day |
| The page sends the context it already has | the server reading the Problem itself | the program needs no right, and what it says is about what is on the screen |
| `verb`, `affects`, `origin`, `because` and a link's own `standing` in the status | leaving them out | without them what breaks is wrong. They are optional: an older status still draws, and its links claim nothing they can't |
| A scene in three.js, ported from the prototype's `scene.js` | plain SVG with a projection of our own, which the first version had | this view is how a person understands what is being built. In SVG it was a tilted form: flat, small and in one colour. The owner saw it and rejected it, and that it saved a dependency doesn't weigh against that. three.js (MIT, no dependencies of its own) is pinned and comes in the explorer's own chunk, 164 KB compressed, only when the tab is opened; `bundle.test.mjs` holds both |
| The first version's SVG stays for a browser without WebGL | the plain graph there | it exists, is tested, and says everything the scene does |
| Names are HTML buttons that are placed like those on a map | text in the scene | they stay sharp, and work with a finger, a key and a screen reader. Where there is no room for all, the important ones show, and the others when one goes nearer |
| A camera of our own | three.js's `OrbitControls` | on a phone a drawing that takes every finger can't be scrolled past: to the side turns, two fingers zoom, up and down is the page's |
| Nothing is drawn while nothing moves, and beads run for five seconds | the prototype's endless loop | a page left open costs no battery, and what moves for longer needs a button that stops it (WCAG 2.2.2) |
| An assumed thing is hollow | only its name's dashed border | at three hundred most names have no room |
| The plain graph stays for a context of free notes | the explorer for all | notes have no layers, and nothing breaks |

## Not in this plan

Live traffic on links, full history with two clocks, a machine-decided
condition, a public Go package, and a graph for a Problem written by hand: it has
no repository, so it has no context.
