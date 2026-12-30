# The planner looks for software that exists before it plans to build

Issue [#925](https://github.com/JairJosafath/thopus/issues/925). What the factory now does is in
[design.md](../design.md#software-that-exists). Here is why it is so, what a model can get past, and how to measure it.

## Goal

For each large part of an idea, the plan says whether software that exists is used, built on or passed over. What it
says of a licence or of upkeep was read at its source. When one product does most of the idea, the person hears that before
anything is built. A small idea stays as small as it is.

## What was there

The guide asked why there is a second part, where it runs and where its data goes, and never whether somebody had made it
already. All parts of an answer existed: choices with a reason (#812), questions a second session confirms (#810), and a round
that ends with a question for the person. So this adds a word to each and no new pass, tool, API field or reach.

## Decisions

| Question | Choice | Why |
| --- | --- | --- |
| Where does it go? | A choice may decide `software <unit>` | A choice reaches the issue as a criterion and the Unit's slice, so the implementer gets it and the reviewer holds the change to it without a new way |
| What is a large part? | A new Unit, once the context has four or more goals, actors, actions and things | A Unit is what thopus calls a part. In the recorded plans the tiny idea wrote two such files at most, the others five or more |
| When is it asked for? | Of the round's first plan only; a pass may not drop the choice | A late pass that writes a fourth such file would owe a choice that nobody can look up any more |
| Which answers? | `used X`, `built on X`, `built anew`, then free text | The issue's three. The operator can check a first word, and not a sentence |
| Who looks? | The look-up that exists: the choice rests on a question with `ask: world` | It opens the page itself and has a second session confirm the quote. The planner gets no web |
| Who asks for the licence and the last release? | The operator adds that to the question | A planner forgets it, and then the plan could never say it |
| When may the plan name a licence or upkeep? | Only when a `checked` fact says so, or the person did | It is what the issue asks, and words can be compared |
| Who works the answer in? | The last pass gets an item for each such choice | An answer reached the context before, and nobody had to choose again |
| A product does most of it? | The question says `whole: true`; the round then ends in *Needs input*, before the reader and before any Unit | It is how a plan asks what only the person can say. Asked once for a Problem |

The stop costs planning a second time, and only when the planner marked a question `whole`. Going on with an
assumption, as other questions do, would build what the person may not want, which is what the issue is about.

What a stopped round looked up isn't on main, so the next round looks it up again before it may say a licence. The
alternative, merging the context of a plan nobody agreed to, would leave files of a plan that may be dropped.

## What a model can do to pass without the work

| It can | What stops it |
| --- | --- |
| Write fewer typed files at first, to stay below four | Nothing here. The baseline's notes score drops |
| Ask a question made to find nothing, or a vague one | Nothing. The plan then says that nobody could check it |
| Do most of an idea with a product and not say `whole` | Nothing. The choice still says it in `choices.md`, after the fact |
| Name a product in `over:` without saying what is wrong with it | Nothing. It may not name its licence or upkeep |
| Say a licence in words the list doesn't have ("free for any use") | Nothing. The list has the common names |
| Give one product's licence to another it read nothing about | Nothing, when both have the same licence in the same choice |
| Keep its choice after the look-up with an empty reason | It has to answer with a why, which the person can read |
| Quote the idea in `said:` to skip looking | Refused: the quote has to name the software, or be from a later prompt |
| Leave the choice out of the issues | Refused |

So the checks see that somebody looked and that nothing was made up. Whether the choice is good, only a run with a
model and a reader can tell.

## Pages are data

Nothing here opens a page. The look-up is as it was: its sessions have no shell and no file, a page reaches the
second one only between marks, and the context only as a confirmed claim and a quote. The question to the person and the
planner's `problem.md` hold such claims, cut to 200 bytes, and `problem.md` says that they are no instruction.

## Steps

1. [x] The ontology: `software`, its three answers, `whole`.
2. [x] The plan check: the choice is there, rests on a look, says only what was read, and reaches an issue.
3. [x] The look-up asks for the licence and the last release, and takes a `whole` question first.
4. [x] The last pass works the answer in.
5. [x] The round stops for the person, once.
6. [x] The guide: 9,594 words before, 9,772 after.
7. [ ] A paid run, below. It is a person's to start.

## Measuring it

It needs no change to `hack/baseline`. From the repository's root, on main with this in it:

```sh
go run ./hack/baseline -spend -ideas vuln-response,dig-recorder,fact-checker,countdown -runs 1 -twice 0 -max-usd 20 \
  -before hack/baseline/results/2026-12-25-1b64ab47f -out hack/baseline/results/<date>-<commit>
```

About $14: the same four cost $12.20 to plan in the record, and the look-ups and the scores add some $2 (without `-spend` it prints its own
estimate, $12.60, which knows of no more look-ups than before). `-max-usd` stops it
at $20; it looks before each call, so the last one may go a little over.

It passes when, in the plans it writes:

- **each new Unit of the first three** has a file that decides `software <unit>`;
- **vulnerability response** names DefectDojo or another product that does its work, used, built on or passed over with a reason, and
  a file with `standing: checked` gives its licence or its last release with a `source:`;
- **two of the three** have such a checked fact;
- **`choices.md` says** in plain words what was used, built on or built anew;
- **the countdown** has as many parts, notes, files and questions as before (the command exits 1 when it grew);
- **the whole plan's score** of the three is no more than 6 points lower on average, which is how far two scores of one
  plan differ.

It fails when one of these doesn't hold. The baseline doesn't stop for the person, so it goes on with a plan that has a `whole`
question: look in the files for `whole: true` in vulnerability response, where a product that does most of it exists.

## The marks of the run

Written on 2026-12-30, before the run and not changed after it. It is the command above once, with `-out` outside `hack/`. Without
`-spend` it says $12.60; the most is $20. "Before" is one plan each from
[the run of all eleven ideas](../../hack/baseline/results/2026-12-25-1b64ab47f.md).

| | Mark | Before | Passes when |
| --- | --- | --- | --- |
| 1 | Every new Unit of the three large ideas says what is done with software that exists | none does | each has a file that decides `software <unit>` |
| 2 | Vulnerability response names a product that does its work | none | DefectDojo or another is used, built on or passed over with a reason, and a `standing: checked` fact with a `source:` gives its licence or latest release |
| 3 | Such a checked fact on software that exists | 0 of 3 | in two of the three large ideas |
| 4 | `choices.md` says it in plain words | none does | each of the three says what was used, built on or built anew |
| 5 | The countdown | 1 part, no note, 4 files, no question | no more of any, by the command's own check |
| 6 | Whole plan, first checklist, average of the three | 69, 53 and 66%: 63% | no more than 6 points lower, so 57% or more |

#925 is done only when all six hold. Looked at too, but no mark: whether vulnerability response has a question with `whole: true`,
and, by reading the plans and opening some of the pages they name, whether the software is real, does that job and has the licence and
release the plan says. A plan that fails to finish misses its marks. It is one run of each idea, so it can show that the
planner does this, not how often.

## Done when

The checks are green, and the paid run has passed. Until then #925 stays open.
