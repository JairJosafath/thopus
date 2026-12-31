# An app's approval rules hold for every change to its parts

**Goal:** What waits for a person is decided by the part a change is for, however the change came. The behaviour is
in [design.md](../../design.md), "Approval rules", and in the bullet "Approval rules are a setting, not daily work".

## Decisions

- **The Unit decides, not the Task's label.** A Task its Unit's Crew started has that Crew's rules. Any other has the
  rules of the Unit's Crew, else the app's. The Task reads them itself, so a Crew a person wrote and left without
  rules has the app's too, and the operator still writes to no Crew it didn't make.
- **A Task a person started names its own reviewer.** Where the rules leave a change to the reviewer they mean the
  Crew's, so another reviewer, or the Crew's verifier left out, makes it wait for a person. `None` stays `None`: such a
  change has no judge at all.
- **Several Crews that disagree:** a Task none of them started waits for a person. To pick one Crew's rules would be a
  guess.
- **No Crew:** the app's rules, and the reviewer the Task names, as nobody named another.
- **The cost cap and the pause stay the Crew's.** They limit what a Crew does by itself. The project's daily budget
  counts every Task.
- **`specApproval` counts for the specs the Crew started for its own Unit.** Any other spec waits for a person, as an
  unset one always did.
- **Tasks under way at the upgrade** are asked at their next pass. One whose change was accepted, and that only takes
  main in, merges. The key of rules alone is as before, so nobody approves twice.
- **Who judges is a setting, as the rules are.** Without rules the reviewer is the guard. The policy
  `approval-rules-by-settings` covers the reviewer, the verifier, the triager (rules rest on labels) and the routes that
  name them. A new Crew names its reviewer, so it is a setting too. Making an app stays free: it guards nothing yet.
- **What stays daily work:** who writes the code, how much at once, releases, schedules, budgets, pauses, and starting
  a Task.

## Done when

- `TestRulesFor`, `TestChangeRulesNeed` and `TestSpecApprovalIsTheUnitsCrews` pass, and so do the envtest containers
  "Approval rules, by the Unit a change is for" and "Approval rules, by who may change settings".
- The chart's copy of the policy equals `config/policy/` (`test/chart`).

Evidence: [rules-hold-for-every-change.txt](../../screenshots/rules-hold-for-every-change.txt).
