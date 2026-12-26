# OpenSysML instead of our own core? Borrow ideas, don't adopt

A spike for #803 (part of #799), 25 December 2026, on OpenSysML v0.14.1. We
wrote the deposit example in it, asked it the prototype's questions and had an
agent change it. The files are in [opensysml/](opensysml/), the output in
[results.txt](opensysml/results.txt).

**Verdict: borrow these ideas.** It can hold our example and answers most
questions. But the parts it lacks are the ones our engine is for, and the same
query gives a wrong answer, without an error, on a release seven weeks old.

## What we tried

| Question | OpenSysML | Against the prototype |
| --- | --- | --- |
| Hold the example | Yes: 37 boxes, 117 links, 11 rules and questions, no errors | Nothing left out. Conditions and effects are plain text in both |
| Get | Yes | The same links for 37 of 37 boxes |
| Trace: what it rests on | Yes | The same for 37 of 37 |
| Trace: what breaks | Mostly | The same reach for 34 of 37. The 3 goals reach nothing: it has no "look at it again", so it can't tell that from "may break" either |
| Conditions on the way | No: a trace returns boxes, not links | The prototype gives them |
| What is missing | Mostly, as queries in a file | 19 of the 21 gaps at the start. It can't follow only "leads to", so "leads to no goal" (2) is missed |
| Slice | No | We wrote one on top, about 60 lines of Go: 11 of 13, 11 of 12 and 18 of 18 boxes the same |
| Refuse a wrong link | Only a warning, and only after we declared the layers disjoint. Its edit call accepts the link and says nothing | The prototype refuses it |
| Run a rule's examples, walk the states | **Yes** | The prototype can't |

**An agent's three changes** (add a guarantor, add an answer page, remove
Contact), made by a fresh agent from the text alone, with no checker: **3 of 3
valid**. A second agent did the same in the prototype's JSON: also 3 of 3. The
two wrote "passes the reply on to the letter writer" in opposite directions,
and neither checker can see that.

## What it costs

| | Measured |
| --- | --- |
| Size | 690,000 lines of Go without tests. A small program that uses it is 63 MB, stripped. The prototype's engine is 181 lines |
| Dependencies | 11 other modules in that program, gRPC and a WebAssembly runtime among them |
| Speed | 0.3 to 1 second to open, then 2 ms a question |
| Licence | Apache-2.0; the 11 modules are Apache, MIT or BSD. The `sysml` command embeds a layout library under LGPL-2.1 |
| Pace | 38 versions since 5 August 2026, all before 1.0 |
| Side effects | A program that uses it writes a cache in the home directory: 4 MB after one run |

**Two silent wrong answers.** Both matter more than a missing feature,
because an agent would believe them.

- On v0.12.1, seven weeks old, our gap queries say that nobody wants a goal
  that somebody wants. v0.13.0 and v0.14.1 get it right. No version reports an error.
- On all three, asking whether a link ends at the box you passed in
  (`row.target == x`) is false when it does. Another spelling works.

**If it stops:** the licence lets us keep a copy, but we couldn't maintain
that much code. The model is standard SysML and passes its strict check, so
other tools should read it (not tried). The queries use OpenSysML's own
library and would be lost.

## What to borrow, for #807

| Idea | In our engine |
| --- | --- |
| Checks are data | Gaps are rules in a file, so a domain adds its own without new code |
| Kinds have typed ends | One table says which layers a kind joins; a wrong link is an error |
| "Did you mean" | An unknown name gives the place and the nearest names |
| Each kind says which way a change travels | Written as a sentence too, since two agents read one line in opposite ways |
| Edits are all or nothing | Removing a box that is in use is refused and lists the links (#808) |
| Rules that run | A rule's right and wrong example can be numbers that a check decides |

## How sure we are

- **Measured by us:** both tables above and the two wrong answers. One example, one
  agent for each notation, three changes each: too few to compare the notations.
- **Judged:** that slice, conditions, "look at it again" and refusing wrong
  links are the heart of our engine, so adopting saves the loader and the
  simple queries and leaves the rest to us.
- **Guessed:** that our own reading side stays far smaller than this dependency.
- **Not checked:** who maintains it and how many they are, its other editors
  and clients, and approvals, which #803 says it doesn't have.

**Look again when** it reaches 1.0, or when we want to simulate a design
rather than describe it. The example converted one to one, so a later export
to SysML stays possible.

## Try it

```sh
go install github.com/Open-MBEE/OpenSysML/cmd/sysml@v0.14.1   # outside this repository
cd docs/plans/done/ontology/opensysml
sysml -validate -warnings-as-errors planes.kerml onto.sysml deposit.sysml
sysml planes.kerml onto.sysml deposit.sysml ask.sysml -run-query "Ask::Breaks x=Deposit::deposit"
sysml planes.kerml onto.sysml deposit.sysml ask.sysml -run-query Ask::WorkGaps
```

`deposit.sysml` was made by a script from the prototype's
`deposit.back.json`, on the branch `claude/practical-mendel-fvfm2i`.
