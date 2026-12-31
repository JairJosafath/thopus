# A split and a merge keep their rules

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
- **The answer says which list asked.** `status.approval.reason` ends with "by the rules of Crew shop, which came here with
  its code". `rule` counts in the Crew's own list, so it stays unset then.
- **A setting.** The policy `approval-rules-by-settings` lets only someone who may change settings set, change or take
  away the field. The probe is at 4, so an operator newer than its policies gives no settings grant.
- **A Task under way isn't asked again** where nothing is inherited: the key of the rules is as it was.

A template's pinned commit has to be in a branch or a tag of the template's own repository. That held already; tests now
say it for a commit that only a pull or merge request's ref has, on a host that sends any commit and on one that sends
whole branches, and that a host that can't be reached is tried again.

## A merge, and the button

- **A merge does the same.** The kept part's Crews inherit the rules of the part that goes away. They are written before
  the Unit names the reshape, which is what a restart goes by, so the rules are there before any code is. They are
  written again before the other Unit is deleted, for rules set in between.
- **Nothing twice, and nothing left out.** A list the Crew has already, inherited or as its own, isn't added. A list past
  the 32 a Crew takes stops the step with a message.
- **The app's rules go along where they would end.** When the kept Crew has rules of its own and the other one followed
  the app, the app's rules as they are then are recorded, under the name of the Crew that had them. Where the app has
  none, its reviewer approved every change: that is recorded as `Reviewer` if the kept Crew's rules say `None` somewhere.
  When both follow the app, nothing is. A split has no such case: its new Unit can't exist yet, so its Crew starts with
  the app's rules.
- **A kept part without a Crew gets no list.** It follows the app's rules, and only someone who may change settings makes
  a Crew with looser ones.
- **The Crew's page takes a list away,** by the right to change settings, after saying which waiting changes that lets go.
  It works that out from the answer in the Task's status, and says "may be merged" where that doesn't settle it. The
  page's server only lets entries go: it adds and changes none.

## Left

- Parts split or merged before this have no list. A person who wants one writes it on the Crew.
- A list taken away while a merge is under way comes back at its end.

## Done when

- `TestInheritedRules`, `TestInherit`, `TestInheritInto` and `TestRulesFor` (`internal/model`), `TestFetchTemplateOfItsOwnRepository`
  (`internal/adapters/git`), and the envtest containers "Approval rules, by the Unit a change is for", "Approval rules, by
  who may change settings" and "Problem reshape" pass.
- `ui/src/model/changeRules.test.ts`, `ui/test/server.test.mjs` and `ui/test/crew-choices.e2e.mjs` pass.
- The chart's copy of the policy equals `config/policy/` (`test/chart`).

Evidence: [a-split-keeps-its-rules.txt](../../screenshots/a-split-keeps-its-rules.txt).
