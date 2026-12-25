# Corrections after opening the sources (these win over the notes)
Ten key claims were opened. None is wrong; these need other words.
- Palantir Scenarios are in beta; merging runs a separate merge action with its own permissions.
- OntologyBench (arxiv.org/abs/2612.10226): "8.2 to 13.2 points over raw data" for human-checked, "no significant downstream gain" for built ones. It tested data questions, not building software.
- Knowledge packs (arxiv.org/abs/2602.12670): +16.6 points is an average over 18 set-ups (+4.1 to +25.7). The result that self-written packs hurt covers only three set-ups, one with a different effort level from its baseline.
- Prose .83, ontology .77, nothing .58 (arxiv.org/pdf/2604.00555): the main model, business questions. The prose was curated from the same ontology. On one of two other models the ontology beat prose significantly on one measure.
- ArchiMate 4: the reason comes from an article by the language's long-time lead at a vendor; the specification is behind a login.
- Layer-stack study (arxiv.org/pdf/2307.10674): the one direct comparison we found, 22 usable results, no overall winner; results differed per task.
- Beads moved its source of truth from a JSONL file in Git to a Dolt database. In-process by default; server mode is optional.
