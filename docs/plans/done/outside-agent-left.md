# Work whose outside agent left the crew

Issue [#985](https://github.com/JairJosafath/thopus/issues/985). Written 2026-12-30, built the same day.

## Goal

When a crew stops naming somebody's own agent, its work goes on with the crew's new agent or ends and says so, and
nothing else waits on it for good.

## What happened before

Run on the code before the change, with `parallel` 1: the Task stayed `Implementing`, `ExternalNotAllowed`, and the
Crew said *1 ready issue waits for a free place* for good. An open pull request stood still the same way, and a
triage held up every later one.

## Decisions

1. **The Task ends and its issue starts again,** instead of the Task getting another agent. `agentRef` can't change:
   the runs, the cost and the offers of a Task are one agent's. A try that continues an open pull request
   exists already.
2. **It waits the Agent's `graceMinutes` first,** 5 by default. A slip in a form, put right a minute later, costs
   nothing: no `ended` is posted while it waits, so the claim stands. The grace is the setting that already
   says how long a silent agent gets, so there is no new one.
3. **What is handed in goes on.** A pull request needs its agent only when the reviewer asks for more. Then the Task ends
   at once if the grace is past. A `done` posted before the operator saw the drop is taken; a later one counts only once the
   agent is named again.
4. **The next try goes on from what was pushed:** the open pull request with its feedback, as before, or now also the
   branch when there is no pull request. The offer to another outside agent names that branch, and `thopus` clones
   it.
5. **It costs no try.** Nobody's work failed. Triages count the same.
6. **The Crew starts it again by itself** when it names somebody for the job. Without one, such as a crew that has no
   spec writer now, the issue goes to a person.
7. **The time of the drop is a condition,** `AgentNamed`, so no CRD changes. It also tells a crew's work from a Task
   made by hand that no crew ever covered, which waits as before.
8. **The end is read live.** Before it ends anything the operator reads the Crews from the API server, not its cache.

## Done when

`internal/controller/task_agent_left_test.go` passes; the output is in
[outside-agent-left-985.txt](../../screenshots/outside-agent-left-985.txt). Not tried with a real agent on a real host.
