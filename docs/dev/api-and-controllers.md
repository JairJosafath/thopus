# API types, controllers and logging

How to add or change a kind, a reconciler or a log line. The rules in
[../../AGENTS.md](../../AGENTS.md) still apply.

## Kubebuilder commands

### Create API (a new kind in this project)
```bash
kubebuilder create api --group factory --version v1beta1 --kind <Kind> --resource --controller
```

Catalog kinds (Framework, Standard, Compute, Deployment, Connector, Domain) have
no reconciler of their own; create them with `--controller=false`. Agent has
two: one only says in `status.image` which image its next run gets, and decides
nothing; `agent-connect` makes, renews and closes the account of an external Agent's
one-time code and reports `Connected`
([plans/done/plan-with-your-own-ai.md](../plans/done/plan-with-your-own-ai.md), step 7). GitProvider's
reconciler registers the operator's event hook and reports `Events`,
`AgentAccess`, `Capabilities`, `CredentialsValid` and the operator's login
([plans/done/git-events.md](../plans/done/git-events.md)).

### Controller for Core Kubernetes Types
```bash
kubebuilder create api --group core --version v1 --kind Pod \
  --controller=true --resource=false
```

### Webhooks
v1 has no webhooks by design: CEL rules and a ValidatingAdmissionPolicy cover
validation, and the operator checks compatibility after creation. If one is added
later, create all types together with
`kubebuilder create webhook --group factory --version v1beta1 --kind <Kind> --defaulting --programmatic-validation`.

## API design

