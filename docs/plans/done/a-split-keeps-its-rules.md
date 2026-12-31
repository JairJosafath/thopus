# A split keeps its rules

**Goal:** A part that is split from another is guarded at least as its code was: the approval rules that the old part's
Crew has of its own go on holding, beside the new part's. The behaviour is in [design.md](../../design.md), "Approval
rules". It follows [checks-are-a-setting.md](checks-are-a-setting.md).

## Decisions

- **Two lists, both asked.** In a list of rules the first match counts, so two lists can't be made into one without
  changing what one of them says. Each list is asked of the whole change, and the strictest answer counts: `Person` over
  `Reviewer` over `None`. A label that asks for a person holds in either list.
- **Recorded on the new Crew, in `spec.inheritedApproval`.** The old Crew may change or go later, and the new part's
  guard shouldn't follow it. It is a field and not an annotation, so the CRD checks it and a person can read it.
- **Only rules of the Crew's own.** Rules the operator copied from the app hold for the new part anyway, and go on
  following the app there. What a Crew inherited itself goes on to the next part, each list once.
- **The answer says which list asked.** `status.approval.reason` ends with "by the rules of Crew shop, which this part was
  split from". `rule` counts in the Crew's own list, so it stays unset then.
- **A setting.** The policy `approval-rules-by-settings` lets only someone who may change settings set, change or take
  away the field. The probe is at 4, so an operator newer than its policies gives no settings grant.
- **A Task under way isn't asked again** where nothing is inherited: the key of the rules is as it was.

A template's pinned commit has to be in a branch or a tag of the template's own repository. That held already; tests now
say it for a commit that only a pull or merge request's ref has, on a host that sends any commit and on one that sends
whole branches, and that a host that can't be reached is tried again.

## Left

- Parts split before this have no list. A person who wants one writes it on the Crew.
- The Crew's page shows the inherited rules. Taking them away has no button yet: `kubectl patch`, as
  [rules.md](../../advanced/rules.md#other-rules-for-one-part) says.

## Done when

- `TestInheritedRules`, `TestInherit` and `TestRulesFor` (`internal/model`), `TestFetchTemplateOfItsOwnRepository`
  (`internal/adapters/git`), and the envtest containers "Approval rules, by the Unit a change is for", "Approval rules, by
  who may change settings" and "Problem reshape" pass.
- The chart's copy of the policy equals `config/policy/` (`test/chart`).

Evidence: [a-split-keeps-its-rules.txt](../../screenshots/a-split-keeps-its-rules.txt).
