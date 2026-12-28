# The list of shared templates

[list.yaml](list.yaml) is the public list of templates that people share. To install one, read
[Shared templates](../docs/guides/shared-templates.md). This page is for adding one.

## 1. Prepare your repository

Put two files beside each other, in the root or in one folder:

| File | What it says |
| --- | --- |
| `proof.yaml` | How to prove the template: [Write a template](../docs/guides/template-authoring.md) |
| `catalog.yaml` | What it brings to a catalog: the entries as you would apply them, without `namespace`, and in `template` only the `path` |

[testdata/shell](testdata/shell) is a whole example. Every folder that `catalog.yaml` names has to be one that
`proof.yaml` proves. Then push a tag.

## 2. Add an entry

```yaml
templates:
  - name: shell-tool
    description: Commands in POSIX shell, with their rules.
    repository: https://git.example.com/you/house-templates
    path: shell                # the folder of the two files; leave it out for the root
    license: Apache-2.0        # an SPDX id
    needs: []                  # what a project has to bring, such as "an AWS account"
    types: [cli]               # the types of app its Framework makes; [] for none
    about: [shell, script]     # words a plan uses for such an app
    versions:                  # the newest last
      - ref: v0.1.0            # a tag or a full commit, never a branch
```

`types` and `about` decide which app the template is offered for: the type has to be the same, and the app's
description has to have one of the words. `types` are checked against your `catalog.yaml`.

## 3. Prove it

From the root of a clone of thopus, with Docker:

```sh
go run ./shared-templates shell-tool@v0.1.0
```

It fetches your tag without a credential and proves it in a container that gets nothing of yours. It then prints a
`proof:` block. Paste that under the version, and run it again: it now says that the list is right. A proof that failed
may be listed too, and says so.

## 4. Open a pull request

The proof is run again, and has to say the same as your block. A person
reads the template's agent instructions before they merge it.

## A new version, and withdrawing one

Add a new version below the others, with a proof of its own. Never move a tag: people get the commit in `proof`, so
a moved tag reaches nobody and fails the next proof.

Never remove a version. Give it, or the whole template, a reason instead, and everybody who uses it can see it:

```yaml
      - ref: v0.1.0
        withdrawn: Its check misses a broken pipe. Use v0.2.0.
```

## A list of your own

Copy the format to a file of your own, and prove it with `go run ./shared-templates -list FILE`.
