# The logo, its files and its rules

Issue: [#879](https://github.com/JairJosafath/thopus/issues/879). Written 2026-12-28, from main at 47f92d5.

**Status:** done. Open are the points in [For the owner](#for-the-owner).

## Goal

The three nested squares give way to a better logo, in the imagery of the banner. It is done when nothing shows the old one
as thopus's logo, when someone can find and download the right file from the repository or the docs, and when a page says how
to use it.

The owner chose from pictures in two rounds on 2026-12-28: a cube on two layers, an orange cube on blue. It is
something built, standing on the layers that the ontology is made of, and the cube is the banner's own.

## What others do

Read on 2026-12-28.

| Project | Files | Rules |
| --- | --- | --- |
| [CNCF artwork](https://github.com/cncf/artwork) | "2 formats (PNG & SVG), 3 layouts": horizontal, stacked and icon, in "color/black/white" | apart |
| [Kubernetes](https://github.com/kubernetes/kubernetes/blob/master/logo/usage_guidelines.md) | the same three layouts, at the CNCF, in 5 colours | a short page: be accurate, and don't suggest an endorsement |
| [Docker](https://www.docker.com/company/newsroom/media-resources/) | symbol, logotype, and both together | clear space, at least 24 pixels high, pictures of what not to do |
| [Supabase](https://supabase.com/brand-assets) | icon and wordmark for light and for dark, a wordmark in one colour; SVG and PNG | which one when, the colours, a download beside each |
| [Tailwind CSS](https://tailwindcss.com/brand) | mark and logotype; `logo-light.svg` and `logo-dark.svg` in the repository | naming: "ComponentStudio for Tailwind CSS", not "Tailwind Studio" |
| [GitHub](https://brand.github.com/foundations/logo) | mark and lockup | black or white mostly, how to write the name, pictures of what not to do |
| [Rust](https://github.com/rust-lang/rust-artwork) | the logo in SVG, and PNGs from 16 to 512 pixels | a [policy](https://rustfoundation.org/policy/rust-trademark-policy/) with uses that need no approval |
| [Python](https://www.python.org/community/logos/) | with the name, and the snakes alone; SVG and PNG | encourages use to say that something works with Python |
| [Grafana](https://grafana.com/trademark-policy/) | | a legal policy with marks and symbols |

Databricks' page of media files could not be found at the address tried.

## What thopus has

| Decision | Why |
| --- | --- |
| Horizontal, stacked, mark: the three layouts of the CNCF | Whoever puts logos of cloud software side by side asks for these |
| The name alone too | The owner asked for it, and Docker has it |
| Four colourings: on light, on dark, black, white | CNCF's three, with the coloured one split in two: its dark letters are lost on a dark page. The names say the background and not the colour, so nobody takes "light" for the wrong one |
| In one colour, gaps part the faces of the cube | One flat colour is one colour: no greys |
| The mark drawn again for 32 and for 16 pixels | The layers blur in a browser tab. The corners are on whole pixels |
| An avatar with its background | A round crop of the mark alone would cut its corners, and a see-through one is lost on some pages |
| SVG for all; one PNG of each in a useful size | SVG makes the sizes unnecessary, and the PNGs are for programs that don't read it. All together are under 1 MB |
| A folder for each layout, and the project, layout and colouring in each name | A downloaded file still says what it is |
| `docs/images/logo/` | The docs' pictures are in `docs/images/`, and the guidelines take these as theirs |
| One source, `logo.yaml`, and `go run . logo` | A colour changes in one place. The docs site's program has what it takes already: Go, a YAML reader and `golang.org/x/image`. No browser is needed, so its own tests can compare each file |
| The guidelines are a page of the docs, under *Help* | They belong to who uses thopus, not to who works on it |

**Left out:** EPS, PDF and AI files (an SVG opens in every program that wants them); a ZIP, which would be a
second copy to keep; PNGs in many sizes; the lockup with a partner's logo that Docker has; a policy in legal words.

## Evidence

![The folder's README](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/879-folder-readme.webp)
![The page of the docs, light and dark](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/879-docs-page.webp)
![The same on a phone](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/879-docs-page-phone.webp)
![The banner, wide and on a phone](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/879-banner.webp)
![The UI: the narrow sidebar, and the menu on a phone](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/879-ui.webp)
![The docs and the UI as tabs of a browser, light and dark](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/879-tab.webp)

The pictures of the UI in `docs/guides/images/` are taken again, as they show the mark.

## For the owner

1. **Social preview:** GitHub keeps its own copy. If you uploaded the old one: *Settings*, *General*, *Social preview*, *Edit*,
   *Upload an image*: `docs/images/social-preview.png`.
2. **Trademark:** the page is a request in plain words and claims no trademark. Trademarks are reserved to you
   ([GOVERNANCE.md](../../../GOVERNANCE.md)). Whether you want a `TRADEMARK.md`, which step 5 of
   [the plan for what is open](../open-and-hosted.md) names, is yours to decide, and also whether merchandise
   needs your word: the page doesn't speak about it.
3. **Other logos:** the logo was compared by eye with about twenty known ones. The nearest is Buffer's stack of
   layers. That is no legal check.
