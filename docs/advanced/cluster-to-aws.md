# Call AWS from a cluster, by hand

For people who know Kubernetes, at your own risk. [Call AWS from a cluster](../guides/aws-from-cluster.md) has the whole story. These are
its steps on the cluster, which have no form in the UI yet.

## Find the cluster's issuer

```bash
kubectl get --raw /.well-known/openid-configuration | jq -r .issuer
```

It must be a public `https` address without a port. `https://kubernetes.default.svc.cluster.local` isn't one.

## Name the issuer

Write the address on the `argoCD` target, in `issuer.yaml`:

```yaml {filename="issuer.yaml"}
spec:
  argoCD:
    tokenIssuer: https://oidc.example.com/id/dev
```

```bash
kubectl -n webshop patch deploytarget dev --type merge --patch-file issuer.yaml
```

## Say who calls whom

The list is whole: name every part that `orders-api` uses. Without a function in it, the function's next release takes
the role away:

```bash
kubectl -n webshop patch unit orders-api --type merge -p '{"spec":{"uses":[{"unit":"receipts"}]}}'
```

## See that it worked

```bash
kubectl -n webshop get unit orders-api \
  -o jsonpath='{.status.conditions[?(@.type=="AWSFunctionsConnected")]}'
```

If it is `False`, the message says what to do; [each reason](../reference/conditions.md#calls-to-aws) has its fix.
