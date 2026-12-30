# A CI runner with room for a Standard's own check

Issue [#953](https://github.com/JairJosafath/thopus/issues/953). Written 2026-12-30.

## Goal

A Python service with ordinary numeric packages passes its own `make check` on a default install. When a check is
killed for memory all the same, the message says what happened and what helps.

## What was measured

The project of the issue: `python-fastapi` and `python-standard` as they render, plus `numpy`, `onnxruntime`,
`tokenizers` and `pyarrow` and a module and a test that import them. It ran outside a cluster, as the CI pool's pod
runs it: a cold checkout on tmpfs with uv's cache and Python in it, a `/tmp` on tmpfs, all in one memory cgroup. The
numbers and the script are in [runner-memory-953.md](../screenshots/runner-memory-953.md).

| Project | Peak | Step | Processes | Files in memory |
| --- | --- | --- | --- | --- |
| the template alone | 490 MiB | mypy | 205 | 285 |
| with the four packages | 1087 MiB | mypy | 417 | 670 |

- **It is the container's limit.** At 1 GiB the kernel kills mypy, with the words of the issue:
  `make: *** [Makefile:37: typecheck] Error 137`. It fails at 1100 MiB too, and passes at 1536 MiB and 2 GiB.
- **Files are more than half of it.** The workflow keeps uv's cache, its Python (108 MiB) and the packages in the
  checkout, which is in memory so that it doesn't stall the node's disk, and that counts against the limit.
- **`numpy` costs most**, 311 MiB: mypy reads its types, which doubles mypy's own memory, and its files add about
  100 MiB. Then `pyarrow`, 185 MiB, all files. `onnxruntime` adds 78 MiB to the `numpy` it brings, `tokenizers` 25.

## Decisions

1. **The message names both causes.** The operator can't tell the runner's own limit from a machine that ran out:
   - The job's log says `Error 137` in both cases.
   - The pod's `OOMKilled` doesn't settle it. With cgroup v2 it follows the kernel's `oom_kill` counter, which
     counts a kill for the machine's sake as well.
   - A runner outside the pool, such as GitHub's, has no pod to read.

   Three kills in one round point to the limit, but don't prove it.
2. **Plain words where a person reads them, the setting where an administrator looks.** The Task and the comment on
   the issue say that the runner needs more memory, and who can give it. `runners.base.resources.limits.memory` is in
   *Troubleshooting* and *Conditions*. "Run fewer jobs at once" is gone: a runner takes one job at a time, so
   fewer jobs give that one no more of its limit.
3. **`RunnerLost` names memory too.** Where the kubelet has the kernel kill a container as a whole, its default with
   cgroup v2, the runner dies with mypy, the log is cut off, and the same cause ends as `RunnerLost`. This and the
   counter in decision 1 were read (the kubelet's `singleProcessOOMKill`, the kernel's `memory.events`, containerd's
   `pkg/oom/v2`) and not tried on a node.
4. **The default becomes 2 GiB** for `runners.base`, the runner that `python-standard` uses. 1536 MiB passes this
   project with 449 MiB to spare, but the runner's own process isn't in the measurement, and one more package of
   `pyarrow`'s size takes 185. The request stays at 128 MiB.
5. **The volumes stay as they are.** The pool's checkout may hold 2 GiB. The shared runner's `workSize` of 512 MiB is
   too small for this project, but it only checks the templates.

## What 2 GiB costs a small machine

| | With 1 GiB, before | With 2 GiB |
| --- | --- | --- |
| Memory requested, which decides if a pod fits | no change | no change |
| Limits of all runners, one project | 28 GiB | 30 GiB |
| Limits of each further project's runners | 13 GiB | 14 GiB |

The quickstart (one project, 8 GiB) and the dedicated install set no limit of their own for this runner, so both get
the new default. A limit reserves nothing: a job that stays under 1 GiB uses what it did before, and one that needs
more failed before. The price is that a heavy Python check can take up to 1 GiB more while it runs. The limits add up to
far more than 8 GiB already, and one `go` job may take 6. On a full node, a pod far above its request is among the
first that Kubernetes ends.

## A lighter check

mypy writes a cache into the checkout that no later job reads. With `MYPY_CACHE_DIR=/dev/null` in the workflow's
*make check* steps the peak falls from 1087 to 955 MiB, and mypy checks the same files. That passes at 1 GiB, with
only 69 MiB to spare, so it goes with the higher limit and doesn't replace it.

## Steps

1. The message, the docs and the measurement: the pull request that adds this plan.
2. **The owner:** `runners.base.resources.limits.memory: 2Gi` in `dist/chart/values.yaml`, and the same in
   `config/runner/base.yaml`, which mirrors it. Done; `TestBaseRunnerHasRoomForAPythonCheck953` in `test/chart` holds
   both and the projects' pool to it.
3. The next version of `python-standard`: `MYPY_CACHE_DIR=/dev/null` in its check workflow, for Gitea Actions and
   the other CI systems. Done in v1.19.0 ([#967](https://github.com/JairJosafath/thopus/issues/967)); the other
   Standards need no change ([mypy-cache-967.md](../screenshots/mypy-cache-967.md)).

Done when the check of the issue's project passes on a default install.
