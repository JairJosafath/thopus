# Choose what merges without you

Out of the box a Crew merges every change that its checks and its reviewer
pass. On a repository that matters you may not want that on the first day. With
`approval` rules the Crew merges what you are sure of and holds the rest for
you.

You need a Crew, such as `orders-cli` of [Your first app](first-app.md). The
commands name it and its project, `webshop`.

## Add the rules

Put
[`approval`](../../config/crd/bases/factory.thopus.io_crews.yaml#spec-approval)
in the Crew's spec and apply it. This Crew merges documentation by itself and
holds everything else for you:

```bash
kubectl -n webshop apply -f - <<'EOF'
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-cli
spec:
  unitRef: {name: orders-cli}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  approval:
    - paths: ["docs/", "*.md"]
      require: None              # documentation merges once CI passes
    - require: Person            # everything else waits for you
EOF
```

Applying this removes what an earlier `kubectl apply` set and this file leaves
out, such as `schedules` from a file: keep both in one file. Schedules that you
added with `kubectl patch` stay.

## What a rule says

Each rule says what it `require`s: `Person` (you approve the pull request),
`Reviewer` (the reviewer Agent's approval merges it, which is what happens
without rules) or `None` (CI alone; no reviewer runs). And it says what it is
for:

- `paths`: a file, a folder ending in `/`, or a pattern with `*` (`*.md`).
  Paths start at the root of the repository. When the Unit is a folder of a
  shared one, which is the default for a planned Problem, put its folder first:
  `orders-api/migrations/`.
- `labels`: the issue has one of these labels.
- `changedLinesOver`: the pull request adds and deletes more lines than this.

**Each changed file takes the first rule that matches it, and the change
needs the strictest of what its files need.** With the rules above, a pull
request that changes `docs/usage.md` merges on CI; one that changes
`docs/usage.md` and `main.go` waits for you, because `main.go` falls to the
second rule. A rule can only loosen the files it names, so you can't let
something through by accident.

## Answer a change that waits

A change that waits for you has passed CI and the reviewer (and the
verifier, when the Crew has one); their approvals are on the pull request.
You find it under *Decisions* in the UI, and in the Task:

```console
$ kubectl -n webshop get task orders-cli-7 -o jsonpath='{.status.approval.reason}'
approval rule 2 (every change) asks for a person
```

On the Git host, **approve** the pull request and the Crew merges it;
**request changes** and the implementer gets another round with your words;
close it and the Task ends. With a Chat ([Matrix](../guides/matrix.md) or
[Slack](../chat-slack.md)), the change has a thread in its `reviews` room: say
`approve` there, or `changes: <what to change>`. While it waits it holds nothing
up: the Crew goes on with the next issue.

## Widen as you gain trust

A common second step is the other way round: the Crew merges by itself except
where it hurts:

```yaml
  approval:
    - paths: ["migrations/", "internal/auth/"]
      require: Person
    - labels: ["risk/high"]
      require: Person
    - changedLinesOver: 400
      require: Person
    - paths: ["docs/", "*.md"]
      require: None
```

`risk/high` is one of the factory's own labels. A Crew with a triager has it
put on an issue whose change, done wrong, would be costly or hard to undo (a
data migration, who may sign in, money), and you can put it on any issue
yourself. It does nothing until a rule names it.

[crew-approval.yaml](../../config/samples/first-app/crew-approval.yaml) is a Crew
of this looser kind: it merges ordinary code on the reviewer's word and holds
dependency changes, `risk/high` and changes over 400 lines.

## When the reviewer asks for you

The reviewer can ask for you too. When it approves a change that no rule
holds and finds it high-risk all the same, the change waits for you with the
reviewer's reason, as if a rule had asked. It never works the other way: no
agent lets a change past a rule of yours. A Crew with no `approval` at all
merges on its reviewer's word.

## Change the rules

Changing the rules takes effect at once, also for changes under way: take a
rule away and what waited for it merges. Specs have their own setting,
`specApproval`, and a Standard change is always reviewed.

## What next

- [Who approves](../concepts/crews.md#who-approves)
- [Give a Crew work on a timer](schedules.md)
- [Release an app](releases.md)
