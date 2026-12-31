# A CI runner's place comes back

Issue [#1023](https://github.com/JairJosafath/thopus/issues/1023). Written 2026-12-30.

## Goal

No pod holds a project's place for a CI runner for good without taking jobs, and a cluster check that fails leaves
what is needed to say why.

## What was found

A pool kept a pod as live until it ended. Two kinds never end: one that doesn't start (its image can't be pulled, no
node has room), and one that runs while the Git host no longer lists its runner. With a pool of one, every job of that
label then waits, and the Task said it was "queued behind other jobs" with none ahead.

Neither was seen on a cluster. The cause found for the stall that led here (*Cluster Checks* of #998) is #1022: a project whose
reconcile fails makes no pod at all, and this rule can't help there.

## Decisions

- **The rule is `model.RunnerPlace`,** a function of what the pod and the host's list say. The Project's reconcile
  applies it (`keepsPlace`).
- **30 minutes to start,** as a setting, `--ci-runner-start-limit`: the go runner's image is some GB and its build
  cache 3 GB more, and a pod replaced halfway begins again.
- **5 minutes unlisted.** The host drops a single-job runner when its job ends, before the pod ends, and one that just
  registered may not be in the list read before. The pod remembers since when, so an operator that restarts goes on
  counting. This isn't a setting: it depends on no install's network or size.
- **A runner with a job stays, and a list that couldn't be read changes nothing.**
- **It counts as a failure of the pool's,** so the backoff of #1699 holds a pool whose image never comes.
- **The pool looks every 5 minutes:** nothing in the cluster changes when the host drops a runner.
- **The Task's message no longer says other jobs are ahead.** The host counts all its runners, also those that take no
  job of this project, so the operator can't know.
- **A cluster check that fails saves the state at once,** before the next check, without a Secret's values.

## Known by

- `TestRunnerPlace1023` in `internal/model`, `TestPoolPlacesComeBack1023` and the spec "replaces a pod whose runner
  its Git host no longer lists" in `internal/controller`.
- `hack/cluster-checks_test.sh`, "a failed check saves what the cluster was doing".

## Not done

A runner that is listed, offline and idle keeps its place. The host may list one as offline just after its own restart.
