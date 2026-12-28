# Harness choice: harnesses, approaches, and benchmarks that decide

GitHub issue #547. Written 2026-12-08 from main at 5928606. It builds on
[harnesses.md](../harnesses.md) (#58, which made the harness table), on
[measure-and-improve.md](measure-and-improve.md) (Scorers and
Benchmarks) and on #546, the report on what fills each agent's context.

**Status: done (2026-12-09).** Every step, #549 to #559, is merged, and
the plan moved to `docs/plans/done/`. What only a person can check is at
the end, under *Left for a person*.

## Goal

A user picks, for each Agent, the agent program it runs (the **harness**)
and how that program is run for its role (the **approach**), and decides
between choices on numbers: a Benchmark runs the same work under two or
more choices and reports quality, cost, time, tokens and each role's fixed
context overhead, measured from the harness's own output, each with its
uncertainty. #546's findings are the first approach besides the harness's
own defaults, `lean`.

## Where we stand (main at 5928606)

**Harnesses.**

- `Agent.spec.harness` is `claude-code` (the default), `codex`
  (experimental: built from its documentation, no recorded run), `stand-in`
  or `external` (`api/v1beta1/agent_types.go`). `internal/agentrunner/harness.go`
  is the table thopus-agent picks from, and a test holds the table, the
  enum and the runner's check to each other
  (`TestTheHarnessEnumIsTheRunnersTable`).
- OpenCode and the Gemini CLI wait for a person's recorded run
  ([harnesses.md](../harnesses.md), steps 6 and 7, decision 11). That still
  holds, and this plan adds no harness. Each new harness is an entry in
  that table.
- `internal/harness/` (`claudecode`, `codex`, `harnesstest`) is the lead
  runtime's: the files a person's own Claude Code session gets in the
  no-cluster mode. #545 removes that mode, and `internal/harness/` with it.
  One part of it is worth keeping: `claudecode.roleTools`, the tools per
  role (#337). Step 2 rebuilds it in `internal/model` for the operator's
  runner.

**How the operator runs a harness today.** Every role runs Claude Code the
same way (`internal/agentrunner/claude.go`):

```
claude -p --dangerously-skip-permissions --output-format stream-json --verbose \
  [--model M] (--session-id ID | --resume ID) [--settings guard.json]
```

It gets the full default system prompt and every built-in tool, including
the web tools. It loads the Unit repository's project settings,
`.claude/agents`, `.claude/skills` and `.mcp.json`. The roles differ only in
the prompt the operator writes. Codex runs `codex exec --json
--dangerously-bypass-approvals-and-sandbox --skip-git-repo-check` for every
role and loads `AGENTS.md` by itself, which the prompt then asks it to read
again.

**What #546 found.** The environment is clean (no user config, plugins,
memory or MCP servers in the image), but the harness is untuned:

- read-only roles (triager, reviewer, verifier, judge) can edit files;
- every role carries every tool's schema, an estimated 15-25k tokens of
  system prompt and tools that no run had measured (since measured on a small
  model: *Not tested, and who can*);
- three roles get no role guide from any Standard, and the spec reviewer
  gets the code reviewer's;
- the planner inlines a 45 KB guide, all of it even on a tending round;
- `AGENTS.md` and `docs/style/` cost read turns and are read whole;
- the triager is asked to find duplicates with no list of issues;
- fix and send-back sessions start fresh and pay all of that again.

Its eleven recommendations are mapped to steps under
*#546's recommendations* below.

**Benchmarks and Scorers** ([measure-and-improve.md](measure-and-improve.md)):

- **Benchmark.** A `Benchmark` runs the same goals from one pinned commit
  under two to four variants. Each variant is an implementer, a reviewer
  and an optional verifier Agent, repeated, in parallel, within a budget.
  Its Implement Tasks end `Approved` instead of merging.
- **Benchmark status.** For each variant: the approval rate (95% Wilson
  interval), mean rounds, median minutes, median cost, and each named
  Scorer criterion's pass rate. Its `comparison` says "no clear difference"
  while the intervals overlap.
- **Scorers and the record.** A Scorer's judge writes a verdict per
  criterion as a Score Task. Each run records its `agent`, `harness` and
  `model` (`status.runs[]`), and its tokens, including `largestSession`,
  but not how the harness was run or what its first turn held.
- **What a Benchmark lacks.** It reports no tokens, no spread for cost or
  time, and nothing per role.
- **The UI.** The Benchmark page (`ui/src/components/objects/BenchmarkPage.tsx`)
  shows each variant's rates. The UI can't create a Benchmark: it is
  `kubectl apply` of YAML such as
  `config/samples/webshop/benchmark-harnesses.yaml`.

**What's missing**, then:

- a choice of approach, in the API, that the runner honours per role;
- a measure of each role's fixed context;
- a Benchmark that compares cost, time and tokens with their uncertainty,
  and context per role;
- pages that show the choice and the numbers;
- a way to start a comparison without writing YAML.

## Decisions, and why

1. **An approach is a named recipe, `Agent.spec.approach`, not free-form
   flags.**
   - **The values.** An enum, `default` (what the harness does on its own:
     today's behaviour) or `lean` (#546's findings). The default is
     `default`, so no install changes.
   - **Where the recipe lives.** Each value is an entry in
     `model.Approaches` (`internal/model`). The entry says, per role and
     harness-neutrally:
     - the tool classes: read, write, shell, web, subagents;
     - which setting sources and MCP servers load;
     - which context is inlined, and how much of the open-context slice is
       given.
     The runner turns the entry into the harness's flags.
   - **Why named and not free-form.** Free-form CLI flags would let an
     Agent's author pass `--mcp-config`, `--add-dir` or `--settings` into a
     sandbox, around the fence. A named recipe is reviewed code that holds
     the fence.
   - **Adding an approach.** A new one is an enum value and a table entry,
     a compatible change. A test holds the enum, the table and the runner
     to each other, as it does the harness table.
2. **Per role means per Agent.** A Crew already names an Agent per role
   (implementer, reviewer, triager, spec writer, verifier), and a Scorer
   names its judge. A user who wants a lean triager and a default
   implementer names two Agents.
   - **Why.** An approach that varied by role inside one Agent would need a
     map on the Agent and a second source for each run's record. The Agent
     the run ran as already is that record.
   - **Role-aware recipes.** `lean` itself is role-aware: its triager gets
     read tools, its implementer write tools.
3. **An approach a harness can't honour is refused at admission.** CEL
   allows `lean` with `claude-code` and `stand-in` only. The stand-in
   records it and scripts a smaller first turn, so envtest can see a
   difference.
   - **Codex** stays `default` until a recorded run shows how its tools and
     project docs can be narrowed (harnesses.md, decision 11).
   - **External Agents** take no approach: the factory runs nothing for
     them.
4. **`lean` on Claude Code is these flags and this context.**
   - **Tools per role.** `--tools` with the role's classes:
     - triager: Read, Grep, Glob;
     - reviewer, verifier and judge: no Edit, Write or NotebookEdit;
     - planner: no Bash;
     - every role: no WebSearch or WebFetch.
     If the pinned CLI lacks `--tools`, step 2 uses `--disallowedTools`
     with the rest. `--allowedTools` would do nothing: it is a permission
     list, and `--dangerously-skip-permissions` grants everything anyway.
   - **What it loads.** `--setting-sources project` and
     `--strict-mcp-config` with no `--mcp-config`. The Unit's `CLAUDE.md`
     and `.claude/agents` still load. Its `.mcp.json` doesn't, and no
     `~/.claude` can leak in.
   - **`AGENTS.md`.** It is inlined from the base branch, trimmed by role:
     its *Review rules* go to the reviewer and the judge only.
   - **The open-context slice.** It is capped at 4 KB for the reviewer,
     verifier and judge.
   - **The planner's guide.** It is split by round kind.
   - **Fix and send-back sessions** resume the round's session instead of
     starting a fresh one.
   - **What `default` keeps.** All of today's behaviour, so a benchmark can
     show what lean costs or saves. The design says that under `default` a
     person's `.mcp.json` and `.claude/settings.json` in the Unit's
     repository reach every role, and under `lean` only `CLAUDE.md`,
     `.claude/settings.json` and `.claude/agents` do.
5. **A fix to what every prompt says is not an approach.** Some of #546's
   findings are plain defects of the prompt, whatever the harness is told:
   - the triager's missing list of issues;
   - the missing role guides, and the spec reviewer handed the code
     reviewer's guide;
   - "the rules in `docs/style/` apply" over three framework files;
   - rules said three times;
   - Codex asked to read an `AGENTS.md` it loaded already.

   They are fixed for every approach. An approach is a choice someone could
   reasonably make either way; a defect is not.
6. **The fixed overhead is measured from the first turn.**
   - **What thopus-agent records.** For each run's first main session:
     - `firstTurnTokens`: the prompt of its first assistant turn, input
       plus cache read plus cache write, from stream-json's usage;
     - `promptBytes`: the size of the prompt it wrote to stdin;
     - from stream-json's `system`/`init` line, how many tools and MCP
       servers the harness offered, and the harness's version.
   - **Where it lands.** `status.runs[].context`.
   - **What is measured and what is estimated.** The first turn is
     measured. The overhead, `firstTurnTokens` less the prompt, is an
     estimate, because the prompt's tokens are taken as bytes/4. The pages
     say "about".
   - **Why a Benchmark can compare it anyway.** On the same goal under the
     same approach the prompt is the same, so a difference in
     `firstTurnTokens` between harness versions or settings is exact.
   - **Across approaches.** Lean's prompt carries `AGENTS.md`, so it is
     larger. The Benchmark sets the total tokens of each Task beside the
     first turn, so a saved read turn shows where it is paid.
   - **Codex.** It reports usage per `exec`, not per model call, so its
     first turn is "not reported", never zero.
7. **A Benchmark variant stays a set of Agents.** The Benchmark spec doesn't
   change.
   - **Why.** Comparing `default` with `lean` is two Agents that differ
     only in `approach`, as comparing harnesses is today. An approach
     override on the variant would make one Agent mean two things, and
     each run's record (the approach on the run) needs one source.
   - **Roles.** The roles a Benchmark compares are the ones its Tasks run:
     implementer, reviewer, verifier. The judge is the Scorer's and the same
     for every variant.
   - **Roles no Benchmark runs.** The triager's, spec writer's and
     planner's overhead is measured on every real run and shown per role,
     harness and approach in the Work area.
8. **Cost, time and tokens are compared on medians with an interval.**
   - **The interval.** Each variant's median minutes, cost and tokens per
     Task comes with a distribution-free 95% interval for the median, from
     order statistics: `model.MedianInterval`, the binomial counterpart of
     the Wilson interval the rates use. Below six Tasks it is the whole
     range, and says so.
   - **The comparison.** It names a variant cheaper, faster or leaner only
     when its interval is wholly below the other's. Otherwise it says "no
     clear difference at N runs", as the rates already do.
   - **Why not more statistics.** Mann-Whitney or a bootstrap would be
     more machinery for 2 to 50 Tasks a variant, and less plain to read on
     a page.
9. **The Benchmark status adds and keeps.** v1beta1 is served, and
   `test/compat` holds old fields.
   - **Added per variant:**
     - `minutes`, `costMilliUSD` and `tokens`, each `{median, low, high,
       of}`;
     - `roles`: one entry per role, with the Agent, harness, approach and
       model that ran it, its runs, the median `firstTurnTokens` with its
       interval, the median overhead and the median tokens.
   - **Kept:** `medianMinutes` and `medianCostMilliUSD`, set from the same
     numbers and marked superseded in their comments.
   - **Removed:** nothing.
10. **The UI starts a Benchmark behind `ui.actions`, and edits no Agent.**
    - **The action.** One allowlisted `POST` of a Benchmark from a Unit's
      page:
      - the base is main's head as the page read it, sent as the commit;
      - goals in plain words or issue numbers;
      - two to four variants picked from existing Agents;
      - repetitions, parallel and a required budget.
    - **What stays out of reach.** Creating or editing an Agent, so a lean
      variant is an Agent someone applied; the design's UI actions say
      "editing the model" is out of reach, and an Agent's credentials and
      image are the cluster's to decide.
    - **Samples.** The samples ship a `default` and a `lean` Agent per role
      to compare.
11. **The default stays `default` until numbers say otherwise.** Flipping
    the API's default to `lean` changes every install's agents. It is a
    later change, made on a Benchmark's result that a person ran on a real
    model, and written in the design with the numbers. No agent runs a real
    model, so no step here flips it.

## #546's recommendations

| # | Recommendation | Where |
| --- | --- | --- |
| 1 | Tools per role | step 2, as `lean` (decision 4) |
| 2 | Pin setting sources, strict MCP; decide what reaches agents | step 2, as `lean`; the decision is decision 4 |
| 3 | The triager's list of issues | step 8, for every approach |
| 4 | Split the planner's guide | step 4, as `lean` |
| 5 | Inline `AGENTS.md`, trimmed per role | step 3, as `lean` |
| 6 | The missing role guides; the spec reviewer's own guide | step 6, for every approach |
| 7 | Name the one style file | step 7, for every approach |
| 8 | Remove the prompt and guide duplication | step 7, for every approach, with Codex's double `AGENTS.md` |
| 9 | Resume instead of a fresh session | step 5, as `lean` |
| 10 | Measure the fixed overhead per role | step 1 |
| 11 | Cap the open-context slice per role | step 3, as `lean` |

## Steps

Each is one issue under #547 (#549 to #559), one builder and one pull request with
`make check`. Each adds its part to `docs/design.md`: *Agents and Tasks*
for the approach, and *Measuring the factory* for the measure and the
Benchmark.

1. **#549: Measure each run's context.** *Done.*
   - **What.** thopus-agent's Claude parser reads the `system`/`init` line
     (tools, MCP servers, version) and the main session's first assistant
     turn's usage. It reports them beside the usage it already reports. The
     operator keeps them as `status.runs[].context` (`firstTurnTokens`,
     `promptBytes`, `tools`, `mcpServers`, `harnessVersion`). Codex reports
     none; the stand-in scripts fixed values.
   - **Done.** A Task's run carries its context. A run whose agent said
     nothing has none, not zeros.
   - **Tests.** Tier 1: `internal/agentrunner` table tests on stream-json
     fixtures (first turn, subagent lines ignored, a stream without an init
     line). Tier 4: an envtest on the stand-in, the run's context kept on
     the Task.
   - **Built, and the choices made.**
     - `tools` and `mcpServers` are counts, not names: the Benchmark and
       the pages compare sizes, and a count fits the termination message
       whatever a Unit's `.mcp.json` names.
     - Only the run's first agent call counts, and in it the first session.
       A fix or send-back call, a session after a handoff, a resumed
       session (`--resume`) and a run that went on from a checkpoint report
       none, since their first turn is not the role's fixed overhead.
     - `model.RunContext.Overhead` is the estimate (first turn less
       `promptBytes`/4, never below zero), for steps 9 and 10.
     - The stand-in reports 18000 tokens of overhead, 12 tools and version
       `stand-in`, and a first turn of that plus its prompt's bytes/4, so a
       smaller prompt under `lean` (step 2) shows as a smaller first turn.
       It still reports no cost and no tokens.
2. **#550: The approach: `Agent.spec.approach` and lean's tools and settings.**
   *Done.*
   - **API.** The enum (`default`, `lean`; default `default`) and the CEL
     rule of decision 3.
   - **The recipe.** `model.Approaches`, with the tools per role that
     `internal/harness/claudecode.roleTools` held, rebuilt in
     `internal/model` (#545 removes the lead runtime).
   - **The operator** passes `THOPUS_APPROACH`. A run records its approach:
     annotation `factory.thopus.io/run-approach`, `status.runs[].approach`
     and `TaskRunConfig.approach`.
   - **The runner** under `lean` passes `--tools`, `--setting-sources
     project` and `--strict-mcp-config`.
   - **Done.** A lean triager's command offers only Read, Grep and Glob. A
     default Agent's command is what it is today.
   - **Tests.** Tier 1: the command per role and approach as a table test,
     the sandbox's env. Tier 4: the CEL rule's failing case (`lean` on
     `codex`); a run records its approach and keeps it after the Agent
     changes.
   - **As built.**
     - **The flag.** `--tools`, an allow list. The pinned CLI (2.1.333)
       has it: run with a dummy key against no server, its stream-json
       `init` line lists exactly the tools `--tools` names (`Read,Grep,Glob`
       gives `Glob, Grep, Read`), and `mcp_servers` is empty under
       `--strict-mcp-config`. It reports the subagent tool `Agent` as
       `Task`. Without `--tools` that CLI offers no Grep or Glob in `-p`
       mode, but a long list of session tools (cron, worktrees, plugins,
       messages, web), which lean drops.
     - **The tool classes** are Claude Code's tools in
       `internal/agentrunner` (`claudeTools`): read is Read, Grep, Glob;
       write is Edit, Write, NotebookEdit; shell is Bash with Monitor and
       TaskStop, which watch and stop what Bash starts in the background;
       subagents is Agent with Skill, the repository's own helpers; web is
       WebFetch, WebSearch.
     - **The judge** reads and runs commands (`git show`), as the
       reviewer. A role the recipe doesn't name gets read alone.
     - **The stand-in** takes `lean` and records it. With step 1 merged,
       its first turn is its fixed overhead plus its prompt's bytes/4, so
       lean's smaller prompts (steps 3 and 4) show as a smaller first turn.
     - **The record.** `status.runs[].approach`, the sandbox's
       `factory.thopus.io/run-approach` and a Score Task's
       `spec.score.config.approach`, all optional and additive.
3. **#551: Lean context: `AGENTS.md` inlined and trimmed, the slice capped.**
   *Done.*
   - **What.** `model.TrimAgentsGuide(role, text)` drops the sections a
     role doesn't use, by heading. Under `lean` the runner reads
     `AGENTS.md` from the base branch, as it does the role guide, and
     inlines it, and the prompt stops asking for the read. The slice is
     capped at 4 KB for the reviewer, verifier and judge, with its path for
     the rest.
   - **Done.** A lean verifier's prompt holds `AGENTS.md` without its
     *Review rules*. A default prompt is unchanged byte for byte.
   - **Tests.** Tier 1: `internal/model` table tests on the aws and ts
     Standards' rendered `AGENTS.md`; prompt tests per role and approach.
   - **As built.**
     - **The recipe.** `model.Approach` gains `InlineAgentsGuide` and
       `SliceLimits` (per role); lean sets both. `TrimAgentsGuide` drops a
       `## ` section by the start of its heading, never a `#` line inside a
       fenced block, and keeps every heading it doesn't know, so a section a
       Standard adds reaches every role.
     - **Who gets what.** *Review rules*: the reviewer and the judge. *Lints*
       and *Style guides*: every role but the triager and the verifier, who
       write and judge no code (#546). *Workflow*: every role but the
       triager, who makes no change. The opening, *The one rule*, *The
       domains*, *Tools* and *kubebuilder* go to every role. On the aws
       Standard's renders a lean verifier's `AGENTS.md` is about 4.4 KB of
       12.4-14.4 KB, a triager's about 2 KB; on ts 2 KB and 0.8 KB of 6.5 KB
       ([evidence](../../screenshots/harness-choice-lean-context.txt)).
     - **The judge** gets `AGENTS.md` too, *Review rules* included: a
       Scorer's criterion may ask whether the change follows them. Its
       prompt asked for no read before, and still doesn't.
     - **The slice.** 4 KB for the reviewer, verifier and judge, with the
       file's path and "read the rest there", as the 16 KB cap already says.
       The spec reviewer keeps the whole slice with the spec writer: a spec
       settles the approach, and the slice is what the planner knows of it.
     - **No `AGENTS.md` on the base** (an adopted repository before its
       onboarding issue merges) leaves the prompt asking for the read, as
       under `default`.
     - **The rendered-Standards test** lives in `internal/scaffold`
       (`TestTrimAgentsGuideOnTheStandards`), the package that renders, since
       `internal/model` can't import it; `internal/model` holds the table
       test on a fixture (`TestTrimAgentsGuide`). It also fails if a
       Standard renames a heading the table names.
     - **Default byte for byte.** Every role's prompt under `default` was
       written out on main and on this branch and compared: identical
       (evidence above). `TestPromptsPerRoleAndApproach` holds the default's
       sentences and its 16 KB slice.
4. **#552: Lean planner: the planner's guide split by round.** *Done.*
   - **What.** `internal/model/planner.md` becomes a core part and a part
     per round kind. A lean tending round gets the core and the
     failed-issue part. `default` gets the parts joined.
   - **Done.** The joined parts equal today's guide byte for byte. A lean
     tending round's prompt is at least 8 KB smaller.
   - **Tests.** Tier 1: `internal/model` tests on the parts; `PlanPrompt`
     per round kind and approach.
   - **Built, and the choices made.**
     - **The guide stays one file.** `planner.md` is not cut into files: a
       person reads and edits the guide whole, the operator still writes it
       whole as `PLANNER.md`, and other steps' edits to it don't conflict
       with a move. `model.plannerCuts` names the first line of each part
       (a heading or a rule's start), and `model.PlannerGuideParts` cuts the
       text there, so the joined parts are the guide byte for byte by
       construction. A cut that an edit breaks (missing, twice, out of
       order) fails `TestPlannerGuideCutsMatchOnce`.
     - **Three parts.** `core`: the intro, *What you read*, *What you
       write*, the rules' heading, rule 6 (ready issues: a tending round may
       split an issue) and rule 15 (no issue may change the agents' rules).
       `failed`: rules 11 and 12. `prompt`: the rest (*Start lean*, the
       story's rules, *The plan's format*). A tending round takes `core`
       and `failed`; a round with a new prompt takes all three, since a
       prompt may answer failed issues too.
     - **The recipe.** `Approach.SplitPlannerGuide`, true for `lean`. The
       runner still reads `PLANNER.md` from the base branch and cuts that
       text, so a branch can't rewrite it; a guide the cuts don't fit (an
       older operator's) is given whole.
     - **The prompt** says the guide holds "the parts a tending round
       needs; the rest of it is in the file", so the planner can read the
       rest from the workspace. A default prompt, and a lean round with a
       new prompt, are what they were byte for byte.
     - **The size.** A lean tending round's guide is 15,465 bytes of
       45,227: about 29.8 KB, some 7.4k tokens, less per tending session.
5. **#553: Lean sessions: fix and send-back sessions resume.** *Done.*
   - **What.** Under `lean`, a fix or send-back session in the same
     sandbox run resumes the round's session (`--resume`) with only the
     failure. It does so only when the model is unchanged and the session
     wasn't handed off for size. The session already holds the issue, so
     #25 holds.
   - **Done.** A lean fix session's command resumes and its prompt is the
     failure alone. A default one is a fresh session with the round's
     prompt, as today.
   - **Tests.** Tier 1: the commands and prompts on the stand-in CLI;
     `default` unchanged.
   - **Built** (#553), and the choices made.
     - **The recipe.** `model.Approach.ResumeSessions`, set on `lean`, so
       the runner asks the recipe, not the approach's name.
     - **Which session.** The round's newest session, kept by the run's
       session log: the round's, or the fix session before, which resumed
       it and kept its ID. Any handoff in the run makes every later session
       fresh: a session past its limit would be past it again.
     - **The model** is the job's for a whole sandbox run, and a session
       resumed from a checkpoint was on it already (`resumeSession`), so
       no further check is needed. A run that went on from a checkpoint
       at its check started no session in this pod: its fixes are fresh.
     - **The prompts.** A resumed fix is told the failure alone, the text
       a fresh fix gets after the round's prompt. A resumed send-back is
       told that it stopped with a `Blocked:` line and why that is not a
       reason, without quoting its own answer back. A session after a
       handoff from a resumed one gets the fresh prompt.
     - **A forgotten session.** When Claude Code answers "no conversation
       found", the runner starts a fresh session with the round's prompt,
       as the pause's resume does.
     - **Tests.** `TestLaterSessionsOfARound` (the stand-in CLI's
       arguments and prompts per approach, fix and send-back, and the
       forgotten session) and `TestRoundSession` (default, an agent that
       can't resume, no session yet, a handoff).
6. **#554: Role guides for the triager, verifier, spec writer and spec
   reviewer.** *Done.*
   - **What.** `docs/agents/{triager,verifier,spec-writer,spec-reviewer}.md`
     in the ts, go, go-operator, python and aws Standards, 1-3 KB each, on
     what that role needs to know of the stack. `roleGuides` hands a Spec
     Task's review `spec-reviewer.md`.
   - **Done.** Every role of every Standard has its guide, and the spec
     reviewer no longer gets `reviewer.md`.
   - **Tests.** Tier 1: the scaffold's table tests that each Standard
     renders the four files; the prompt test of the spec review's guide.
     Tier 2: `make validate-yaml` for the templates' samples.
   - **Built, and the choices made.**
     - The guides branch on the Unit's Framework (and, for python-cli, its
       type: command, worker or job), so each render speaks of its own
       stack. `TestStandardsWriteEveryRoleGuide` renders every
       `templateCombos` row of each Standard and holds each guide to 1-3 KB.
     - No Standard has a `make verify` target, so each verifier guide says
       how to start the Unit and what stays open: envtest for the operator
       (no cluster), `cdk synth` and the code without AWS for aws, the
       built bundle or `vite preview` for the web apps.
     - The guides hold stack knowledge only. The rules the prompts already
       state (change nothing, the verdict's JSON, the protected files) stay
       in the prompts, so step 7 has nothing new to remove.
     - `AGENTS.md`'s *Workflow* now points at "the file in `docs/agents/`
       named after your role" instead of naming two of the six.
     - The Standards are bumped: go-standard, ts-standard and
       python-standard v1.16.0, go-operator-standard v1.13.0, aws-standard
       v1.41.0.
7. **#555: One style file, and no rule said twice.** *Done.*
   - **What.** The prompts name `docs/style/principles.md` and the
     framework's file instead of "the rules in `docs/style/`". The
     protected-files, Standard-change and "when CI runs the full check"
     rules stay in the prompt alone, and the Standards' guides and
     `AGENTS.md` refer to them. Under Codex, which loads `AGENTS.md` by
     itself, the prompt says it is already loaded.
   - **Done.** No rule text appears in both a prompt and a template.
   - **Tests.** Tier 1: a test that the prompt's rule paragraphs are absent
     from every Standard's rendered guides; prompt tests per harness and
     framework.
   - **Built, and the choices it made.**
     - The rule paragraphs moved to `internal/model/prompt_rules.go`, which
       the runner's prompts call and `model.PromptRules` lists with
       placeholders. scaffold's `TestNoPromptRuleInAStandard` renders every
       combination of every Standard, with either checks setting, and fails
       when `AGENTS.md`, a role guide or a subagent shares eight words in a
       row with a rule. It failed on 86 renders before the templates
       changed. The reviewer's `introduced`/`holes` rule counts as one too.
     - "The style files" are what `AGENTS.md`'s *Style guides* section lists
       on the base branch (`model.StyleGuides`), without `SOURCES.md`: the
       Standard renders that list for the Unit's language and framework, so
       the operator learns no Standard's layout. For ts that is
       `typescript.md`, the framework's file and `principles.md`; for aws,
       also `aws.md`. A Unit whose `AGENTS.md` lists none gets no style line.
     - "When CI runs the full check" needed the prompt to know the Unit's
       checks: the operator sends `THOPUS_CHECKS=BeforeRelease` when the
       repository's CI runs only the light check (`status.standard.checks`),
       and the implementer's and reviewer's prompts say so. The guides'
       "tag a release by hand" steps went with the section: the Crew tags.
     - The prompt's hook example is now generic (a `Makefile` target that
       skips a step whose file isn't there yet), and each guide names its
       stack's, the only part of *Standard changes* a guide keeps.
     - `AGENTS.md`'s *Workflow* item 6 says the prompt lists the protected
       files and keeps who owns which.
     - aws-standard keeps its rules for a person or agent working without
       the operator (#277's `TestAWSStandardGuidesHoldWithoutTheOperator277`),
       now marked "Without the operator", and says the prompt wins under it.
     - `Harness.LoadsAgentsGuide` marks Codex; its prompts say `AGENTS.md`
       is loaded and ask for no read.
     - The Standards are bumped: go-standard, ts-standard and
       python-standard v1.17.0, go-operator-standard v1.14.0, aws-standard
       v1.42.0.
   - **Evidence.** `docs/screenshots/555-no-rule-twice.txt`: the shingle
     test failing on main's templates, then passing.
8. **#556: The triager sees the repository's issues.** *Done.*
   - **What.** The controller lists the repository's open and recently
     closed issues (number and title, at most 100, with the existing
     `ListIssues` port, and a closed filter if the port lacks one) into the
     triage job. `TriagePrompt` quotes them between the data markers.
   - **Done.** A triage prompt lists the other issues, and "duplicate"
     names one of them.
   - **Tests.** Tier 1: the prompt test. Tier 4: an envtest on the fake Git
     host, the job carries the list. Tier 3: `make test-gitea` if the port
     gains the filter.
   - **Built, and the choices it made.**
     - The port gained `ListClosedIssues(repo, limit)`: closed issues, the
       newest filed first, from one page. Every host orders by when an issue
       was filed; none of them orders by when it was closed. Gitea serves 50
       a page, so on Gitea the closed half holds at most 50.
     - `model.TriageOthers` picks the list: the open issues, then the
       closed, each newest first, without the issue itself, at most 100,
       with room kept for 30 closed ones, since a duplicate is often of
       something done. Titles are one line of at most 200 bytes.
     - It travels as `THOPUS_ISSUES` (JSON) and the prompt quotes it between
       `issues` markers that grow as the issue's do. With no other issue the
       prompt says so, so "duplicate" is never a guess.
     - On a repository Units share, the list is the Unit's issues, as every
       other listing through the Unit's view is.
     - A triager outside the cluster gets no list in its work order: it
       reads the issue tracker itself.
9. **#557: The Benchmark compares cost, time, tokens and context, with
   intervals.** *Done.*
   - **What.** `model.MedianInterval`, and the comparison of decision 8
     over approval, criteria, minutes, cost and tokens. The variant status
     fields of decision 9, with each role's config read from its runs. A
     sample, `config/samples/webshop/benchmark-approaches.yaml`: a
     `default` and a `lean` implementer and reviewer.
   - **Done.** A Benchmark of two variants on the stand-in that differ only
     in approach reports both variants' tokens and each role's first turn,
     and calls the lean one leaner only when the intervals part.
   - **Tests.** Tier 1: table tests of the interval, including n < 6, and
     of the comparison. Tier 2: the sample. Tier 4: an envtest of the
     two-variant Benchmark.
   - **Built, and the choices made.**
     - **No comparison below six.** Under six values the interval is the
       whole range, whose coverage falls short of 95% (94% at five, 75% at
       three, none at one). The comparison names a variant faster, cheaper,
       leaner or with a smaller first turn only when both medians rest on
       at least six values (`model.MedianMinRuns`), and says so in the
       sentence while either has fewer. The status still gives the range.
     - **The interval's rank.** `model.MedianInterval` takes the k-th
       smallest and largest value, k the largest with
       P(Binomial(n, 1/2) < k) at most 2.5%: the extremes from 6 to 8
       values, the second from 9 to 11, the third from 12 to 14. A table
       test holds it to those ranks.
     - **What counts.** A Task's tokens count only when every run reported
       them (`runsWithout` 0), so a partial sum never reads as leaner; a
       cost counts when above zero, as before; minutes are creation to end.
       A role's first turn counts the runs that reported one (a run's first
       main session, decision 6), and its tokens the runs that reported
       theirs.
     - **A role's configuration** is the one most of its runs recorded, the
       first seen on a tie: an Agent edited mid-Benchmark leaves its runs
       their own record.
     - **First turns are compared too**, per role, in the same sentence:
       that is where a lean approach's saving shows first.
     - **The sentence** keeps to the field's 1000 bytes, cut between
       findings with " ...". The old approval-only sentence is gone;
       nothing parsed it.
     - **The stand-in** still reports no tokens (it spends none). The
       envtest fakes each run's tokens and reports the stand-in's own
       context for a smaller lean prompt; on the stand-in in a cluster a
       variant's tokens read as not reported.
     - **Kept fields.** `medianMinutes` and `medianCostMilliUSD` are set
       from the same medians, marked superseded. The UI reads them until
       step 10 shows the new fields.
10. **#558: The pages show the choice and the numbers.** *Done.*
    - **What.**
      - Agent page: harness and approach.
      - Task page: each run's approach and context, "about" on the
        overhead.
      - Benchmark page: per variant, quality (approval, criteria), cost,
        minutes and tokens with their intervals, and a table per role of
        first turn, overhead and tokens.
      - Work area: groups by approach as well as harness and model, and
        adds *Context per role*, the median first turn per role, harness
        and approach over real runs.
      - `FactoryReport` and the release report group by approach too,
        held by the shared fixture.
    - **Done.** The demo's Benchmark shows a default and a lean variant
      with all of it.
    - **Tests.** `make ui-test`: model and component tests. Tier 1: the Go
      report's fixture test. Screenshots in `docs/screenshots/` from the
      demo.
    - **Built, and the choices made.**
      - **An Agent page.** The UI had none (an Agent opened Work), so step
        10 adds one, phaseless: harness (with "the default" when unset),
        approach and what it means, model, image, limits, the Tasks it
        implements, reviews or verifies, and its runs' first turns by role.
        The Crew page's Agents link to it, and search opens it.
      - **A configuration's name** is `harness · model`, and
        `harness · model · lean` for an approach other than the default, in
        the UI's `configKey` and Go's `ReportConfigKey` alike. The default,
        and a run from before approaches (no approach recorded), add
        nothing, so the names and groups of every earlier report hold. The
        report's table is headed *Harness, model and approach*.
      - **The shared fixture** gains a lean run (`docs-19`, a group of its
        own), a run that says `default` (`checkout-11`, still sonnet's) and
        a lean Score (`score-quality-12`); `TestFactoryReportFixture` and
        `report.test.ts` hold both sides to them.
      - **"Real runs"** in *Context per role* are the factory's own work: a
        Benchmark's Tasks are left out, as decision 7 leaves the roles a
        Benchmark runs to its page. Stand-in runs stay, under their
        harness's name. The panel is over every Task the page holds, not a
        period: a role's first turn changes with a harness version, which
        each row names (the newest reported), not with the week.
      - **First turns are written in full** ("14,300 (13,800 to 15,100, of
        7)"): `formatTokens`' "14k" hid intervals that move by hundreds.
        Tokens a Task or a run keep "1.7M".
      - **A median below six values** says "the whole range of N", as the
        status's interval is.
      - **A status from before step 9** has no intervals: the page shows
        its kept `medianMinutes` and `medianCostMilliUSD` without one, and
        "–" for tokens. The demo keeps one such Benchmark beside the new
        `implementer-approaches`.
      - **The demo** adds the lean pair (`implementer-lean`,
        `reviewer-lean`), the approaches Benchmark with both variants'
        roles, and context on the real runs of `orders-api-10` and `-11`.
        It adds no Benchmark run Tasks: they would show in the tokens chart
        as still going (a Benchmark's runs end Approved), which is not this
        step's to change.
    - **Evidence.** [`docs/screenshots/ui-benchmark-approaches.png`](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-benchmark-approaches.png),
      [`ui-agent-lean.png`](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-agent-lean.png), [`ui-agent-default.png`](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-agent-default.png),
      [`ui-task-run-context.png`](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-task-run-context.png), [`ui-work-context-per-role.png`](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-work-context-per-role.png), each with
      a `-dark` twin, from the demo.

11. **#559: Start a Benchmark from the UI.** *Done.*
    - **What.** On a Unit's page, behind `ui.actions`:
      - pick 2-4 variants from the namespace's Agents (each an implementer,
        an optional reviewer and verifier);
      - give goals and the budget;
      - the base is the commit the page read for main.
      One `POST` in `ui/server.mjs`'s allowlist, every other field refused,
      and the row in the design's *UI actions*.
    - **Done.** The form creates a valid Benchmark. The server refuses any
      other field, a branch as base, or a missing budget.
    - **Tests.** `make ui-test`: the form's model and the server's
      allowlist tests. Tier 4 isn't needed: the CRD's CEL already refuses
      a bad Benchmark, and tier 2 holds the form's output against the CRD.
    - **Built, and the choices made.**
      - **The base** is the Unit's `status.checks.commit`, the commit of
        the latest CI result on main, which the operator reads from main's
        head. A Unit that reports none (no Standard) gets no form, and a
        sentence saying why: the page never sends a branch, and the server
        refuses anything but 40 lowercase hex.
      - **Variants** are named after their implementer (lowercased, cut to
        16 characters, made unique with `-2`), so the form has no name to
        type and the CRD's pattern always holds. The pickers list the
        Unit's namespace's Agents with their harness and model.
      - **Goals** are one box each, up to ten: `12` or `#12` is that issue,
        anything else the goal in words; blank boxes are dropped.
      - **No Scorers.** The issue names no Scorer, and the allowlist takes
        only the fields it names, so `scorerRefs` is refused. A Benchmark
        to be judged by Scorers is still `kubectl apply`.
      - **The form judges nothing:** a missing implementer, no goal or a
        budget that is not a whole number goes as it is (the budget left
        out), and the server's or the CRD's refusal shows.
      - **Tier 2:** `test/e2e/testdata/ui-benchmark.yaml` is what the form
        makes from a filled-in form (`benchmarkForm.test.ts` holds the two
        equal), and `make validate-yaml` holds it to the CRD.
    - **Evidence.** [`docs/screenshots/559-ui-start-benchmark.png`](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/559-ui-start-benchmark.png), the form
      after a start, from the browser test.

**Order and what runs in parallel.**

- **From the start:** steps 1, 2, 6, 8 and 11 need nothing of each other.
- **After step 2:** steps 3, 4 and 5, in parallel with each other.
- **After step 6:** step 7, since both change the Standards' guides.
- **After steps 1 and 2:** step 9.
- **After step 9:** step 10.

Steps 1 and 2 both add to `TaskAgentRun` and `claude.go`. The second to
merge takes main in. That is a small conflict, not a reason to wait.

## Done when

- Every step is merged with `make check`, and the design says what main
  does.
- A user can:
  - set `approach: lean` on an Agent;
  - run the sample Benchmark of `default` against `lean`;
  - read on the Benchmark page, and in its status, each variant's quality,
    cost, time and tokens with intervals, and each role's first turn and
    overhead.
- Each of #546's recommendations is built, or refused with the reason, in
  the step that takes it.

## Not tested, and who can

No agent runs a cluster. The steps were held by the stand-in, stream-json
fixtures and envtest; #601 then ran the pinned Claude Code (2.1.354 by then)
through the runner on a small open model
([the run](../../screenshots/601-real-model.txt),
[how](../../dev/testenv.md#a-real-model)).

- **The `--tools` flag: settled.** `--tools`, `--setting-sources project` and
  `--strict-mcp-config` do what decision 4 needs: each lean role is offered its
  own tools and no more, and no MCP server, user or local settings or user's
  agent loads, where the same run under `default` loads them all.
  `Skill` offers Claude Code's own bundled skills too, not only the
  repository's.
- **The real overhead: measured on that model.** About 12.5k tokens for a
  `default` triager, 3.8k for a lean one, 10.8k for a lean reviewer and 11.6k
  for a lean implementer, by that model's tokenizer: under #546's 15-25k. Lean saves most where a role
  has few tools; the schemas of Bash, the subagents and the skills are most of
  the implementer's. Not shown: the number on a Claude model, which counts
  tokens its own way and may be offered other tools. Step 1 makes every run
  give it.
- **The numbers that would flip the default.** A person with a cluster and
  a key runs `config/samples/webshop/benchmark-approaches.yaml` at a cost.
  Its result is what decision 11 waits for.

## Left for a person

Every step is merged. Two checks needed a real model and were filed as #601.
Neither needs a person: `make test-real-model` makes both, and the *Real
model* workflow repeats them when the runner or Claude Code's pin changes.

- **A real model run under `lean` (#550).** Its `init` line offers only the
  role's tools, no MCP servers and no user settings, and its run records the
  real first turn and overhead (#549).
- **A resumed session keeps its context (#553).** A lean fix or send-back
  session resumes the round's finished `-p` session with `--resume`, and its
  first request holds every turn of that session, without the "no
  conversation found" fallback.

By hand, from the steps' pull requests, not filed under #361 since
each is a read, not a run: a few renders of #554's role guides read for
accuracy about their stack (aws-ec2-ts, python-fastapi, go-kubebuilder);
and *The numbers that would flip the default* above, the sample Benchmark
on a cluster, which decision 11 waits for.
