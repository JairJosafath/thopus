# Templates

A template is a folder of files at a fixed version, and every part of an app starts
from a few of them. For an app planned from an idea, the planner chooses.

![What thopus can build today, nine kinds of app. A web page or browser game, a service, a command, a worker, a job, a function on AWS, a Kubernetes operator and a VS Code extension each show the languages and tools they start with. The ninth, a phone app, is grey: for that one you bring your own template.](../drawings/shelf.svg)

## Choose by what you build

A part (a `Unit`) names a **Framework**, its first code, and a **Standard**, its rules and
checks. Its **Deployment** ships it; on Kubernetes a **Compute** sizes it.

| You build | `type` | Framework | Standard | Compute | Deployment |
| --- | --- | --- | --- | --- | --- |
| a web page or web app | `static-site` | `react-vite` | `ts-standard` | `small` | `k8s-manifests` |
| a game in the browser | `static-site` | `godot-web` | `godot-standard` | `small` | `k8s-manifests` |
| an HTTP service in Python | `service` | `python-fastapi` | `python-standard` | `small` | `k8s-manifests` |
| a program that keeps running, without a page or an API | `worker` | `python-cli` | `python-standard` | `small` | `k8s-manifests` |
| a program that runs once at each release | `job` | `python-cli` | `python-standard` | `small` | `k8s-manifests` |
| a command-line program in Go | `cli` | `go-cli` | `go-standard` | none | `gitea-release` |
| a command-line program in Python | `cli` | `python-cli` | `python-standard` | none | `gitea-release` |
| a command-line program in TypeScript | `cli` | `node-cli` | `ts-standard` | none | `gitea-release` |
| a VS Code extension | `extension` | `vscode-extension` | `ts-standard` | none | `gitea-release` |
| a browser extension | `extension` | `react-vite` | `ts-standard` | none | `gitea-release` |
| a Kubernetes operator in Go | `operator` | `go-kubebuilder` | `go-operator-standard` | `small` | `gitea-release` |
| an HTTP API on AWS Lambda | `function` | `aws-lambda-ts`, `aws-lambda-go` or `aws-lambda-py` | `aws-standard` | none | `gitea-release` |
| a Node service on AWS, on the internet | `service` | `aws-fargate-ts` | `aws-standard` | none | `gitea-release` |
| a Node service on AWS, inside a network of its own | `service` | `aws-ec2-ts` | `aws-standard` | none | `gitea-release` |
| a consumer of a queue, or of events, on AWS | `worker` | `aws-queue-ts`, `aws-event-ts` | `aws-standard` | none | `gitea-release` |
| a scheduled job on AWS | `job` | `aws-schedule-ts` | `aws-standard` | none | `gitea-release` |
| a static site on AWS | `static-site` | `aws-static-site-ts` | `aws-standard` | none | `gitea-release` |

| Your app needs | Add | Goes with |
| --- | --- | --- |
| PostgreSQL on Kubernetes | Connector `postgres` | `python-fastapi`, `python-cli` as worker or job |
| PostgreSQL on AWS | Connector `rds` | AWS Frameworks but `aws-static-site-ts` |
| One more DynamoDB table | Connector `dynamodb` | AWS Frameworks but `aws-static-site-ts` |
| Agents that know webshops | Domain `webshop` | any Framework |

