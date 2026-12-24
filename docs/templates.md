# Templates

thopus starts each app from templates: folders of files at a fixed version. This
page helps you choose among the ones it brings, and says what each gives your app.
You rarely have to choose yourself: for an app planned from an idea, the planner
does, from the same list.

## Choose by what you build

A Unit (one app or service) names a **Framework**, the app's first code, and a
**Standard**, its rules and checks. How it ships is its **Deployment**. An app on
Kubernetes also has a **Compute**, its size. `type` is the Unit's `spec.type`.

| You build | `type` | Framework | Standard | Compute | Deployment |
| --- | --- | --- | --- | --- | --- |
| a web page or web app | `static-site` | `react-vite` | `ts-standard` | `small` | `k8s-manifests` |
| an HTTP service in Python | `service` | `python-fastapi` | `python-standard` | `small` | `k8s-manifests` |
| a program that keeps running, without a page or an API | `worker` | `python-cli` | `python-standard` | `small` | `k8s-manifests` |
| a program that runs once at each release | `job` | `python-cli` | `python-standard` | `small` | `k8s-manifests` |
| a command-line program in Go | `cli` | `go-cli` | `go-standard` | none | `gitea-release` |
| a command-line program in Python | `cli` | `python-cli` | `python-standard` | none | `gitea-release` |
| a command-line program in TypeScript | `cli` | `node-cli` | `ts-standard` | none | `gitea-release` |
| a VS Code extension | `extension` | `vscode-extension` | `ts-standard` | none | `gitea-release` |
| a Kubernetes operator in Go | `operator` | `go-kubebuilder` | `go-operator-standard` | `small` | `gitea-release` |
| an HTTP API on AWS Lambda | `function` | `aws-lambda-ts`, `aws-lambda-go` or `aws-lambda-py` | `aws-standard` | none | `gitea-release` |
| a Node service on AWS, on the internet | `service` | `aws-fargate-ts` | `aws-standard` | none | `gitea-release` |
| a Node service on AWS, inside a network of its own | `service` | `aws-ec2-ts` | `aws-standard` | none | `gitea-release` |
| a consumer of a queue, or of events, on AWS | `worker` | `aws-queue-ts`, `aws-event-ts` | `aws-standard` | none | `gitea-release` |
| a scheduled job on AWS | `job` | `aws-schedule-ts` | `aws-standard` | none | `gitea-release` |
| a static site on AWS | `static-site` | `aws-static-site-ts` | `aws-standard` | none | `gitea-release` |

Then the parts that you can add:

| Your app needs | Add | Goes with |
| --- | --- | --- |
| a PostgreSQL database on Kubernetes | Connector `postgres` | `python-fastapi`, and `python-cli` as a worker or a job |
| a PostgreSQL database on AWS | Connector `rds` | every AWS Framework but `aws-static-site-ts` |
| one more DynamoDB table | Connector `dynamodb` | every AWS Framework but `aws-static-site-ts` |
| agents that know what a webshop is about | Domain `webshop` | any Framework |

None fits? [Write a template of your own](template-authoring.md), or [bring a
repository you have](adopt.md).

### Example: a service with a database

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

The Framework, the Standard, the Compute and the Connectors are written into the
repository once, when the Unit is made. A Connector that you name later is not added;
of these, only the Standard's files follow a new version. A pair that doesn't fit is
refused, and the Unit's status says why. [Scaffolding, templates and
Standards](concepts/scaffolding.md) explains both.

## Every template and its version

These are the versions that this release of thopus installs, from
[templates/versions.txt](../templates/versions.txt). `kubectl -n webshop get
frameworks,standards,computes,deployments.factory.thopus.io,connectors,domains`
lists what your project has. The `hello` templates in the repository are for tests, and
are not installed.

