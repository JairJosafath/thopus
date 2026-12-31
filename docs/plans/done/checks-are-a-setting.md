# What a change must pass is a setting

**Goal:** Who may act in a project, and not change its settings, changes nothing of what a change must pass before it
merges, releases or deploys. The behaviour is in [design.md](../../design.md), the bullet "What a change must pass is a
setting too". It follows [rules-hold-for-every-change.md](rules-hold-for-every-change.md), which did the same for the
approval rules and who judges.

## Decisions

Every field that the right to act can write was asked one question: can it make a change merge, release or deploy with
less than the settings say? The policy `approval-rules-by-settings` holds those that can.

| Kind | Held | Why |
| --- | --- | --- |
| Standard | all but `template.ref`: the rest of its spec, the annotations of its shared template, its ownerReferences | its files are the check, and `protectedPaths` guard them |
| Unit | `standardRef`, `checkContexts`, `checkCommand`, `gitProviderRef` | they pick the check, and where it runs |
| Unit | `type`, `frameworkRef`, `computeRef`, `deploymentRef` | the Standard's files are rendered from them |
| Unit | `reshape`, in a new one too, and `place` | they say which code the Unit's agents may change |
| Problem | `gitProviderRef`, once it exists | its later Units get it, as they get `agents.reviewer` |
| Task | the labels of the Problem and the round, the annotations `plan-*`, the ownerReferences | the operator's record of which plan was checked |
| Task | a new one of `kind: Triage` | its agent sets the labels a rule may ask for |

- **Who may create Standards may change one.** The catalog, the seed and the starter write Standards and have no right
  that says settings. Who can make a Standard already says what the parts to come must pass; the right to act has only
  `patch`.
- **The whole Standard, not a list of dangerous fields.** A test walks the fields of its spec, so a new one fails until
  the policy and the test know it.
- **What stays daily work, as the UI offers it:**
  - A Unit's `checks`: it does something only where the Standard's `checksBeforeRelease` allows it, which is held, and a
    release still waits for the full check.
  - A Unit's `deploy`: whether a version waits for a person is on the DeployTarget, a setting. Letting one in is what
    acting is for.
  - A Standard's `template.ref`: a new version of the same template.
  - A Unit's `retry`, `standard-take` and `standard-keep`, its texts, Connectors, uses and operations; a Crew's
    implementer, budgets, schedules and releases; the rest of a Problem; an Implement Task; a Benchmark, which merges
    nothing.
- **The probe is at 3,** so an operator newer than its policies gives no settings grant.

## Left

- **A split part and the old Crew's own rules.** The new Unit gets the app's rules, also where the old Unit's Crew has
  stricter ones of its own. It should get those. Rules are lists where the first match counts, so "the stricter of the
  two" is not one list after the other; it needs a design of its own.

## Done when

- The envtest container "What a change must pass, by who may change settings" passes, and the older one, "Approval
  rules, by who may change settings".
- The chart's copy of the policy equals `config/policy/` (`test/chart`).

Evidence: [checks-are-a-setting.txt](../../screenshots/checks-are-a-setting.txt).
