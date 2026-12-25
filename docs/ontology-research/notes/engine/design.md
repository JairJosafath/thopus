# The ontology engine: combined design, after the attack

**What it is.** A library that keeps one graph of what we understand about a problem: why, who, what happens, what exists, what we build. Agents, the factory and people read it and change it through the same ten calls. It knows nothing about thopus.

**1. Shape.** Five planes, nine node kinds at most (goal, actor, action, thing, part; pins: rule, question, example; scope). A scope is a column through all planes. Kinds, planes and checks are data, so a domain can add its own.

**2. Links.** A link has its own id. 11 verbs: 5 inside a plane, 6 across. It can carry: values, a condition ("only when"), an effect, how many, what breaks without it. Dated facts hang on it: decided by someone, or observed in a place (test, live). Presence is computed: planned, seen, missing, unexpected. A link never runs code; that is an action. v1: stable ids, conditions, and "seen" facts from CI only. Full two-clock history later.

**3. Honesty.** Domain facts and our decisions are separate. Every item has a standing: stated, assumed, checked. A gap can be filled, asked, or marked outside. Never a hole count as score.

**4. Boundary.** In: meaning, checks, trace, slice, diff, plan, apply. Out: storage, network, login, running agents, live measurements (the host passes them in).

**5. API.** Read, for everyone: At, Log, Wait, Get, Find, Trace, Slice, Diff, Plan. Write, for one holder only: Apply. Asking "what if" is a read. One Go implementation; command line for agents; WebAssembly for the UI. Applying replans on the newest version and refuses if the outcome differs.

**6. Truth.** Strict YAML in the Problem's Git repository, one file per item, links in the file they start from. Agents send typed changes, not rewritten files. CRDs stay the truth for everything the factory acts on. One writer: the operator.

**7. Factory.** Planner proposes changes. Operator checks and applies. Each part's agents get a slice. Results from CI come back as "seen" facts. A mismatch becomes a question or an issue. The explorer is the Problem's Context tab.

**8. Explorer.** One selection shared by all views: 3D stack or flat, trace, grid, holes, changes, API. Prototype in `demo/` (engine.js 150 lines, app.js, six domains).

**9. Build or adopt.** Build a small core. First a time-boxed spike with OpenSysML (Go, Apache-2.0) to see whether it makes the core unnecessary.

**10. Order.** (0) Pilot, 18 builds: today's planner against a brief of checked facts; stop builder-facing work if the gain is under 15 points. Whether typed structure beats prose needs the 72-build run; until then builders get prose made from the graph. (1) Read side: format, checks, slice, explorer. (2) Write side: plan and apply. (3) Seen facts from CI. (4) History, more domains, experts.

**Least certain.** Typed structure helping builders at all; 3D helping people; the Who plane; one writer.

## What the attack changed
Fixed in the prototype (tests in demo/test.js; old version in attack/engine.before.js):
- Changing a rule or a goal reached nothing, and a changed action missed the part performing it (14 of 43). Trace now separates "may break" from "look at it again".
- Conditions were ignored. Trace now reports them ("only when ..."). They are plain sentences, so the answer is "maybe".
- "Seen running" survived rewiring a link; now it is dropped.
- Mistyped ids and unknown operations passed silently; a plan could land on another ontology. Both refused.
- Slices could drop a part's own work, data or rules. Own work and data are kept, and the slice says when it is over budget.
- "unpaid" counted as "paid"; harming a goal counted as serving it; "Show flags changes nothing" was a false alarm (new link kind: tells).

Still open:
1. Link kinds are not settled. A shared custody calendar was refused: "both parents must agree", "must never see", an order issued by a court. Model five unlike domains before freezing the format.
2. Something seen running that nobody planned can't be recorded yet.
3. "relates" has one default direction for impact; each relation should say its own.
4. Computed things ("who has the child today") are reported as never made.
5. Conditions a machine can decide need a small language (CEL). docs/architecture.md keeps that out of business rules, so the engine package needs its own rule there.
6. thopus's settled "open context: kind is any word" ends if kinds are typed. Proposal: a typed core, any other kind still allowed as a free note.
7. A Part must map to a Unit, or there are two accounts of what we build.
8. The prototype refuses a plan when the version moved; the design wants it planned again.
9. The remaining holes in the samples are partly missing content and partly the check's own limits.
