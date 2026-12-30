# A browser extension is released as files

Goal (#929): a person can have a browser extension built with React and Vite, and its release holds the files they
load unpacked in Chrome, as a zip.

## Why the rule refused it

`gitea-release` attaches what `make dist` writes directly into `dist/`. It was for programs and VS Code extensions.
#1607 let it take `function`, `service` and `static-site` too, because an AWS Framework's release carries its cloud
assembly, and #1773 added `worker` and `job`. `CheckDeploysItself` keeps every other Framework out: a website's build
is folders, which the workflow doesn't attach, and a website is served, not downloaded. So the rule is right for
websites. What was missing is a choice for a web build that people do download.

## The ways considered

| Way | For | Against |
| --- | --- | --- |
| `gitea-release` takes a `static-site`'s build | the smallest change to the rule | every website could get a release of files that nobody serves, by one wrong word in a plan; the type would no longer say that it is served; nothing writes a manifest |
| a Framework of its own, `browser-extension` | a clear name in the catalog | a second copy of `react-vite`, its lock file and its upkeep; about 60 places in `ts-standard` that ask for `react-vite` would have to ask for both |
| **`react-vite` also makes an `extension`** | the type says what it is, `gitea-release` takes that type already, and one Framework serves both, as `python-cli` serves `cli`, `worker` and `job` | the template asks for the type in seven files |

The third is built. `static-site` with `gitea-release` stays refused, so no website gets a release of files.

## Steps

1. `react-vite` v1.4.0: as an `extension` it writes `manifest.json` (Manifest V3, the page as the popup, no
   permissions) and builds into `out/`.
2. `ts-standard` v1.19.0: `make dist` packs `out/` as `dist/<unit>-<version>.zip`, `make check` packs it too and reads
   it back, and the guides say what an extension adds.
3. `gitea-release` v1.20.0: `RELEASING.md` names the zip and where the version is.
4. The refusal names `k8s-manifests`, and type `extension` for a Framework that makes one.
5. The catalog entries in `dist/chart/values.yaml`, which the owner changes.

## Choices

- **The version is in `package.json` alone.** The build writes it into the manifest, so a release changes one file, as
  for every Node template. Chrome takes only numbers there; the whole version goes in `version_name`.
- **`make dist` runs `package.json`'s `build` script,** not Vite itself. A content script needs a build of its own, and
  the Makefile is protected: an agent adds that build to the script.
- **No icon.** Chrome wants PNG and takes no SVG, and shows the name's first letter without one.
- **No store.** A release is for people who load the extension themselves. The zip has `manifest.json` at its root, as
  the Chrome Web Store asks, so a person can upload it there.

## Done when

`TestBrowserExtensionPlansOnReactVite929` and `TestReactViteAsABrowserExtension929` pass, and a rendered extension
passes its `make check` and loads in Chromium from its zip:
[browser-extension.txt](../../screenshots/browser-extension.txt).
