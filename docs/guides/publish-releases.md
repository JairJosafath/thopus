# Publish releases, the older way

A Crew's field `publishReleases` copies each release of its app to a GitHub
repository. It is deprecated. Read this if your install still uses it, or if an
app planned from an idea publishes to GitHub, which goes through the same field.
For anything new, [make a DeployTarget](../getting-started/deploys.md#ship-each-release-to-its-targets):
it does the same and more.

> **Status:** tested against a fake GitHub, not yet against a real organization.
> [What the levels mean](../reference/status.md)

## What you need

- **A Crew,** the app's team of agents, with `tagReleases: true`. The API refuses
  `publishReleases` without it.
- **A GitHub repository** with a first commit, and a token for it or a GitHub App,
  in a Secret named `orders-cli-github`. [Steps 1 and 2 of the deploy
  guide](../getting-started/deploys.md#ship-each-release-to-its-targets) make
  both; change the Secret's name.

The field stays valid in `v1beta1`. The API version after it drops the field.

## Move to a DeployTarget

A DeployTarget takes the same repository and the same Secret, unchanged. Both ways
may be on at once: each finds the release that the other made and leaves it alone.

1. **Make the target.** Copy the Crew's settings into it. Give `tagPrefix` always:
   without one the Crew publishes `v0.2.0`, and a target `orders-cli-v0.2.0`.

   | On the Crew, under `publishReleases` | On the DeployTarget, under `spec` |
   | --- | --- |
   | `github.repository` | `github.repository` |
   | `github.tokenSecretRef` | `credentialsSecretRef` |
   | `tagPrefix`, or nothing | `github.tagPrefix`, or `""` |
   | `latest` | `github.latest` |
   | `source.path`, `source.tagPrefix` | `github.source.path`, `github.source.tagPrefix` |

   ```yaml {filename="deploytarget.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: DeployTarget
   metadata:
     name: orders-cli-releases
     namespace: webshop
   spec:
     github:
       repository: your-name/orders-cli
       tagPrefix: ""
       source:
         path: "."
     credentialsSecretRef:
       name: orders-cli-github
   ```

2. **Name it on the Unit,** the object that describes the app. If its
   `spec.deploy` has entries already, add this one to them instead:

   ```bash
   kubectl apply -f deploytarget.yaml
   kubectl -n webshop patch unit orders-cli --type merge \
     -p '{"spec":{"deploy":[{"target":"orders-cli-releases"}]}}'
   ```

3. **Wait** until the entry is `Deployed`:

   ```bash
   kubectl -n webshop get unit orders-cli \
     -o jsonpath='{range .status.deploys[*]}{.target} {.phase}: {.message}{"\n"}{end}'
   ```

4. **Take the field out.** What is on GitHub stays:

   ```bash
   kubectl -n webshop patch crew orders-cli --type json \
     -p '[{"op":"remove","path":"/spec/publishReleases"}]'
   ```

For an app planned from an idea there is nothing to move yet. Its
[`spec.releases`](../getting-started/releases.md#publish-them-on-github-too)
is still the way, and the operator writes the Crew's field from it.

## What the field does

[crew-publish.yaml](../../config/samples/first-app/crew-publish.yaml) is a whole
Crew with it. The field alone:

```yaml
spec:
  tagReleases: true
  publishReleases:
    github:
      repository: your-name/orders-cli
      tokenSecretRef: {name: orders-cli-github}
    tagPrefix: ""       # "cli-" publishes v0.2.0 as cli-v0.2.0
    latest: true        # false: never GitHub's Latest release
    source:             # leave out to publish no source
      path: cli         # the folder in the repository; "." is all of it
      tagPrefix: cli/   # the default: the folder and "/"; nothing for "."
```

When a release's CI runs have succeeded, the operator makes a draft on GitHub,
uploads each file and then publishes it, so nobody sees half a release. Its name
is the app's and the version, such as *Orders CLI v0.2.0*. Its notes are those of
the release on the project's own Git host, or else the titles of the merged issues.

- **Only the newest release is published.** If the next one is tagged before the
  last was published, that one is left to you, with the Event
  `ReleaseNotPublished`.
- **Several apps can share a repository.** Give each its own `tagPrefix` and its own
  folder, none inside another. Set `latest: false` on all but the one that people
  install.

### The source

With `source`, each release first puts the app's source, as of its tag, into the
folder, in one commit on the default branch. What was in the folder is replaced.
Every other file stays. [What is left
out](../getting-started/deploys.md#publish-a-service-on-github), and the license,
the README and the check for secrets, are the same as for a DeployTarget.

The commit is tagged with the folder, a slash and the version: `cli/v0.2.0`. That
is the tag that Go looks for, so this works for a Go program in the folder `cli`:

```bash
go install github.com/your-name/orders-cli/cli@v0.2.0
```

Its `go.mod` must declare `module github.com/your-name/orders-cli/cli`. With another
module path the source is published all the same, and the Event
`SourceNotGoInstallable` says which path and tag Go expects.

## See that it worked

```bash
kubectl -n webshop get crew orders-cli \
  -o jsonpath='{.status.lastRelease.publish.state}: {.status.lastRelease.publish.message}{"\n"}'
```

A release that could not be published, on the Crew `orders-api` (demo data):

```console
Failed: GitHub refused the token in Secret orders-api-github: 401 Bad credentials
```

The state goes from `Pending`, while the release's CI runs, to `Publishing` and
`Published`. `publish.url` is then the release's page. A failure is tried again
every minute, so for most reasons repairing the cause is enough.

## When it doesn't work

The reason is on the Crew's condition `Published`:

```bash
kubectl -n webshop get crew orders-cli \
  -o jsonpath='{.status.conditions[?(@.type=="Published")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `Waiting` | Nothing yet: the release's CI runs haven't all succeeded. If one failed, run it again. |
| `TargetDiffersFromProblem` | The Crew's setting isn't the one that its Problem's `spec.releases` gives. The release waits until you make the two the same. |
| `SecretMissing` | Make the Secret in the Crew's namespace, with the key `token`, or an App's `appId`, `installationId` and `privateKey`. |
| `SecretUnreadable` | The operator couldn't read the Secret. The message says why. |
| `Unauthorized` | GitHub refused the token: it expired, was revoked, or lacks *Contents: Read and write*. For an App, check its two IDs, its key and that it is still installed. |
| `RepositoryNotFound` | There is no such repository, or the token can't see it. |
| `RepositoryRenamed` | The repository has a new name. Put it in the setting. |
| `RepositoryReplaced` | Another repository took the name of the one published to before. Name the right one, or accept this one with the annotation that the message gives. |
| `EmptyRepository` | Push a first commit. |
| `NoReleaseFiles` | The release on the project's Git host is missing or has no files. Look at the CI run of its tag. |
| `TagTaken` | GitHub has a release or tag of that name that thopus didn't make. Delete it, or set a `tagPrefix`. |
| `SourceTagTaken` | The same for the source's tag. Delete it, or set `source.tagPrefix`. |
| `FolderOverlaps` | Another Crew publishes to the same folder, or to one inside or around it. Both wait until one moves. |
| `SourceTooLarge` | A file is over GitHub's 100 MiB. Take it out, or mark it `export-ignore` in `.gitattributes`. |
| `BranchProtected` | The default branch refuses the token's pushes. Let its user push there. |
| `GitHubError` | GitHub failed, limited the rate or couldn't be reached. thopus tries again. |

For three reasons the repair goes out only with the **next** release, because the
source is read at the release's tag:

| Reason | What to do |
| --- | --- |
| `LicenseMissing` | Commit a `LICENSE` file at the app's root. |
| `ReadmeMissing` | Commit a `README.md` there. |
| `SecretFound` | The message names the file and line. Take the secret out and replace it. For a false alarm, put `thopus:allow-secret` on the line. |

## Next steps

- [Deploy an app](../getting-started/deploys.md): targets, their order, approval and
  going back.
- [Release an app](../getting-started/releases.md): how often versions go out.
