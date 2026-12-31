# Approval rules from files

For people who know Kubernetes, at your own risk. [Approvals](../guides/approvals.md) says what waits for you
without any of this, and how you answer. The rules below have no form in the UI yet.

The examples use a made-up app, `webshop`. A patch replaces a whole list: name every rule you want to keep.

## Require your approval

This rule makes every change to `webshop` wait for you, in parts that come later too:

```yaml {filename="approve-all.yaml"}
spec:
  crewDefaults:
    approval:
      - require: Person
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file approve-all.yaml
```

It holds for changes under way too, and for those that prepare a release. With `approval: null` the rules are gone, and
what waited can merge. **What overrules it:** a crew's own rules, below. And two kinds of change never wait for a rule:
an agent's change to a [protected file](../concepts/fence.md#what-an-agent-can-change), and an update of the part's
Standard or operations files.

### Other rules for one part

Rules on a crew (a `Crew`) replace the app's for that part. Here `storefront` needs only its reviewer:

```yaml {filename="own-rules.yaml"}
spec:
  approval:
    - require: Reviewer
```

```sh
kubectl patch crew storefront -n webshop --type merge --patch-file own-rules.yaml
```

![One rule and one cost limit on the app webshop, and what its crews have. The crew of orders-api has none of its own and takes the app's. So does the crew of a part that comes later, from its first change. The crew of storefront has its own, set by hand, and keeps them.](../drawings/crew-defaults.svg)

`approval: null` on the crew gives it the app's again. A crew you wrote yourself has the app's too, until it has its own
([`after v0.34.1`](../reference/status.md)).

When thopus splits a part or merges two, the rules that the old part's crew had of its own go with the code, into the
other crew's `inheritedApproval`. In a merge that holds for the app's rules too, where the crew that stays has its
own. They hold beside that part's rules, and the strictest answer counts. To end that, use
*Take away the rules from ...* on the crew's page ([`after v0.34.1`](../reference/status.md)).

Work you start by hand, with *Start a task* or a `Task` from a file, follows the rules of its part. It also waits for you
when it names another reviewer than the part's crew has, or leaves out the crew's verifier
([`after v0.34.1`](../reference/status.md)).

Setting rules, naming who reviews, verifies or triages, and making a crew take the right to
[change settings](../operate/access.md). So does changing what a change must pass: a part's Standard, checks and Git host
([`after v0.34.1`](../reference/status.md)).

## Require approval for risky changes

Here `webshop` merges by itself, except where a mistake is costly. The `*` matches the folder of any part.

```yaml {filename="approve-risky.yaml"}
spec:
  crewDefaults:
    approval:
      - paths: ["*pyproject.toml", "*uv.lock"]
        require: Person
      - labels: ["risk/high"]
        require: Person
      - changedLinesOver: 400
        require: Person
      - paths: ["*.md"]
        require: None
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file approve-risky.yaml
```

You or a [triager](crew.md#a-whole-crew) put `risk/high` on an issue. Without a rule the label does nothing.

**What overrules it:** the reviewer. On a crew with rules it can send you a change that no rule holds. It can't merge a
change that a rule holds for you.

### What a rule says

| `require` | Who must approve |
| --- | --- |
| `Person` | You, after the checks and the reviewer |
| `Reviewer` | The reviewer, as without rules |
| `None` | Green checks alone |

| Field | Matches |
| --- | --- |
| `paths` | A file, a folder that ends in `/`, or a pattern. `*` stands for any characters, slashes too |
| `labels` | An issue with one of these labels |
| `changedLinesOver` | More lines added and deleted than this |

Paths start at the root of the repository. Where parts share one, `migrations/` on the app matches in no part, and the
change merges: write `*migrations/*`. A rule without a field is for every change but
[a protected file's](../concepts/fence.md#what-an-agent-can-change).

Each file takes the first rule that matches it. Then [the strictest answer holds for the whole
change](../guides/approvals.md#require-approval-for-risky-changes). A file that no rule matches needs the reviewer.

## Review a spec before the code

Give the crew a spec writer, and say who approves what it writes:

```yaml {filename="spec.yaml"}
spec:
  specWriter: {name: planner}
  specApproval: Person
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file spec.yaml
```

From then on the label `status/needs-spec` [starts a spec](../guides/approvals.md#review-a-spec-before-the-code). With
`specApproval: Reviewer` the reviewer approves plans. Approval rules don't count here.

## Pause from a file

The UI has this as [*Pause*](../guides/approvals.md#pause-an-app).

```yaml {filename="pause.yaml"}
spec:
  paused: true      # start nothing new
  pauseRuns: true   # running agents save their work and stop
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file pause.yaml
kubectl patch crew NAME -n webshop --type merge --patch-file pause.yaml   # a crew you wrote yourself
```

To resume, set both to `false`. A crew that you paused by hand stays paused. A crew that you wrote yourself, as for a
repository you brought, isn't paused with the app.

## An account to review with

The approval of Gitea's admin, `c4admin`, doesn't count on a pull request. [Single
sign-on](../operate/access.md#sign-in-to-gitea-with-the-same-account) gives you an account that does. Without it:

```sh
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
kubectl -n gitea port-forward service/gitea 3000:3000   # leave it running
```

Then [make the account](../guides/approvals.md#make-yourself-an-account-in-gitea) in Gitea itself.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| A change merged without you | The crew has rules of its own, or the path needs a `*` in front |
| Every change waits, also small ones | A rule without a field comes first in the list, or holds for the whole app |

## Next steps

- [Crews from files](crew.md): who writes, who reviews, and on what limits.
