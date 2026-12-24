# Use the factory on GitLab

This guide has the factory keep an app's repository on GitLab, on gitlab.com
or on a GitLab you run, instead of the Gitea it installs. The factory makes a
project for the app, its agents push branches there, GitLab CI checks them,
and the factory opens and merges the merge requests. At the end, the first
app is built on GitLab, and its releases can go out as GitLab releases too.

> [!IMPORTANT]
> Nobody has run this against a real GitLab yet. The code passes its tests
> against a fake one, written from GitLab's documentation. Try it first in a
> group that holds nothing else.

## What you need

- **A factory that runs,** with a project (`webshop` here) and the agents'
  token: steps 1 and 2 of [Install with Helm](../getting-started.md).
- **A clone of thopus** at the tag of the release you run, for the samples.
- **A GitLab group,** or a subgroup (`group/subgroup`). A user's own namespace
  works too, when it is the user whose token you give.
- **A plan with project access tokens.** They are what the agents push with.
  A GitLab you run has them on every tier; gitlab.com has them from Premium.
- **An account for the factory** that may create projects in the group and is
  a maintainer of them. What the factory does shows under this account's name,
  so make one for it.
- **Runners** the group's projects can use. The factory brings none to GitLab:
  jobs run on GitLab's shared runners or on yours. A job that builds an image
  needs a runner that runs privileged Docker services.

The cluster has to reach the GitLab's address, and so do the agents' pods.

## 1. Make the token

Sign in as the factory's account and make a personal access token
(*Edit profile → Access tokens*) with these scopes:

| Scope | What the factory does with it |
| --- | --- |
| `api` | makes and protects projects, pushes the first commit, opens and merges merge requests, files issues, reads pipelines, makes the agents' tokens and the webhook |
| `write_registry` | pushes a release's images to the project's container registry |

The token stays with the operator. An agent gets a project access token of
its one project, as a developer, with `write_repository` and `read_api`. It
expires after two days, and the operator makes a new one when needed.

## 2. Make the Secret

```bash
read -rsp 'GitLab token: ' GITLAB_TOKEN; echo
kubectl -n webshop create secret generic gitlab-credentials --from-literal=token="$GITLAB_TOKEN"
unset GITLAB_TOKEN
```

## 3. Add the GitProvider

Set `owner` to your group. For a GitLab you run, set `url` to its address,
with its path if it has one, and without `/api/v4`.
Every field is in the reference:
[GitProvider](../../config/crd/bases/factory.thopus.io_gitproviders.yaml).

```bash
kubectl apply -f - <<'EOF'
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  name: gitlab
  namespace: webshop
spec:
  provider: gitlab
  url: https://gitlab.com
  owner: your-group
  credentialsSecretRef:
    name: gitlab-credentials
EOF
kubectl -n webshop get gitprovider gitlab \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

The conditions say what this GitLab gives the factory:

| Condition | What to expect |
| --- | --- |
| `AgentAccess` | `Available`. It says that the factory can ask for project access tokens, not that GitLab gives them: the first Task shows that ([below](#when-it-doesnt-work)). |
| `Capabilities` | `Missing`, which names what GitLab doesn't have for the factory: runners of its own and, until `spec.packages.pypi` names one, a Python index. This is no error. |
| `Events` | `Registered`, then `Receiving` after the first delivery. See [Changes at once, or at the next poll](#changes-at-once-or-at-the-next-poll). |

You can have the chart make the same GitProvider, with an entry of
`gitProviders` ([the chart's README](../../dist/chart/README.md#git-providers)).

## 4. Give the group its CI variables

On Gitea and GitHub the factory sets the variables that CI needs for your own
packages and images. On GitLab it doesn't, so you set the ones you need, in the group's
*Settings → CI/CD → Variables*. A first app in Go needs none of them.

| Variable | Set it when |
| --- | --- |
| `THOPUS_CI_IMAGE_GO`, `THOPUS_CI_IMAGE_BASE` | your runners can't pull the release's toolchain images from `ghcr.io`: name your copies |
| `THOPUS_NPM_SCOPE`, `THOPUS_NPM_REGISTRY`, `THOPUS_NPM_TOKEN` | your apps install private npm packages |
| `THOPUS_PYPI_INDEX`, `THOPUS_PYPI_TOKEN` | your apps install Python packages from an index of yours |

Mark the tokens as masked. Don't mark them as protected: jobs on an agent's
branch need them too, so give tokens that can only read.

## 5. Build the first app there

A Unit names its Git host in `spec.gitProviderRef`, and it is scaffolded once.
So name GitLab before you apply the app for the first time. In the clone of
thopus, this makes a copy of the first app's sample that does:

```bash
mkdir -p config/samples/first-app-on-gitlab
cat > config/samples/first-app-on-gitlab/kustomization.yaml <<'EOF'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
- ../first-app
patches:
- target:
    group: factory.thopus.io
    kind: Unit
    name: orders-cli
  patch: |-
    - op: replace
      path: /spec/gitProviderRef/name
      value: gitlab
