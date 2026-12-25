# Write a sitting

A sitting is one file here: the checks of issue #361 that a person makes with one account, cluster or
machine. `hack/manual.sh` finds it by its header, so nothing lists it. [How to run
one](../../docs/dev/manual-checks.md) is for the person.

```bash
#!/usr/bin/env bash
# title: Example
# minutes: 10
# needs: an account on example.com
# check: hello | #123 | What example.com answers | the adapter's error mapping is wrong
# check: page | #124 | The page opens | the guide is wrong
#
# Anything else you want to say. hack/manual.sh runs this file; it does nothing by itself.

preflight() { # asks, and says everything that is missing. It makes nothing
  tool curl "install curl"
  setting EXAMPLE_URL "Its address" https://example.com
  secret EXAMPLE_TOKEN "Its token, with scope read"
  [ -n "$EXAMPLE_TOKEN" ] || return 0
  http EXAMPLE_TOKEN GET "$EXAMPLE_URL/me"
  if [ "$http_status" = 200 ]; then have "the token"; else missing "the token" "$EXAMPLE_URL answers $http_status"; fi
  cleaning || ! wanted page || tool git "install git"
}
versions() { echo "example: $EXAMPLE_URL"; } # more lines for the evidence's head

check_hello() {
  http EXAMPLE_TOKEN GET "$EXAMPLE_URL/missing"
  same "a missing thing" "$http_status" 404
}
check_page() {
  will_make "project $MANUAL_NAME-example on $EXAMPLE_URL"
  http EXAMPLE_TOKEN POST "$EXAMPLE_URL/projects" "{\"name\": \"$MANUAL_NAME-example\"}"
  eyes "Open the project" "$EXAMPLE_URL/$MANUAL_NAME-example" "its name, and no error"
}

made() { # ID<TAB>WHAT, a line for each thing of ours that is still there
  http EXAMPLE_TOKEN GET "$EXAMPLE_URL/projects"
  [ "$http_status" = 200 ] || return 1
  printf '%s' "$http_body" | jq -r --arg n "$MANUAL_NAME-" '.[] | select(.name | startswith($n)) | "\(.name)\tproject \(.name)"'
}
unmake() { http EXAMPLE_TOKEN DELETE "$EXAMPLE_URL/projects/$1"; [ "$http_status" = 204 ]; }
```

## The rules

- A `check:` line has four fields: a name (`a-b` runs `check_a_b`), its issues, what it checks, and what
  a failure means. The checks run in that order, each in a subshell with `set -e`: hand a value to a
  later check with `remember` and `recall`.
- A check can run again: it takes what it made before instead of making it twice.
- Assert what a script can see. `eyes` is for the rest.
- Every name you make starts with `$MANUAL_NAME`. Call `will_make` before the first.
- `made`, `unmake`, `versions` and `commits` are optional. `clean` runs `preflight` first, with `cleaning` true.
- A secret goes through `secret`, and on to a program with `NAME=$NAME program`, `http` or `git_as`: never
  as an argument, in a URL or in a file. `hide` takes out of the evidence what is private but no secret.
- A sitting of another issue than #361 says so with `# issue: 787`, and its pull request names that one.
- A check whose result is more than evidence, such as a recording the tests read, writes it in the repository,
  and `commits` prints those paths, one a line, for the pull request (`harnesses.sh`).
- When the result differs by machine, set `EVIDENCE_PART` at the top of the file, such as `EVIDENCE_PART=macos`
  from `uname`: each part has its own evidence folder, results and branch.
- Write for bash 3.2, macOS and Linux.
- Test it as `hack/manual/<sitting>_test.sh`, against a fake `curl`, `git` or `kubectl`: `make test-hack` finds it.

## The helpers

| For | Helpers of [hack/lib/manual.sh](../lib/manual.sh) |
| --- | --- |
| Asking | `setting NAME QUESTION [DEFAULT]`, `secret NAME QUESTION [-]`, `confirm QUESTION`; a default of `-` lets it stay empty |
| The preflight | `tool`, `have`, `missing`, `without`, `leave_out WHY CHECK...` (the others still run), `wanted CHECK...`, `cleaning` |
| Asserting | `same WHAT GOT WANT`, `has WHAT TEXT PART`, `succeeds WHAT CMD...`, `until_true SECONDS WHAT CMD...`, `pass`, `fail`, `note` |
| Ending a check | `stop WHY` (failed), `skip WHY` |
| A person | `will_make THING...`, `eyes DO ADDRESS SEE` |
| Calling | `http SECRET_NAME METHOD URL [BODY]`, then `$http_status`, `$http_headers` and `$http_body`; `download SECRET_NAME URL FILE`; `git_as SECRET_NAME USER ARG...` |
| Keeping | `remember NAME VALUE`, `recall NAME`, `hide VALUE`, `sha256_of FILE`, `$STATE` (a folder outside git) |
