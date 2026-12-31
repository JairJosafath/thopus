/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// ConditionNameMatchesNamespace is False when a Project isn't named after its
// namespace. The admission policy normally stops that; this is the fallback.
const ConditionNameMatchesNamespace = "NameMatchesNamespace"

// ProjectReconciler adopts the kinds a Project owns directly (a
// Problem, GitProvider, the catalog entries and Agents), gives the namespace the
// Session client's ServiceAccount, shares the operator's Secrets into it when it
// opts in, and rolls up status.
type ProjectReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// APIReader reads Secrets and Namespaces without caching them.
	APIReader client.Reader
	// SharedPullSecrets name the pull Secrets in SourceNamespace, the
	// operator's own, that it copies into every opted-in project namespace.
	// SharedSecrets name the token Secrets there, which the model proxy reads
	// and the operator never copies: the copies an earlier release made are
	// deleted (#1137). With neither, it shares nothing.
	SharedSecrets     []string
	SharedPullSecrets []string
	SourceNamespace   string
	// SharedSecretsRecheck is how often an opted-in Project looks at its
	// sources again; DefaultSharedSecretsRecheck when zero.
	SharedSecretsRecheck time.Duration
	// ModelProxyURL, when set, is the model proxy's URL in SourceNamespace: the
	// agent fence then lets sandboxes reach the proxy's pods.
	ModelProxyURL string
	// OperatorVersion and ChartVersion are written to status.factory:
	// buildinfo.Version and the chart's THOPUS_CHART_VERSION.
	OperatorVersion string
	ChartVersion    string
	// UIServiceAccount is the UI's ServiceAccount, let read the pods of every
	// project namespace (ensureUIPodReader); none when its name is empty.
	UIServiceAccount types.NamespacedName
	// SettingsSubjects are who the install gives the settings grant, in every
	// project namespace (ensureUISettings); nobody when empty.
	SettingsSubjects []rbacv1.Subject
	// SettingsRole is the ClusterRole they get there, the install's <ui>-settings.
	SettingsRole string
	// SettingsRecheck is how often the policies that bound the grant are asked
	// for again; DefaultSettingsRecheck when nil.
	SettingsRecheck func() time.Duration
	// settingsAsked is when each namespace last had them all, a time.Time by name.
	settingsAsked sync.Map
	// Starter is the install's suspended CronJob that a Project's spec.starter runs a
	// Job from (ensureStarter); without a name no Project gets one. StarterRole is
	// the ClusterRole that Job's ServiceAccount has in the project meanwhile.
	Starter     types.NamespacedName
	StarterRole string
	// StarterRecheck is how often the CronJob is read again;
	// DefaultStarterRecheck when zero.
	StarterRecheck time.Duration
	// Git makes the Provider of each GitProvider, for the CI runner pool's
	// registration token.
	Git GitClient
	// GoCache is the claims of each project's Go build caches, one for its
	// sandboxes and one for its CI pool (ensureGoCaches); with no StorageClass
	// there are none, and pods build on their image's warm cache (#120).
	GoCache GoCacheClaims
	// ClusterDNS is where cluster DNS runs, the peers the agent and CI fences
	// let port 53 out to (--cluster-dns, ClusterDNSPeers); nil means
	// DefaultClusterDNS, kube-dns in kube-system (#1257).
	ClusterDNS []networkingv1.NetworkPolicyPeer
	// Fence says whether the cluster enforces the agents' policy, which each
	// Project reports; nil reports nothing (#778).
	Fence *FenceChecker
	// ClosedRanges are the address blocks the agent, CI and test environment
	// fences keep HTTPS from besides model.PrivateRanges (--closed-range,
	// model.ClosedRanges); nil adds none (#756).
	ClosedRanges []string
	// RunnerRecordKept is how long an ended pool pod stays readable;
	// DefaultRunnerRecordKept when zero.
	RunnerRecordKept time.Duration
	// RunnerBackoff is how long a CI runner pool waits after a pod failed on
	// its own, doubled per failure in a row; DefaultRunnerBackoff when zero.
	RunnerBackoff time.Duration
	// RunnerStartLimit is how long a CI runner pool's pod may take to start its
	// runner before it is replaced; model.DefaultRunnerStartLimit when zero.
	RunnerStartLimit time.Duration
	// Now tells the time of the project's daily budget; nil means time.Now.
	Now func() time.Time
	// packagesApplied is, per namespace/GitProvider, the packagesActions last
	// sent to the owner's host (ensurePackagesActions).
	packagesApplied sync.Map
	// readTokens is, per namespace/GitProvider, the read credential last set
	// on its repositories' Actions (ensureJobsReadToken).
	readTokens sync.Map
	// ownerLocks holds, per owner on a Git host, the lock of what the
	// reconciler writes on the owner itself (lockOwner).
	ownerLocks sync.Map
}