EOF
kubectl apply -k config/samples/first-app-on-gitlab
kubectl -n webshop wait unit/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

Then file the first issue in the new project, with the title, text and label
that [Your first app](../getting-started/first-app.md#4-the-first-issue) gives.
The label is `status/ready`.

## See that it worked

- The group has a private project `orders-cli`. Its `main` is protected:
  nobody pushes to it, and maintainers merge.
- A merge request opens for the issue, and its pipeline has a job `check`.
- Once the pipeline passes and the reviewer Agent approves, the operator
  merges it: one squashed commit and a merge commit.

[Watch it build](../getting-started/first-app.md#5-watch-it-build) has the
commands to follow it from the cluster.

## Publish releases to GitLab

This is a separate choice: an app on any Git host can ship its releases to a
GitLab project, through a DeployTarget. Each release becomes a GitLab release
with its files, which go into the project's generic package registry. An app
that builds an image has it copied to the project's container registry, when
that registry is on.

1. Make the project on GitLab. Give it a first commit.
2. Make a project access token for it, with the role *Maintainer* and the
   scope `api`. A group or personal access token works too; a deploy token
   doesn't.
3. Make the Secret and the target:

   ```bash
   read -rsp 'GitLab token: ' GITLAB_TOKEN; echo
   kubectl -n webshop create secret generic webshop-gitlab --from-literal=token="$GITLAB_TOKEN"
   unset GITLAB_TOKEN
   kubectl apply -f - <<'EOF'
   apiVersion: factory.thopus.io/v1beta1
   kind: DeployTarget
   metadata:
     name: webshop-gitlab
     namespace: webshop
   spec:
     gitlab:
       project: your-group/webshop
     credentialsSecretRef:
       name: webshop-gitlab
   EOF
   kubectl -n webshop get deploytarget webshop-gitlab
   ```

   For a GitLab you run, add `url: https://gitlab.example.com` under `gitlab`.
   Leave it out for gitlab.com. Add `source: {}` to publish each release's
   source into a folder of the project as well.

4. Name the target in the app's `spec.deploy`. If the list is there already,
   this adds to it:

   ```bash
   kubectl -n webshop patch unit orders-cli --type json \
     -p '[{"op":"add","path":"/spec/deploy/-","value":{"target":"webshop-gitlab"}}]'
   ```

The release `v0.1.0` of `orders-cli` gets the tag `orders-cli-v0.1.0`, so
several apps can share the project. `tagPrefix` changes that.
[Releases and deploys](../getting-started/deploys.md#ship-each-release-to-its-targets)
says how to follow a deploy, approve one and roll back.

## What differs from Gitea

- **CI is GitLab CI.** The scaffold writes `.gitlab-ci.yml`, which includes
  the files under `.gitlab/workflows/`.
- **The rules for a merge** live in two places. GitLab protects `main` and
  asks for a pipeline that passes. The files that agents may not change, and
  the checks by name, are kept in the project's CI/CD variable
  `THOPUS_BRANCH_RULES`, and the operator checks them when it merges. A
  maintainer who merges by hand isn't held to those.
- **Packages** go to GitLab's registries: images to the project's container
  registry, and npm packages under the scope of the top-level group
  (`@your-group`). Python packages are published only when `spec.packages.pypi`
  names an index. `spec.packages` can name an npm registry of yours too.

### Changes at once, or at the next poll

The operator makes a webhook so that a change on GitLab is seen at once. A
group's webhook needs Premium or Ultimate; without it, each project gets one,
within ten minutes of its making.
GitLab must reach the address in the chart's `gitEvents.url`. By default that
is a name inside the cluster, so gitlab.com reaches nothing, and the factory
polls: everything works, a little later. For deliveries, set `gitEvents.url`
to a public HTTPS address that leads to the operator's Service, and
`gitEvents.from` to where GitLab's deliveries come from. Both hold for every
Git host of the factory: if you also use the chart's Gitea, name its namespace
in `from` too, and give an address that it reaches as well.

## When it doesn't work

The operator's log is in
`kubectl -n thopus-system logs -l control-plane=controller-manager`.

| What you see | What to do |
| --- | --- |
| A Task never starts a run and doesn't say why, and the operator's log says *GitLab made no project access token* | Check the plan (Premium on gitlab.com), and that the token's account is a maintainer of the project. |
| The pipeline stays *pending* | No runner takes the job. Turn on shared runners for the group, or add one. |
| The image job fails to reach Docker | Its runner must run privileged Docker services. |
| `Events` says `RegisterFailed` | The message has GitLab's answer. The factory polls until it is fixed. |
| The DeployTarget isn't Ready | `SecretMissing` and `SecretIncomplete`: make the Secret with the key `token`. `CredentialRefused`: make a new token, with the scope `api` and the role *Maintainer*. `Unreachable`: check the address. |

## What next

- [Adopt a repository](../adopt.md) that you already have. The `adopt` command
  doesn't read GitLab's CI files, so you write the names of the checks in
  `spec.checkContexts` yourself.
- [Releases and deploys](../getting-started/deploys.md)