Or [write your own](../guides/template-authoring.md), or [bring a repository](../guides/adopt.md). When a plan needs what isn't here, thopus
[looks in a shared list, or has one drafted](../guides/shared-templates.md#when-nothing-installed-fits).

## A service with a database

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: orders-api
  namespace: webshop
spec:
  problemRef: {name: webshop}
  description: Takes and tracks orders.
  type: service
  gitProviderRef: {name: gitea}
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
  connectorRefs: [postgres]
```

A later Connector isn't written; only the Standard's files follow a new version
([what is written once](../concepts/scaffolding.md)). A pair that doesn't fit is refused, and
the part says why.

## What you start with

| Framework | You start with | A release gives |
| --- | --- | --- |
| `python-fastapi` | FastAPI and `uv` on port 8000, `/` and `/healthz`; with `postgres`, a pool and `/readyz`. JSON log lines without query, headers or body (`LOG_LEVEL`) | a container image |
| `python-cli`, `cli` | Python 3.12+ with `argparse` | a wheel and a source archive |
| `python-cli`, `worker` | A loop that backs off while it fails and stops on SIGTERM | a container image |
| `python-cli`, `job` | One run, exit 0 or 1, again at each Argo CD release | a container image |
| `react-vite`, `static-site` | React 19 and TypeScript, built into `dist/` | nginx without root, port 8080 |
| `react-vite`, `extension` | The same page as the popup of a browser extension, with a Manifest V3 `manifest.json` that asks for no permissions | a `.zip` to unpack and load in Chrome with *Load unpacked* |
| `godot-web` | A small game in Godot 4.7, its rules tested without a screen | nginx without root, port 8000; with `gitea-release`, the site as one archive |
| `node-cli` | TypeScript for Node 22+, one file | an npm package, `<scope>/<unit>` |
| `go-cli` | Go 1.27, `run()` tested whole | six binaries and `SHA256SUMS` |
| `vscode-extension` | For VS Code 1.100+, tests run without it | a `.vsix` |
| `go-kubebuilder` | A kubebuilder v4 operator, metrics with TLS and login. Run `kubebuilder create api` first | image, binaries, `install.yaml` by digest, `SHA256SUMS` |

- **Sign-in to `python-fastapi`.** All routes but `/healthz` and `/readyz` need a JWT
  (RS256 or ES256). Set `OIDC_ISSUER` and `OIDC_AUDIENCE` before the first deploy, on
  Kubernetes in the ConfigMap `<unit>-auth`. Its placeholders answer 503. Without an issuer
  it doesn't start unless `AUTH_DISABLED=true`, as in the devcontainer.
- **`godot-web` doesn't go to AWS yet.** A part has one Framework, and there
  `aws-static-site-ts` brings the bucket and CloudFront. Host the archive yourself.
- **A website has no release of files.** `gitea-release` refuses a `static-site`
  that doesn't deploy itself, and says what to pick: `k8s-manifests` serves it. What
  people load as files, a browser extension, is type `extension`.
- **The npm scope** is the GitProvider's `spec.packages` at creation, `@thopus` by default.
- **The Go module path** is the repository's where the host serves modules, else
  `thopus.local/<project>/<unit>`.

## Frameworks for AWS

[Tested against fakes](status.md), no real AWS account yet.

Each is an app plus AWS CDK infrastructure that deploys itself, without a Compute.
[Deploy to AWS](../guides/aws.md) has the steps.

| Framework | Builds | Who may call it |
| --- | --- | --- |
| `aws-lambda-ts`, `-go`, `-py` | HTTP API on Lambda with a DynamoDB table | requests signed with AWS credentials |
| `aws-fargate-ts` | Node on ECS behind an internet HTTPS load balancer | Cognito users; `/health` open |
| `aws-ec2-ts` | Node on EC2, load balancer inside its network | the same |
| `aws-queue-ts`, `aws-event-ts` | a function on an SQS queue or EventBridge events | no users |
| `aws-schedule-ts` | a scheduled function | no users |
| `aws-static-site-ts` | S3 behind CloudFront and a web application firewall | everyone |

Logs go to CloudWatch as JSON. The static site has only access logs, in an S3 bucket.
All read
[`spec.operations`](../guides/aws.md#say-what-the-app-promises).

## Standards

Each brings `make check`, its CI workflow for Gitea, GitHub and GitLab, `AGENTS.md`, style
guides and helper agents (`factory-self` only the workflow). An agent changes a protected
file only [in a change of its own](../concepts/fence.md#what-an-agent-can-change), and never `AGENTS.md`
or the agents' guides.

| Standard | `make check` runs |
| --- | --- |
| `python-standard` | ruff, strict mypy, pytest, a package build |
| `ts-standard` | Prettier, ESLint without warnings, `tsc`, vitest, a build |
| `godot-standard` | every script and scene loads, the tests, the build for the web |
| `go-standard` | golangci-lint, gofumpt, goimports, `go vet`, `go mod tidy`, `go test -race` |
| `go-operator-standard` | golangci-lint, gofmt, goimports, `go vet`, `go mod tidy`, generated files current, `go test -race` with a Kubernetes API server |
| `aws-standard` | the language's tools, then CDK: ESLint, `tsc`, CDK Nag, cfn-lint |
| `factory-self` | thopus' own check, not for your app |

- **`go-standard` limits size:** a function has at most 60 lines, 40 statements, 5 arguments,
  3 results, cyclomatic complexity 10, cognitive 15; a line 120 characters; a file 300 code lines.
- **`aws-standard` runs the sets in `test-sets.txt`;** a line starting `root` runs as root
  in its own job.
- **Private packages:** set the variables `THOPUS_NPM_SCOPE`, `THOPUS_NPM_REGISTRY`,
  `THOPUS_PYPI_INDEX` and the secrets `THOPUS_NPM_TOKEN`, `THOPUS_PYPI_TOKEN` on the Git
  host. A GitHub App also reads the project's other private repositories.
- **Your CI image** on GitHub and GitLab: `THOPUS_CI_IMAGE_GO` or `THOPUS_CI_IMAGE_BASE`.

## Compute and Deployments

`small` requests 50m CPU and 64 MiB, and limits at 250m and 256 MiB.

| Deployment | Adds | A release |
| --- | --- | --- |
| `k8s-manifests` | `Dockerfile`, `deploy/k8s/` (no Service for a worker, a Job for a job) | builds an `amd64` and `arm64` image with SBOM and provenance, run by an [Argo CD target](../guides/deploys.md#deploy-to-a-cluster-with-argo-cd) |
| `gitea-release` | a release workflow and `RELEASING.md` | attaches `make dist` files, on any Git host; builds the image too for an operator and `aws-fargate-ts` |

> [!IMPORTANT]
> On the built-in Gitea, an image build waits until you [register a runner that builds
> images](../operate/gitea.md#build-container-images).

## Connectors

| Connector | Makes | You do |
| --- | --- | --- |
| `postgres` | PostgreSQL 17 as `<unit>-postgres`, one 1 GiB volume, also in the devcontainer; `DATABASE_URL` | the Secret below, in the app's namespace; backups |
| `dynamodb` | one encrypted table, paid per request; each function may make only the calls it is given | nothing |
| `rds` | Aurora Serverless v2, PostgreSQL 16; password from Secrets Manager, or the Data API | nothing |

```bash
kubectl -n webshop-apps create secret generic orders-api-postgres \
  --from-literal=password="$(openssl rand -hex 24)"
```

| `rds` | Development | Production |
| --- | --- | --- |
| Capacity units | 0 to 1, pauses | 0.5 to 8, plus a reader |
| Backups | 1 day | 35 days |
| Stack deleted | goes too | protected, leaves a snapshot |
| New password | never by itself | every 30 days |

A Framework that can't use `dynamodb` or `rds` gives `NotWired`.

## The `webshop` Domain

Words and topics on catalog and search, cart, checkout and orders, stock, payments,
pricing and money, accounts and personal data. Each has good practices, common mistakes,
choices made and sources, written to `docs/agents/domain/webshop/`.

## Every template and its version

[Template versions](../../templates/versions.txt) lists them, with what goes together. This lists those of
your project:

```bash
kubectl -n webshop get frameworks,standards,computes,deployments.factory.thopus.io,connectors,domains
```
