# Release an app

A Problem's app is released when its plan says so. The planner names the Units
that ship, and the Crew of each then prepares and tags the releases, once a day
unless you choose [another rhythm](#how-often-it-releases). CI puts the finished
files on the release in Gitea, and on GitHub too if you want. You never edit the
Crew for this.

You need a Problem that is `Planned` ([Your first Problem](problems.md)). The
commands name the Problem `cel-lens`, its Unit `linter` and its project
`cel-lens`; put yours in their place.

## Turn releases on

1. **Ask for it.** If the Problem's choices don't say a Unit ships
   releases, add a prompt, such as "Release the CLI.". The next round turns
   releases on and files at least one issue for it: a release with no merged
   work is never made.
2. **Say where they go**, for releases on GitHub as well. Make the token as in
   step 1 of [Ship each release to its
   targets](deploys.md#ship-each-release-to-its-targets). Then store it in the
   Problem's namespace, under the name used below:

   ```bash
   read -rsp 'GitHub token: ' GH_TOKEN; echo
   kubectl -n cel-lens create secret generic cel-lens-github --from-literal=token="$GH_TOKEN"
   unset GH_TOKEN
   ```

   Then name the Unit in the Problem's
   [`spec.releases`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-releases):

   ```yaml
   spec:
     releases:
     - unit: linter                         # the Unit, as the plan names it
       github:
         repository: your-name/cel-lens     # owner/name on github.com
         tokenSecretRef: {name: cel-lens-github}
       tagPrefix: ""                        # optional, as on a Crew
       latest: true                         # optional, as on a Crew
       source: {path: linter}               # optional, as on a Crew; entries of one repository need folders apart
   ```

   With `source`, the app's source goes out too. Source goes out only with a
   license and a README at its root, and with no secret in it. Set
   `spec.license` (such as `MIT`) on the Project or the Unit before the Unit is
   scaffolded; for one that is scaffolded already, commit a `LICENSE` file to
   its repository.

   This sets the repository and the Secret with a command:

   ```bash
   kubectl -n cel-lens patch problem cel-lens --type merge -p \
     '{"spec":{"releases":[{"unit":"linter","github":{"repository":"your-name/cel-lens","tokenSecretRef":{"name":"cel-lens-github"}}}]}}'
   ```

   An entry turns releases on for its Unit by itself, and sets the
   `publishReleases` of the Crew the Problem made for it at once, without
   waiting for a round; the next round's planner sees it too and names the Unit
   if the plan hasn't made it yet. Up to 10 entries, one per Unit. With [the
   UI's actions](../guides/ui.md#turn-on-more-actions) on, *Settings* on the
   app's page sets them too, under *Releases published to GitHub*. The Secret is
   always yours to make.

## Turn releases off

Releases only turn on by themselves: a later plan that leaves a Unit out, or an
entry removed from `spec.releases`, changes nothing on its Crew, and what is on
GitHub stays. To stop releasing, edit the Crew. A Crew the Problem didn't make,
such as one you made for a Unit of your own, is never changed: its releases are
yours.

## See how they go

The Problem shows each app's releases in `status.apps`: whether they are on,
where they are published, the latest tag with links to its Gitea and GitHub
releases, and a sentence on how they go, such as how to turn them on.
`kubectl get problem` prints the latest tags:

```bash
kubectl -n cel-lens get problem cel-lens
kubectl -n cel-lens get problem cel-lens -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

When a release run or a publish failed, the Crew named after the Unit says why.
[Publish releases to GitHub](deploys.md#publish-releases-to-github) lists the
reasons.

## How often it releases

By default a release goes out once a day, at 18:00 UTC. That is the **cut**:
the Crew ships what is merged by then and moves the rest to the next release. A
day of fixes alone goes out as the next patch (`v0.14.1` after `v0.14.0`).
Agents keep starting and merging Tasks all day; only while the cut release's
prepare issue runs does a Task ready to merge wait (`WaitingForRelease`), so
the changelog holds all the tag carries.

Choose your own in the Problem's
[`spec.releaseCadence`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-releasecadence).
The Problem sets it on the Crews it made:

```yaml
spec:
  releaseCadence:
    every: Day                 # Day, Week, or Release: each release as soon as it is done
    at: "09:00"                # HH:MM, 24-hour; default 18:00
    timeZone: Europe/Amsterdam # an IANA name; default UTC
    # weekday: Monday          # only with every: Week; default Friday
```

A time zone the operator can't load stops the Crews (`Ready=False`,
`InvalidTimeZone`).

### Something that can't wait

A fix of a crash that users hit can ship at once: ask for it in a prompt ("ship
the login fix today") and the planner marks it, or add the `release/now` label
to the issue in Gitea yourself; once merged, its release goes out with the
day's work so far. `status.apps[].nextRelease` says what the next release holds
and when it goes out.

### A release for each round

With `every: Release`, each round of the planner makes a release of its own, as
soon as its work is done: fixes go in the next patch version, other work in the
next minor (`v0.1.0`, then `v0.2.0`). Once the round's issues are merged, the
Crew prepares the release (the version files and a changelog) and tags it.

The Crew first waits for the Tasks at work to end, so that the changelog lists
all that the tag carries. Until then its condition `Released` is `False`, reason
`PrepareWaitsForTasks`. It starts no new issue meanwhile, except an urgent one
or a Standard change that a blocked Task waits for.

## What next

- [Releases and deploys](deploys.md): ship each release to a cluster or to AWS.
- [Take requests from GitHub issues](requests.md)
