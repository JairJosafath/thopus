# Checks by hand

Some checks need a real account, cluster or machine, so only a person can make them
([#361](https://github.com/JairJosafath/thopus/issues/361)). `hack/manual.sh` makes each a sitting: it asks for what
it needs, does what a script can do, and shows you the rest one step at a time.

```bash
hack/manual.sh                    # the sittings, what each needs, and what is done
hack/manual.sh preflight github   # everything that is missing, before anything is made
hack/manual.sh run github         # the checks that haven't passed yet
hack/manual.sh clean github       # delete what the sitting made
```

## Run a sitting

1. **See what it needs.** `preflight` names every missing tool, permission and scope in one go. A check
   that can't run with what you have, such as one without a cluster, is left out, and the others run:

   ```text
     ok       the token of ada, with every scope
     MISSING  a plan with rulesets on private repositories: acme is on Free, and needs Team: https://github.com/...
     left out guide: no cluster named
   ```

2. **Run it.** It shows what it will make, and asks first. Stop with Ctrl+C whenever you like: the same
   command goes on with the checks that have no pass. To do one check again, name it:

   ```bash
   hack/manual.sh run github answers
   ```

3. **Do the steps that need eyes.** Each has the address and what you should see. If you see something
   else, answer no and say what: that is evidence too.
4. **Hand it in.** The end says what a failed check means for which issue, and prints the command that
   opens the pull request. `hack/manual.sh result github` says it again.
5. **Clean up.** `clean` lists what it will delete and asks. It touches only names that start with
   `thopus-manual`.

## Your secrets

| What | Where it goes |
| --- | --- |
| A token you type, or set as the variable the question names | To the one program that needs it. Never on a command line or in a file. |
| Other answers, such as an organization's name | `.dev/manual/`, outside git, so you answer once. |
| The evidence | `docs/screenshots/manual/<sitting>/`, one text file for each check. Your secrets, and anything that looks like one, are replaced by `[redacted]`. |

The evidence becomes public, with the names of your test organization and repositories. Read it before you
commit it.

## Add a sitting

One file in [hack/manual/](../../hack/manual/README.md), which says how.
