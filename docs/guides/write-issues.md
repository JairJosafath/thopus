# Write a good issue

An agent builds what an issue's checklist says, and the reviewer judges the change
by the same checklist. The planner writes such issues for apps it plans. You can
write your own.

![One checklist, used three times. The planner writes it into an issue. The implementer builds what each line says. The reviewer marks each line met or not met.](../drawings/one-checklist.svg)

## 1. Start from the template

Repositories from a thopus Standard have an issue template called **Task** (on
GitLab, the description template `task`):

| Section | What goes in it |
| --- | --- |
| Context | Why it matters, what exists |
| Goal | What is true when it is done |
| Acceptance criteria | The checklist. **The only part a crew requires** |
| Out of scope | What to leave alone |
| Notes | Files, libraries, pitfalls |
| Dependencies | Issues to close first. Also set them beside the issue, under *Dependencies* on Gitea or *Blocked by* on GitHub: the crew reads only that |

On GitLab only thopus records dependencies: label the second issue
`status/ready` once the first is closed. Size an issue for one pull request.

## 2. Write criteria that a test can check

The crew needs a heading `Acceptance criteria` (no colon) with at least one `- [ ]`
item. Name the input and what must come out. These are made up, for `orders-api`:

| Weak | Strong |
| --- | --- |
| "Reorder should work." | "A reorder has each line at its current price." |
| "Handle sold-out things." | "A sold-out line is left out, and the answer names it." |
| "Don't break anything." | "The old order doesn't change." |

A whole issue, also made up:

```markdown
## Goal
A customer reorders a past order at today's prices.

## Acceptance criteria
- [ ] A reorder has each line at its current price.
- [ ] A sold-out line is left out, and the answer names it.
- [ ] The old order doesn't change.
```

## 3. Ask for a spec when the shape is open

For a new file format or protocol, let an agent write a design first. A crew needs a
`specWriter` for that, and the planner's crews have none: [add
one](approvals.md#review-a-spec-before-the-code), or the label does
nothing.

| Step | Who |
| --- | --- |
| Label the issue `status/needs-spec` | You |
| Writes the design in a pull request | An agent |
| Approves it (with `specApproval: Reviewer`, the reviewer does) | You |
| Adds the criteria and labels the issue `status/ready` | thopus |

## 4. Keep some work for people

| Work | Do |
| --- | --- |
| Purchases, accounts, your own decisions | Keep it off `status/ready` |
| Sign-in, money, a data migration | Add `risk/high` and [a rule](approvals.md) that holds it for you |

## 5. Hand it over

| Label | Effect |
| --- | --- |
| `status/proposed` | A template issue starts here. Nothing happens yet |
| `status/ready` | A Task starts, and the label becomes `status/in-progress` |
| `unit/orders-api` | Needed too when several parts share the repository |

## Let an agent triage issues

A crew with a triager reads `status/proposed` issues and makes one ready, asks for
a spec, asks you, or closes it. Without one, you sort.

Choose one on the crew's page: *Who helps*, *Change who helps*, *Sorts new issues*. For all crews at once, it is on the app's
*Settings*, *The app's crews*. That is one more paid run for each new issue ([`after v0.34.1`](../reference/status.md)).

**What overrules it:** the milestone `Later` keeps an issue out of its sight.

## When it doesn't work

| What you see | Do |
| --- | --- |
| `status/needs-human`, no Task | The checklist is missing; the comment shows an example. Add it, label `status/ready` |
| `status/needs-human` after a Task | Read the comment, change what was wrong, label `status/ready`. After three failed Tasks, split it |
| Merged, but wrong | File the rest as a new issue |

Next: [your coding rules](better-results.md), when a good issue still fails.
