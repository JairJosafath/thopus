# The catalog without the chart's Gitea (#779)

**Goal.** An install on GitHub, GitLab or a Gitea of one's own has the full
catalog in the projects it names, by settings alone.

```yaml
gitea: {enabled: false}
catalog:
  projects: [webshop]
```

## What was there

- `template.url` is any `http(s)` Git repository; `template.path` can name a
  folder of it (#35). The operator reads it with the GitProvider's token when
  the hosts are the same, and without one elsewhere.
- The thopus repository is public, so nobody needs a copy to read it. But a
  fetch loads the ref's whole tree into the operator's memory: 220 MB at a
  thopus release, 4 MB of it templates, against a limit of 512Mi.

## Decisions

1. **One repository, a tag per template:** `go-cli/v1.4.0` holds go-cli's
   files at its root. A fetch is small, the pins are `versions.txt`'s, and a
   copy is one repository, not 30.
   - Not a release tag with `path: templates/go-cli`: the size above, and every
     release would move every Standard's pin, so open a pull request on every
     Unit for its CI image alone (#284).
2. **The default is the thopus repository.** Release pushes the tags there,
   before the chart that names them. No new repository, package or account.
3. **A copy is one command,** `push-templates` in the seed image, which holds
   that release's templates: it works with an image from a registry of one's
   own and no internet. It is the script Release runs. The commits are
   the same on every host, it adds what is missing and moves nothing.
4. **`catalog.projects` is its own list,** beside `gitea.projects`, whose
   render doesn't change. A project in both is the seed's.
5. **A person's entry is theirs.** The Job skips one of the same kind and name
   without `app.kubernetes.io/managed-by: thopus-chart`. Taking the label off
   makes a chart's entry yours.
6. **An upgrade never pins to a tag that isn't there.** The Job lists the
   repository's tags first and fails, naming what is missing, before it
   applies anything. A Standard's update that stopped on `UnpinnedRef` isn't
   tried again until its `ref` changes, so this is cheaper than repairing it.
   The Job holds no token: a private repository isn't checked, and the
   guide says to push before the upgrade.

## Done when

- [x] The entries are the Gitea catalog's, address and ref apart, pinned as
  `versions.txt`: `TestProjectCatalogIsTheGiteaCatalog779`.
- [x] The real templates, pushed to an empty repository, are read by the
  operator's Git client at each pin; a person's entry stays; missing tags
  change nothing: `TestProjectCatalogJob779` (envtest, under the Job's RBAC).
- [x] `push-templates.sh`: `hack/push-templates_test.sh`, and by hand to a
  private repository on a local Gitea 1.27.3: 33 tags, then none.
- [x] The renders with the chart's Gitea are byte for byte what they were.
- [x] [The guide](../../guides/github.md#the-catalog), by example.

Not tested before a release: the tags on github.com (the first release after
this makes them), and the push to a real GitHub or GitLab.
