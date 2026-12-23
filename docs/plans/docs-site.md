# A versioned documentation site (#676)

**Goal.** Whoever finds thopus reads its docs as they read those of any
established Kubernetes project: a site with a quickstart, a start their own AI
agent does for them, installation, concepts, guides, operations and
reference, for the release they run. A release publishes its docs by itself.

## What others do

Read on 2026-12-23, from the repositories and live sites of 22 projects
(cert-manager, Argo CD, Argo Workflows, Flux, Crossplane, Kubebuilder, Istio,
Kyverno, KEDA, External Secrets, Prometheus Operator, Tekton, Cilium,
Temporal, Traefik, Helm, Backstage, kagent, Karpenter, agent-sandbox, Gateway
API, GoReleaser):

- **Generator:** Hugo 11, the MkDocs family 4, Docusaurus 3, one each of four
  others.
- **Versions:** 17 of 22 have them; 13 of those one per minor, not per patch.
- **Place:** the docs are in the code's repository in 11, and in part in 2.
- **Order:** introduction, get started, installation, concepts, guides,
  operations, reference, troubleshooting, contributing.
- **Beyond the norm:** reference generated from the release (kagent, Cilium),
  a start for AI agents (4 of 22), `llms.txt` (5 of 22), old versions kept
  from outranking the current one (KEDA, Crossplane, Traefik).

## Decisions

- **Hugo with the Hextra theme.** Hugo is the peers' norm, is one Go program,
  and reads GitHub's Markdown as GitHub does, so a guide stays readable in the
  repository. We built the same guides with each candidate:

  | Candidate | Why not |
  | --- | --- |
  | Hugo and Docsy | As much code of our own as Hextra: its version menu breaks under a path such as `/thopus/`. Needs npm and a Sass older than 2.0. |
  | Material for MkDocs | End of life on 2027-05-05; MkDocs 1.x had its last release in August 2024. |
  | Zensical | 0.x, and its versions rest on a stopgap fork of mike. Look again when it has its own. |
  | Docusaurus | The best versions of all, for about 1,200 npm packages to keep current. The fallback if Hugo fails us. |
  | Starlight, VitePress | Versions are an early plugin, or absent. |
  | Antora, Sphinx, mdBook | Made for AsciiDoc or reStructuredText, or without versions. |

  Hextra leans on one maintainer and is before 1.0, so it is pinned and
  vendored, and a browser test covers what we build on it.
- **Hugo is a pinned Go tool** in `docs/site/go.mod`, a module of its own:
  Go builds it from checksummed source, and the operator's `go.mod` doesn't
  change. The theme, Mermaid, the search library and the font are committed,
  so a build needs no network once Go has the modules. Tests compare the
  copies with the published packages.
- **One build per version, from its tag, each time.** Every run builds every
  version with main's theme, so a fix to the site reaches the old versions,
  and no built page or copy of an old guide is committed. Hugo's own versions
  feature is not used: with it, Hextra's search in an old version answers from
  the newest.
- **One version per minor,** from its newest patch: `/v0.33/`. `/latest/` is
  the newest release, where the root leads, and `/next/` is main. The newest
  six minors stay; that is a setting. Main's docs reach `latest` with the next
  release, since a tag can't change. The first is v0.33: v0.32 documents kinds
  that are gone and links to its files on GitHub.
- **Old versions step back.** A page points search engines to its twin in
  `latest`, or asks not to be listed when it has none, and carries a notice
  that leads to the same page in `latest`.
- **Guides stay where they are.** Release scripts, tests, the UI and the CLIs
  name their paths. The navigation (`docs/site/nav/`, a file per section)
  gives each its place and address. A link that leaves the published pages
  goes to GitHub at that version's tag. Plans, screenshots and research are
  not published.
- **A broken link fails the build,** and so does a bad anchor, raw HTML or a
  diagram without a title, with the file and line, on `next` only: a dead link
  in a tag can't be fixed and mustn't block a release. `next` is the checkout
  that builds, committed or not, so the check and the preview are the same
  build.
- **Nothing is forgotten.** A guide under `docs/` that no navigation file lists
  fails `next`, unless `docs/site/site.yaml` says it isn't for the site.
- **The reference is generated:** the custom resources from `config/crd/bases`
  and the chart's values from `values.yaml`, by a small Go program at build
  time. No tool on offer reads ours: crd-ref-docs writes an empty page and
  drops the CEL rules, and helm-docs finds no comments. The commands' `-h`
  output is committed, and a check fails when it is stale. The Go API is
  pkg.go.dev's.
- **The AI-guided start wraps the quickstart script.** The reader pastes a
  short prompt; their agent downloads one Markdown file and follows it. It
  checks the machine, shows a plan and waits for a yes, never asks for a key,
  proves the result and says how to undo it. The models are NVIDIA NemoClaw's,
  Coder's and Clerk's. It runs outside a clone: AGENTS.md rightly tells an
  agent in one never to touch a cluster.
- **Agents can read the docs too:** `llms.txt` and a Markdown twin of every
  page.
- **GitHub Pages, from a workflow of its own.** `docs.yml` runs when Release
  has succeeded (a release made with `GITHUB_TOKEN` starts no workflow, and a
  failed one leaves its tag), on pushes to main and by hand. One deployment
  replaces the whole site.

## Navigation

Sections are named for what the reader wants, and each page has one Diátaxis
type (tutorial, how-to, reference, explanation).

| Section | Holds |
| --- | --- |
| Get started | What is thopus, Quickstart, Set up with an AI agent, Your first app, Your first Problem |
| Install | Requirements, Install with Helm, Model credentials, Production install, Upgrade, Uninstall |
| Concepts | The model, Scaffolding and Standards, Crews and Tasks, The fence, Comparison, Glossary |
| Guides | Build, agents and models, Git hosts, requests, chat, ship |
| Operate | Access, backup and restore, monitoring, node loss, cost |
| Reference | Custom resources, chart values, commands, templates, compatibility |
| Help | Troubleshooting, FAQ, support |
| Contribute | Set up, structure, tests, writing docs |

## Steps

1. The site: build, theme, versions, link check, landing page, today's guides.
2. On top of it, side by side: the generated reference; concepts; get started
   and the AI-guided start; install, operate and help; guides and contribute.
3. The workflows that check a pull request's docs and publish the site.

## Done when

- `next` builds with no broken link or anchor, and a page that has one fails.
- The version menu, search and notice work in a browser, in light, dark and
  on a phone.
- Every kind, every CEL rule and every chart value has its place in the
  reference.
- The owner has turned Pages on (Settings, Pages, Source: GitHub Actions) and
  a release has published its docs. That is the owner's act.