// projectWorkers is how many Projects reconcile at once, so one project's slow
// Git host, or many projects after a restart, hold no other project's Session
// access, fence and runners (#992); one Project never runs twice at once.
// Everything a reconcile writes in the cluster is its own namespace's, or, for
// the starter's Job, named after the Project; the reconciler's memory is
// sync.Maps keyed by the namespace. What two projects can share is a Git
// host's owner: lockOwner has them write it in turn.
const projectWorkers = 4

// +kubebuilder:rbac:groups=factory.thopus.io,resources=projects,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=projects/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=projects/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;create;update;delete
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;create;update;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;create;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=gitproviders;frameworks;standards;computes;deployments;connectors;domains;bundles;agents,verbs=get;list;watch;update;patch

// namespaceDeleting is whether the namespace's deletion was asked, from the
// cache that watches namespaces' metadata.
func (r *ProjectReconciler) namespaceDeleting(ctx context.Context, name string) (bool, error) {
	ns := &metav1.PartialObjectMetadata{}
	ns.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Namespace"))
	if err := r.Get(ctx, client.ObjectKey{Name: name}, ns); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return !ns.DeletionTimestamp.IsZero(), nil
}

// Reconcile adopts the Project's direct children and updates the roll-up.
func (r *ProjectReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var project factoryv1beta1.Project
	err := r.Get(ctx, req.NamespacedName, &project)
	if apierrors.IsNotFound(err) && req.Name == req.Namespace {
		// The pool goes with the Project: its pods and their kept records,
		// which garbage collection cannot let go (#1697).
		if err := r.dropPool(ctx, req.Namespace); err != nil {
			return ctrl.Result{}, err
		}
		// A Problem gets its Project from its first round, whose planner needs
		// the shared pull Secret, so an opted-in namespace is shared into before.
		settings, err := r.settingsBeforeProject(ctx, req.Namespace)
		if err != nil {
			return ctrl.Result{}, err
		}
		recheck, err := r.shareBeforeProject(ctx, req.Namespace)
		return ctrl.Result{RequeueAfter: soonestRecheck(recheck, settings)}, err
	}
	if err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	// A namespace on its way out takes no new object, and Kubernetes 1.33 and
	// later delete the Project in it only once no pod is left: the pool goes
	// now, or its kept records hold both for as long as they are kept (#361).
	deleting, err := r.namespaceDeleting(ctx, project.Namespace)
	if err != nil {
		return ctrl.Result{}, err
	}
	if deleting {
		return ctrl.Result{}, r.dropPool(ctx, project.Namespace)
	}
	// First, and written at once: what follows may fail, and a run's cost must
	// be on record before its Task can go (#943).
	nextDay, err := recordProjectDay(ctx, r.Client, &project, r.now())
	if errors.Is(err, errStaleProject) {
		log.V(1).Info("Project changed since it was read; reading it again")
		return ctrl.Result{RequeueAfter: staleProblemRetry}, nil
	}
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("recording what the project's runs cost today: %w", err)
	}
	status := project.Status.DeepCopy()

	if project.Name != project.Namespace {
		setCondition(&status.Conditions, project.Generation, ConditionNameMatchesNamespace, metav1.ConditionFalse,
			"NameMismatch", fmt.Sprintf("a Project must be named after its namespace, %q", project.Namespace))
		log.Info("Skipped Project not named after its namespace", "namespace", project.Namespace)
		return ctrl.Result{}, r.writeStatus(ctx, &project, status)
	}
	setCondition(&status.Conditions, project.Generation, ConditionNameMatchesNamespace, metav1.ConditionTrue,
		"NameMatches", "")
	r.Fence.setProjectCondition(&project, status)

	// First, before anything that a holder of the grant could make fail: taking it
	// back waits for nothing.
	settings, settingsRecheck, err := r.ensureUISettings(ctx, project.Namespace, &project)
	if err != nil {
		return ctrl.Result{}, err
	}
	reportSettings(&project, status, settings)
	if err := r.adoptChildren(ctx, &project); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureSessionAccess(ctx, &project); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureUIPodReader(ctx, &project); err != nil {
		return ctrl.Result{}, err
	}
	// It fails by itself: the project's fence and runners don't wait for it.
	starterRecheck, starterErr := r.ensureStarter(ctx, &project, status)
	if errors.Is(starterErr, errStaleProject) {
		log.V(1).Info("Project changed since it was read; reading it again")
		return ctrl.Result{RequeueAfter: staleProblemRetry}, nil
	}
	if err := r.ensureAgentNetwork(ctx, &project); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureTestEnvironmentNetwork(ctx, &project); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureGoCaches(ctx, &project); err != nil {
		return ctrl.Result{}, err
	}
	ci, err := r.ensureCIRunners(ctx, &project, status)
	if err != nil {
		return ctrl.Result{}, err
	}
	if ci.retry != nil {
		// What follows may fail on the same host: say it first.
		if err := r.writeStatus(ctx, &project, status); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := r.ensurePackagesActions(ctx, &project, ci.providers); err != nil {
		return ctrl.Result{}, err
	}
	recheck, err := r.shareSecrets(ctx, &project, status)
	if err != nil {
		return ctrl.Result{}, err
	}
	readRecheck, err := r.ensureJobsReadToken(ctx, &project, ci.providers)
	if err != nil {
		return ctrl.Result{}, err
	}
	recheck = soonestRecheck(soonestRecheck(soonestRecheck(recheck, readRecheck), settingsRecheck), nextDay)
	recheck = soonestRecheck(recheck, starterRecheck)
	if ci.recheck > 0 && (recheck == 0 || ci.recheck < recheck) {
		recheck = ci.recheck
	}
	r.rollUp(status)
	if err := r.writeStatus(ctx, &project, status); err != nil {
		return ctrl.Result{}, err
	}
	if err := errors.Join(ci.retry, starterErr); err != nil {
		// The queue's backoff retries the host's token, and the starter.
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: recheck}, nil
}

