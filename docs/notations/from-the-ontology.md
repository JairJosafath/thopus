# From the ontology to a diagram

`internal/drawing/view` reads the graph of [the ontology
engine](../dev/ontology.md). Its links give the boxes and arrows. What only a
notation asks, such as the type of a column, stands in a table in the text of a
file. The engine needs no word for it, and a person can read it.

| Diagram | From the links and keys | From tables |
| --- | --- | --- |
| `context`, `containers` | who `does` what a Unit `performs`, whom an action `tells`, which Unit `uses` which | `type` of an actor; `description`, `technology` and `shape` of a Unit; what an arrow is for |
| `data` | what a Unit keeps, and the verb between two things | the fields |
| `process/NAME` | `leads to`, with `when` and `time`; `trigger`; `nature`; who does it | `question` at a choice, `message` to or from outside |
| `states/NAME` | `states`, and an `effect` such as `open > asked` | |
| `decisions/NAME` | | the decision table in a rule |
| `register` | the goals that actions on personal data serve, and whom they tell | `whose data`, `kept for`, `lawful basis`, `security`, and the controller |
| `kubernetes`, `aws` | which Unit `uses` one on the other side | what each Unit runs as |

A name is the file's own as words: `send-the-letter` is *Send the letter*. A
detail `called` gives another.

## The tables

[The deposit example](../../internal/drawing/example/deposit) has all of them.

**Details** of a file. Those of a Unit stand in a note about that Unit alone, and
those of the software as a whole in a note about no Unit. A detail that isn't
known is a gap that lists the ones that are.

```markdown
| Detail | Says |
| --- | --- |
| technology | Python and Django |
```

| About | Details |
| --- | --- |
| The whole | `called`, `description`, `law`, `controller`, `contact`, `officer`, `representative`, `joint controllers`, `processors`, `transfers` |
| A Unit | `called`, `description`, `technology`, `shape` (app, web, store or queue), `security` |
| An actor | `called`, `type` (person or system) |
| An action | `called`, `question`, `message` |
| A thing | `called`, `whose data` (or nobody), `kept for` |
| A goal | `called`, `lawful basis` |

**Arrows** between containers, in the note about a Unit. The other table is headed
`Used by`. A row without a link in the ontology is a gap too.

```markdown
| Talks to | For | How |
| --- | --- | --- |
| case-records | Reads and writes cases in | SQL |
```

**Fields** of a thing. A type that ends in `?` may be empty. A key is `primary`,
`unique`, or `to` and the name of a thing.

```markdown
| Field | Type | Key |
| --- | --- | --- |
| id | uuid | primary |
| case_id | uuid | to case |
| sent_on | date? | |
```

**A decision** in a rule. The first heading is the hit policy; an empty one stands
for the double line between inputs, outputs and note.

```markdown
| U | Answer (yes, no) | | Next step | | Note |
| --- | --- | --- | --- | --- | --- |
| | yes | | wait | | |
| | no | | ask again | | After a week. |
```

**What runs**, in a note whose `units` it is about. For AWS the headings are
`AWS group` or `AWS service`, `ID`, `Name` and `In`. Arrows are the same for both.

```markdown
| Kind | Name | Namespace |
| --- | --- | --- |
| Deployment | shop | webshop |

| From | To | For |
| --- | --- | --- |
| Service/shop | Deployment/shop | |
```

**Where a Unit runs** is a choice's to say, when there is one (`decides: [route web]`,
[design](../design.md#how-it-is-built)): it puts the Unit in the one drawing or the other, and a table
that says otherwise is the gap `route`. The table may stand in the choice itself, so
that both change together.

**From a cluster to AWS.** An arrow may end at a Unit that runs on the other side,
by the name of its file. [The price watch example](../../internal/drawing/example/prices)
has one Unit in a cluster and one on AWS. Each side's note says its half: the
call, and how the caller logs in. What either half lacks is a gap in that
diagram, and so is an arrow between Units of which none `uses` the other.

```markdown
| From | To | For |
| --- | --- | --- |
| CronJob/price-watcher | ServiceAccount/price-watcher | logs in to AWS as |
| CronJob/price-watcher | price-function | signed HTTPS |
```

When a Unit is on both sides, the notes are two ways to run the whole, as in the
deposit example, and each has to have every Unit.

## What is worked out, and what isn't

- **How many** of one go with another follows from the keys. Many to many is a
  gap until a thing stands between the two.
- **Ways out with conditions** are a choice, ways to events a wait for the first
  one, and other ways are taken all at once.
- **Ways that split and meet again** are a gap: nothing says whether the next step
  waits for all of them.
- **A task that nobody does** is a gap. An event stands with whoever it follows.
- **A state that nothing leads out of** is an end.
- **An action that leads to nothing and comes from nothing** is in no process.

The gaps of a diagram are its own: a question's `closes` can't name them, as the
engine doesn't know them.
