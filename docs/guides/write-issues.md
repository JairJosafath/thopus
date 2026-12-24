# Write a good issue

A Crew (the agents that work on one Unit) builds what an issue's checklist
says, and its reviewer judges the change by that same checklist. An issue
without one goes back to you before any agent runs. This page is for issues you
write yourself. A planned app's planner writes its own.

## What you need

- A Unit (one app or service) with a Crew, such as `orders-cli` of
  [Build an app by hand](../getting-started/first-app.md).
- An account on the Git host that may file and label issues there.

## 1. Start from the template

Repositories that thopus makes with one of its Standards have an issue template
called **Task**. On Gitea and GitHub, choose it under *New issue*. On GitLab it is
the description template `task`. It has these sections:

| Section | What goes in it |
| --- | --- |
| Context | Why this matters, and what exists today |
| Goal | One paragraph: what is true when this is done |
| Acceptance criteria | The checklist. **This is the one part that a Crew requires** |
| Out of scope | What this issue leaves alone, so that it stays one pull request |
| Notes | Files, libraries to use, known pitfalls |
| Dependencies | Issues that must be closed first |

Size it for one pull request: a few files, one concern. For a dependency, also
add the other issue under *Blocked by* or *Dependencies* beside the text. The
Crew reads that, not the section. On GitLab only thopus can record a dependency:
there, label the second issue `status/ready` once the first is closed.

## 2. Write criteria that a test can check

The Crew looks for a heading `Acceptance criteria`, of any level, with at least
one `- [ ]` item under it. It reads the first such section, up to the next
heading. `Acceptance criteria:` with a colon is not found.

A good criterion names an input and what must come out: an exit code, a
message, a status, a file. The implementer turns each one into a test. The
reviewer reports each as met or not met.

These pairs are made up, for `orders-cli`.

**A bug.** Give the command, what it printed and what it should print.

| Weak | Strong |
| --- | --- |
| "Prices with a comma don't work." | "`printf '2 4,50\n' \| orders-cli total` prints an error that names line 1 to standard error, and exits 1." |
| "Add a test." | "A test runs that input and fails without the fix." |

**A feature.** Say what happens at the edges, or the agent chooses.

| Weak | Strong |
| --- | --- |
| "Support discounts." | "`orders-cli total --discount 10` takes 10 percent off the total and prints it with two decimals." |
| "Handle wrong values." | "A discount below 0 or above 100 prints the usage to standard error and exits 2." |
| "Don't break anything." | "Without `--discount`, the output is the same as before." |

**A dependency update.** Say how far it may go, and what to leave.

| Weak | Strong |
| --- | --- |
| "Update everything." | "Every module in `go.mod` is at its newest minor or patch version. No major version changes." |
| "Make sure it works." | "`make check` passes, and the pull request lists what was updated, and what was left and why." |

If nothing needs an update, the agent says so and the Crew closes the issue
without a pull request. For an update that comes back every week, use
[a schedule](../getting-started/schedules.md).

## 3. Ask for a spec when the shape is open

Some issues need a decision before code: a new subcommand tree, a file format,
a network protocol, a change that several packages must agree on. Ask for a
spec first, a short design that you read before anyone builds it. It needs a
Crew with a `specWriter`:

1. Label the issue `status/needs-spec` instead of `status/ready`. It needs no
   acceptance criteria yet.
2. An agent writes the design to `docs/specs/` in a pull request titled
   `Spec: ` and the issue's title.
3. Approve that pull request, ask for changes, or close it to decline. (A Crew
   with `specApproval: Reviewer` leaves this to its reviewer.)
4. After the merge, thopus writes the criteria into the issue and labels it
   `status/ready`.

![A decision card for a spec, with a one-sentence summary, links to its pull request and issue, and the buttons Approve spec and Ask for changes](images/crop-decision-spec.webp "Read the summary before the code exists. Demo data.")

## 4. Keep some work for people

Don't label these `status/ready`:

- work that needs an account, a purchase or a device that no
  [test environment](test-environments.md) gives;
- a decision that is yours, such as a price, a licence or who gets access;
- a refactoring across the whole codebase, or a problem that you can't describe
  yet. Split it, or ask for a spec;
- work that you want to learn from.

For changes to sign-in, money or a data migration, an issue is fine. Add the
label `risk/high`, and [an approval rule](../getting-started/approvals.md) that
holds that label for a person.

## 5. Hand it over

In a repository that several Units share, which is the default for a planned
app, also add the label `unit/` and the Unit's name, such as `unit/orders-api`.
Without it no Crew takes the issue. A repository with one Unit needs no such label.

An issue from the template starts as `status/proposed`. Nothing happens to it
until you change that label to `status/ready`. A Crew with a triager (an agent that
sorts new issues) reads proposed issues itself. It can make one ready, ask for a
spec, ask you a question, or close a duplicate.

A Crew takes ready issues with `priority/urgent` first. An issue that is blocked
by an open one waits.

## See that it worked

The label changes to `status/in-progress`, and a Task starts, named after the
Unit and the issue. For issue 7 of `orders-cli`:

```bash
kubectl -n webshop get task orders-cli-7
```

## When it doesn't work

**The issue gets `status/needs-human` and there is no Task.** The checklist is
missing. The comment on the issue says so, with an example to copy:

```text
This issue has no "Acceptance criteria" section with a checklist ("- [ ] ..."), so a reviewer could not tell when it is done. Add one, then label it status/ready again. For example:
```

Fix the text, and label it `status/ready` again.

**It gets `status/needs-human` after a Task failed.** The comment says why. The
Crew doesn't try again by itself: change what was wrong, and label the issue
`status/ready`. After three failed Tasks it takes that issue no more. Split it,
make it clearer, or do it by hand. [Get better results](better-results.md) helps you find what to
change.

**It was merged and isn't right.** A merged issue isn't built again. File the
rest as a new issue.

## Next steps

- [Get better results](better-results.md): what to change when a good issue
  still fails.
- [Configure a Crew](crew.md): add a triager, a spec writer or a verifier.
- [Issue labels](../reference/labels.md): every label and who sets it.