| Template | Kind | Version | What it makes | Pairs with |
| --- | --- | --- | --- | --- |
| python-fastapi | Framework | v1.8.0 | an HTTP service in Python with FastAPI | python-standard, small, k8s-manifests; postgres |
| python-cli | Framework | v1.4.0 | a command-line program in Python; or a worker that keeps running, or a job that runs once | python-standard; gitea-release for a program, small and k8s-manifests for a worker or a job, with postgres |
| react-vite | Framework | v1.3.0 | a web app in React and TypeScript, built into a static site | ts-standard, small, k8s-manifests |
| node-cli | Framework | v1.4.0 | a command-line program in TypeScript for Node | ts-standard, gitea-release |
| go-cli | Framework | v1.4.0 | a command-line program in Go | go-standard, gitea-release |
| go-kubebuilder | Framework | v1.7.0 | a Kubernetes operator in Go | go-operator-standard, small, gitea-release |
| vscode-extension | Framework | v1.4.0 | a VS Code extension in TypeScript | ts-standard, gitea-release |
| aws-lambda-ts | Framework | v1.8.0 | an HTTP API on Lambda in TypeScript, with a DynamoDB table | aws-standard, gitea-release; dynamodb and rds |
| aws-lambda-go | Framework | v1.11.0 | the same API in Go | aws-standard, gitea-release; dynamodb and rds |
| aws-lambda-py | Framework | v1.8.0 | the same API in Python | aws-standard, gitea-release; dynamodb and rds |
| aws-fargate-ts | Framework | v2.6.0 | a Node service in a container on ECS, behind an HTTPS load balancer | aws-standard, gitea-release; dynamodb and rds |
| aws-ec2-ts | Framework | v1.7.0 | a Node service on EC2, behind an internal HTTPS load balancer | aws-standard, gitea-release; dynamodb and rds |
| aws-queue-ts | Framework | v1.6.0 | a worker that reads an SQS queue | aws-standard, gitea-release; dynamodb and rds |
| aws-event-ts | Framework | v1.6.0 | a worker that takes EventBridge events | aws-standard, gitea-release; dynamodb and rds |
| aws-schedule-ts | Framework | v1.6.0 | a job that runs on a schedule | aws-standard, gitea-release; dynamodb and rds |
| aws-static-site-ts | Framework | v1.3.0 | a static site on S3 behind CloudFront | aws-standard, gitea-release |
| python-standard | Standard | v1.17.0 | the rules, checks and agent guides for Python | python-fastapi, python-cli |
| ts-standard | Standard | v1.17.0 | the same for TypeScript | react-vite, node-cli, vscode-extension |
| go-standard | Standard | v1.19.0 | the same for Go | go-cli |
| go-operator-standard | Standard | v1.15.0 | the same for a Kubernetes operator | go-kubebuilder |
| aws-standard | Standard | v1.46.0 | the same for an app on AWS, with checks of its infrastructure | every AWS Framework |
| factory-self | Standard | v1.4.0 | the check of the thopus repository itself; not for an app of yours | go-kubebuilder |
| small | Compute | v1.3.0 | small CPU and memory requests and limits | k8s-manifests; go-kubebuilder |
| k8s-manifests | Deployment | v1.14.0 | a Dockerfile, Kubernetes manifests and an image for each release | python-fastapi, react-vite, python-cli as a worker or a job |
| gitea-release | Deployment | v1.16.0 | a release with the app's files, on Gitea, GitHub or GitLab | the command-line, extension, operator and AWS Frameworks |
| postgres | Connector | v1.5.0 | a PostgreSQL database on Kubernetes and in the devcontainer | python-fastapi; python-cli as a worker or a job |
| dynamodb | Connector | v1.6.0 | one more DynamoDB table in the app's AWS stack | every AWS Framework but aws-static-site-ts |
| rds | Connector | v1.2.0 | an Aurora PostgreSQL cluster in the app's AWS stack | every AWS Framework but aws-static-site-ts |
| webshop-domain | Domain | v1.2.0 | what a webshop is about, for the agents to read | any Framework; the catalog names it `webshop` |

## Frameworks for Kubernetes, and for downloads

Each has a first working version of the app, its tests, and a README that says how
to run, check and ship it.

