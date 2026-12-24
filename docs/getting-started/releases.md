# Release an app

A release is a version of your app that somebody can download or run. For an app
planned from an idea, thopus makes them by itself once the plan says that the app
ships. This page turns that on, publishes the releases on GitHub if you want, and
chooses how often they go out.

> **Status:** publishing to GitHub is tested against a fake GitHub, not yet against a real organization.
> [What the levels mean](../reference/status.md)

## What you need

- **An app planned from an idea,** whose Problem (the object that holds the idea)
  has the phase `Planned`: [Build your first app](problems.md).
- **For GitHub:** a repository there with a first commit.

The commands use the Problem `webshop` in the project `webshop`, and its Unit
`orders-api`, one of the apps it was split into. Put your names in their place.

If you wrote the Crew yourself, the Problem never changes it. Set
`tagReleases: true` on it instead: [Deploy an app](deploys.md#what-you-need) has the
command.

## Turn releases on

Ask for it, like any other change. On the app's page, under *Ask for a change*,
write "Release the orders API." The next planning round turns releases on for that
app and files at least one issue, because a version with nothing new in it is
never made.

You make no milestones and edit no Crew, the app's team of agents. The Crew
prepares each version, with a changelog, and tags it. CI then puts the files on
the release in the project's own Git host.

### Publish them on GitHub too

1. **Make a token** for the one repository, as in step 1 of [Ship each release to
   its targets](deploys.md#ship-each-release-to-its-targets), and store it:

   ```bash
   printf 'GitHub token: '; read -rs GH_TOKEN; echo
   kubectl -n webshop create secret generic orders-api-github --from-literal=token="$GH_TOKEN"
   unset GH_TOKEN
   ```

2. **Name the app** in the Problem's
   [`spec.releases`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-releases),
   with your repository in place of `your-name/orders-api`:

   ```bash
   kubectl -n webshop patch problem webshop --type merge -p \
     '{"spec":{"releases":[{"unit":"orders-api","github":{"repository":"your-name/orders-api","tokenSecretRef":{"name":"orders-api-github"}}}]}}'
   ```

An entry turns releases on by itself, without a planning round. This command
replaces the whole list, so write every entry you want in it: one for each app, ten
at most. An entry also takes these:

| Field | What it does |
| --- | --- |
| `tagPrefix` | Goes before the version in the tag. `api-` gives `api-v0.1.0`, for a repository that several apps share. |
| `latest` | `false` keeps the app's releases from becoming the repository's *Latest*. |
| `source.path` | Publishes the app's source as well, into this folder. `.` is the whole repository. Apps that share a repository need folders apart. It needs [a license, a README and no secrets](deploys.md#publish-a-service-on-github). |
| `requests` | [Takes requests](requests.md) from the repository's issues. |

With [the UI's actions](../guides/ui.md#turn-on-more-actions) on, *Settings* on the
app's page has the same, under *Releases published to GitHub*.

To run the app somewhere, instead of offering files to download, [name a
target](deploys.md) on the Unit.

## Choose how often

Versions go out once a day at 18:00 UTC, with what is merged by then. What is
still open moves to the next version. Set another rhythm in the Problem's
[`spec.releaseCadence`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-releasecadence):

```bash
kubectl -n webshop patch problem webshop --type merge \
  -p '{"spec":{"releaseCadence":{"every":"Week","weekday":"Monday","at":"09:00","timeZone":"Europe/Amsterdam"}}}'
```

| Field | Values | When you leave it out |
| --- | --- | --- |
| `every` | `Release` (each version as soon as its work is done), `Day` or `Week` | `Day` |
| `at` | A time, `HH:MM` on a 24-hour clock | `18:00` |
| `timeZone` | An IANA name, such as `Europe/Amsterdam` | `UTC` |
| `weekday` | A day, with `every: Week` only | `Friday` |

The Problem sets this on every Crew it made. The first version is `v0.1.0`. A
release of fixes alone gets the next patch version, `v0.1.1`; anything else the next
minor one, `v0.2.0`.

**Something can't wait?** Ask for it in those words, such as "ship the login fix
today", or put the label `release/now` on its issue. Once the issue is merged, its
version goes out at once, with whatever else is merged.

## See that it worked

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

```console
orders-api: Release v0.2.0 could not be published to webshop-co/orders-api; the Crew says why and tries again.
storefront: Releases are off: ask for them in a prompt, or name this app in spec.releases.
catalog-api: The app has no Crew yet, so nothing releases it.
```

This is demo data, with three apps in three states. `status.apps` also links each
app's latest release, and says in `nextRelease` what the next one holds and when it
goes out. `kubectl get problem` shows the latest versions in the column `RELEASES`.

![A table of releases and targets. orders-api v0.2.0: CI succeeded, publishing failed, staging is Degraded with a link to bug 19, prod waits for approval and still runs v0.1.0](../guides/images/crop-releases.webp "The web UI has a table of every version and how far it got. Demo data.")

## Turn releases off

Nothing turns releases off by itself, not even a later plan that leaves the app
out. An entry in `spec.releases` keeps them on, so take that out first. If it is the
first one:

```bash
kubectl -n webshop patch problem webshop --type json \
  -p '[{"op":"remove","path":"/spec/releases/0"}]'
```

Give thopus a few seconds to see that, because it sets the Crew one last time.
Then turn the Crew's releases off:

```bash
kubectl -n webshop patch crew orders-api --type merge \
  -p '{"spec":{"tagReleases":false,"prepareReleases":false,"publishReleases":null}}'
```

`kubectl -n webshop get crew orders-api -o jsonpath='{.spec.tagReleases}'` prints
`false`. If it prints `true`, run the second command again. What is on GitHub stays.
A later prompt that asks to release the app turns releases on again.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `could not be published` | The Crew of the same name says why, in its condition `Published`. [Every reason and its repair](../guides/publish-releases.md#when-it-doesnt-work). |
| `was tagged, but its CI run failed` | Open the run of the tag on the Git host. |
| The Crew's `Ready` is `False`, `InvalidTimeZone` | The operator doesn't know the name in `timeZone`. Correct it on the Problem. |
| A Task is approved and not merged, reason `WaitingForRelease` | Nothing. A version is being prepared, and the Task merges once that is tagged, so that the changelog is complete. |
| The Crew's `Released` is `False`, `PrepareWaitsForTasks` | Nothing. The Crew lets the Tasks at work end before it writes the changelog. |

## Next steps

- [Deploy an app](deploys.md): send each version to staging and production.
- [Take requests from your users](requests.md): let them ask for the next one.
- [Releases and deploys](../concepts/releases.md): what happens between a merge and
  a release.
