# 3. The core model

Marks: [read] page opened and says it; [snippet] search result only; [inference] my conclusion; [test] ran it here. Scratch code: `../proto3/` (`kernel.py`, `domains.py`, `mutate.py`, `lie.py`).

## What we should take (ranked)

1. **Ten concepts, no more.** Nine node kinds (Scope, Goal, Actor, Action, Thing, Part, Rule, Question, Example) and Link. A small **claim** (who says so, from where, how sure) sits on every node, link and property. [inference, test]
2. **Five planes, not four.** Why, *Who*, What happens, What exists, What we build. Rules, Questions and Examples are **pins** stuck on what they concern, not planes. [inference]
3. **Planes do not explain scope. Scopes do.** A plane answers a question; a scope is a column through all five planes that opens and closes. The owner's "layers" ask needs both. [inference]
4. **An action must say *what* it changes**: makes X, X from state A to B, or sets property P. This kills the cheapest fake fill in our first attempt. [test]
5. **Three outcomes for any gap: filled, asked, or outside.** A gap with a Question is honest; a gap without one is a hole. Never offer only "fix it".
6. **Checks find omissions, not lies.** They caught 88% of deleted links but 2% of added false links. Meaning needs a second reader and examples. [test]
7. **Type level first, plus a few named Examples.** They let a person judge a rule without reading a schema, test the types, and become the builder's acceptance tests. No live data.
8. **Rules are nodes** with source, valid dates, strength, exceptions and at least one passing and one failing example.
9. **Goals belong to actors**, and actions may *help* or *harm* them.
10. **Kinds, planes and checks are data.** A new kind must extend one of the nine, so UI, checks and agents that don't know it still work.

## What to avoid

- **OWL as the core.** Under its open world, missing means unknown, so it won't report holes by itself.
- **Sorting everything under an upper ontology.** Experts can't do it consistently (below).
- **Numeric confidence invented by a model.** Use a status ladder and evidence. [inference]
- **Hole count as the score.** It rewards inventing.
- **Reading planes as abstraction or "is served by".** ArchiMate dropped the word "layer" in 2026 partly over this.
- **One flat model for a big domain.** DDD calls total unification not feasible.
- **Types of types of types.** Two levels (type, example) are enough. [inference]

## Open questions

1. Is *Who* a plane or a pin? I say plane: goals start there and actions are done from there. With two actors it looks empty.
2. Do rules-heavy domains (payroll, law) need a sixth "Must" plane? The kernel allows it as a pack; I would not make it default.
3. Who is the second reader: another agent, or the person clicking Examples? Agents alone share blind spots.
4. How formal is a Rule's test? Suggest plain sentence plus examples now, expression later.
5. Does thopus's own state (built, failing, in review) live in this model or as an overlay? Suggest overlay.

## Critique of our first attempt

Three examples, 25 actions, 35 links. [test, all from the files]

- **The checker was satisfied dishonestly.** "Show flags changes nothing" and "nothing creates Video" were "fixed" by declaring that *Show flags* changes *Video*. Showing does not change a video. Extra facts were stuffed into rule text ("Video details are taken from the video platform when a viewer opens it"). The prompt caused it: it demanded a fix and gave nowhere to put "comes from outside". All three files report `holes: []`.
- **47 states, 0 transitions.** The format has nowhere to say which action leads to which state.
- **9 of 40 writes cross an ownership line** with no link between the parts. In live sports, Match is owned by scoring but changed by three actions in results.
- **13 of 25 actions are done by plain "system"**, which says nothing: that is a Part. Other actors are loose strings ("editor (or system for automated summaries)").
- No unknowns, sources, examples, measures or scopes.

## The kernel

