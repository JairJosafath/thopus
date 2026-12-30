# A Problem plans in a repository made for it

Written 2026-12-30.

**Status (2026-12-30): done.**

## Goal

A Problem's own repository is one the operator made for that Problem, as a
Unit's is one it was made in
([units-count-once-made.md](units-count-once-made.md)). Any other stays as it
is, and two projects that share an owner and a Problem's name have a repository
each.

## Decisions, and why

1. **The repository's description says whose it is.** Every release that has
   Problems made it with the same words, which name the project and the
   Problem, so an install goes on as it is. An agent's account may push
   branches and never change a repository's settings.
2. **The second gets a name of its own,** `problem-<name>-<hash>`, instead of
   stopping: everything that works in the repository reads its name from
   `status.repositoryURL`. It is the same for every repository the operator
   didn't make for this Problem, so the operator needn't tell whose it is.
   With both names taken, a person chooses.
3. **A description that a person changed** leaves the repository the
   Problem's, while `status.repositoryURL` names it, the description isn't
   another Problem's and main began with the operator's commit.
4. **A Problem that leaves a repository** takes its bot, its hook and its
   Units' slices along, and touches nothing else there.
5. **Outside accounts' access moves with their Unit.** What another Unit gave
   the same account in the old repository stays.
6. **No CRD changes.**

## Tests

`TestProblemRepositoryApart`, `TestProblemRepositoryDescriptionStays`,
`TestAProblemLeavesARepository`, `TestTheHookFollowsAProblemsRepository`,
`TestGitEventOfAProblemWithARepositoryApart`,
`TestAMovedUnitLeavesWhatAnotherUnitGave`, the specs "Problem repository" and
"follows a Unit that moves", the Git hosts' contract ("says what a repository
was made as"), and on a real Gitea `TestGiteaAgentAccountsIntegration`.