| Framework | What you start with | What a release gives |
| --- | --- | --- |
| `python-fastapi` | Python 3.12 or later, `uv` and FastAPI, on port 8000. Routes `/` and `/healthz`; with `postgres` also a connection pool and `/readyz`, which asks the database. One JSON line in the log per request, without query, headers or body; `LOG_LEVEL` sets the level. | a container image |
| `python-cli`, type `cli` | Python 3.12 or later with `argparse`. Results go to stdout, errors to stderr. | a wheel and a source archive |
| `python-cli`, type `worker` | A loop that does a round of work, waits longer while rounds fail, and stops cleanly on SIGTERM. No port and no Service. | a container image |
| `python-cli`, type `job` | A program that does its work once and exits with 0, or 1 when it failed. Argo CD runs it again at each release. | a container image |
| `react-vite` | React 19 and TypeScript, built by Vite into files in `dist/`. | an image that serves them with nginx, without root, on port 8080 |
| `node-cli` | TypeScript for Node 22 or later, in one file. | an npm package, `<scope>/<unit>` |
| `go-cli` | Go 1.27, with `run()` tested as a whole. | six binaries, for Linux, macOS and Windows on amd64 and arm64, and `SHA256SUMS` |
| `vscode-extension` | A TypeScript extension for VS Code 1.100 or later. Its tests run without VS Code. | `<unit>-<version>.vsix` |
| `go-kubebuilder` | A kubebuilder v4 operator, whose metrics need TLS and a login. Run `kubebuilder create api` first: it brings the first kind and its tests. | an image, binaries, `install.yaml` that names the image by digest, and `SHA256SUMS` |

- **Sign-in to `python-fastapi`.** Every route but `/healthz` and `/readyz` needs a
  bearer token, a JWT signed with RS256 or ES256. Set `OIDC_ISSUER` and
  `OIDC_AUDIENCE` to your sign-in provider's before the first deploy. On Kubernetes
  they are in the ConfigMap `<unit>-auth`, in `deploy/k8s/auth.yaml`. It has
  placeholders, with which the app starts and answers 503. Without an issuer it
  doesn't start, unless `AUTH_DISABLED=true`, which its development container sets.
- **The npm package's scope** comes from the GitProvider's `spec.packages` when the
  Unit is made, `@thopus` by default, and stays.
- **The Go module's path** is the repository's own on a host that serves Go modules,
  such as GitHub. Elsewhere it is `thopus.local/<project>/<unit>`.

## Frameworks for AWS

Each is an app and its infrastructure as an AWS CDK app. It deploys itself, so it
takes no Compute. [Deploy to AWS](guides/aws.md) has the steps.

> **Status:** tested against a fake AWS, not yet against a real account.
> [What the levels mean](reference/status.md)

| Framework | What it builds | Who may call it |
| --- | --- | --- |
| `aws-lambda-ts`, `aws-lambda-go`, `aws-lambda-py` | an HTTP API on Lambda, with a DynamoDB table | requests signed with AWS credentials |
| `aws-fargate-ts` | a Node service in a container on ECS, behind an HTTPS load balancer on the internet | users who sign in with Cognito; `/health` is open |
| `aws-ec2-ts` | a Node service on EC2, behind an HTTPS load balancer that only its own network reaches | the same |
| `aws-queue-ts` | a function that reads an SQS queue | no users |
| `aws-event-ts` | a function that takes EventBridge events | no users |
| `aws-schedule-ts` | a function that runs on a schedule | no users |
| `aws-static-site-ts` | a site on S3, behind CloudFront and a web application firewall | everyone |

