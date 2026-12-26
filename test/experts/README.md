# A trial of the experts

Does looking a question up give the right answer, and "unknown" when nobody
has one? This command tries it on a real model and the real web (#810). No
check and no CI runs it; `make test` holds only its questions and its judging.

```sh
go run ./test/experts                                    # opens the pages, calls no model
go run ./test/experts -spend -out test/experts/results/<date>-<model>.json
```

It uses the Claude Code login the machine has and reads no credential itself.
It is no sandbox, so Claude Code keeps its permission checks (`--permission-mode
auto`). It starts nothing more once `-max-usd` (3) is spent.

Each set was committed before a model ran on it. [questions.json](questions.json)
(`-set 1`) showed what the rules got wrong. [questions2.json](questions2.json)
(`-set 2`) was written after that was put right, and [questions3.json](questions3.json) (`-set 3`)
after what set 2 showed was. A set says most the first time it is tried:

- **Questions** go through both sessions. `states` and `says` are what a right
  answer has. Two of them have no good source, and one has authorities that differ.
- **Readings** go only to the second session: a fact and its page, and whether
  a careful reader confirms it. Every quote is on its page, so only the
  reading can tell the wrong ones.

| Result | Is |
| --- | --- |
| right | As the set says |
| missed | "Unknown" where there was an answer, or a right fact refused. It costs a person a question |
| wrong | A wrong answer, a guess, or a wrong fact confirmed. It would be built |

What came of it is in [the plan](../../docs/plans/done/ontology/experts.md).
