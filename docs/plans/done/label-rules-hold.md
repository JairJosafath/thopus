# A label rule goes on holding a change

**Goal:** A Crew's approval rule can ask for a person by a label
(`risk/high`). Once that label was seen on an issue, the rule goes on holding
the issue's change until a person approves it or a person who may loosen it
takes the label off. The behaviour is in [design.md](../../design.md),
"Approval rules".

## Decisions

- **What the Task keeps:** the labels that hold, in a condition of its own
  (`LabelsAskForPerson`). It needs no new API field, and `NeedsYou` and
  `status.approval` give the reason.
- **When it reads:** on every pass while the Crew has such a rule, and an
  issue event starts a pass. Before a step that rests on the rules' answer it
  also reads the Git host's record of the label's changes, so a label counts
  whenever it was on the issue.
- **Whose removal counts:** a person's with write access, by the host's
  record. The operator, the factory's agents, an external Agent's account,
  apps and bots don't count. This is who may approve a change, so whoever
  can loosen a rule could have approved the change too.
- **A label with no record of its removal holds.** A label deleted from the
  repository is such a one.
- **A new try** starts from the labels the issue's other Tasks kept and the
  host's record.
- **A label after the agents' approval,** while the branch takes in main,
  sends the change back to checks and review, then to the person. A change a
  person approved stays approved.
- **The answer is of the labels too:** the key in `status.approval.rules`
  names the labels that hold, so the rules are asked again when they change.

## Steps

1. `internal/model/label_hold.go`: which labels hold, as a pure rule, and
   what `ApprovalFor` says of one no longer on the issue.
2. `ports.IssueLabelHistory` for the fake, GitHub, GitLab and Gitea, with its
   contract suite.
3. `internal/controller/task_label_hold.go`: reading, keeping and asking.

## Done when

`internal/model/label_hold_test.go`, `contract.IssueLabelHistory` and the
envtest container "Crew approval rules by label" pass:
[the output](../../screenshots/label-rules-hold.txt).
