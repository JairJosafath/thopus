# People run thopus at their own responsibility

Issue: [#883](https://github.com/JairJosafath/thopus/issues/883). Written 2026-12-28, from main at 47f92d5.

**Status:** done. The owner has read the text, and it was merged on 2026-12-28 in
[#884](https://github.com/JairJosafath/thopus/pull/884). [What the owner decided](#what-the-owner-decided) came after it.

This plan and the text are not legal advice. No lawyer wrote or read them.

## Goal

Who is about to run thopus knows what stays theirs, and what they can do about it. It is done when the README and
the docs say so in plain words, each sentence is true of the code, `LICENSE` is unchanged, and the owner has read it.

## What others do

Read on 2026-12-28, from each project's own site and its published package (the Go module proxy, PyPI). "Nothing"
means nothing beyond the license in the files that were read, not in the whole project.

| Project, license | In the repository | In the docs or on the site |
| --- | --- | --- |
| Kubernetes 1.38.0, Apache 2.0 | README: nothing. No `NOTICE` in the root | Footer: copyright, and a link to the foundation's policies |
| Argo CD 3.6.7, Apache 2.0 | README: nothing. No `NOTICE` in the root | [Security considerations](https://argo-cd.readthedocs.io/en/stable/security_considerations/): facts, no disclaimer. One workaround on another page is "at the user's own risk" |
| Backstage, Apache 2.0 | not read | [Threat model](https://backstage.io/docs/overview/threat-model): two parts on what whoever runs it is responsible for, each with what to do |
| OpenTofu 1.13.13, MPL 2.0 | README: nightly builds are experimental and not for production | Footer: as Kubernetes |
| Gitea 1.27.3, MIT | README: a line that names the license | Nothing on the first pages |
| Home Assistant 2026.12.3, Apache 2.0 | README: nothing | [Terms](https://www.home-assistant.io/tos/) of about 2,700 words, for the website and its services |
| **Agents that act or spend** | | |
| Auto-GPT 0.2.2 of 2023, MIT | README: a *Disclaimer* of about 280 words: as is, own risk, the cost of tokens, and an indemnity | Later docs: one [warning](https://docs.agpt.co/classic/usage/) at the mode that runs without a limit |
| Claude Code, commercial terms | not read | [Security](https://code.claude.com/docs/en/security): a heading *User responsibility* with one sentence, then what to do |
| OpenHands 1.11.0, MIT | README: nothing | [Setup](https://docs.openhands.dev/openhands/usage/run-openhands/local-setup): one sentence at the model key, to set a limit on the cost |
| Browser Use 1.0.12, MIT | README: the library is free, models and hosted browsers cost money | Limits on the cost in the price page |
| Aider 0.86.2, Apache 2.0 | README: nothing | Nothing on the pages read |
| OpenClaw | not read | [Security](https://docs.openclaw.ai/gateway/security): one trust boundary for each install, and what to do |

GitHub's [Open Source Guides](https://opensource.guide/notices/) say what the license is for here: such licenses make clear that a
project is offered as is, to protect who contributes.

What follows from it:

- Large projects leave the law to the license, and say nothing more.
- Tools whose agents act say more, and the useful ones say it as a task: what is yours, and what to do.
- It stands where it matters: at the key, at the mode without a limit, on the security page.
- Only Auto-GPT's old README repeats the license in its own words, and adds an indemnity.

## Is it needed?

**For the law, probably not:** sections 7 and 8 of the Apache License already say that there is no warranty, that
who uses the work carries the risk, and that contributors aren't liable, unless the law or a written agreement says
otherwise. **For people, yes:** nobody reads that before an install, and it can't say what is special here, namely that
agents merge without asking and spend without a limit until you set one.

| A plain notice | |
| --- | --- |
| Adds | That people know it before they start. Where the settings are. Perhaps that nobody can say they weren't told, which a lawyer would have to judge |
| Doesn't add | Protection beyond the license. It can't take away rights that the law gives, such as those of consumers, and doesn't try |
| Could do harm | If it contradicts the license or repeats it in other words, so that two texts compete. If it sounds as if no right were left. If it promises something, such as that a setting makes it safe |

So the text points to the license for the terms, says "as far as the law allows", as the license does, says that it changes
nothing, and gives no promise about a setting.

## The text, and where it stands

In full once, on [Your responsibility](../../install/responsibility.md). Elsewhere it is a line with a link.

| Place | Why there | Where the idea is from |
| --- | --- | --- |
| `docs/install/responsibility.md`, in *Install* | It is read before an install. A table: what is yours, and what to do | Backstage's threat model, Claude Code's *User responsibility* |
| README, a short section above the license line | Who reads about the license is there | Auto-GPT had it in the README; ours is a fifth as long |
| The footer of every docs page | It is found from anywhere, on the docs of older releases too | Kubernetes and OpenTofu link their policies there |
| *Install with Helm*, at the agents' token | This is where the first credential goes in | OpenHands, at the model key |
| *Quickstart*, *With a model key* | The same | The same |
| *Production install*, under the title | A team decides there | |
| `hack/quickstart.sh`, before it asks for the key, and `dist/chart/README.md` | Who comes from a release or a chart index reads no other page | OpenHands, at the model key |

### What each sentence rests on

| Sentence | Checked in |
| --- | --- |
| By default no person is asked before a merge | `docs/design.md`, *Approval rules*: a crew without rules reviews and merges everything |
| A few changes never wait for a rule | The same: the rules are for Implement Tasks. [The fence](../../concepts/fence.md#what-an-agent-can-change) lists them |
| A target not marked as production takes every release | `api/v1beta1/deploytarget_types.go`: `tier` defaults to `development`, and empty `approval` then means `None` |
| No limit in money until you set one | [Cost](../../operate/cost.md) |
| What an agent reads it can send, and the provider sees it | [The fence](../../concepts/fence.md#what-an-agent-can-reach), [What leaves the cluster](../../concepts/where-it-runs.md) |
| Before 1.0, much of it only tested | [Feature status](../../reference/status.md) |
| The backup leaves out Secrets and apps' data | [Backup](../../operate/backup.md) |

### Left out on purpose

- An indemnity, governing law, rules on age or export, a claim of compliance: not ours to say.
- Trademarks: #879 has the logo's guidelines.
- `NOTICE`: under section 4(d) whoever passes thopus on must pass on its attribution notices. [Apache's own
  guide](https://infra.apache.org/licensing-howto.html) keeps it for notices that the law requires. A disclaimer there would
  travel with every copy and add nothing.
- A box to agree to: the license needs none, and it would stand in the way of scripts.

## What the repository promises now

The README, the roadmap, the security policy, the first page of the site, and the pages of *Get started*, *Install*
and *How it works* were searched for "safe", "secure", "guarantee", "always", "never", "every agent" and the like.

| Sentence | Finding | Done |
| --- | --- | --- |
| The site's first page: "The fence around every agent" | Too much: an agent outside the cluster has no limit on network, time or money | Now "around the agents in your cluster" |
| *Who does the work*: "the limits that hold for every crew" | The same | Now "the limits around the agents in your cluster" |
| `SECURITY.md`: an answer within 3 business days, an estimate within 10 | A promise in time, from a project with one owner. It is no untruth | Now "we aim to", [by the owner's word](#what-the-owner-decided) |
| `ROADMAP.md`: "A promise: what your install builds keeps working when you upgrade" | Holds from 1.0 on, and says so | Left |
| "An agent in thopus can't merge" | True: the Git host refuses it, and the page lists the limits of the rest | Left |

"Safe", "secure" and "guarantee" promise nothing in those pages.

## How it is checked

- `TestFooterResponsibility` and a case of `TestProblems` in `docs/site/internal/site`: the line is on each page of each
  version, leads to the guide, or to GitHub from a release without it, and the build fails when the guide is gone.
- `go run . check` in `docs/site` for the links, `make check` for the rest.
- Pictures, light, dark and on a phone: `docs/screenshots/883-*.webp`.

## What the owner decided

By the owner's word of 2026-12-28:

1. The text is right as it stands.
2. `SECURITY.md` says "we aim to" for the 3 and the 10 business days. "Never later than 14 days" stays: the [OpenSSF
   criteria](../../dev/openssf.md) ask for it.
3. `hack/quickstart.sh --key` says, before it asks for the key, that real agents spend from this account with no limit until
   you set one, with the page's address. `dist/chart/README.md` links to the page. Both name it on GitHub's main, which works
   for a release from before the page too, and outside the repository.

If thopus is ever sold or hosted for others, a lawyer should write terms: this page isn't them.
