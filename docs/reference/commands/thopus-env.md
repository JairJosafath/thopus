# thopus-env

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

Runs in an agent's sandbox, which has it on its path, and in the test environment that the run
leased. `run` and `test` are for the agent; the factory itself calls `serve` and `install`. For how
to give a project an environment, see
[Give agents a browser, a GPU, a Mac or a phone](../../guides/test-environments.md).

The environment has what each needs, and the factory sets it:

- `run` and `test`: `THOPUS_ENV_<NAME>_URL` and `THOPUS_ENV_<NAME>_TOKEN`, and
  `THOPUS_ENV_<NAME>_CA` for an environment over public HTTPS
- `serve`: `THOPUS_ENV_TOKEN`, the lease's token

`run` ends with the exit code of its command, or with 125 when it couldn't run it. A command
line that `thopus-env` doesn't take ends with 2.

```text
usage:
  thopus-env run <name> [--] <command> [args...]
  thopus-env test <name> --type instrumentation|xctest|xctest-ui --app <file> --tests <file>
                  [--out <dir>] [--timeout 3h]
  thopus-env serve [--listen :7070] [--work /work] [--tls]
  thopus-env install <path>
```

A flag takes one dash or two: `-name` and `--name` are the same.

## Flags of test

`-type`, `-app` and `-tests` are required.

### `-app`

string

the app: an .apk, or an .ipa

### `-out`

string, default `test-runs/<name>`

where the report and the artifacts go

### `-tests`

string

the test package

### `-timeout`

duration, default `3h0m0s`

how long to wait for the result

### `-type`

string

the test package's type: instrumentation, xctest, xctest-ui

## Flags of serve

### `-listen`

string, default `:7070`

the address to listen on

### `-tls`

boolean

serve HTTPS with the certificate the lease's token makes, which the run pins: a remote environment, reached over the internet

### `-work`

string, default `/work`

the folder each run's tree goes in
