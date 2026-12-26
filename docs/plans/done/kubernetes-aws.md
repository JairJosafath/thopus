# A part on Kubernetes calls a part on AWS

Issue [#817](https://github.com/JairJosafath/thopus/issues/817), part of #799.

**Status (2026-12-26): done.** Steps 1 to 7 are built and tested offline, against fakes. Nobody has run it on a
real AWS account; those steps are for a person and stand in #361.

**Goal.** A Unit in a cluster that `uses` a function on AWS can call it: it logs in to AWS without a
key anyone stores, may call only the functions it uses, and reads their addresses from its
configuration.

## How it works

1. The cluster gives the pod a short-lived ServiceAccount token whose audience is `sts.amazonaws.com`.
2. AWS trusts the issuer of those tokens: an IAM OIDC identity provider, made once per account by a person.
3. The function's own CDK stack makes one IAM role for each caller. Its trust policy names that one
   ServiceAccount, and its only permission is to invoke that one API.
4. The operator writes the function's address, region and role into the caller's Argo CD Application,
   which fills in a ConfigMap. Nothing of it is in a repository.
5. The caller's code trades its token for the role's credentials and signs the request.

## Decisions

| Decision | Why |
| --- | --- |
| `DeployTarget.spec.argoCD.tokenIssuer` is the setting, empty by default | Whether AWS can reach a cluster's issuer depends on where the cluster runs. Empty means no login, and a condition says so; there is no fallback to a key. |
| A web identity token, not EKS Pod Identity or IAM Roles Anywhere | It is plain Kubernetes, so it works on any cluster whose issuer is public. Pod Identity needs EKS, Roles Anywhere a certificate authority. |
| The role is in the function's stack | It is made, changed and deleted with the function, and its policy names the API without anyone copying an ARN. |
| The operator renders the callers into `infra/operations.ts`, through the pull request it already opens for `spec.operations` | The issuer is part of a condition's key in the trust policy, so it must be known at synth. That file is already the operator's to render again. |
| Callers come from `uses`, per tier | `uses` already says who calls whom. A development caller gets no role in production. |
| A Framework says `signedCalls` | The operator can't know which stacks make the roles. A user's own template can say so too. |
| The scaffold writes the login, once | As for Connectors: a function used later is reported, not added. |
| Addresses arrive as Argo CD kustomize patches | The repository stays the same for every target, and no code or commit holds an address. |
| A caller ships before its function does | Each side's first release would otherwise wait for the other's. The condition says what is missing, and the addresses follow by themselves. |

## Steps

1. API: `tokenIssuer`, `signedCalls`, the Unit's status fields and the condition `AWSFunctionsConnected`.
2. `internal/model`: the callers, the addresses and the condition's rules, as table tests.
3. Adapters: the stack's role outputs; the Application's patches.
4. The Unit controller: callers, addresses, the condition, and the watches that wake each side.
5. Templates: `infra/callers.ts` in the three `aws-lambda-*`; the ServiceAccount, token, ConfigMap and
   NetworkPolicy in `k8s-manifests`; `app/aws_functions.py` in `python-fastapi` and `python-cli`.
6. Docs: `docs/design.md`, and a guide with the one-time setup in AWS.
7. The diagrams, after #811: the Kubernetes and the AWS drawing each show the caller, the call and the
   login, and say as a gap what the ontology lacks ([pictures](../../notations/kubernetes.md#a-unit-on-the-other-side)).

## Done when

- `make check` and the template tests pass: the manifests, the synthesised stack and its policy, and the
  caller against a stand-in that refuses an unsigned request.
- The checks that need a real account and cluster are in the pull request as steps for a person.

## Not in it

- **AWS calling into the cluster.** It needs an address of the cluster that AWS can reach and a login the
  other way round; nothing here prepares it.
- **`aws-fargate-ts` and `aws-ec2-ts`** as the called side: they take a user pool's tokens, not signed requests.
