# Approvals

Approval rules say which changes wait for you before thopus merges them. Without rules, green checks and the
reviewer are enough.

![Where work can wait for you, on its way from an issue to production. A spec waits, if you ask for one. A change waits only if an approval rule says so. A deploy to production waits. A release goes by itself, unless a rule holds the change that prepares it.](../drawings/how-needed.svg)

Each part has its own crew (a `Crew`), and a new crew starts without rules. The examples use a made-up app,
`webshop`. Approval rules are [tested against fakes](../reference/status.md).

## What you need

- `kubectl`, and an app with a crew.
- An account on the Git host that isn't thopus's own.

### Make yourself an account in Gitea

The approval of Gitea's admin, `c4admin`, doesn't count. [Single
sign-on](../operate/access.md#sign-in-to-gitea-with-the-same-account) gives you an account. Without it:

```sh
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
kubectl -n gitea port-forward service/gitea 3000:3000   # leave it running
```

1. Sign in at <http://localhost:3000> as `c4admin`, with the password printed first.
2. Under *Site Administration*, *Identity & Access*, *User Accounts*, create your account.
3. In the organization `webshop`, make a team `builders`: all repositories, with *Write* on code, issues and pull
   requests. Add your account. Don't add it to `Owners`, who can pass every guard.
4. Sign out, and review with the new account.

## Require your approval

This rule makes every change to `payments-worker` wait for you:

```yaml {filename="approve-all.yaml"}
spec:
  approval:
    - require: Person
```

```sh
kubectl patch crew payments-worker -n webshop --type merge --patch-file approve-all.yaml
```

The changes that prepare a release wait for you too. Patch every crew, and again when the app gets a part.

![One change on its way to main, with approval required. The implementer writes it, the checks run, the reviewer judges it. Then it waits for you, and thopus merges it after your yes.](../drawings/one-change.svg)

The patch replaces the crew's whole list of rules, and holds for changes under way too. With `approval: null`
the rules are gone, and what waited can merge. **What overrules it:** two kinds of change never wait
for a rule: an agent's change to a [protected file](../concepts/fence.md#what-an-agent-can-change), and an update of the part's Standard or operations
files.

## Require approval for risky changes

Here `orders-api` merges by itself, except where a mistake is costly. These paths are for a repository that
parts share. If the part has its own (`layout: multirepo`, as on v0.33.2), leave `orders-api/` out: else the first
rule never matches, and such a change merges without you.

```yaml {filename="approve-risky.yaml"}
spec:
  approval:
    - paths: ["orders-api/pyproject.toml", "orders-api/uv.lock"]
      require: Person
    - labels: ["risk/high"]
      require: Person
    - changedLinesOver: 400
      require: Person
    - paths: ["orders-api/docs/", "*.md"]
      require: None
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file approve-risky.yaml
```

![When a change waits for you. After the checks and the reviewer, thopus looks at the files and the labels of the change. If a rule calls it risky, it waits for you, and is merged after your yes. If not, it is merged at once.](../drawings/one-change-risky.svg)

You or a [triager](../concepts/crews.md#write-a-crew) put `risk/high` on an issue. Without
a rule the label does nothing.

**What overrules it:** the reviewer. On a crew with rules it can send you a change that no rule holds. It can't merge a change that a rule holds for you.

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

Paths start at the root of the repository, so in a shared one with the part's folder. A rule without a field
is for every change.

**Each file takes the first rule that matches it. Then the strictest answer holds for the whole change.** A file
that no rule matches needs the reviewer.

![One change touches three files, and the strictest answer decides for all of it. The usage page needs only green checks. The Python file needs the reviewer. The file with the dependencies needs you. So the whole change waits for you.](../drawings/strictest-wins.svg)

## Review a spec before the code

A spec is a written plan for one issue. You approve it before an agent writes code:

```yaml {filename="spec.yaml"}
spec:
  specWriter: {name: planner}
  specApproval: Person
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file spec.yaml
```

![An issue that gets a spec first. The spec writer writes the plan, the reviewer judges it, and then the plan waits for you. After your yes the issue is ready and the implementer starts.](../drawings/one-change-spec.svg)

Put the label `status/needs-spec` on the issue, beside `unit/orders-api`. The plan comes as a pull request with one page in `docs/specs/`.
With `specApproval: Reviewer` the reviewer approves plans. Approval rules don't count here.

## Pause an app

Stop all work on an app, for example while you fix production:

```yaml {filename="pause.yaml"}
spec:
  paused: true      # start nothing new
  pauseRuns: true   # running agents save their work and stop
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file pause.yaml
```

![What a pause does to an app. The next issue stays where it is, and a running agent saves its work. When you resume, an agent takes the issue, and the saved run goes on.](../drawings/one-change-paused.svg)

To resume, set both to `false`. A crew that you paused by hand stays paused.
A crew that you wrote yourself, as for a repository you brought, isn't paused with the app. Pause it
with the same file: `kubectl patch crew NAME -n webshop --type merge --patch-file pause.yaml`.

## Answer a change that waits

The UI lists it under *Decisions*:

![The list of decisions in the web UI, with filters for questions, specs and deploys](../guides/images/ui-decisions.webp "Everything that waits for a person, of all apps. Demo data.")

| On the pull request | Then |
| --- | --- |
| Approve | thopus merges it |
| Request changes | The implementer gets another round, with your words |
| Close | The work on it ends |

## When it doesn't work

| What you see | What to do |
| --- | --- |
| Your approval changes nothing | Approve the newest commit, with an account that isn't thopus's |
| A change merged without you | The rule is on another crew, or its path lacks the part's folder, or names it in a repository of the part's own |

## Next steps

- [Who approves](../concepts/change.md): where your approval stands in the round.
- Approve from [Slack](../guides/matrix.md#approve-in-slack) or [Matrix](../guides/matrix.md).
