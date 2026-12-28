# The repository, now that it is public

The review of #868, on main at d4d714a62, 2026-12-28. It is a list of findings, the most valuable first. This
page changes nothing itself. The pull request that brought it does finding 14, #872 half of finding 10,
and #874 mends a shell test that failed now and then.

## In short

- **No live credential was found.** `make secrets-scan` over 5,825 commits, those of closed pull requests
  included, gave two hits. Both are `curl -u` with two shell variables, in a commit that is not on main.
- **Four clicks matter most:** the settings of findings 1, 2 and 3.
- **CI minutes no longer cost anything.** What is left to save is waiting and false alarms.
- **A clone is large because of pictures.** Removing them from main is safe and gives most of the gain.
  Rewriting history is not worth it.

## Findings

*Who* is an agent, the owner's **yes** (a reserved path, then an agent can do it) or the owner's **clicks**.

| # | What | Evidence | Cost | Advice | Effort | Who |
| --: | --- | --- | --- | --- | --- | --- |
| 1 | Main accepts a pull request with red or no checks. | Ruleset `protek-main` (26948045) has `deletion`, `non_fast_forward` and `pull_request` with 0 approvals; no `required_status_checks`. `.github/required-checks` is read only by `hack/lib/github.sh land`. | One wrong click or one agent that skips `land` puts a broken change on main. | Require `Secrets` now. **Don't** require the whole list, as [the launch plan](open-source-launch.md) says: see [below](#1-required-checks). | 1 min; a gate for the rest is half a day | clicks, then agent |
| 2 | A self-hosted runner would be open to strangers. | `docs/dev/devices.md:626` accepts root on the device "for a private repository with one owner". The guard is `head.repo.fork && 'ubuntu-latest'` in each workflow, but a fork's pull request runs the fork's copy of the workflow, so the fork can remove it. The last runs were all on GitHub's runners. | Root on the owner's machine, with its logins. GitHub: self-hosted runners ["should almost never be used for public repositories"](https://docs.github.com/en/actions/reference/security/secure-use). | Keep `RUNS_ON` unset, remove any registered runner, ask approval for every outside contributor. Later remove `hack/gh-runner` and the expression. | 3 min; removal a day | clicks, then yes |
| 3 | Three free safety settings are off. | API: `secret_scanning`, `secret_scanning_push_protection` and private vulnerability reporting are all disabled. [SECURITY.md](../../SECURITY.md) sends reporters to the button that isn't there. | gitleaks sees a key only after it is public. A reporter has no private way in but a profile. | Turn all three on. | 2 min | clicks |
| 4 | 154 MB of pictures as evidence, most of them named nowhere. | `docs/screenshots` has 756 pictures; the file names of 684 (140 MB) appear in no text file (some plans name only the folder or a pattern). 641 were added in December. | A clone with all branches is 281 MB, and `--depth 1` still 175 MB, for every CI job, agent and contributor. | **Done** in [#880](https://github.com/JairJosafath/thopus/issues/880): 783 pictures are deleted, all that nothing uses today. The advice was: delete the unnamed ones from main; history keeps them. Without any of these pictures the newest commit packs to 31 MB. | 1 to 2 hours | agent, by a yes |
| 5 | The rule that makes finding 4 grow is still there. | `AGENTS.md`: "save evidence in `docs/screenshots/`". | At December's pace, over 100 MB a month. | **Done** in #880 ([Evidence](../dev/evidence.md)): text evidence stays in Git. Pictures go in the pull request's text, or in a run's artifact. | 30 min | agent, by a yes |
| 6 | Red runs on main that no change caused. | In the [sample](#ci-measured), *Tests* failed four times on main: the same spec twice, on two unrelated changes (`problem_request_sources_test.go:507`); a failed download of envtest; and a real race, which #859 fixed the same day. | An owner who learns that red often means nothing misses the one that does. | **Done** in #875: the spec's plan reached the operator before its cache had the Compute the plan names. | done | agent |
| 7 | *Real model* makes a pull request wait an hour. | Median 59.5 min for a run that passes, the slowest check of a pull request. Of the last 70 runs 50 were cancelled by a newer push and 17 passed. | An hour for each change to the agent runner. Its test files start it too. | Leave `internal/agentrunner/**/*_test.go` out of its paths, and start it when the pull request leaves draft. What is lost: a late answer on a draft. This narrows a check, so it is the owner's to decide. | 30 min | yes |
| 8 | CI builds its tools again on each run. | *Lint*: "Check linter configuration" took 52 to 69 s in four runs. One log shows the build of golangci-lint and its plugin, then 0.1 s of checking; `controller-gen` took 25 s more. | About 1.5 of *Lint*'s 7.4 min, and one more download that can fail. | Cache the built tools (`.dev/make/bin`) with `actions/cache`, keyed on the `Makefile` and `.custom-gcl.yml`, and build all of them on a miss. A new key for `setup-go`'s cache is not enough (#873, closed): the first run fills it, and one without a Go change would leave it thin. **Done** in #875, for *Tests* too, with `go.mod` in the key. | done | agent |
| 9 | Nothing runs every test between releases. | `test.yml:19` and `lint.yml:10`: each run is partial, "only a release" runs all. Release's full check takes 30 min. | A wrong selection shows up on release day. | Run `make check FORCE=1` weekly on `ubuntu-latest`. It is free now. `hack/check-workflows.sh` forbids `FORCE` outside *Release* (#127), so that rule must allow this one workflow. **Done** in #886: *Weekly full check*, on Wednesdays. | done | yes |
| 10 | Two workflows were made manual to save minutes. | `test-e2e.yml:3`: "costs too much and keeps failing"; it has 0 runs. `test-chart.yml` has 1 run, 7 min, passed; its text plans for two CPUs, a public repository gets four. | A check nobody runs is no check, and it still has to be maintained. | *Test Chart* weekly: #872 does it. Run *E2E* once by hand: fix it, or delete it where *Cluster Checks* covers it. | E2E unknown | agent; dropping E2E: yes |
| 11 | The plans for paid hosting are public. | [hosted-dedicated.md](hosted-dedicated.md) and [open-and-hosted.md](open-and-hosted.md): the offer, its order and other companies' prices. No customer, account number or price of ours; `deploy/dedicated/prices.example.yaml` says its numbers are made up. | Competitors and customers can read the strategy. It is no leak: decision 1 says everything is open. | Keep the technical plan. Move *For the owner* and later prices to a private repository. What was public stays in history. | 1 hour | agent, by a yes |
| 12 | A linter plugin is not pinned. | `.custom-gcl.yml:11`: `version: latest`, while the rest is pinned by version or digest. | A new release runs in CI and on the owner's machine unseen, and can turn main red. | `version: v0.11.0`, the newest today. **Done** in #886, and `hack/check-linter-plugins.sh` holds it. | done | yes |
| 13 | Agents read a very long spec. | [design.md](../design.md) is 43,211 words, and `AGENTS.md` sends every change in behaviour there. | Tokens and time in each session that reads it whole. | Split it by subject, with a short index that says which part a task needs. | 1 to 2 days | agent |
| 14 | Generated files fill the diff of a pull request. | CRDs exist twice (`config/crd/bases`, `dist/chart/templates/crd`); `docs/site/_vendor` has 199 files. | A reviewer scrolls past them. | **Done here**, in `.gitattributes`. GitHub folds them; one click opens them. The RBAC role stays unfolded. | done | agent |
| 15 | `hack/lib/github.sh` does what GitHub does. | 3,270 lines, and 2,324 of tests; `hack` and the rest hold 36,357 lines of shell. Waiting for checks and merging is GitHub's auto-merge, which is off. | Each change to the way of working is a change to a large shell program. | After finding 1's gate, turn on auto-merge and drop the waiting and yolo parts. Keep the issue rules. | 1 to 2 days | yes |
| 16 | Branches with work stay behind. | 17 branches besides main, each with commits main lacks, so [Branch hygiene](../../.github/workflows/branch-hygiene.yml) keeps them; the oldest two are of 2026-12-09. *probe-361* is still listed under Actions, though its file is gone. | A stranger can't tell what is alive. | Delete those whose issue is closed; disable *probe-361*. | 15 min | clicks |
| 17 | The empty wiki and Projects are on, Discussions off. | API: `has_wiki` and `has_projects` true, `has_discussions` false. No topics on the repository. | Places without an answer. A question has to become an issue. | Wiki and Projects off. Discussions only if the owner will read them; issues are enough until there are users. | 1 min | clicks |
| 18 | `make check` runs its quickest checks last. | `hack/check.sh:89`: `lint` and `validate-yaml` come before `license-headers` (3 s), `names` (1 s) and `doc-links` (3 s). | A missing license header shows after about ten minutes, for a person and for an agent. | Run the three first. **Done** in #886. | done | yes |
| 19 | The first run tells a newcomer little. | See [the trial](#as-an-outside-contributor), steps 3 and 5. | "Passed" on an empty change, and a bare 403 when GitHub's anonymous limit is used up. | Say in DEVELOPMENT.md that a clean clone skips every step; let `hack/k8s-openapi.sh` name the limit and `GITHUB_TOKEN`. | 1 hour | agent, by a yes |

### Looked at, and fine

- **Dependabot's limit of two** holds per ecosystem, and updates come grouped, so it holds little back. Its
  reason (busy runners) is gone; fewer pull requests is still right for one owner.
- **The runs on a push to main** repeat a pull request's checks: 1,472 of the sample's 6,933 minutes for the six
  largest workflows. They cost nothing, one of them found the race that #859 fixed, and they keep CodeQL's view of main and the Go cache fresh. Until finding 1 is
  done they are also the only check on what skipped `land`.
- **`hack/reader`** (120 Markdown files) is a measurement with its input and results; its Go tests use it. It is
  small.
- **`docs/site/_vendor`** is 1.1 MB and lets the docs build without a download. **`docs/plans/done`** is text and
  small; it is history, and nothing sends an agent there by default.
- **Workflow rights:** no `pull_request_target`, `permissions: {}` at the top, actions pinned by commit.
  OpenSSF Scorecard gives 7.2, with 10 for both points.
- **Larger runners** need an organization on a paid plan. Free for this repository: 4 CPUs and 16 GB on Linux,
  `ubuntu-24.04-arm` included, 20 jobs at once, 5 of them on macOS
  ([runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners),
  [limits](https://docs.github.com/en/actions/reference/limits)).

## Exactly what to click or change

### 1. Required checks

*Settings → Rules → Rulesets → protek-main → Require status checks to pass → Add checks →* `Secrets` *→ Save*.

`Secrets` is the only check that every pull request starts. The others have `paths`, and
[GitHub leaves a required check pending](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/collaborating-on-repositories-with-code-quality-features/troubleshooting-required-status-checks)
when its workflow is skipped by path: requiring *UI* would block every pull request that doesn't touch the UI.
So the second step is one small job, *Checks*, that starts on each pull request, waits for whichever of
`.github/required-checks` started, and fails when one failed. That one can be required.

### 2. Runners

1. *Settings → Secrets and variables → Actions → Variables*: `RUNS_ON` must not be there.
2. *Settings → Actions → Runners*: the list must be empty.
3. *Settings → Actions → General → Approval for running fork pull request workflows*: **Require approval for all
   external contributors**.

This session's network refuses these three pages of the API, so their present state is not checked.

### 3. Security settings

*Settings → Security and quality → Advanced Security*: **Enable** beside *Private vulnerability reporting*, then
**Enable** beside *Secret Protection*. *Push protection* is a setting of its own there; check that it is on too.

### 12. The linter's plugin

Done in #886. In `.custom-gcl.yml`:

```diff
-    version: latest
+    version: v0.11.0
```

## The size of a clone

| What | MiB |
| --- | --: |
| A full clone, all branches | 281 |
| `--filter=blob:none` | 182 |
| `--depth 1` | 175 |
| The newest commit, without the pictures in `docs/screenshots` | 31 |
| Main's whole history today | 274 |
| Main's whole history without any picture and without a `thopus` binary committed once | 39 |

**Advice: don't rewrite history.**

- **It would save** about 235 MiB, once per full clone, which took 8 seconds here.
- **It would break** the hash of nearly every commit: the release tags and what is signed for them (signatures and
  provenance name a commit), every hash in the docs and issues, every open branch, clone and worktree.
- **It would not remove anything from GitHub** by itself: the refs of closed pull requests keep the old objects
  until GitHub's support clears them.
- Finding 4 gives a shallow or a blobless clone most of the gain and breaks nothing. If the owner ever wants the
  rewrite, it is cheapest now, before there are forks (0 today).

## CI, measured

The API's runs of 20 to 27 December: 3,688, of which the first 600 of each day were read, 1,614 in all. So the
shares hold for the sample, not the exact week. Minutes are from a run's start to its end.

| Workflow | Runs in the sample | Minutes | Share | Median of a passing run | Lost if it were dropped |
| --- | --: | --: | --: | --: | --- |
| Tests | 168 | 1,431 | 21% | 12.1 | the Go and envtest rules; nothing replaces it |
| CodeQL | 177 | 1,072 | 15% | 7.0 | security findings on a pull request; a weekly scan would still find them, after the merge |
| Lint | 204 | 1,031 | 15% | 5.8 | layering, YAML and shell tests |
| Real model | 37 | 958 | 14% | 59.5 | the only run of the real CLI |
| Docs check | 149 | 618 | 9% | 4.1 | broken docs pages before a merge |

Outside a pull request's daily path, *Release* is the slowest, with a median of 72 minutes. *Secrets* is the most
repeated workflow, 1,316 runs since the start, at 0.8 minutes each. Cancelled runs took 1,134 of the sample's
minutes. A job waited 6 seconds for a runner (median of 83 jobs; the longest 21), so there is no queue to shorten.

## As an outside contributor

A fresh clone, then only what [CONTRIBUTING.md](../../CONTRIBUTING.md) and [DEVELOPMENT.md](../dev/development.md)
say, on Linux:

1. **The clone** took 8 seconds, for 281 MiB.
2. **`./dev setup --lite`** installed zsh, Go and Node, and stopped at `uv`: this session's network refuses the
   releases page of other projects. That is no fault of the repository; the *macOS* workflow runs the same command
   on GitHub's machines. The rest was run without what comes after it (`uv`, `jq`, `fzf`, `kubebuilder`).
3. **The first `make check`** says "passed" in 12 seconds and skips every step, since nothing changed.
   [DEVELOPMENT.md](../dev/development.md) presents it as the check that the setup works, but it shows nothing.
4. **A one-function change** in `internal/model` selected 52 packages. On 4 CPUs, from cold and with other work
   beside it: `vet` 2m15s, `lint` 6m48s, then `validate-yaml` stopped after 3m39s.
5. **`validate-yaml` asks GitHub's API** for the Kubernetes schemas (`hack/k8s-openapi.sh`). Here the network refused
   it. An outsider without a token shares GitHub's limit for anonymous calls, and the message is only
   `curl: (22) ... 403`. This stops the check before any test has run.
6. **The remaining steps**, run by name: `license-headers` failed, rightly, on the new file, and takes 3 seconds. In a
   plain `make check` it comes after `lint`, so the contributor hears of it after ten minutes. With the header it
   passed, and so did `names` and `ui-test` (1m13s).
7. **`test`** took 17m28s and failed in one package. The controller suite passed, its two halves in 12m40s and
   15m27s. `features` failed: `TestInstallVerifiesTheDownload` found temporary files that `install.sh` should have
   removed. This session puts a guard in front of `rm`, which is the likely cause; it was not run without the guard,
   so that is not proven.

So what is written is enough to build, lint and test a change. No `make check` went green from start to end here:
the network stopped steps 2 and 5, and step 7 has its one failure. Finding 18, done since (#886), and
finding 19 are what would make it less rough. A fork's pull request gets the same checks once the owner lets it run; none needs
a secret.
