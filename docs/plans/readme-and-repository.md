# The front page of the repository

Issue: [#866](https://github.com/JairJosafath/thopus/issues/866). Written 2026-12-28, from main at d4d714a.

**Status:** the banner, the README and the social picture are made, and so is the new layout of `docs/`
([#880](https://github.com/JairJosafath/thopus/issues/880)). Open is the settings
page: see [What was done](#what-was-done) and [For the owner](#for-the-owner).

## Goal

Someone who opens the repository sees within seconds what thopus is, finds the docs, and can start. It is done
when the README has a banner, the address of the docs and the 3D explorer, when each claim in it is true, and
when each choice below names who else makes it.

## What was compared

Sixteen repositories, read on 2026-12-28. The README is `README.md` on the default branch (Cilium's is
`README.rst`), from `raw.githubusercontent.com/<repository>/<branch>/`. The Markdown files were asked for there
by name, in the root, `.github/` and `docs/`. For ten projects in Go the whole file tree was read too, from the
module's zip on `proxy.golang.org`.

| Repository | README's words | At the top | Shows the product | Has a command | Tree read at |
| --- | --- | --- | --- | --- | --- |
| argoproj/argo-cd | 529 | badges | yes | no | v3.6.7 |
| backstage/backstage | 473 | wide banner | yes | no | |
| cilium/cilium | 1,686 | logo, light and dark | no | no | v1.20.6 |
| coder/coder | 738 | logo, light and dark | yes | yes | v2.40.4 |
| crossplane/crossplane | 832 | wide banner | no | no | v2.5.0 |
| dagger/dagger | 412 | title | no | yes | v1.0.0 |
| fluxcd/flux2 | 528 | title | no | no | v2.10.2 |
| kagent-dev/kagent | 897 | logo, light and dark | yes | no | |
| kedacore/keda | 434 | logo | no | no | v2.21.2 |
| kubernetes-sigs/kubebuilder | 1,086 | logo | no | no | v4.16.0 |
| n8n-io/n8n | 503 | wide banner | yes | yes | |
| OpenHands/OpenHands | 1,803 | logo | yes | yes | |
| supabase/supabase | 1,132 | logo, light and dark | yes | no | |
| temporalio/temporal | 330 | logo | no | yes | v1.33.0 |
| tilt-dev/tilt | 373 | logo | no | yes | v0.38.0 |
| windmill-labs/windmill | 2,085 | wide banner | yes | yes | |

Words are what `wc -w` counts, markup included; the median is 634. "Shows the product" is a picture of its
screen; Temporal and Tilt show a video's cover instead.

## The README

| Decision | Who does it | Why here |
| --- | --- | --- |
| A picture with the name first | 13 of 16 have a banner or logo in the first five lines, 4 of them a wide banner | The owner asked for a banner |
| It is about 3 to 1 | Backstage, Crossplane and n8n have about 4 to 1 | A little higher, so that the name and the line under it can be read at 343 pixels |
| A light and a dark version | 4 of 16 | Our drawings have both already |
| The docs' address on a line of its own, then a row of links | 5 of 16 have a row of links before the first section, 4 of those with the docs in it | The owner asked for the address. It is written out, so that it can be read and not only clicked |
| Three badges | 13 of 16 have badges, from 2 to 13 | Release, license and Scorecard say something that can be checked. More would push the text down |
| A sentence that says what it is, before any section | 16 of 16 say it in the opening | It is the docs' own sentence |
| A picture of the product before the command | 8 of 16 show their screen; n8n, Coder and OpenHands show it before the first command | The drawing says what happens, the explorer what is special. Both come before *Try it* |
| A command to paste | 7 of 16 | The quickstart needs no account, so there is no reason to send people elsewhere first |
| A *Status* section, and "before 1.0" in the opening | 0 of 16 | Theirs are in production use, ours isn't. Being honest wins over the custom |
| No table of contents, no list of features, no stars or contributors | 3 of 16 have a list of contents (KEDA, kagent, Windmill) | GitHub makes one. With no users yet, there is nothing to show off |
| About 700 words, some 430 of them text to read | Median 634, counted the same way | The detail is on the docs site |

Pictures with text have a version for a phone (`media="(max-width: 767px)"`), as on the docs site: the wide
drawing has letters of 5 pixels there.

Two claims of the old README were not true: the quickstart doesn't run on ARM before 0.34.0, and GitLab has run
on GitLab's own server since 0.33.2, not only against an imitation. The explorer came after 0.33.2, so its
caption says that it isn't released.

## The banner

Three designs, each in light and dark. The letters are Inter, as in the docs, drawn as outlines, because GitHub
loads no font for a picture.

| Design | Idea | |
| --- | --- | --- |
| **A, layers** | The five layers of the ontology, with the solids and the cables of the 3D explorer | **Chosen:** nobody else's repository could have it, and it leads into the picture of the explorer below |
| B, the road | You ask, agents build, thopus merges | Clear, but the drawing under it says the same, and its small words are lost on a phone |
| C, the fence | The logo's nested squares as a blueprint: the cluster, the sandbox, the work | The calmest, and says the least |

All three: `docs/screenshots/866-banners.webp`. A is in `docs/images/banner.svg` and `banner-dark.svg`. The others are in `docs/screenshots/866-banner-*.svg`. To
switch, copy the pair over A's and change the alt text in the README. The line in it, *The open software
factory*, is the owner's description of the repository. `docs/images/social-preview.png` is A at 1280 × 640.

The README on GitHub, light, dark and on a phone of 390 pixels: `docs/screenshots/866-readme-*.webp`.

## The Markdown files in the root

| File | Decision | Who has it in the root |
| --- | --- | --- |
| `README.md`, `LICENSE` | stay | 16 of 16 |
| `CONTRIBUTING.md` | stays | 15 of 16 |
| `AGENTS.md`, and `CLAUDE.md`, which points to it | stay | 13 and 4 of 16 |
| `SECURITY.md` | stays | 11 of 16, and Kubebuilder has it in `.github/` |
| `CODE_OF_CONDUCT.md` | stays | 10 of 16 |
| `MAINTAINERS.md` | stays | 8 of 16, some as `OWNERS`. `CODEOWNERS` and Governance point to it |
| `NOTICE` | stays | 4 of 16. The Apache License asks to pass it on |
| `ROADMAP.md` | stays | 2 of 16; Argo CD has it in `docs/`. Before 1.0 it is what people look for |
| `GOVERNANCE.md` | stays | 1 of 16. It is the owner's file |
| `SUPPORT.md` | **moved to `.github/`** | 0 of 16; Argo CD has it in `docs/`. GitHub finds it there as well, and it only points to a page |
| `DEVELOPMENT.md` | **moves to `docs/dev/development.md`**, with the layout below | 1 of 16 (kagent). Contributing leads to it |

`SUPPORT.md` moves in this change, by the owner's word of 2026-12-28. `DEVELOPMENT.md` is named in `hack/`, `.vscode/` and
the docs' menu, so it moves together with those.

## The layout of docs/

Carried out later, when the docs are up to date. Today it holds four things, for different people: guides, notes
for developers, plans, and evidence. `docs/screenshots` alone was 870 files and 157 MB when this was written.

What the ten trees show:

- **Guides are in folders by reader or subject** where the repository has them: Argo CD (`operator-manual`,
  `user-guide`, `developer-guide`), Coder (`install`, `admin`, `reference`), Cilium and Kubebuilder. Crossplane,
  Dagger, Flux, KEDA and Tilt keep no guides in `docs/`.
- **Notes for developers are apart:** `contributing/` in Crossplane, `docs/developer-guide/` in Argo CD,
  `docs/development/` and `docs/architecture/` in Temporal.
- **Plans have a folder of their own:** Crossplane's `design/`, Flux's `rfcs/`, Kubebuilder's `designs/` and Argo
  CD's `docs/proposals/`. Three of the four stand outside `docs/`.
- **No tree has a folder of evidence.** That is in pull requests.

| Now | Proposal | Reason |
| --- | --- | --- |
| Thirteen guides loose in `docs/` (`adopt.md`, `github.md`, `alerts.md` and others) | into `docs/guides/`, `docs/operate/` and `docs/reference/`, by the menu's sections | Whoever browses GitHub finds what the site's menu says. `url` in `docs/site/nav/` keeps the addresses |
| `docs/getting-started/` with 17 files | only the pages of *Get started*; the others to `guides/` and `install/` | An install for production is no first step |
| `architecture.md`, `design-history.md`, `openssf.md`, `DEVELOPMENT.md` | `docs/dev/` | They are for who works on thopus |
| `design.md` | stays | It is the spec, and `AGENTS.md`, the code and the plans name it there |
| `docs/plans/` | stays, with `done/` | Agents find their work there by `AGENTS.md`. Moving 308 files buys nothing |
| `docs/screenshots/`, `docs/ux-research/`, `results*.md` | `docs/evidence/`, for text and small pictures; new pictures go in the pull request | It keeps them out of the way of guides. What is in Git's history stays in a clone, so moving alone saves no space |

It is done in steps, each its own pull request with its links: first the loose guides, then the notes for
developers, then the evidence. `hack/check-doc-links.sh` and `go run . check` in `docs/site` prove each.

### What was done

**Step 1, the guides.** Fourteen guides and two pointers moved, each to the folder of its address on the site:

| To | Files |
| --- | --- |
| `docs/guides/` | `adopt`, `alerts`, `external-agents`, `github`, `shared-templates`, `template-authoring`; from `getting-started/` also `approvals`, `checks`, `deploys`, `releases`, `requests`, `schedules`, `steer` |
| `docs/operate/`, `docs/reference/`, `docs/help/` | `monitoring`; `templates`; `getting-started/troubleshooting` |

No address of the site changed. v0.33.2 has no menu of its own and gets main's, which now names files that it has
elsewhere, so an entry of the menu can say where its guide was (`before`, in `docs/site/README.md`).

A pointer stays where v0.33.2 sends people, in its chart, its samples or what its commands print: `adopt.md`,
`alerts.md`, `external-agents.md`, `github.md`, `monitoring.md` and `getting-started/deploys.md`. They can go when
v0.33.2 is no longer supported.

These stay, because moving them costs more than it gives:

| File | Why |
| --- | --- |
| `getting-started.md` | The notes of every release, `hack/release.sh`, `hack/quickstart.sh`, *Verify release* and the chart's tests name it. It would need a pointer at the same place, so `docs/` would be no emptier |
| `architecture.md` | Some 40 files name it, `AGENTS.md` and each message of `.golangci.yml` among them, and v0.33.2's chart does, so a pointer would have to stay. It stands beside `design.md`, which stays for the same reason |
| `getting-started/dedicated.md`, `getting-started/operations.md` | `hack/release.sh` raises the version in one folder of guides, and these two have one. A second folder is a change to how a release is cut, and not to a path. The chart and the installer of v0.33.2 name both in their errors |
| `chat-slack.md`, `comparison.md`, `requests-jira.md`, `requests-linear.md`, `getting-started/agents.md` | They are pointers already, at the place that v0.33.2 names |
| `getting-started/ai-agent.md`, `getting-started/webshop.md` | Pointers of *Get started*, in its folder |

**Step 2, the notes for who works on thopus.** `DEVELOPMENT.md` is `docs/dev/development.md`, and `design-history.md` and
`openssf.md` are beside it. No released chart, command or message names one of them, so no pointer stays.

**Step 3, the evidence.** On 2026-12-28 the owner said yes to deleting the pictures in `docs/screenshots/` that no text
names. Of 795 pictures (171 MB) 172 (71 MB) are deleted. Nothing else is, and the history is as it was.

**Commit `a7dccf8ef7085bb48115934abb4d82a2232f3fad` still has everything**; [Evidence](../dev/evidence.md#an-old-picture) has
the command that gets a picture back.

These stay, because a text names them or may mean them:

| Kept | Pictures | Why |
| --- | --: | --- |
| A text has the file name | 80 | It is named |
| `778-*`, `866-banner-*`, `866-readme-*`, `883-*`, `ui-shell-*`, `ui-overhaul/496-*`, `ui-v2/576-story-*`, `ui-v2/576-home-*` | 194 | A plan names them by that pattern |
| `ui-overhaul/` and `ui-v2/`, the others | 301 | In doubt: two finished plans name the folders and `<issue>-before-<view>.png`, but none of the files. They are 57 MB |
| `ui-object-*`, `docs-content/`, `docs-site/`, `702-*`, `818-explorer-*`, and the dark twin of a named picture | 48 | In doubt: a test builds the name, a finished plan links the folder, or the picture belongs to a named one |

**New pictures go in the pull request**, by the hash of a commit that takes them in and one that takes them out again.
[Evidence](../dev/evidence.md) has the rule and the commands. `make names` fails on a new picture in `docs/screenshots/`
(`hack/check-pictures.sh`).

**No folder `docs/evidence/`.** The deletion took away what made the move worth it. What is left is a record that
grows by text alone. A move would rewrite the paths in some 75 finished plans and break the links that issues have to
the text files on main, to give a folder a better name. `results.md`, `results-v3.md` and `ux-research/` stay for the
same reason.

## For the owner

GitHub's settings can't be changed from an agent's session.

1. **Description, website and topics:** on the repository's page, the gear beside *About*.
   - Description: `The open software factory: describe an app, and AI agents plan, build, review and release it on
     your own Kubernetes cluster.` It is yours, with what it does behind it, because search results show only this
     line. To keep yours as it is, change nothing.
   - Website: `https://jairjosafath.github.io/thopus/`
   - Topics: `ai-agents` `coding-agents` `agentic-ai` `software-factory` `kubernetes` `kubernetes-operator`
     `platform-engineering` `developer-tools` `devops` `gitops` `self-hosted` `claude-code` `llm` `code-review`
     `automation` `ontology` `knowledge-graph` `gitea` `helm` `golang`
2. **Social preview:** *Settings*, *General*, *Social preview*, *Edit*, *Upload an image*:
   `docs/images/social-preview.png`.
