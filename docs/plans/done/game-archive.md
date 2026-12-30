# A game is released as an archive

Goal (#958): the docs, the tested combinations and the rule agree that a game in the browser can be released as an
archive, and a Unit whose workflow makes no release on purpose is asked for nothing.

## The game

`godot-web` is a `static-site` whose `make dist` packs the site, and its combination with `gitea-release` is tested.
`CheckDeploysItself` refused it, as it refuses every website that doesn't deploy itself: a website is served, not
downloaded ([browser-extension.md](browser-extension.md)). A game is both: people play it on their own site or on one
for games, which take the built files.

| Way | For | Against |
| --- | --- | --- |
| Drop the combination and its docs | no new field | takes away a release that is built and tested, and `make dist` in `godot-standard` then does nothing |
| A list of names in the rule | the smallest change | a catalog's own Framework can't be on it |
| A type of its own, as the extension has | the type says what it is | a game is served as a `static-site` too, so one type would mean what two do |
| **`releasesFiles` on the Framework** | its author says it, for any catalog | a field in `v1beta1`, and the chart's copy of the CRD |

The fourth is built. The field is optional and false by default, so nothing else changes: a website on `react-vite`
stays refused.

## The missing release

The workflow of `k8s-manifests` attaches the image it built or fails. So when it passes and there is no release, it had
none to make: there is no Dockerfile, or GitLab's CI pushed the image itself. `PackagesPublished` is then True with the
reason `NoPackage`, and its message says why there is no release.

- **No new state or reason.** `NoPackage` already means that there is nothing to publish, and is settled, so the Git
  host isn't asked again on each poll.
- **An adopted Unit and a Deployment of the user's own stay `NoRelease`.** What their workflows meant isn't known, and a
  release may still come.

## Done when

`TestBrowserGameIsReleasedAsAnArchive958`, `TestNoReleaseDue958` and the spec "asks for nothing where the Unit's workflow
had no release to make (#923, #958)" pass: [game-archive.txt](../../screenshots/game-archive.txt).
