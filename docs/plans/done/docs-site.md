# A versioned documentation site (#676)

**Status (2026-12-23): built,** in #686 to #692 and fitted together by #693.
The first publication waits for the owner ([Left for a person](#left-for-a-person)).
Evidence: [docs/screenshots/docs-site](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/docs-site).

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
type (tutorial, how-to, reference, explanation). `docs/site/nav/` is the truth;
this is what each section is for.

| Section | Holds |
| --- | --- |
| Get started | What is thopus, Quickstart, Set up with an AI agent, Your first Problem, Your first app by hand, The webshop example, and the instructions an AI agent follows |
| Install | Requirements and trust, Install with Helm, Model credentials, Production install, Verify, Upgrade and roll back, Uninstall |
| Concepts | The model, Scaffolding and Standards, Crews, The fence, Releases and deploys, How thopus compares, Glossary |
| Guides | Steer the work, Build, Agents and models, Connect, Ship |
| Operate | Access, Gitea's address, backup and restore, node loss, monitoring, cost |
| Reference | Chart values, templates, compatibility, custom resources, commands |
| Help | Troubleshooting, FAQ, Get help |
| Contribute | From an issue to a merge, set up, structure, API types, tests, writing docs |

What a reader does with a running factory is in Guides, not in Get started,
even where the file is under `docs/getting-started/`: the files stay where
scripts and tests name them, and an address, once published, has to stay.

## Steps

1. The site: build, theme, versions, link check, landing page, today's guides
   (#678, #686).
2. The workflows that check a pull request's docs and publish the site (#684,
   #687).
3. Beside each other, on top of the first: the guides (#683, #688), the
   generated reference (#679, #689), install, operate and help (#682, #690),
   concepts (#680, #691), get started and the AI-guided start (#681, #692).
4. The whole (#693). Merged, the parts linked little to each other, and the
   browser test looked for pages that others had replaced. Seven reviewers
   read the 105 pages; what held of their findings is fixed: the links between
   the parts, search, the menu, and what the pages had wrong.

## Done when

- `next` builds with no broken link or anchor, and a page that has one fails.
  **Done:** 105 pages, none.
- The version menu, search and notice work in a browser, in light, dark and
  on a phone. **Done:** 15 browser tests.
- Every kind, every CEL rule and every chart value has its place in the
  reference. **Done:** tests in `docs/site` hold it.
- The owner has turned Pages on and a release has published its docs. **Open.**

## Left for a person

- Turn Pages on: Settings, Pages, Source: GitHub Actions. Only the owner can.
- Add `docs-check` to the workflows in `hack/check-workflows_test.sh`; `hack/`
  is the owner's to change. Until then one case of Lint's shell tests fails.
- See the first release publish its docs.
