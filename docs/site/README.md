# Write the docs

The site is every guide of a version, in the order of its navigation, with
[Hugo](https://gohugo.io) and the [Hextra](https://github.com/imfing/hextra)
theme. This folder holds the program that builds it. The guides stay where
they are, under `docs/`, and read as well on GitHub.

## Preview an edit

```sh
cd docs/site
go run . serve
```

This serves the docs of your checkout, committed or not, on
<http://localhost:1313/thopus/>. Edit, then reload the page: it is built again
when a file changed. The first run compiles Hugo, which takes about a minute.
You need Go and nothing else.

Before you push, run `go run . check`: a pull request fails on what it finds.
*Docs check* (`.github/workflows/docs-check.yml`) also tests this program, lints
it, looks for known vulnerabilities and runs [the browser test](#the-browser-test).

It keeps the whole site it built for a week, as `docs-site` on the run's page.
To look at a pull request's docs, download that file and serve it:

```sh
unzip docs-site.zip -d docs-site
python3 -m http.server --directory docs-site   # http://localhost:8000/thopus/
```

## Add a page

1. Write the guide as a Markdown file under `docs/`. Its first line is its
   title, `# Like this`, and it is the only heading of that level.
2. Give it a place in a file of `docs/site/nav/`, one file per section:

   ```yaml
   title: Guides                  # the section, as the menu has it
   tab: Guides                    # its tab in the bar; the title when not set
   description: One task each.    # on the section's own page
   pages:
     - source: docs/guides/adopt.md  # from the repository's root
       menu: Adopt a repository   # when the title is too long for the menu
       type: how-to               # tutorial, how-to, reference or explanation
       description: Put a Crew on a repository you have.   # what a reader gets from it
       search: [existing code]    # words to find it by that its title lacks
     - group: Connect             # a heading in the menu
       pages:
         - source: docs/guides/github.md
     - generated: values          # pages that a program makes
   ```

   The description of a section or a group may link to a guide, by its path
   from the repository's root as in `source`.

3. Run `go run . index`, which writes [docs/README.md](../README.md), the list
   of the guides on GitHub, from `nav/`. A test fails until you do.
4. Look at it in the preview.

Sections with the same `tab` share one, and the menu beside a page has that
tab's pages alone. The tab leads to the page of its first section, which goes on
with the other sections of the tab, each under a heading with its description
and its pages. Those sections have a page of their own too. A tab adds nothing
to an address, so a section can change tabs after a release.

The address is the section and the file's name: `/guides/adopt/`. A group adds
nothing to it, and a section's groups come after its other pages. `slug` sets
the last part, `url` the whole address, and a section can have a `slug` too. The
site shows `description` wherever it lists the page. An address is a promise:
once a release has published it, [it leads somewhere](#move-a-page).

A release raises the line `VERSION=X.Y.Z` in docs/getting-started.md and in the
pages directly in docs/getting-started/, and nowhere else. On any other page
don't write a release number: look it up, as docs/install/upgrade.md does.

A guide under `docs/` that no file lists fails the check, so none is
forgotten. One that isn't for readers of the site goes under `unlisted` in
`site.yaml`.

A guide has three more settings:

| Setting | What it does |
| --- | --- |
| `planned: true` | The guide may not exist yet. The menu, the index and the links in a `description` leave it out until it does. Take the line away then |
| `hidden: true` | The guide has its address, and the search, `llms.txt` and the sitemap have it. No menu, list or index does |
| `limit: 900` | How many words it may have, when its type's [limit](#warnings) doesn't fit it |

## Move a page

An old address always leads on to where the text is now. There are four cases:

- **The page goes to another section.** Keep its address with `url`.
- **The file goes to another folder.** Name the file that it was with `before`, as in
  `before: docs/adopt.md`, and keep the address with `url`. v0.33.2 has main's menu and the file
  at its old place, and shows it from there. Where a release or its commands name the old file, leave
  a pointer there, as below. It needs no entry in `nav/`, because the guide has its old address.
- **Its text goes into another guide.** Leave the file, since code and old links
  name it, and make it a pointer: the marker, the title and a link for a reader
  on GitHub.

  ```md
  <!-- moved: docs/concepts/crews.md#more-hands -->
  # Tune a Crew

  This is now part of [Who does the work](../concepts/crews.md#more-hands).
  ```

  The marker names a guide of the navigation from the repository's root, and may
  name a heading. Leave the pointer's entry in `nav/`: it says which address leads
  on. The site has the pointer in no menu, index, search, `llms.txt` or sitemap. A
  link to it leads to the new page, whatever heading the link names. A reader's
  bookmark of a heading keeps it when the marker names none, and is at the top
  when the new page has no such heading. When the marker names one, all go there.
  The check reads the pointer's own links and HTML as those of any guide.
- **A section or a group goes, or gets another name.** Its own page had an
  address too. Give that to what took over, a section, a group or a guide:

  ```yaml
  title: How it works
  was: [guides, guides/recipes]
  ```

A build of all versions fails when an address of the newest release leads
nowhere in `next`. A release without a `nav/` of its own, v0.33.2, has main's, so a
change of the menu moves its pages too: `addresses/v0.33.2.txt` lists what it had,
and the build fails when one of those leads nowhere in it. What it has no page for
leads to the section, or to the first page. The file goes when that release does. A version has the redirects of its own pointers and `was`. A
pointer's entry can have a `was` too. An address there is a plain path such as
`guides/connect`, and none that a page has: the check fails on any other.

A test that reads a page by its name reads the page that its pointer leads to
(`text` in [quickstart_test.go](quickstart_test.go)).

## The shape of a page

[The writing style](../dev/writing.md) says what each type of page has. The
check of your checkout ([internal/shape](internal/shape/shape.go)) fails, with
the file, the line and what to do, on:

- a guide without a `description` or a `type` in `nav/`;
- two pages with the same title in the menu, on any tab;
- a tutorial or a how-to with a heading `## What you need` after a numbered step;
- a link to `docs/plans/`, its whole address on GitHub too;
- [a badge](#badges) with other words than the three there are.

No heading is asked for. The first two hold for every guide, the others not for
the pages of *Contribute*, and none for a released version.

## No Kubernetes for a user

A page for users says how to do a thing in the UI. `kubernetes` in `site.yaml` holds the guides to it
([internal/kubernetes](internal/kubernetes/kubernetes.go)). It counts a page's lines that have `kubectl` or `helm`, or
that start a manifest with `apiVersion:`:

- `sections` are the ones that may have such lines, by their slug. Generated pages may too.
- `pages` are the guides that have some still, each with how many. One more line fails, and so does the first one on
  any other page.
- After you take lines out, the check warns until you lower the page's count to what it says. A page without any leaves
  the list. Never raise a count.

After a merge conflict in the list, take the lower count and run the check. Two pull requests that both lower a page
from 5 to 4 merge without a conflict, though the page has 3. That is why a count that is too high is a warning, at the
end of the output, and doesn't fail main: lower it with your next change.

The UI's texts have lists of their own, in `ui/src/model/kubernetesTexts.test.ts`.

## No setting without a form

Every everyday setting has its place in the UI, and the guides name it. `noForm` in `site.yaml` holds them to that
([internal/noform](internal/noform/noform.go)): words such as "no form", "not in the UI yet" or "only in files" fail on a
page for users.

- `sections` are the ones that may say it, by their slug.
- `stays` are the things that whoever runs the cluster does, such as test environments and Argo CD, each with its page.
  A paragraph, a row or an item that links to one of these may have the words. Better is a plain sentence that says who
  does it.

An entry that no page for users links to is a warning: the thing has a form by now, or a guide forgot it. Never add an
everyday setting: build its form.

## Warnings

A link to a pointer, or to a heading that another guide no longer has, fails.
The check says which page to link to.

The check prints these and passes:

- a page with more words than its type may have: an explanation 700, a tutorial
  650, a how-to 750. `limit` in `nav/` sets another number for one page;
- more than two paragraphs or 80 words between two things to look at. Those are
  pictures, code and tables;
- an explanation without a drawing, an SVG, in its first 60 words.

What a reader reads counts as words: text, headings, tables and captions. Code
and alt texts don't. A reference may have any length unless it has a `limit`,
and the pages of *Contribute* are held to none of these.

`strict: true` in `site.yaml` makes these fail too.

## Links, pictures and diagrams

Write a link as GitHub wants it, relative to the file:
`[Install](../getting-started.md#1-install-the-factory)`. On the site it leads
to the page. A link to a file that isn't on the site, such as a sample or
`docs/design.md`, leads to GitHub at the version's tag.

The check fails, with the file and the line, on:

- a link or an image whose file doesn't exist;
- an anchor that no heading has, on the same page, in another guide, in a generated page or in a
  Markdown file on GitHub;
- a Mermaid diagram: the site draws none;
- raw HTML, which the site leaves out. Put a placeholder such as `<name>` in
  backticks. A comment is fine.

A link whose text is a file's name, `[github.md](github.md)`, shows the
page's menu title on the site. A link with a query, such as
`x.md?plain=1#L3`, always leads to GitHub.

A picture is an image of the repository, best an SVG, with an alt text that
says what it shows. The title is its caption, in plain text:

```md
![The card of a spec, with a summary and two buttons](images/spec.webp "Read the summary first. Demo data.")
```

- A click opens the picture at full size.
- For the dark theme, put a second file beside it, `images/spec-dark.webp`. The
  site finds it by its name; the Markdown names the first alone. An SVG without
  one gets its light and dark swapped.
- For a phone, put `images/spec-phone.webp` beside it, and
  `images/spec-phone-dark.webp`. A window narrower than 768 pixels shows it, and
  a click still opens the first. Without one a phone shows the first whole; an
  SVG or a picture without a dark twin that is wider than 720 pixels it scrolls
  sideways, so that its words can be read.
- `ui/scripts/docs-shots.mjs` takes the pictures of the UI, with two pixels to a
  point. The site shows a `.webp` with a dark twin at half its pixels at most,
  so that a small card isn't blown up.
- Give a picture a paragraph of its own. One in a line of text or in a link has
  no caption.

The first page has its picture, with a `caption`, in `landing.yaml`. Like that
page's words it is main's for every version.

A drawing is made with [the drawing kit](../dev/drawings.md), not as a Mermaid
block.

A link to a file of [the logo](../images/logo/README.md) saves the file. One to any other picture
leads to GitHub.

Notes use GitHub's own form, `> [!NOTE]`, with `TIP`, `IMPORTANT`, `WARNING`
or `CAUTION`.

Put what a command prints in a `console` block, and a message or a text to copy
in a `text` block. Their long lines wrap, unless a line has three spaces or more
between words, as the columns of `kubectl get` have: then the block scrolls. So
does one in any other language.

In a block of YAML, light the lines that the text is about. `filename` puts a
name above it. GitHub shows the block without either, and the manifest is
checked all the same:

````md
```yaml {filename="unit.yaml",hl_lines=[3,"5-7"]}
````

## Badges

A badge says how far a feature is tested. It is a link in code to *Feature
status*, in a paragraph of its own right below a heading:

```md
## Runners on another machine

[`experimental`](../reference/status.md)
```

The site puts it beside the heading, whose anchor stays as it was. GitHub shows
the link. It says `experimental`, `tested against a stand-in` or, for what that
release doesn't have yet, `after v0.33.2`, `after v0.34.1` or `after v0.35.1`. It can stand in a line of text or a
table too. When the last page about one of these releases is gone, take it out of
[internal/shape](internal/shape/shape.go) and `layouts/_markup/render-link.html`.

## Versions

```sh
go run . build -base-url https://HOST/thopus/ -out public
```

This builds the whole site: `/next/` from the checkout, a folder for each of
the newest minors from its newest patch's tag, and `/latest/` for the newest of
them. A tag brings its own guides and navigation; one from before the site has
main's navigation without the pages it lacks. Main's theme goes on all of them,
so a fix to the site reaches the old versions. A problem in a tag is printed
and stops nothing, since a tag can't be fixed.

| Flag | What it does |
| --- | --- |
| `-only next` | builds those versions alone, and the rest of the site without the others |
| `-releases FILE` | takes the published releases from a file, a tag a line, or from standard input with `-`. A list without a release is an error. Without it every tag `vX.Y.Z` of the clone counts, and a release that failed leaves its tag |
| `-out DIR` | the folder to write, `public` when not set |
| `-base-url URL` | where the site will be; links for search engines and agents are whole addresses |

The clone needs its tags: `git fetch --tags`.

`site.yaml` has the settings:

| Setting | What it is |
| --- | --- |
| `github`, `branch` | where links to files go, and the branch `next` is |
| `minors` | how many minors keep a folder. An older one becomes a link to its docs on GitHub |
| `oldest` | the first minor that may have a folder |
| `unlisted` | guides under `docs/` that need no place in the navigation |
| `kubernetes` | the sections that may ask for Kubernetes, and [the pages that do still](#no-kubernetes-for-a-user) |
| `noForm` | the sections that may say that the UI lacks something, and [what stays with whoever runs the cluster](#no-setting-without-a-form) |
| `strict` | whether the check's [warnings](#warnings) fail |

`landing.yaml` holds the words and the picture of the first page. A card
whose guide a version lacks is left out there, and `older` has the cards of a
version that lacks them all.

`numbers.yaml` has the factory's numbers on that page. `go run ./hack/results`
writes it from the newest report in `docs/results`; don't edit it. Without a
report there is no such file, and the page has no numbers.

## Publish

GitHub Pages serves the site, and *Docs* (`.github/workflows/docs.yml`) puts it
there. The owner turns that on once: **Settings**, **Pages**, **Source: GitHub
Actions**. Then run *Docs* by hand, or wait for the next release. Until then
each run builds the site, says that Pages is off and deploys nothing.

Every run builds all versions again from main's newest commit and the
published releases, and replaces the whole site. It runs:

- when *Release* has succeeded, for the new version. A failed one starts no
  build. If it failed after its GitHub release was made, that release counts as
  published and the next run has its docs. A draft or a pre-release gets none;
- on a push to main that changes the docs or what they are made of, for `next`;
- by hand: **Actions**, **Docs**, **Run workflow** on `main`, or
  `gh workflow run docs.yml`.

Runs wait for each other, and each builds what is newest when its turn comes. A
problem in main's docs fails the run, and the site stays as it was, without a
new release's docs too, until main is fixed. If only **Deploy** failed, run
*Docs* by hand: starting the failed job again deploys what that run built, which
may be older than the site. Run *Docs* by hand too after a change of the site's
domain, since every address in the pages has it.

**A fix to an old version.** A change to the theme or to this program reaches
every version with the next run. A guide's text is fixed at its tag: the fix is
on `next` once it is merged, and on `latest` with the next release. The older
minors keep what their last patch said.

**Undo a bad deployment.** Fix or revert the change on main: the push publishes
the site again. When that takes too long, open the last good run of *Docs* and
start its **Deploy** job again, not all jobs: it deploys the site that run built,
which GitHub keeps for 30 days. The next run replaces it, so fix main all the
same.

**Take a release's docs off.** Mark the release as a pre-release and run *Docs* by
hand. Its minor then shows the patch before it, or goes when there is none. The
quickstart's download follows GitHub's latest release, so that moves back too.

## Pages that a program makes

A generator is a Go type with two methods, `Name` and `Pages`, that gets a
version's files and returns pages of Markdown
([internal/generate](internal/generate/generate.go) says what each field is).
Register it in `main.go` and place it in the navigation with
`- generated: NAME`. A page can stand for files of the repository. A guide's
link to `dist/chart/values.yaml` then leads to the values' page on the site,
and to the file on GitHub.

There are five, and one kind of page that is committed:

| Page | Made from | By |
| --- | --- | --- |
| Custom resources | `config/crd/bases`, with an example from `config/samples` and the guides that have a manifest of the kind, apply a sample of it or link to its file | [internal/crds](internal/crds/crds.go), at each build |
| Limits and defaults | the numbers in `config/crd/bases`; a list's CEL rule counts when it allows less than `maxItems` | [internal/crds](internal/crds/limits.go), at each build |
| Helm chart values | `dist/chart/values.yaml` and its comments | [internal/values](internal/values/values.go), at each build |
| Template versions | `templates/versions.txt`, and `catalog.entries` of `dist/chart/values.yaml` for what goes together | [internal/templates](internal/templates/templates.go), at each build |
| Release notes, under *Help* | its own text; the notes themselves are on GitHub | [internal/releases](internal/releases/releases.go), at each build |
| Commands | what each command prints for `-h` | [internal/commands](internal/commands/commands.go), when you run `go run . commands` |

The commands' pages are in `docs/reference/commands`, because a build of the
site doesn't build the operator. `go test ./...` fails when one is stale: run
`go run . commands` and commit what changed. A tag from before they were
committed has none.

The reference has more fields than a reader wants at once. The fields of a
custom resource's `status`, and those of a chart value that holds several, wait
in a closed box below a table of their names and first sentences. A generator
asks for it with `Folded`, the ids of such headings. A link to a field opens its
box, the search finds what is in one, and the page's Markdown has it all. On a
narrow window a table of fields has their type and default below the name.

*Conditions and reasons* is written by hand. A test fails when it lacks a reason
of `api/v1beta1`, `internal/model`, `internal/controller` or `internal/engine`:
a `Reason` constant, or a text right after a condition's status in a call.

## Manifests in the guides

A fenced block of YAML with an object of `factory.thopus.io`, or one that a
shell command reads from `<<'EOF'`, is checked against the CRDs of the same
checkout ([internal/manifests](internal/manifests/manifests.go)). A field that
doesn't exist, a wrong type or a value outside its limits fails
`go run . check`, with the line. CEL rules aren't checked: they take an API
server.

## The browser test

```sh
cd docs/site/browser
npm ci
npx playwright install chromium
npm test
```

It builds the site, then checks in a browser what the build can't: the version
menu, the notice, search within one version, copying a page, the menu beside a
page at each width, the mark in "On this page", the reference's closed boxes,
pictures and their captions, logos on cards and nowhere else, wrapped output,
badges and lit lines, phones, and accessibility with axe in light and dark.
`SITE=DIR npm test` tests a site that is already built, and `CHROMIUM=PATH` uses
a browser you have. It needs the clone's tags.

## Update what is vendored

| What | Where | How |
| --- | --- | --- |
| Hugo | `go.mod`, which has its version | `go get -tool github.com/gohugoio/hugo@VERSION && go mod tidy` |
| Hextra | `_vendor/`; its version is in `modules.txt` | `go tool hugo mod get github.com/imfing/hextra@VERSION && go tool hugo mod vendor && go mod tidy` |
| FlexSearch | `assets/js/flexsearch.bundle.min.js` | see below |
| Inter | `static/fonts/` | see below |

`browser/package.json` has the versions of the last two. Raise one there,
run `npm install`, and the browser test names the file to copy from
`node_modules`. That test compares them byte for byte, and `go test ./...`
does the same for Hextra with the module Go downloads, so a changed copy
doesn't pass.

The drawings hold the letters of Inter that they use, so after a new Inter file run
`go run . draw` too, which draws all of them again ([the drawing kit](../dev/drawings.md)).

Dependabot proposes updates every week, of Hugo and the test's packages as
well. Its pull request for one of the last two stays red until you copy the
file on its branch, and it doesn't see Hextra: look for a new version by hand.

Their licences are in `static/licenses/` and go out with the site.

A file under `layouts/` or `assets/` with the path of one of Hextra's takes its
place, and an update of Hextra doesn't change it. This lists them:

```sh
(cd _vendor/github.com/imfing/hextra && find layouts assets -type f) |
  while read -r file; do if [ -e "$file" ]; then echo "$file"; fi; done
```

They are the page (`docs/single.html`), its menu, "On this page", breadcrumb,
pager and version menu, the code block, Mermaid block, image and link in
`layouts/_markup/`, and the scripts `sidebar.js` and `toc-scroll.js`, with a few
small ones. After an update, compare each with the new version in `_vendor/`,
take over what changed there, and run the browser test. Look at the version menu
too (`layouts/_partials/language-switch.html`): it sits in the theme's language
menu and uses its class names. `custom.css` and what is in
`layouts/_partials/custom/` have a place that the theme leaves for a site.
