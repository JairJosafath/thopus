# Connect GitLab

When your code has to be in a GitLab group, thopus can work there instead of in
the Gitea that it installs, on gitlab.com or on a GitLab you run. Each app
becomes a private project of the group. The agents push branches, GitLab CI
checks them, and the operator (thopus's controller in your cluster) opens and
merges the merge requests. To keep the code elsewhere and only publish on GitLab,
go to [Publish releases to GitLab](#publish-releases-to-gitlab).

> **Status:** tested against a fake GitLab, not yet against a real group.
> [What the levels mean](../reference/status.md)

Not sure that GitLab is the host you want? [Choose a Git host](git-hosts.md)
compares the three.

## What you need

- **The factory installed,** with project `webshop` and the agents' token:
  steps 1 and 2 of [Install with Helm](../getting-started.md#1-install-the-factory).
- **A GitLab group** or subgroup (`group/subgroup`) that holds nothing else, for
  a first try. A user's own namespace works too, when it is the user whose token
  you give.
- **A plan with project access tokens,** which the agents push with. A GitLab you
  run has them on every tier; gitlab.com has them from Premium.
- **An account for the operator** that may create projects in the group and is a
  maintainer of them. What the operator does shows under its name, so make one
  for it.
- **Runners** that the group's projects can use: GitLab's shared ones or yours.
  thopus brings none to GitLab. A job that builds an image needs a runner that
  runs privileged Docker services.
- **A clone of thopus** at the tag of the release you run, for step 5.

The cluster has to reach the GitLab's address, and so do the agents' pods.

## What you create

| What | Where | For whom |
| --- | --- | --- |
| A personal access token with two scopes | the operator's account | the operator: it makes projects, guards `main`, merges, and makes the agents' tokens |
| Secret `gitlab-credentials` | namespace `webshop` | only the operator reads it |
| GitProvider `gitlab` | namespace `webshop` | names the group and the Secret |
| CI variables, if you need them | the group | GitLab CI |

You make nothing for the agents. The operator gives each one a project access
token of its one project: a developer, with `write_repository` and `read_api`,
which expires after two days. The operator makes a new one before that.

## 1. Make the token

Sign in as the operator's account and make a personal access token
(*Edit profile → Access tokens*) with these scopes:

| Scope | What the operator does with it |
| --- | --- |
| `api` | makes and protects projects, pushes the first commit, opens and merges merge requests, files issues, reads pipelines, makes the agents' tokens and the webhook |
| `write_registry` | pushes a release's images to the project's container registry |

## 2. Make the Secret

`username` is the login of the account that the token belongs to. By it thopus tells its
own reviews from a person's, so don't leave it out:

```bash
printf 'GitLab token: '; read -rs GITLAB_TOKEN; echo
kubectl -n webshop create secret generic gitlab-credentials \
  --from-literal=username=your-token-account --from-literal=token="$GITLAB_TOKEN"
unset GITLAB_TOKEN
```

## 3. Add the GitProvider

A GitProvider is the object that names a Git host. Set `owner` to your group.
For a GitLab you run, set `url` to its address, with its path if it has one, and
without `/api/v4`:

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
```

The chart can make the same object from an entry of `gitProviders`
([the chart's README](../../dist/chart/README.md#git-providers)). Every field is
in the reference:
[GitProvider](../../config/crd/bases/factory.thopus.io_gitproviders.yaml).

Read what the operator found:

```bash
kubectl -n webshop get gitprovider gitlab -o jsonpath='{.status.operatorLogin}{"\n"}'
kubectl -n webshop get gitprovider gitlab \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

The first command prints the login of the operator's account, so GitLab took
the token. The second prints three conditions. Two of them are `False` on a
GitLab that works:

| Condition | What to expect |
| --- | --- |
| `AgentAccess` | `True`, `Available`. It says that the operator can ask for project access tokens, not that GitLab gives them: the first Task shows that ([below](#when-it-doesnt-work)). |
| `Capabilities` | `False`, `Missing`. It names what GitLab doesn't have for thopus: runners in your cluster and, until `spec.packages.pypi` names one, a Python index. Nothing to fix. |
| `Events` | `False`, `Registered`: the webhook exists. It turns `True`, `Receiving` when a delivery arrives ([below](#changes-at-once-or-at-the-next-poll)). |

## 4. Give the group its CI variables

On Gitea and GitHub the operator sets the variables that CI needs for your own
packages and images. On GitLab you set them, in the group's *Settings → CI/CD →
Variables*. A first app in Go needs none.

| Variable | Set it when |
| --- | --- |
| `THOPUS_CI_IMAGE_GO`, `THOPUS_CI_IMAGE_BASE` | your runners can't pull the release's toolchain images from `ghcr.io`: name your copies |
| `THOPUS_NPM_SCOPE`, `THOPUS_NPM_REGISTRY`, `THOPUS_NPM_TOKEN` | your apps install private npm packages |
| `THOPUS_PYPI_INDEX`, `THOPUS_PYPI_TOKEN` | your apps install Python packages from an index of yours |

Mark the tokens as masked. Don't mark them as protected: jobs on an agent's
branch need them too, so give tokens that can only read.

## 5. Build a first app there

[Build an app by hand](../getting-started/first-app.md#3-the-model-and-the-crew)
builds `orders-cli`, a small command-line program. Its Unit (one app or service)
names the Git host, and it doesn't move to another one later. So make a copy of
the sample that names GitLab, in the clone of thopus, and apply that instead of
the one that page uses:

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

Then file the first issue in the new project, with the title, the text and the
label `status/ready` that
[Build an app by hand](../getting-started/first-app.md#4-the-first-issue) gives.

To have thopus plan an app from your words instead, name `gitlab` in the
Problem's `gitProviderRef`:
[Say which host an app uses](git-hosts.md#say-which-host-an-app-uses).

## See that it worked

- The group has a private project `orders-cli`. Its `main` is protected: nobody
  pushes to it, and maintainers merge.
- A merge request opens for the issue, and its pipeline has a job `check`.
- Once the pipeline passes and the reviewer Agent approves, the operator merges
  it: one squashed commit and a merge commit.

`kubectl -n webshop get crew,tasks` follows it from the cluster, as in
[Watch it build](../getting-started/first-app.md#5-watch-it-build).

## What differs from Gitea

- **CI is GitLab CI.** Each project has a `.gitlab-ci.yml`, which includes the
  files under `.gitlab/workflows/`.
- **The rules for a merge** are in two places. GitLab protects `main` and asks
  for a pipeline that passes. The files that agents may not change, and the
  checks by name, are in the project's CI/CD variable `THOPUS_BRANCH_RULES`,
  and the operator checks them when it merges. A maintainer who merges by hand
  isn't held to those.
- **Packages go to GitLab's registries:** images to the project's container
  registry, and npm packages under the scope of the top-level group
  (`@your-group`). Python packages are published only when `spec.packages.pypi`
  names an index. `spec.packages` can name an npm registry of yours too.

### Changes at once, or at the next poll

GitLab's webhook delivers to the chart's `gitEvents.url`. By default that is a
name inside the cluster, which gitlab.com can't reach. Then the operator asks
GitLab for new issues every minute, and everything works a little later. A
group's webhook needs Premium or Ultimate; without it, each project gets one,
within ten minutes of its making.

For deliveries, set `gitEvents.url` to a public HTTPS address that leads to the
operator's Service, and `gitEvents.from` to where GitLab's deliveries come from.
Both settings hold for every Git host of the factory. If you also use the
chart's Gitea, name its namespace in `from` too, and give an address that it
reaches as well.

## Publish releases to GitLab

This is a separate choice, and needs none of the steps above: an app on any Git
host can ship its releases to a GitLab project, through a DeployTarget (a place
where releases go). Each release becomes a GitLab release, with its files in the
project's generic package registry. An app that builds an image has it copied
to the project's container registry, when that registry is on.

1. Make the project on GitLab. Give it a first commit.
2. Make a project access token for it, with the role *Maintainer* and the scope
   `api`. A group or personal access token works too; a deploy token doesn't.
3. Make the Secret and the target:

   ```bash
   printf 'GitLab token: '; read -rs GITLAB_TOKEN; echo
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
   Add `source: {}` to publish each release's source into a folder of the
   project as well.

4. Name the target in the app's `spec.deploy`. If the list is there already,
   this adds to it. If the app has no list yet, use the path `/spec/deploy` and put
   the value in `[ ]`:

   ```bash
   kubectl -n webshop patch unit orders-cli --type json \
     -p '[{"op":"add","path":"/spec/deploy/-","value":{"target":"webshop-gitlab"}}]'
   ```

The release `v0.1.0` of `orders-cli` gets the tag `orders-cli-v0.1.0`, so several
apps can share the project. `tagPrefix` changes that. To follow a deploy, approve
one or roll back, see
[Deploy an app](../getting-started/deploys.md#ship-each-release-to-its-targets).

## When it doesn't work

The operator's log is in
`kubectl -n thopus-system logs -l control-plane=controller-manager`.

| What you see | What to do |
| --- | --- |
| `operatorLogin` stays empty | The operator couldn't read the Secret, or GitLab refused the token. The log says which. |
| A Task never starts a run and doesn't say why, and the operator's log says *GitLab made no project access token* | Check the plan (Premium on gitlab.com), and that the operator's account is a maintainer of the project. |
| The pipeline stays *pending* | No runner takes the job. Turn on shared runners for the group, or add one. |
| The image job fails to reach Docker | Its runner must run privileged Docker services. |
| `Events` is `RegisterFailed` | The message has GitLab's answer. The factory polls until it is fixed. |
| The DeployTarget isn't Ready | `SecretMissing` and `SecretIncomplete`: make the Secret with the key `token`. `CredentialRefused`: make a new token, with the scope `api` and the role *Maintainer*. `Unreachable`: check the address. |

## Disconnect

1. Delete the apps that are on GitLab: `kubectl -n webshop delete unit orders-cli`.
   The project stays on GitLab, with its history.
2. Delete the GitProvider and the Secret, in this order:

   ```bash
   kubectl -n webshop delete gitprovider gitlab
   kubectl -n webshop delete secret gitlab-credentials
   ```

   If the chart made the GitProvider, take its entry out of `gitProviders` too,
   or the next upgrade makes it again.
3. On GitLab, delete the webhook of the group or of each project, the operator's
   token, and the project access tokens. Do this last: while the GitProvider
   exists, the operator makes the webhook again.

To stop only the publishing, take the target out of the app's `spec.deploy`, then
delete the DeployTarget, its Secret and its token. What is published stays.

## Next steps

- [Adopt a repository](../adopt.md) that you already have. The `adopt` command
  doesn't read GitLab's CI files, so you write the names of the checks in
  `spec.checkContexts` yourself.
- [Deploy an app](../getting-started/deploys.md): approve what goes into
  production, and roll back.
- [Take requests](../getting-started/requests.md) from Linear, Jira or GitHub
  issues.