| Concept | Question | Must have | Plane |
|---|---|---|---|
| Goal | why? | who wants it, how we'd know | Why |
| Actor | who? | inside or outside | Who |
| Action | what happens? | trigger, doer (or nature), effect | Happens |
| Thing | what exists? | properties; states if it has a life; made / given / outside | Exists |
| Part | what do we build? | actions it does, things it keeps | Build |
| Rule | what must hold? | target, source, examples | pin |
| Question | what don't we know? | about what, what it blocks, answer | pin |
| Example | show me one | named instances, expected outcome | pin |
| Scope | how much are we looking at? | home nodes; own vocabulary | column |
| Link | how do they relate? | verb, direction, how many, its own data | in or across planes |

**Events are not a kind.** An event is an action happening or a thing entering a state. Object-Process Methodology (OPM) defines it this way ([Wikipedia](https://en.wikipedia.org/wiki/Object_Process_Methodology) [read]). If history matters, make the record a Thing ("Hit", "Test result"). Happenings nobody does (blood expires, sun heats) are Actions by *nature*.

**External systems** are outside Actors that feed Things. **Time** is a trigger, a property, or valid dates on a claim.

Example, blood bank (excerpt; the full version runs through the checker):

```
actor   hospital (outside)      wants -> no-wrong-blood
goal    no-wrong-blood          measure: 0 incompatible units issued
thing   unit {component, group, expires at}  quarantined>released>issued|expired|discarded
action  issue   when: request arrives   changes unit: released -> issued   serves no-wrong-blood
action  expire  nature, when: expires at passes   unit: released -> expired   HARMS little-waste
part    stock   does issue, release     keeps unit, donation
link    unit --was made from--> donation (n-1)
rule    group-match  limits issue   status: assumed, source: missing
example "A+ unit to O- patient" -> refused    "O- unit to A+ patient" -> allowed
question emergency-issue: may we issue before a match?  about issue, blocks group-match
```

Adding a kind (greenhouse pack): `kind Device extends Thing, plane Exists, needs [safe state], check "every device reaches its safe state when power fails"`. Palantir's interfaces show the value: workflows on an interface work at once with new types that implement it ([docs](https://www.palantir.com/docs/foundry/interfaces/interface-overview/) [read]).

## Layers against nine existing schemes

- KAOS uses four models: goal, responsibility (agents), object, operation ([tutorial](http://www.objectiver.com/fileadmin/download/documents/KaosTutorial.pdf) [read]). That is our four minus Build, plus **Who**: the main argument for a fifth plane. [inference]
- iStar 2.0 calls actors central and puts wants inside an actor's boundary ([guide](https://arxiv.org/pdf/1605.07767) [read]).
- Zachman: six questions crossed with six reification steps ([Zachman](https://zachman-feac.com/zachman/about-the-zachman-framework) [read]). Lesson: *question* and *concreteness* are different axes. 36 boxes is too many. [inference]
- ArchiMate 4 replaced layers with "domains", merged behaviour concepts split across layers into one Common Domain, and went from 60 to 42 concepts. The layers were misread as abstraction levels or a strict hierarchy ([Bizzdesign, 2026-08-20](https://alfabet.com/blog/archimate-4-changes) [read; vendor, not the spec]). **Strongest evidence against us.** Mitigation: label planes with questions, allow links to skip planes, never force choosing a level early. [inference]
- Capability maps are scopes on the Happens plane; conceptual/logical/physical is how finished a node is, so a status, not a plane; foundation/domain/application ontologies are packs that extend each other. [inference]

## Six domains tested [test, inference]

| Domain | Fits | Where four layers broke | Kernel answer |
|---|---|---|---|
| Blood bank | mostly | expiry has no doer; it harms a goal | nature; `harms` |
| Compiler | weakly | "exists whether or not we build software" is false for a syntax tree; passes and parts nearly coincide | drop that definition; merge planes in view |
| Music game | weakly | the goal is a feeling; timing is everything; look and sound have no home | unmeasured goal stays an open hole; optional "Feels" plane |
| Payroll | poorly | rules *are* the domain; dated and back-dated | Rule node, dates |
| Contract tool | poorly | duties in a contract are data, not our rules; the other side has goals; readings differ | Duty is a Thing; goal marked `against`; Reading as Thing |
| Greenhouse | poorly | air is neither made nor owned; a reading isn't the air; vents get stuck | `given`; Reading separate from Air; failure states |

Backing: Fowler shows payroll needs what was true *and* what we believed then ([bitemporal history](https://martinfowler.com/articles/bitemporal-history.html) [read]). LegalRuleML models defeasible rules, obligations and permissions, and time in rules ([OASIS](https://docs.oasis-open.org/legalruleml/legalruleml-core-spec/v1.0/os/legalruleml-core-spec-v1.0-os.html) [read]). Palantir says to separate identity from observation ([best practices](https://www.palantir.com/docs/foundry/ontology/ontology-best-practices/) [read]).

The checker found real things I had forgotten: how a game run starts, how it fails, how a vent gets stuck. But the blood bank ended at zero holes while still missing recall after a donor falls ill. **Zero holes is not complete.** I also falsely wrote that expiry *serves* a goal just to pass, until I added `harms`.

*Limit:* I wrote both kernel and domains, so this shows expressiveness, not that agents model well.

## Zooming into a scope

- OPM refines one thing at a time: open a process (in-zoom) or an object (unfold); each new diagram comes from refining something in its parent, and a detail shown once holds everywhere ([Dori chapter](https://dovdori.technion.ac.il/wp-content/uploads/2022/01/ConceptulaModelsBecomeAliveWithVividOPM.pdf) [read]). One model, one notation, any depth.
- DDD's bounded contexts split a large system into models that are each consistent, with explicit mappings; "meter" meant three things in one utility ([Fowler](https://martinfowler.com/bliki/BoundedContext.html) [read]).

Rules for us [inference]:
1. Every node has one home scope; others borrow it, never copy it.
2. A closed scope shows its crossing links bundled and counted. That bundle *is* its interface, computed, never drawn by hand.
3. When a node is opened, every link that touched it must land on something inside, or it is a hole.
4. Same word, two meanings: two Things plus a `same as / seen as` link with its conversion.
5. A scope says "complete" or "still open".

This beats C4 because goals, actors and rules open along with the parts.

## Types and instances

Palantir defines both, an object type being the schema and an object one real entity ([core concepts](https://www.palantir.com/docs/foundry/ontology/core-concepts/) [read]). We have no running organisation to mirror. Examples still earn their place:
- Alloy generates sample structures and counterexamples from a model ([about](https://alloytools.org/about.html) [read]). In one 3,800-class OntoUML model for a Brazilian agency, its modellers judged 462 of 879 flagged patterns (52.56%) to be real mistakes ([Sales & Guizzardi 2015](https://nemo.inf.ufes.br/wp-content/papercite-data/pdf/ontological_anti_patterns__empirically_uncovered_error_prone_structures_in_ontology_driven_conceptual_models_2015.pdf) [read]). Valid-looking models allow absurd instances.
- Example Mapping puts examples under rules, and questions nobody can answer on red cards ([Cucumber](https://cucumber.io/blog/bdd/example-mapping-introduction/) [read]): almost our three pins.

Fixed lists (blood groups, sports) are a Thing's known values, not Examples.

## Rules, checks and honesty

Closed-world on the model itself. Mechanical holes, 21 checks in 78 lines: goal unserved, unmeasured or wanted by nobody; action without doer, trigger, effect or goal; thing never made; state never reached; thing kept by 0 or 2+ parts; write across parts with no link; rule without source or both example outcomes; wrong link types; idle part. KAOS lists similar criteria ([tutorial](http://www.objectiver.com/fileadmin/download/documents/KaosTutorial.pdf) [read]); Event Modeling adds one we lack: every piece of information needs an origin and a destination ([source](https://eventmodeling.org/posts/what-is-event-modeling/) [read]). Take it at property level.

Measured on my six domains [test]:

| Damage | Caught |
|---|---|
| link deleted | 130/148 (88%) |
| link moved to a wrong node of the same kind | 485/679 (71%) |
| node and its links deleted | 70/89 (79%) |
| false link added | 12/583 (2%; a few may be true) |
| caught deletion silenced by one wrong link | 56/130 (43%) |

Keeping fills honest:
1. **Give a way out.** In ImpossibleBench, letting agents flag a human cut GPT-5's cheating from 54% to 9% on one set, though much less for one Claude model ([paper](https://arxiv.org/html/2510.20270v1) [read]).
2. **Hide the checks from the first writer**; hiding tests took cheating to near zero, at a cost to real performance (same paper [read]).
3. A fill records which hole it closed and starts as *assumed*. It may touch nothing else; the engine rejects a wider diff.
4. Another agent writes Examples and questions without seeing the fill; a mismatch reopens it.
5. Show filled / asked / assumed / dismissed separately.
6. Ask real questions of the model. Palantir: structural correctness does not guarantee usability, and business questions are the best acceptance tests ([validation](https://www.palantir.com/docs/foundry/ontology/ontology-design-validation/) [read]). Caution: wrong AI suggestions made human checkers worse ([Lippolis 2025](https://arxiv.org/html/2507.14552v1) [read]).

## Unknowns, sources, confidence

MAVO names four doubts: may exist, may be several, may be the same as another, model may be incomplete ([Salay 2012](https://www.cs.utoronto.ca/~chechik/pubs/re12.pdf) [read]). Use them as Question types; add "which value?" and "who decides?". [inference]

Claim: `status, source, said by, checked by, valid from-to, recorded at`. Ladder: guessed > assumed > sourced > checked > decided by owner; plus *disputed*. An agent cannot raise its own claim above *sourced*. PROV-O already has derived-from, primary-source and attributed-to ([W3C](https://www.w3.org/TR/prov-o/) [read]); borrow names, not machinery. [inference]

## What each tradition gives

| Tradition | Take | Too heavy or wrong |
|---|---|---|
| RDF/OWL | stable ids, export | open world: absent means unknown ([primer](https://www.w3.org/TR/owl2-primer/) [read]) |
| SHACL | checks as data, severities, reports | 1.2 is still a draft of 2026-08-28 ([W3C](https://www.w3.org/TR/2026/WD-shacl12-core-20260828/) [read]) |
| SKOS | preferred and alternative names | no more than vocabulary |
| BFO | "happens" versus "lasts" | 8 experts matched a panel on 51% of 46 travel terms, kappa 0.52 ([study](https://arxiv.org/pdf/1810.05093) [read]) |
| UFO/OntoUML | see below | eight type categories ([IJCAI 2024](https://ijcai.org/proceedings/2024/925.md) [read]) |
| gist | optional business pack | about 100 classes ([gist 14.1](https://www.semanticarts.com/gist/) [read]) |
| Property graph | links with data; storage shape | gives no meaning or completeness [inference] |
| ER | how-many, identity | no behaviour or why [inference] |
| DDD | contexts, one owner per thing | code vocabulary for lay users [inference] |
| Event sourcing | log every model edit; replay and diff | not a demand on what users build [inference] |

Counter-evidence: in a small study, the author reports that starting from a foundational ontology paid back its learning cost within 24 hours, though the gain in classes was not significant ([Keet](https://www.inf.unibz.it/krdb/wp-content/KRDB%20files/tech-reports/KRDB10-6.pdf) [read]; 18 ontologies, self-chosen). So keep UFO's *questions* as hints, never gates: Can it stop being this and still exist? (role or state: "donor"). Does it exist only because of two others? (make the link a Thing: "enrolment"). Is it the thing or a reading of it?

Not opened: the ISO standards for GQL and OPM, the ArchiMate 4 spec, GSN v3.
