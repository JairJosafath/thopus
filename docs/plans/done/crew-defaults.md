# Plan: a Problem sets its Crews' approval rules and task budget

Issue [#736](https://github.com/JairJosafath/thopus/issues/736).

## Goal

A person says once, on the app, which changes wait for them and what a task may cost. Every part has
that, one that a later prompt adds too.

## What happened before

`ensureCrew` made a new Crew with the Problem's Agents, `parallel` and `releaseCadence`, and nothing else a
person had set on the other Crews. A later part's changes needed only the reviewer, whatever they touched, and
its Tasks had no cost limit.

## Decisions

| # | Topic | Decision | Why |
| --- | --- | --- | --- |
| D1 | Where | `Problem.spec.crewDefaults`, with `approval` and `taskBudgetUSD`, the Crew's own types and checks. | One place to set them, beside `parallel` and `releaseCadence`. A block of its own says that a Crew may differ, which those two don't allow. |
| D2 | Not on the Project | A Project gets no such field. | The issue leaves it open ("perhaps"). One level is enough to close the gap, and a second adds a question of which wins to a safety rule. It can be added later. |
| D3 | Existing Crews | A change on the Problem reaches them too, except where a Crew has its own value. | A rule set on the app that held only for parts made afterwards would be the same trap the other way round. |
| D4 | What is a Crew's own | A value that is set and that the Problem did not write last. The Problem records what it wrote in an annotation on the Crew: a key of the rules, and the budget. Each field is judged by itself. | Without a record, the app's old value on a Crew looks like a person's. The key has a bounded size; 16 rules in full could pass an annotation's limit. |
| D5 | Unset on a Crew | Means the app's, also when a person cleared it. | A missing rule must never be the weaker one by accident. Who wants no rules on one Crew says so: `require: Reviewer`. |
| D6 | A value set by hand is no longer recorded | It stays the Crew's, also when the app later gets the same value and then a looser one. | Else rules a person set on every Crew, as the docs asked until now, could be loosened from the app. |
| D7 | A broken record | Counts as none, so what the Crew has is its own. | It never takes a rule away. |
| D8 | The write | The defaults go in one patch with `parallel` and `releaseCadence`, under an optimistic lock. | A person who edits the rules at that moment must not be written over from an older read. |
| D9 | Paths | Stay as on a Crew: from the repository's root. The docs write app rules with a leading `*` (`*migrations/*`). | It matches in every part's folder and in a repository of its own. Rewriting a person's paths per part would hide what the rule says. |
| D10 | The UI | No control for it. The Crew's page shows the rules it has, the app's included. | The UI server writes only the fields it lists, and approval rules aren't among them for a Crew either. |

An upgrade changes nothing: without `crewDefaults` neither field is written. When a person first sets it, Crews
with no rules get the app's, and Crews with rules keep them; `approval: null` on such a Crew hands it over.

## Steps

1. The API: `ProblemCrewDefaults`, the annotation, and the generated CRDs. `test/compat` passes.
2. The rule: `model.NextCrewDefaults`, with table tests.
3. The controller: `setCrewDefaults`, called by `ensureCrew` and `syncParallel`, with envtest specs, one for each
   refused value too.
4. The docs: design, approvals, configuration, cost and the first app; the drawing `crew-defaults`.

## Done when

`TestNextCrewDefaults` and the specs of *Problem crew defaults* pass, and `make check` does. Their output:
[736-crew-defaults.txt](../../screenshots/736-crew-defaults.txt).