Every kind is served at `v1beta1` alone, its types in `api/v1beta1`, the
storage version (`+kubebuilder:storageversion` sits on them;
`TestEveryCRDStoresTheHub` and `TestEveryCRDServesV1beta1Alone` in
`internal/controller` hold every generated CRD to that). `v1alpha1` was
dropped before thopus's first release, which no install stored
([design.md](../design.md#compatibility), #1963). A new kind is created at
`v1beta1` (`--version v1beta1`: kubebuilder's default is `v1alpha1`) and
joins `WebhookCRDs` in `internal/controller/webhook_cert.go` and the RBAC
markers there and in `storage_migrator.go`, which `TestWebhookCRDsAreEveryCRD`
checks. A field change keeps the promise within `v1beta1`, and `test/compat`
holds it to the last release's schema.

**The next version** comes beside `v1beta1` by the rules of
[Compatibility](../design.md#compatibility) and
[plans/done/api-versions.md](../plans/done/api-versions.md): its package
becomes the hub and the storage version; each `v1beta1` type becomes
`Convertible` to it through one generic converter (an unstructured round
trip, a per-kind hook for what differs, and the
`factory.thopus.io/<version>-fields` annotation for a field with no home: the
`api/v1alpha1/conversion.go` that #1963 removed, in the history); a kind whose
shape differs marks its hub type
`+kubebuilder:metadata:annotations="factory.thopus.io/conversion=webhook"`, so
its CRD converts by the operator's webhook (`TestConversionMarkFollowsTheShapes`);
and `v1beta1` is deprecated in that release. The webhook server, its
certificate (`WebhookCert`), the `/convert` handler, the chart's
`webhook.enabled` and the kustomize and chart wiring stay in place for it,
unused until then. Moving the storage marker needs nothing else:
`StorageMigrator` (`internal/controller`) rewrites
the stored objects at the next start and logs `Rewriting the stored objects at
the storage version` and `Rewrote the stored objects at the storage version`
per CRD, with `storedVersions`, `storage` and `objects`, at least 10 seconds
apart for a kind that has objects (it walks them until a later walk writes
nothing, #650); a failed pass logs
`Failed to migrate the stored objects; trying again` and the wait.

**Key markers for** `api/*/*_types.go`:

```go
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=".status.phase"

// On fields:
// +kubebuilder:validation:Required
// +kubebuilder:validation:Enum=static-site;service;job;worker
// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="problemRef is immutable"
// +kubebuilder:default="value"
```

**After a change to `*_types.go` or its markers**, regenerate what they
describe, and commit it with the change:

```bash
make manifests  # config/crd/bases, config/rbac/role.yaml, and the chart's copies of them
make generate   # the zz_generated DeepCopy methods
```

`make manifests` writes `dist/chart/templates/crd` and the chart's manager
role too (`hack/chart-crds.sh --write`, `hack/chart-role.sh --write`), so a
regenerated base never lands without the chart's copy: that happened three
times in a day under yolo mode, where nothing checks before the merge, and
main went red each time (#1670, #1689). `hack/chart-crds.sh` and
`hack/chart-role.sh` (in `make validate-yaml`, so in `make check`) still fail
when the copies differ, and CI's *Lint* job then runs `make check-generated`,
which fails when a generated file differs from what is committed.

- **Use** `metav1.Condition` for status (not custom string fields). Phases are a
  convenience on top of conditions.
- **Use predefined types**: `metav1.Time` instead of `string` for dates
- **Follow K8s API conventions**: Standard field names (`spec`, `status`, `metadata`)
- **Keep fields minimal.** `displayName` and `description` on Problems and Units;
  `metadata.name` is the stable id.
- **A `DeployTarget` has exactly one member** (CEL), each with its adapter
  ([architecture.md](../architecture.md), Deployer): `github` (`repository`,
  `latest`) and `gitlab` (`project`, and `url` for a self-hosted GitLab,
  unset for gitlab.com) need `credentialsSecretRef`; `argoCD` is an Argo CD in the
  operator's cluster and needs none (the rule reads "set credentialsSecretRef
  unless the member is argoCD"): `namespace` where Argo CD runs and its
  Applications live (default `argocd`), `project` (default `default`),
  `destination.namespace` (required) and `destination.server` (default
  `https://kubernetes.default.svc`). Which Units may name a member is
  `deployMembers` in `internal/model/deploy.go`: `argoCD` needs a Deployment
  that writes `deploy/k8s/`; the rest is `Incompatible`.

## Controller design

**RBAC markers in** `internal/controller/*_controller.go`:

```go
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units/finalizers,verbs=update
// +kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch
```

The envtest suite runs every reconciler as the operator's ServiceAccount, bound
to the generated `config/rbac/role.yaml`, so a call a marker doesn't grant fails
the spec that makes it, with `forbidden` in the reconciler's log.

**Implementation rules:**
- **Idempotent reconciliation**: Safe to run multiple times; a repeat reconcile of a
  `Ready` Unit changes nothing
- **Re-fetch before updates**: `r.Get(ctx, req.NamespacedName, obj)` before `r.Update` to avoid conflicts
- **A field another reconciler writes is kept as the object has it.** The answer to a
  status write puts it into the object, not into the copy a reconcile goes on with, whose
  next write would take it back, also under the optimistic lock (`keepContext`,
  `keepProjectDay`; #1014).
- **Never compare a status with a copy older than your own last write.** The cache
  lags a reconciler's own writes, and most `For` predicates drop status changes, so a
  status that changed back looks unchanged and nothing corrects it. Read the object
  with `getNewest` and end with `saw` (`internal/controller/newest_seen.go`): it reads
  live only while the cache is behind, so it costs no request otherwise (#969)
- **Structured logging**: `log := log.FromContext(ctx); log.Info("msg", "key", val)`
- **Owner references**: Enable automatic garbage collection (`SetControllerReference`)
- **Watch secondary resources**: Use `.Owns()` or `.Watches()`, not just `RequeueAfter`
- **Thin reconcilers**: Decisions about types, layers and files belong in
  `internal/model` and `internal/scaffold`, not in the controller
- **Read a Unit's catalog choices through `Unit.Choices()`**, never
  `Spec.FrameworkRef` and its siblings: a Unit may name a Bundle
  (`spec.bundleRef`), and `Choices()` gives the spec's refs, else the
  expansion in `status.bundle`. Only `resolve` reads the Bundle to expand it,
  and only until the Unit is scaffolded; after that `reportBundleCurrent`
  reads it to report `BundleCurrent`, never to apply it.
- **A Ready Unit only reports.** `resolve` reads the Problem's
  `spec.domainRefs` once, for the scaffold; after that `reportDomainsApplied`
  (`unit_domains.go`) compares them with `status.scaffoldedDomains`, the
  names the scaffold recorded (and its commit's `Scaffolded-Domain` trailers,
  for a recovered one), and reports `DomainsApplied`, never rescaffolds. The
  Standard update renders with those same Domains, not the Problem's current
  ones. They are recorded, never inferred from `scaffoldedFrom`: a changed
  choice or a Domain named like a Connector would be misread.

## Logging

**Follow Kubernetes logging message style guidelines:**

- Start from a capital letter
- Do not end the message with a period
- Active voice: subject present (`"Deployment could not create Pod"`) or omitted (`"Could not create Pod"`)
- Past tense: `"Could not delete Pod"` not `"Cannot delete Pod"`
- Specify object type: `"Created repository"` not `"Created"`
- Balanced key-value pairs

```go
log.Info("Starting reconciliation")
log.Info("Created repository", "url", repoURL)
log.Error(err, "Failed to push initial commit", "container", name)
```

**Reference:** https://github.com/kubernetes/community/blob/master/contributors/devel/sig-instrumentation/logging.md#message-style-guidelines

## References

### Essential Reading
- **Kubebuilder Book**: https://book.kubebuilder.io
- **controller-runtime FAQ**: https://github.com/kubernetes-sigs/controller-runtime/blob/main/FAQ.md
- **Good Practices**: https://book.kubebuilder.io/reference/good-practices.html

### API Design & Implementation
- **API Conventions**: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md
- **CEL validation rules**: https://kubernetes.io/docs/tasks/extend-kubernetes/custom-resources/custom-resource-definitions/#validation-rules
- **ValidatingAdmissionPolicy**: https://kubernetes.io/docs/reference/access-authn-authz/validating-admission-policy/
- **Markers Reference**: https://book.kubebuilder.io/reference/markers.html

### Tools & Libraries
- **controller-runtime**: https://github.com/kubernetes-sigs/controller-runtime
- **Gitea API**: https://docs.gitea.com/development/api-usage
- **Dev Container features**: https://containers.dev/implementors/features/
