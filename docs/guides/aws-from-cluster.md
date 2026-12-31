# Call AWS from a cluster

A part in your cluster can call a function on AWS without a key: AWS trusts the
cluster's own tokens, and each caller may reach only the functions it uses.

This is [Tested against fakes](../reference/status.md). In the made-up example,
`orders-api` runs in the cluster and calls `receipts`, a function on AWS.

## What you need

| You need | Why |
| --- | --- |
| `receipts` made on `aws-lambda-ts`, `-go` or `-py`, [shipping to AWS](aws.md) | only these take callers from a cluster |
| `orders-api` [shipping with Argo CD](deploys.md) 2.9 or later | it carries the addresses |
| A cluster whose token issuer has a public `https` address without a port | AWS fetches the issuer's keys |
| Someone who may make identity providers in the AWS account | once for each account and cluster |

Many managed clusters have a public issuer. Whoever runs yours [can look it
up](../advanced/cluster-to-aws.md#find-the-clusters-issuer).

**A cluster without a public issuer can't log in to AWS this way.** An address such as
`https://kubernetes.default.svc.cluster.local` is one. thopus says so on the part, and uses no
key instead.

## 1. Let AWS trust the cluster

In the account that runs `receipts`, with the address from above:

```bash
aws iam create-open-id-connect-provider \
  --url https://oidc.example.com/id/dev \
  --client-id-list sts.amazonaws.com
```

This alone gives nobody access: a role has to name the caller too.

## 2. Name the issuer

The environment that `orders-api` ships to needs the same address. The issuer belongs to the cluster, so whoever runs it
[names it there](../advanced/cluster-to-aws.md#name-the-issuer), once.

## 3. Say who calls whom

The planner says it for you when it makes `orders-api`, if your idea needs the call. The part's page then has *Uses
`receipts`*. If it is [added later](../advanced/cluster-to-aws.md#say-who-calls-whom), the part's repository lacks the login, and the part says
`AddedAfterScaffold`. File an issue that adds it.

## 4. Release the function

thopus opens a pull request in the repository of `receipts` that lists `orders-api` as a caller,
and merges it when its checks pass. The next release of `receipts` makes the role. **In production
that release waits for your approval**, as each one does. Then thopus restarts `orders-api` with
the address.

| `orders-api` ships to | It may call |
| --- | --- |
| a development target | `receipts` in development |
| a production target | `receipts` in production |

## Call it

The Python templates have the code. The address is in the environment, never in the code:

```python
from app.aws_functions import AWSFunction

answer = AWSFunction.from_env("receipts").request("GET", "/items/1")
```

The part may open connections to its own namespace and to port 443, and no others. If it needs
another port, add it to `deploy/k8s/aws-functions.yaml`.

## See that it worked

Turn on *Advanced mode* in **Account settings**, *Preferences*. The page of `orders-api` then has the condition
`AWSFunctionsConnected`. `True` means that the part has the address and the role of each function. If it is `False`, the
message says what to do; [each reason](../reference/conditions.md#calls-to-aws) has its fix.

| AWS answers | Look at |
| --- | --- |
| `InvalidIdentityToken` | step 1: the provider's address and audience, in the right account |
| `AccessDenied` for the role | the environment's namespace and issuer: the role names both |
| `403` from the function | which function the part calls: its role reaches one |

## Take it away

[Take the function out of what the part uses](../advanced/cluster-to-aws.md#say-who-calls-whom). thopus removes the caller with a pull request, and the function's
next release deletes the role. The identity provider stays until you delete it.