// adoptChildren sets the Project as owner of every kind it owns directly. These
// kinds have no parent field: the Project is found by namespace.
func (r *ProjectReconciler) adoptChildren(ctx context.Context, project *factoryv1beta1.Project) error {
	lists := []client.ObjectList{
		&factoryv1beta1.ProblemList{},
		&factoryv1beta1.GitProviderList{},
		&factoryv1beta1.FrameworkList{},
		&factoryv1beta1.StandardList{},
		&factoryv1beta1.ComputeList{},
		&factoryv1beta1.DeploymentList{},
		&factoryv1beta1.ConnectorList{},
		&factoryv1beta1.DomainList{},
		&factoryv1beta1.BundleList{},
		&factoryv1beta1.AgentList{},
	}
	labels := projectLabels(project.Namespace)
	for _, list := range lists {
		if err := r.List(ctx, list, client.InNamespace(project.Namespace)); err != nil {
			return err
		}
		items, err := metaItems(list)
		if err != nil {
			return err
		}
		for _, obj := range items {
			if err := adopt(ctx, r.Client, r.Scheme, project, obj, labels); err != nil {
				return fmt.Errorf("adopt %T %s: %w", obj, obj.GetName(), err)
			}
		}
	}
	return nil
}

// rollUp writes what the Project reports of the factory itself.
func (r *ProjectReconciler) rollUp(status *factoryv1beta1.ProjectStatus) {
	status.Factory = &factoryv1beta1.FactoryVersions{OperatorVersion: r.OperatorVersion, ChartVersion: r.ChartVersion}
}

