# A first run in five minutes (#610)

Step 4 of [open-and-hosted.md](../open-and-hosted.md), which took over what was
open of #53. Done before this plan: `hack/quickstart.sh` (Docker only, pinned
`kind`, `kubectl` and `helm` with checksums, the stand-in Problem, the UI
forwarded, `--down`), README's first screen, and the guide cut into pages.

**Status: built (2026-12-09); a person's check is left.** Every step is
merged (#621), #610 is closed, and the plan moved to `docs/plans/done/` on
2026-12-23. What is left is the run on a person's Linux, macOS and WSL
machine, #365, and a run of `--key` with a real key, both at the end under
*Left for a person*.

## Goal

One command on a machine with Docker that never ran thopus ends, within
five minutes, in a running thopus that has taken an idea to a merged change
on the stand-in Agent, with no key; the same command given a model key does
it with a real agent, and the key never enters a sandbox. README states the
time it measured and where it comes from, and *Verify Release* runs the
script itself for each release it checks.

## Steps

1. **The script ends at a merged change, timed.** It waited for the
   Problem's plan and then said a merge would follow. It now waits for the
   first Implement Task of the project to be `Merged`, ends at once on a
   Problem that is `Failed` or `NeedsInput`, prints the time from the
   command to the merge, and notes each step's end in
   `THOPUS_HOME/timings` (`cluster`, `chart`, `planned`, `merged`).
2. **A key swaps the stand-in for the chart's Agents.** `hack/quickstart.sh
   --key` asks for a Claude token or an Anthropic API key without echo;
   `THOPUS_MODEL_KEY` gives it without a terminal. The script puts it, on
   stdin, into Secret `claude-credentials` of `thopus-system` before the
   chart, as `CLAUDE_CODE_OAUTH_TOKEN` (a token, `sk-ant-oat…`) or
   `ANTHROPIC_API_KEY`, and applies `config/samples/problem/first-run.yaml`,
   a Problem on the chart's Agents `planner`, `implementer` and `reviewer`.
3. **A workflow times it on GitHub's hosted runner.** `quickstart.yml` runs
   the script as README gives it, the runner's own `kind`, `kubectl` and
   `helm` hidden so it downloads its pinned ones, and writes the timings to
   the job summary. It runs on pull requests that change the script or the
   workflow, every Wednesday, on demand, and from Verify Release.
4. **Verify Release runs the script.** A job of verify-release.yml calls
   `quickstart.yml` with the release's tag, next to its install, multinode
   and upgrade checks, which stay as they are.
5. **README states the measured time,** with the run it comes from, and
   [docs/getting-started/quickstart.md](../../getting-started/quickstart.md)
   gives the second command.

## Decisions

- **The key goes where the guide's step 2 puts it, and nowhere else.** The
  chart's Agents name the shared Secret `claude-credentials`; the model
  proxy mounts it in `thopus-system` and adds the key to the agents'
  requests, and a sandbox never holds it (docs/design.md, the `secrets`
  skill). The script stores it before `helm upgrade --install`, so the proxy
  starts with it; the proxy reads the mounted file, so a later key reaches
  it too. The key is in no argument (stdin to `kubectl create secret
  --from-file=…=/dev/stdin`), in no output, and the script unsets
  `THOPUS_MODEL_KEY` before it runs anything.
- **The key's kind is read from its prefix.** A Claude token starts
  `sk-ant-oat`; anything else is taken as an API key. The proxy reads the
  token first, then the key, so both work; one name per kind keeps the
  command a single flag.
- **`--key` asks; it never takes the key as an argument.** An argument lands
  in shell history and `ps`. Without a terminal, `--key` refuses and names
  `THOPUS_MODEL_KEY`. The time to type the key isn't counted.
- **The real Agents get a Problem of their own,** `first-run`, whose idea is
  small on purpose (one Unit, one issue): the first run costs a few minutes
  of a model, and the stand-in's Problem keeps the name the guide and Verify
  Release wait on.
- **"A merged change" is the first Implement Task in `Merged`.** The plan's
  own Task isn't a change to a Unit; the project namespace is the
  quickstart's own, so any Implement Task there is the Problem's.
- **The time is measured where a stranger's isn't: GitHub's hosted
  runner,** today 4 CPUs and 15 GiB (the job summary names what it had).
  The job runs
  on the literal `ubuntu-latest`, an exception in
  `hack/check-workflows.sh` like Scorecard's: on a device the number would
  be the device's. Freeing the runner's preinstalled SDKs is outside the
  clock; downloading `kind` and `helm` is inside it. The runner's `kubectl`
  is in `/usr/bin`, which can't leave `PATH`, so the script uses it and the
  job says so in a warning: its download, a few seconds, isn't in the number.
- **One node gets the runners' requests Verify Release gives a hosted
  runner.** The first timed run planned in 2m50s, then sat 30 minutes with
  the stand-in's change in `Checking`: a go CI job's pod was `Pending` on the
  4-CPU node, under the chart's requests (500m and 1Gi a go job, a CPU and
  2Gi the image runner). The quickstart's tuning now sets the go, go-release
  and image runners to 100m and 128Mi, as Verify Release has for a hosted
  runner, and a failed run describes its pending pods.
- **No login.** The workflow passes no `GHCR_USER`/`GHCR_TOKEN`: the
  published packages are public, and a run that needed a login would be
  the regression.
- **The workflow is reusable rather than a step of Verify Release's
  matrix,** so a pull request that changes the script runs it too, and
  Verify Release's own checks don't change while #605 reruns them.
- **README states the number the workflow measured, with the run.** If it
  is over five minutes, README says so: the measurement is the claim, the
  five minutes the goal.

## Done when

- `hack/quickstart_test.sh`: no key ends at a merged change with the
  timings; a key is stored as the right Secret key before the chart, in no
  argument and no output, and Problem `first-run` names the real Agents;
  `--key` without a terminal refuses; a failed Problem ends the wait.
- `hack/check-workflows_test.sh`: `quickstart.yml` alone may run on the
  literal hosted runner.
- The Quickstart workflow's run on this plan's pull request reached a
  merged change, and README states its time and links it: **3m53s**,
  [run 48406822181](https://github.com/JairJosafath/thopus/actions/runs/48406822181)
  (cluster 45 s, chart 145 s, plan 186 s, merge 233 s, thopus 0.33.1). The
  run before it, without the runners' requests, planned in 170 s and never
  merged (run 48399984585).
- Verify Release has the quickstart job. Its first run, for v0.33.2, passed
  on 2026-12-23
  ([run 51355881039](https://github.com/JairJosafath/thopus/actions/runs/51355881039)).
- Step 4 is marked in [open-and-hosted.md](../open-and-hosted.md).

## Left for a person

The run on macOS and on Docker Desktop, as in WSL, with 8 GiB free (#365; the Quickstart
workflow is the Linux run, from a file and from a pipe, to `--down`), and a run of `--key` with a real key, which no CI here holds.
