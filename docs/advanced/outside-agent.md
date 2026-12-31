# Your own AI in a crew, by hand

For people who know Kubernetes, at your own risk. [Your own AI in a crew](../guides/your-ai-in-a-crew.md) does all this in **Account
settings**. In v0.34.1 and older there is no form: use `kubectl` as yourself, not as a ServiceAccount.

## Register the agent

Put your own name in `delegateOf`, as this prints it:

```sh
kubectl auth whoami -o jsonpath='{.status.userInfo.username}{"\n"}'
```

```yaml {filename="jane-laptop.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: jane-laptop
  namespace: webshop
spec:
  description: Jane's local Claude Code.
  harness: external
  external:
    account: jane-agent
    roles: [implementer, specWriter]
    delegateOf: jane@example.com
```

Send it the issues with the label `jane`:

```yaml {filename="routes.yaml"}
spec:
  routes:            # replaces the whole list
    - label: jane
      implementer: {name: jane-laptop}
```

```sh
kubectl apply -f jane-laptop.yaml
kubectl patch crew orders-api -n webshop --type merge --patch-file routes.yaml
```

thopus now gives the account write access to the repository. On GitHub the account must accept an invitation.
**What overrules it:** a route higher in the list. Without a route for it, the agent loses its access.

## Set up its folder

[Install `thopus`](../guides/your-ai-in-a-crew.md#2-set-up-its-folder) first. To reach the Gitea that comes with thopus, keep
this running:

```sh
kubectl -n gitea port-forward service/gitea 3000:3000
```

Copy what it needs to know, so that the agent needs no access to the cluster:

```sh
g=factory.thopus.io
mkdir shop
kubectl -n webshop get units.$g,gitproviders.$g,crews.$g -o yaml > shop/cluster.yaml
kubectl -n webshop get gitprovider gitea -o jsonpath='{.status.operatorLogin}{"\n"}'
```

With the forwarded port, change the GitProvider's `spec.url` in this copy to `http://localhost:3000`. Then set:

```sh
export THOPUS_OPERATOR=THE-LOGIN-IT-PRINTED
export THOPUS_GIT_HOST=http://localhost:3000
printf 'Token of the agent account: '; read -rs THOPUS_GIT_TOKEN; echo
export THOPUS_GIT_TOKEN
```

Let git use the same token. This stores only the name of the variable:

```sh
git config --global credential.http://localhost:3000.username jane-agent
git config --global credential.http://localhost:3000.helper '!f() { echo "password=$THOPUS_GIT_TOKEN"; }; f'
```

Then [take an issue](../guides/your-ai-in-a-crew.md#3-take-an-issue).

## See what the part thinks of the account

```sh
kubectl get unit orders-api -n webshop -o jsonpath='{.status.outsideAccounts}{"\n"}'
```

To stop it, remove the route, before you delete the part or its project.