func (r *ProjectReconciler) writeStatus(ctx context.Context, project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus) error {
	keepProjectDay(project, status)
	if equality.Semantic.DeepEqual(&project.Status, status) {
		return nil
	}
	orig := project.DeepCopy()
	project.Status = *status.DeepCopy()
	return r.Status().Patch(ctx, project, client.MergeFrom(orig))
}

// countActive counts Sessions in phase Active.
func countActive(sessions []factoryv1beta1.Session) int {
	n := 0
	for _, s := range sessions {
		if s.Status.Phase == factoryv1beta1.SessionActive {
			n++
		}
	}
	return n
}

// metaItems returns the items of a typed list as client.Objects.
func metaItems(list client.ObjectList) ([]client.Object, error) {
	objs, err := meta.ExtractList(list)
	if err != nil {
		return nil, err
	}
	out := make([]client.Object, 0, len(objs))
	for _, o := range objs {
		obj, ok := o.(client.Object)
		if !ok {
			return nil, fmt.Errorf("unexpected item type %T", o)
		}
		out = append(out, obj)
	}
	return out, nil
}

// SetupWithManager sets up the controller with the Manager. Anything in the
// namespace can change the adoption or the roll-up, so it all maps to the Project
// named after the namespace. Only what adoption reads passes: creations and
// deletions. A
// Namespace maps to the Project named after it when its shared-secrets label
// changes, or when it is made with it: the reconcile shares into an opted-in
// namespace that has no Project yet. The same goes for its made-in label, for the
// settings grant.
func (r *ProjectReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toProject := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
		return []reconcile.Request{requestFor(obj.GetNamespace(), obj.GetNamespace())}
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Project{}).
		WithOptions(controller.Options{MaxConcurrentReconciles: projectWorkers}).
		Owns(&corev1.ServiceAccount{}).
		Owns(&rbacv1.Role{}).
		Owns(&rbacv1.RoleBinding{}).
		Owns(&networkingv1.NetworkPolicy{}).
		Owns(&corev1.Pod{}).
		Watches(&factoryv1beta1.Problem{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.GitProvider{}, toProject, specChanged()).
		Watches(&factoryv1beta1.Framework{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Compute{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Deployment{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Connector{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Domain{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Bundle{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Standard{}, toProject, createOrDelete()).
		Watches(&factoryv1beta1.Agent{}, toProject, createOrDelete()).
		// A local TestEnvironment's ci block keeps a CI runner pool.
		Watches(&factoryv1beta1.TestEnvironment{}, toProject, specChanged()).
		Watches(&factoryv1beta1.Unit{}, toProject, unitPhaseChanges()).
		// What a Task's runs cost counts against its project's daily budget.
		Watches(&factoryv1beta1.Task{}, handler.EnqueueRequestsFromMapFunc(budgetedProjectOfTask(mgr.GetClient())),
			taskSpendChanges()).
		WatchesMetadata(&corev1.Namespace{}, handler.EnqueueRequestsFromMapFunc(
			func(_ context.Context, obj client.Object) []reconcile.Request {
				return []reconcile.Request{requestFor(obj.GetName(), obj.GetName())}
			}), builder.WithPredicates(predicate.Or(labelChanged(factoryv1beta1.LabelSharedSecrets),
			labelChanged(factoryv1beta1.LabelMadeIn), deletionStarted()))).
		WatchesRawSource(r.Fence.Source(func(ctx context.Context) []reconcile.Request {
			var projects factoryv1beta1.ProjectList
			if err := mgr.GetClient().List(ctx, &projects); err != nil {
				return nil
			}
			reqs := make([]reconcile.Request, 0, len(projects.Items))
			for _, p := range projects.Items {
				reqs = append(reqs, requestFor(p.Namespace, p.Name))
			}
			return reqs
		})).
		Named("project").
		Complete(r)
}