All write their logs as JSON to CloudWatch, except that the static site has access
logs only. All read the Unit's
[`spec.operations`](guides/aws.md#say-what-the-app-promises): backups, recovery goals
and who the alarms tell.

## Standards

A Standard for your apps brings `make check`, the workflow that runs it in CI,
`AGENTS.md`, the style guides that agents read, and helper agents in
`.claude/agents/`. `factory-self` brings only the workflow. A Standard's files
follow the Standard's version, and agents may not change the protected ones, such as
the workflow and `AGENTS.md`. Each has CI for Gitea Actions, GitHub Actions and
GitLab CI.

| Standard | What `make check` runs |
| --- | --- |
| `python-standard` | ruff for format and every lint rule, mypy in strict mode, pytest, and a build of the package |
| `ts-standard` | Prettier, ESLint without warnings, `tsc`, vitest, and a build of the site or the package |
| `go-standard` | golangci-lint, gofumpt, goimports, `go vet`, `go mod tidy`, `go test -race` |
| `go-operator-standard` | golangci-lint with kubebuilder's settings, gofmt, goimports, `go vet`, `go mod tidy`, a check that generated files are current, and `go test -race` with a Kubernetes API server to test against |
| `aws-standard` | the tools of the app's language, then the CDK app: ESLint, `tsc`, a synth with CDK Nag, cfn-lint |
| `factory-self` | thopus' own check. Not for an app of yours. |

- **`go-standard` limits size,** because agents write long functions unless something
  stops them. A function has at most 60 lines, 40 statements, 5 arguments and 3
  results; its cyclomatic complexity is at most 10 and its cognitive complexity 15.
  A line has at most 120 characters, a file 300 lines of code.
- **`aws-standard` runs tests that you name** in `test-sets.txt`, one set a line. A line
  that starts with `root` runs as root, in a CI job of its own.
- **Private packages.** CI installs from your npm registry and Python index when the
  owner's variables `THOPUS_NPM_SCOPE`, `THOPUS_NPM_REGISTRY`, `THOPUS_PYPI_INDEX` and
  the secrets `THOPUS_NPM_TOKEN` and `THOPUS_PYPI_TOKEN` are set on the Git host. On
  GitHub, with a GitHub App, it can also read the project's other private
  repositories.
- **Your own CI image.** On GitHub and GitLab the check runs in the toolchain image of
  the release, unless `THOPUS_CI_IMAGE_GO` or `THOPUS_CI_IMAGE_BASE` names another.

## Compute

| Compute | What it sets on the app's container |
| --- | --- |
| `small` | Requests 50m CPU and 64 MiB of memory; limits 250m CPU and 256 MiB |

## Deployments

| Deployment | What it adds | What a release does |
| --- | --- | --- |
| `k8s-manifests` | A `Dockerfile`, and `deploy/k8s/` with a Deployment and a Service (no Service for a worker; a Job for a job) and a README on how to apply it by hand | Builds the image for `linux/amd64` and `linux/arm64`, with an SBOM (a list of what is in it) and its provenance. An [Argo CD target](getting-started/deploys.md#deploy-to-a-cluster-with-argo-cd) runs it. |
| `gitea-release` | A release workflow, and `RELEASING.md` on how to tag, check and repair a release | Runs `make dist` and attaches the files to the release, on Gitea, GitHub or GitLab. For an operator and for `aws-fargate-ts` it builds the image too. |

> [!IMPORTANT]
> On the Gitea that thopus installs, a job that builds an image waits until you
> [register a runner that builds images](operate/gitea.md#build-container-images). A
> project gets none by itself.

## Connectors

| Connector | What it makes | What you do |
| --- | --- | --- |
| `postgres` | PostgreSQL 17 on Kubernetes, `<unit>-postgres`: one copy with a volume of 1 GiB. Another in the development container. The app gets `DATABASE_URL`. | Make the Secret `<unit>-postgres` with the key `password` in the namespace that the app runs in. Backups are yours to arrange. |
| `dynamodb` | One encrypted table, paid per request. Each function may make only the calls it is given. | Nothing |
| `rds` | An Aurora Serverless v2 cluster with PostgreSQL 16. The app reads its password from Secrets Manager, or uses the Data API. | Nothing |

For `postgres`, in the namespace `webshop-apps`:

```bash
kubectl -n webshop-apps create secret generic orders-api-postgres \
  --from-literal=password="$(openssl rand -hex 24)"
```

`rds` differs by the place it is deployed to:

| Setting | Development | Production |
| --- | --- | --- |
| Size, in Aurora capacity units | 0 to 1, and it pauses | 0.5 to 8, with a second instance to read from |
| Backups | 1 day | 35 days |
| When the stack is deleted | it goes too | it is protected, and leaves a snapshot |
| New password | never by itself | every 30 days |

A Unit whose Framework can't use `dynamodb` or `rds` is refused, with the reason
`NotWired`.

## Domains

A Domain is text for the agents: what a field is about. `webshop` has a list of words
and seven topics: catalog and search, cart, checkout and orders, stock, payments,
pricing and money, and accounts and personal data. Each topic has good practices,
common mistakes, the choices that were made and the sources. It is written to
`docs/agents/domain/webshop/`.

## Next steps

- [Write a template of your own](template-authoring.md): your stack, or your house
  rules.
- [Scaffolding, templates and Standards](concepts/scaffolding.md): what is written
  once, and what follows a new version.
- [How the templates are tested](dev/templates-tested.md), if you change one of these.
