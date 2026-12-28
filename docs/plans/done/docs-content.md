# Docs that show thopus (#699)

**Goal.** A reader who has never seen thopus can answer from the first screen
of the README and of the site: what does it do, what do I give it, what do I
get back, what does it need, and what isn't proven? And from there, every page
does one job, shows its result and leads to the next.

[docs-site.md](docs-site.md) built the site. Its pages were correct and
read as generic. This plan changes what they say and how a reader moves.

## What we learned

Read on 2026-12-23 and 24: some 50 pages of Databricks' and Warp's docs, the docs and
READMEs of about 20 projects (Argo CD, Flux, Crossplane, Kargo, Temporal,
Stripe, Kubernetes, OpenHands, GitHub's coding agent and others), Diátaxis,
the style guides of Google, Microsoft and GitLab, and Nielsen Norman Group's
studies of reading and menus. All 67 of our own guides and 40 READMEs.

- **The good ones show the product.** An example with a picture stands on the
  first screen; hard numbers stand beside the feature. Ours had pictures on
  one page and real output on two.
- **Tabs, then one short menu.** Databricks, Warp and Stripe have tabs in the
  bar and show only that tab's pages, all in sight, under small labels.
  Hidden menus are used far less (27% against about 50% on desktops in NN/g's
  study).
- **A README is short.** 16 comparable ones have a median of about 580 words.
  Ours had 2,729, and named another company's product before it said what
  thopus is.
- **Coding agents need their own pages:** how to write an issue for one, what
  can go wrong, how to get better results. We had none.

## Decisions

- **Six tabs:** Get started (with Install), Concepts, Guides, Operate,
  Reference, Help (with Contribute). `tab` in `docs/site/nav/` sets it, and a
  tab changes no address.
- **Files and addresses stay.** Scripts and tests name the files, v0.33 is
  built with main's navigation, and an address is a promise. A page that
  moves in the menu keeps its address with `url`.
- **Four page shapes and a style guide,** in
  [docs/dev/writing.md](../../dev/writing.md), held by `go run . check` where a
  program can: descriptions, *What you need*, *Next steps*, no links to plans,
  no two pages of one name.
- **Three labels for evidence:** demo data, a stand-in run, a real run with
  its version. The one real run on record is of 0.3.0, and says so.
- **One page for what isn't proven,** and one line on each page it concerns,
  in place of about 20 sentences in as many words.
- **No** votes, page-type labels, reading times or folding menus: no peer
  shows the last two, and a static site can't collect the first.

## Steps

1. Navigation: tabs, a menu per tab, cards on section pages, headings on small
   screens, captions and dark pictures, the checks, an index at `docs/README.md`.
2. Evidence: pictures of the UI's demo that a script can take again, the real
   pull request of 0.3.0, real `kubectl` tables.
3. New pages: How a change gets built, What runs where, Risks, Write a good
   issue, Let an app fix itself, Get better results, Configure a Crew, Choose
   a Git host, Feature status, Limits (generated), Conditions and reasons,
   Issue labels, Writing style, and two recipes: From an alert to a fix, Your
   first month on your own code.
4. Every other page into its shape; what is wrong in them corrected; the long
   ones split or cut.
5. README, `ui/README.md`, `ROADMAP.md`, `CONTRIBUTING.md`, `DEVELOPMENT.md`,
   `SECURITY.md`, a `SUPPORT.md`.
6. Facts checked against the code by someone who didn't write them; the whole
   site read as a newcomer, in a browser, light, dark and on a phone.

## Done when

- `go run . check` in `docs/site` finds nothing, with the new checks on.
- Every tutorial and how-to shows the result of its main command, or says in
  words what it is where nothing real exists.
- README is at most 800 words and shows a change that agents made.
- The menu of every tab fits its pages without folding, and the browser test
  passes.

## What came out

- 127 pages in six tabs; the README has under 800 words, from 2,729.
- Six readers who hadn't written the pages checked them against the code and
  corrected over 120 claims. Two more read the built site, as newcomers and as
  designers: 47 findings, then 35 smaller ones after the repairs.
- They found faults that weren't about words: `adopt` proposes check names that
  GitHub never reports (#700), and the UI's demo showed more agents at work
  than it had places.
- Evidence: [checks.txt](../../screenshots/docs-content/checks.txt) and the
  [pictures beside it](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/docs-content).
- The record of the real run on 0.3.0 was pruned from `docs/screenshots/`; it is
  `getting-started-0.3.0.md` at commit `a0f2b86b`.

## Left for a person

- One run with real agents on the current version, kept as evidence: the issue,
  spec, pull request, review, `kubectl get tasks` over time and the running
  app. Until then 0.3.0 is the only one.
- Someone new to thopus tries the quickstart and *Build your first app* from
  the text alone and writes down where they stopped.
- `dist/chart/README.md`, 6,705 words, is the owner's file: the audit's
  outline for it is in the issue. The READMEs of `templates/` need a version
  of each template, so they go with the next change to the templates.
