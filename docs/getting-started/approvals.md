# Require your approval

Out of the box a Crew (the agents that work on one Unit) merges every change
that passes its checks and its reviewer. Nobody asks you. With `approval` rules
you say which changes wait for a person, by file, label or size, and which need
no review at all.

Approval rules are [tested against a fake Git host](../reference/status.md), not yet on a
real one.

## What you need

- A Crew, such as `orders-cli` of [Build an app by hand](first-app.md) in project
  `webshop`.
- `kubectl` on the cluster.
- An account of your own on the Git host. An approval by one of the factory's
  accounts doesn't count, and on the Gitea that comes with thopus that includes
  its admin, `c4admin`. The next section makes you one. With [single
  sign-on](../operate/access.md#sign-in-to-gitea-with-the-same-account) you have one
  already: skip it. On GitHub or GitLab your own account will do, unless the operator
  works with its token. Then approve with another person's account, or give the
  operator a machine account.

## Make yourself an account in Gitea

1. Open Gitea at <http://localhost:3000>, with this running in a second terminal:

   ```bash
   kubectl -n gitea port-forward service/gitea 3000:3000
   ```

2. Sign in as its admin. This prints the password; the name is `c4admin`, unless
   you changed it:

   ```bash
   kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
   ```

3. Open the menu of your account at the top right, then *Site Administration*,
   *Identity & Access*, *User Accounts*, and press *Create User Account*. Give a
   name, an email address and a password.
4. Open the organization `webshop`, then *Teams*, *New Team*. Name it `builders`,
   choose *All repositories*, and give it *Write* on *Code*, *Issues* and *Pull
   Requests*. Open the team and add the new account to it. Leave `Owners` alone:
   who administers a repository can pass every guard on it.
5. Sign out, and sign in with the new account. Use this one for reviews.

## Hold everything but the documentation

A good first rule set for a repository that matters:

```bash
kubectl -n webshop patch crew orders-cli --type merge \
  -p '{"spec":{"approval":[{"paths":["docs/","*.md"],"require":"None"},{"require":"Person"}]}}'
```

Changes to documentation now merge once CI passes. Every other change waits for
you. The patch replaces the Crew's whole list of rules, and takes effect at
once, also for changes under way.

## What a rule says

Every rule has a `require`:

| `require` | Who lets the change in |
| --- | --- |
| `Person` | You, after CI, the reviewer and the Crew's verifier, if it has one, passed it |
| `Reviewer` | The reviewer Agent. This is what happens without rules |
| `None` | CI alone. No reviewer runs |

And it says what it is for. A rule without any of these is for every change:

| Field | Matches |
| --- | --- |
| `paths` | A file, a folder ending in `/`, or a pattern: in `*.md` the `*` stands for any characters, slashes too. Paths start at the root of the repository, without a `/` in front. |
| `labels` | The issue has one of these labels. |
| `changedLinesOver` | The pull request adds and deletes more lines than this. |

**Each changed file takes the first rule that matches it. The change needs the
strictest of what its files need.** With the rules above, a pull request that
changes `docs/usage.md` merges on CI. One that changes `docs/usage.md` and
`main.go` waits for you, because `main.go` falls to the second rule. A file that
no rule matches needs the reviewer.

When a Unit is a folder of a shared repository, which is the default for a
planned app, put its folder first: `orders-api/migrations/`.

[Every field](../../config/crd/bases/factory.thopus.io_crews.yaml#spec-approval)
has its limits: at most 16 rules, each with at most 16 paths and 16 labels.

## Loosen it as you gain trust

A common second step is the other way round. The Crew merges by itself, except
where a mistake is costly:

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

`risk/high` is a label you can put on any issue. A Crew with a triager (an agent
that sorts new issues) puts it on work that is costly or hard to undo, such as a
data migration. It does nothing until a rule names it.

[crew-approval.yaml](../../config/samples/first-app/crew-approval.yaml) is a
whole Crew of this kind, to copy. It names no namespace, so apply it with
`kubectl -n webshop apply -f`. Applying a file removes what an earlier file set
and this one leaves out, such as `schedules`. Keep both in one file.

## Answer a change that waits

You find it in the UI under *Decisions*, and as a Task in phase
`AwaitingApproval`.

![The list of decisions in the web UI, with filters for questions, specs and deploys](../guides/images/ui-decisions.webp "Everything that waits for a person, of all apps. Demo data.")

On the Git host:

- **Approve** the pull request, and the Crew merges it. In Gitea that is *Files
  Changed*, *Review*, *Approve*.
- **Request changes**, and the implementer gets another round with your words.
- **Close** it, and the Task ends.

With a chat ([Matrix](../guides/matrix.md) or [Slack](../chat-slack.md)) the
change has a thread in its `reviews` room. Say `approve` there, or `changes:`
and what to change.

A waiting change holds up nothing else. The Crew goes on with its next issue.

## See that it worked

For a Task that waits, here one for issue 7, this prints which rule held it:

```bash
kubectl -n webshop get task orders-cli-7 -o jsonpath='{.status.approval.reason}{"\n"}'
```

With the rules above it is:

```text
approval rule 2 (every change) asks for a person
```

**An approval that counted** has your account's name in the Task's status, and the
Task goes on to `Merged`:

```bash
kubectl -n webshop get task orders-cli-7 -o jsonpath='{.status.approval.approvedBy}{"\n"}'
```

Empty means that nobody's approval has counted yet.

The reviewer can also ask for you. When it finds a change high-risk that no rule
holds, the change waits with the reviewer's reason. That only happens on a Crew
that has rules. It never works the other way: no agent lets a change past a rule
of yours.

To undo it, take the rules away. **What waited for a person then merges:**

```bash
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"approval":null}}'
```

## When it doesn't work

**Your approval changes nothing.** You approved with an account of the factory, or
the pull request got new commits after the review. On GitHub or GitLab, the account
whose token the operator uses is one of the factory's. Approve the newest commit
with [an account of your own](#what-you-need) that the operator doesn't use.

**A change merged that you wanted to see.** Look at `status.approval` of its Task:
it names the rule and the file that decided. Two kinds of change never follow
these rules:

- A spec, a design in `docs/specs/`. It has a setting of its own, the Crew's
  `specApproval`, which asks for a person unless you change it.
- A Standard change: an agent's change to protected files, such as the CI
  workflow. The reviewer always judges it, and
  [you can't require a person for it](../concepts/fence.md#what-an-agent-can-change).

## Next steps

- [Who approves](../concepts/crews.md#who-approves): every approval in the life
  of a change.
- [Schedule recurring work](schedules.md): now that you know what may merge.
- [Connect Slack](../chat-slack.md) or [Matrix](../guides/matrix.md): approve from
  your phone.
