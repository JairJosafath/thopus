# Harness transcripts

What each harness's CLI prints in the scenes of the contract every harness
passes (`harness_test.go`): a change, a review, a blocked issue, a failed
call and an unavailable service. The test has a stand-in CLI print the file
of a scene and holds the harness's agent to the same answers.

- `claude-code/`: written by hand, line by line in the form of
  `../claude-stream.jsonl`, which is a recorded run of Claude Code. They
  hold only the lines the parser reads.
- `codex/`: written by hand from OpenAI's documentation of `codex exec --json`.
- `opencode/` and `gemini-cli/`: written by hand in the form of their
  recorded runs, with only what the parsers read.
- `<harness>/recorded/`: a real run of the CLI, which the *Recordings*
  workflow made on a small model that runs on GitHub's runner
  (`hack/recording/record.sh`), or a person with `hack/manual.sh run
  harnesses`; `run.txt` says of which version and model. The workflow also
  records a call refused with a 400 (`failed`) and one answered 503
  (`unavailable`). They show what the CLI prints, not what its vendor's own
  servers answer it. Never edit one: `TestRecordedRuns` holds the parser to what the CLI printed.
