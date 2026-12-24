# Verify the release and use your own registry

A thopus release is 13 images and a Helm chart, signed by the workflow that
built them. Do this when your organization runs only software whose origin it has
checked, or when your nodes can't pull from `ghcr.io`. The three parts are optional,
and you can do one without the others:

- [Check the signatures](#check-the-signatures) before you install.
- [Make the cluster refuse unsigned images](#make-the-cluster-refuse-unsigned-images)
  from then on.
- [Use your own registry](#use-your-own-registry) instead of `ghcr.io`.

## What you need

- To check the signatures:
  [cosign](https://docs.sigstore.dev/cosign/system_config/installation/), `git`,
  `curl`, `jq`, and bash 4 or later, which macOS doesn't bring.
- To refuse unsigned images: Kyverno 1.13 or later, or the sigstore
  policy-controller, running in the cluster.
- For a registry of your own: the right to push to it, `helm`, `kubectl`, and a tool
  that copies images.

## Check the signatures

1. Go to the release you are about to install:

   ```bash
   VERSION=$(curl -fsSL https://api.github.com/repos/JairJosafath/thopus/releases/latest | jq -r '.tag_name | ltrimstr("v")')
   git clone https://github.com/JairJosafath/thopus && cd thopus && git checkout "v$VERSION"
   ```

   This takes the newest release. If you install another one, set `VERSION` to that.

2. Check every image, the list of what is in each image (its SBOM), and the
   chart:

   ```bash
   hack/verify-signatures.sh "v$VERSION"
   ```

cosign prints what it checked for each one. When everything passed, the last line is
this (example output, for 0.33.2):

```console
v0.33.2: every image and the chart are signed by https://github.com/JairJosafath/thopus/.github/workflows/release.yml@refs/tags/v0.33.2, and every image has its SBOM
```

If something isn't signed, it names it, as in `...: no signature by ...`, and ends
with an error. Don't install that release. The first releases weren't signed, so
the check fails for them.

To check one image by hand:

```bash
cosign verify "ghcr.io/jairjosafath/thopus/operator:$VERSION" \
  --certificate-identity "https://github.com/JairJosafath/thopus/.github/workflows/release.yml@refs/tags/v$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

The *Release* workflow signs with a certificate that names itself and the
release's tag, so no key has to be kept or handed out. Sigstore's public log
records every signature. Each image has build provenance too, which GitHub's
command line checks:
`gh attestation verify oci://<image>@<digest> --repo JairJosafath/thopus`.

## Make the cluster refuse unsigned images

The policies below check each thopus image when its pod is made. They name
only thopus's registry, so Gitea, Agent Sandbox and your apps aren't checked.
Pick the one for the controller that your cluster runs. Apply it after you have
upgraded to a signed release: it refuses the images of an unsigned one.

**With [Kyverno](https://kyverno.io/docs/writing-policies/verify-images/sigstore/)
1.13 or later:**

```yaml
apiVersion: kyverno.io/v1
kind: ClusterPolicy
metadata:
  name: thopus-signed-images
spec:
  webhookTimeoutSeconds: 30
  rules:
    - name: thopus-release
      match:
        any:
          - resources:
              kinds: [Pod]
      verifyImages:
        - imageReferences:
            - "ghcr.io/jairjosafath/thopus/*"
          failureAction: Enforce
          # The chart names images by tag; Kyverno resolves the tag, checks the
          # digest's signature and pins the pod to that digest.
          mutateDigest: true
          attestors:
            - entries:
                - keyless:
                    subject: "https://github.com/JairJosafath/thopus/.github/workflows/release.yml@refs/tags/v*"
                    issuer: "https://token.actions.githubusercontent.com"
                    rekor:
                      url: https://rekor.sigstore.dev
```

**With the [sigstore policy-controller](https://docs.sigstore.dev/policy-controller/overview/):**
it checks only namespaces with the label `policy.sigstore.dev/include=true`, so
label `thopus-system`, `gitea` and each project's namespace.

```yaml
apiVersion: policy.sigstore.dev/v1beta1
kind: ClusterImagePolicy
metadata:
  name: thopus-signed-images
spec:
  images:
    - glob: "ghcr.io/jairjosafath/thopus/**"
  authorities:
    - keyless:
        url: https://fulcio.sigstore.dev
        identities:
          - issuer: https://token.actions.githubusercontent.com
            subjectRegExp: '^https://github\.com/JairJosafath/thopus/\.github/workflows/release\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+$'
```

### See that it worked

Restart the UI, which makes a new pod that the policy
checks:

```bash
kubectl -n thopus-system rollout restart deployment/thopus-ui
kubectl -n thopus-system rollout status deployment/thopus-ui
```

A refused image stops the rollout, and `kubectl -n thopus-system get events`
says why. To undo it, delete the policy `thopus-signed-images`.

A fork signs with its own workflow: put its owner and name in the image pattern
and in the identity.

## Use your own registry

The published images need no login. Use a registry of your own when the nodes
can't reach `ghcr.io`, or may pull only from a mirror.

1. Copy the images to your registry, each at the release's version as its tag.
   This lists the ones that the chart's values name:

   ```bash
   helm show values oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" |
     grep -o 'ghcr.io/jairjosafath/thopus/[a-z-]*' | sort -u
   ```

   Gitea's own image (`gitea.image`) and Agent Sandbox's come from elsewhere.
   Mirror them too if the nodes can't reach those registries.

2. In your values file, set each `repository` that names
   `ghcr.io/jairjosafath/thopus` to your copy. They are under
   `manager.image`, `ui.image`, `ciImages`, `gitea.seed.image`, `runners`,
   `agents.image` and `testEnvironments`:

   ```yaml
   manager:
     image:
       repository: registry.example.com/thopus/operator
   ui:
     image:
       repository: registry.example.com/thopus/ui
   ```

3. If your registry needs a login, make a pull secret in the release's
   namespace and in Gitea's, before the install:

   ```bash
   printf 'Registry user: '; read -r REGISTRY_USER
   printf 'Registry password: '; read -rs REGISTRY_PASSWORD; echo
   for ns in thopus-system gitea; do
     kubectl create namespace $ns --dry-run=client -o yaml | kubectl apply -f -
     kubectl -n $ns create secret docker-registry mirror --docker-server=registry.example.com \
       --docker-username="$REGISTRY_USER" --docker-password="$REGISTRY_PASSWORD"
   done
   unset REGISTRY_PASSWORD
   ```

   Name it in your values. The operator reads it from a setting of its own:

   ```yaml
   global:
     imagePullSecrets: [{name: mirror}]
   manager:
     imagePullSecrets: [{name: mirror}]
   gitea:
     createNamespace: false
   ```

   You don't need one in the projects' namespaces. The operator copies the ones
   of `global.imagePullSecrets` there, for the agents and the CI runners.

4. [Install](../getting-started.md#1-install-the-factory) or
   [upgrade](upgrade.md#change-a-setting) with that file. If the chart is in
   your registry too, log in first with
   `helm registry login registry.example.com`, and install from there.

**See that it worked.** This lists every image in the cluster. None starts with
`ghcr.io/jairjosafath/thopus`:

```bash
kubectl get pods -A -o jsonpath='{range .items[*]}{.spec.initContainers[*].image} {.spec.containers[*].image}{"\n"}{end}' \
  | tr ' ' '\n' | sort | uniq -c
```

For a project, this says which pull secrets were copied:

```bash
kubectl -n webshop get project webshop \
  -o jsonpath='{.status.conditions[?(@.type=="SecretsShared")].message}'; echo
```

**To undo it,** take the `repository` and pull secret settings out and apply again.
The images come from `ghcr.io` again.

**On Kind** you need no pull secret: `docker pull` each image, then
`kind load docker-image` it into the cluster.

A signature stays with its image only when your copy tool copies it. If the
cluster also [refuses unsigned images](#make-the-cluster-refuse-unsigned-images),
put your registry in the policy's image pattern, and give the controller the
pull secret: Kyverno in `verifyImages[].imageRegistryCredentials.secrets`, the
policy-controller in `authorities[].source[].signaturePullSecrets`.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `bad substitution` | Your bash is older than 4. Install a newer one. |
| `no signature by ...` for every image | `VERSION` is one of the first releases, which weren't signed, or cosign can't reach the registry or Sigstore. The lines above it say which. |
| A pod in `ImagePullBackOff` after you changed registry | `kubectl -n <namespace> describe pod <pod>` names the image. It isn't in your registry at that tag, or the pull secret is missing or wrong. |

[Troubleshooting](../getting-started/troubleshooting.md#the-install) has the rest.

## Next steps

- [Install with Helm](../getting-started.md) at the `VERSION` you checked.
- [Upgrade and roll back](upgrade.md): check the new release here first, and copy its
  images to your registry before you upgrade.
