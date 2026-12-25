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

## A sitting that GitHub runs

The *GitLab* workflow (`.github/workflows/gitlab.yml`) runs the `gitlab` sitting on a GitLab of its own,
with the answers in a file (`MANUAL_TTY`) and the stand-in Agent on the cluster (`GITLAB_AGENT`). Its
evidence is the run's artifact, and says `seen by a person` nowhere. You run the sitting for what is
left: gitlab.com, and a change by a real model.

## Your secrets

| What | Where it goes |
| --- | --- |
| A token you type, or set as the variable the question names | To the one program that needs it. Never on a command line or in a file. |
| Other answers, such as an organization's name | `.dev/manual/`, outside git, so you answer once. |
| The evidence | `docs/screenshots/manual/<sitting>/`, one text file for each check. Your secrets, and anything that looks like one, are replaced by `[redacted]`. |

The evidence becomes public, with the names of your test organization and repositories. Read it before you
commit it.

## Try the explorer on a phone

`hack/manual.sh run phone` serves the page's explorer ([#818](https://github.com/JairJosafath/thopus/issues/818))
to a phone on the same Wi-Fi, with made-up data and without a cluster. It needs Go and Node 22.18 or later, builds the page, shows the
address for the phone (as a QR code too if `qrencode` is installed) and asks what you see. The page is served
only while a check runs; whoever is on the same network can open it then. If the phone can't, let the port
through this computer's firewall, or name another address with `PHONE_ADDRESS` when a VPN is on.

## Record what the agent CLIs print

`hack/manual.sh run harnesses` records real runs of Codex, OpenCode and the Gemini CLI
([#787](https://github.com/JairJosafath/thopus/issues/787)), which thopus's parsers are written and tested
from. CI has recorded all three on a small model that runs on GitHub's runner (the *Recordings* workflow), so the
format is known. Yours adds what only a key shows: a vendor's own model and server. One of the three is enough: what
you don't have is named and left out.

1. **Install what you want to record.** Node.js 20 or later, then:

   ```bash
   npm install -g @openai/codex@0.179.0       # the version in the agent image
   npm install -g @opencode/cli@2.6.7         # OpenCode 2; opencode-ai is the old one
   npm install -g @google/gemini-cli@0.74.1
   ```

2. **Have a key, or a model you host.**

   | CLI | A key | Or a server of yours |
   | --- | --- | --- |
   | Codex | [OpenAI](https://platform.openai.com/api-keys) | Ollama 0.13.3 or later: `http://localhost:11434/v1` |
   | OpenCode | of the provider in the model's name, such as `anthropic/claude-sonnet-5-5` | the same |
   | Gemini CLI | [Gemini](https://aistudio.google.com/apikey) | LiteLLM: `http://localhost:4000`. Ollama doesn't speak Gemini's API |

   On a server of yours, take a model that can call tools, such as `qwen3-coder`: a weak one doesn't make the
   file it is asked for, and then nothing is kept.

3. **Run it**, and answer yes to each CLI:

   ```bash
   hack/manual.sh run harnesses
   ```

4. **Commit** the evidence and `internal/agentrunner/testdata/harness/<CLI>/recorded/`, with the command it prints
   at the end. When `codex-parser` failed, commit all the same: the parser then follows your recording.

- **Time:** an estimated 15 minutes with the installs. A model on your own machine can take longer: `LIMIT=3600`
  gives each scene an hour in place of 15 minutes.
- **Cost:** an estimate, as nobody has measured it: well under $1 for each CLI, for three short runs. Set a spending limit
  on the key. A model you host costs nothing.
- **What the CLI may do:** the flags let it act without asking you, and they are shown before you say yes. It works
  in an empty repository under `/tmp`, with a home of its own, and gets none of your settings or variables. It
  still runs as your user, and nothing stops it from leaving that folder.
- **What is checked:** a recording that holds your key, home folder, user name, e-mail address, machine name or server's address
  is thrown away. If your user name is an everyday word, `NAME_IS_A_WORD=1` keeps it.

## Add a sitting

One file in [hack/manual/](../../hack/manual/README.md), which says how.
