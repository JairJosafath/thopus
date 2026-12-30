# A repository counts once its Unit was made there

Written 2026-12-30.

**Status (2026-12-30): done.**

## Goal

One rule says which repositories are a project's: a repository counts once its
Unit was scaffolded or adopted there. Everything the operator does for a Unit
in a repository goes by it.

## Decisions, and why

1. **`model.MadeRepository` is the rule,** and the controllers ask it through
   `madeIn`, `madeWhereNamed` and `unitRepository`. `status.scaffoldedPlace`
   says where; for a Unit that went `Ready` before the operator recorded it,
   `status.repositoryURL` does, and the operator then records the place. So an
   install goes on as it is, whatever release scaffolded its Units.
2. **`status.repositoryURL` is set with `Ready`.** Until then the
   `RepositoryCreated` condition says the address, and the UI links it.
3. **The operator keeps its own secret and hook to the same list.** It removes
   `THOPUS_READ_TOKEN`, by name, and the hook at its own address from a
   repository a Unit names and wasn't made in. It touches nothing else there.
4. **A reshape's source** that no Unit is in any more is read while its main
   holds the `.thopus.yaml` naming the project and the Unit.
5. **No CRD changes.** The fields are there already.

## Tests

`TestMadeRepository` (the rule), `TestRepositoriesCountOnceTheirUnitIsMade`,
`TestMadeWhereNamed` and `TestSettleAddressOfAMove` (statuses of this and older
releases), the specs "The repositories that count as a project's", and the
adapters' `TestRepositoryActionsSecret418`, `TestEventsOnGitHub` and
`TestEventsWithoutGroupHooks299`.
