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
	"slices"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// UnitReconciler makes a Unit a child of its Problem, checks its
// catalog choices, scaffolds its repository once and counts its active Sessions.
type UnitReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// GitEvents is the receiver of the Git host's deliveries; nil when it is
	// off, and the reconciler polls alone.
	GitEvents *GitEventsReceiver
	// APIReader reads Secrets without caching them, and the Unit itself while
	// the cache is behind (newest).
	APIReader client.Reader
	// Git reaches the Git hosts.
	Git GitClient
	// ScaffoldOptions configure the parts of a scaffold the operator owns.
	ScaffoldOptions scaffold.Options
	// CIImages are the toolchain images a scaffolded GitHub check falls back
	// to without its Actions variable (--ci-image-go, --ci-image-base: the
	// chart's ciImages, #284); one left empty is model.DefaultCIImages'.
	CIImages model.CIImages
	// ScaffoldTimeout bounds the Git calls of one scaffold attempt; zero means two minutes.
	ScaffoldTimeout time.Duration
	// ScaffoldSettle is how long a new Unit waits after its creation
	// before it is scaffolded, so a model applied in one go has its
	// Problem, Connectors and Domains there (#43); nil or zero waits not at all.
	ScaffoldSettle func() time.Duration
	// ChecksRecheck is how often a Ready Unit reads its checks; zero means a minute.
	ChecksRecheck time.Duration
	// SecretRecheck is how often a Unit waiting for its credentials Secret
	// looks again; zero means 15 seconds.
	SecretRecheck time.Duration
	// Recorder emits the Unit's Events about its Standard's files and
	// its deploys; nil emits none.
	Recorder events.EventRecorder
	// Deployers ship the Unit's releases to its spec.deploy, by
	// DeployTarget member.
	Deployers ports.Deployers
	// DeployMembers returns a DeployTarget member's row; nil means the
	// model's table. Tests give members needs no real member has yet.
	DeployMembers func(name string) (model.DeployMember, error)
	// DeployPoll is how often a Unit with a deploy in flight reads its
	// targets again; zero means 15 seconds.
	DeployPoll time.Duration

	// deploySaid remembers each deploy's last Event, by Unit UID and
	// target.
	deploySaid sync.Map
	// deploySources is, by Unit UID and target, the last release's
	// source read from the Git host (sourceRead) and checked against the
	// target's own Secret, so each poll of the deploy doesn't download the
	// archive again.
	deploySources sync.Map
	// imageSaid remembers each Unit's last image Event, by UID: its
	// release's tag and state.
	imageSaid sync.Map
	// imagePushed remembers each Unit's last image push, by UID, until
	// a reconcile writes it: the push runs in a goroutine of its own and
	// hands its result over here, and the cache can lag that status write by
	// a reconcile, which must not push again (#1573: liveUnit can't
	// replace it, as the result has to reach the reconcile somewhere).
	imagePushed sync.Map
	// imagePushing holds each Unit's image push in flight, an
	// *imagePush by UID, and imagePushEnded wakes the Unit when one ends.
	imagePushing   sync.Map
	imagePushEnded chan event.GenericEvent
	// OutsideAccessTimeout is how long a deleted Unit tries to take
	// away the access it gave its agents and an outside account on a Git
	// host that fails it, before it leaves the access and goes; zero means
	// ten minutes, as a Problem waits for its bot (#308).
	OutsideAccessTimeout time.Duration
	// uids remembers each Unit's UID by NamespacedName, so a reconcile
	// that finds the Unit gone (it carries a finalizer only once its agents
	// have access or while an outside account is listed, so the Get may be
	// NotFound with no object) still knows whose entries to forget (#1629).
	uids sync.Map
	// agentsHeld has the UID of each Unit holdAgentsFromBefore looked at.
	agentsHeld sync.Map
	// newest tells a cache that is behind the reconciler's own last write of a
	// Unit, whose status it is compared with (#969).
	newest newestSeen
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=units,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units/finalizers,verbs=update

// +kubebuilder:rbac:groups=factory.thopus.io,resources=gitproviders;frameworks;standards;computes;deployments;connectors;bundles;domains,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=sessions,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=crews;deploytargets;projects;agents,verbs=get;list;watch
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get

// unitWorkers is how many Units reconcile at once, so one
// Unit's long upload to a deploy target holds no other's scaffold,
// checks or deploys (#1446); one Unit never runs twice at once. The
// reconciler's own state is sync.Maps keyed by the Unit's UID.
const unitWorkers = 4

// defaultSecretRecheck is how often a Unit waiting for its credentials
// Secret looks again, unless SecretRecheck says.
const defaultSecretRecheck = 15 * time.Second

func (r *UnitReconciler) secretRecheck() time.Duration {
	if r.SecretRecheck > 0 {
		return r.SecretRecheck
	}
	return defaultSecretRecheck
}

// forget drops what the per-UID maps remember of a Unit that is being
// deleted (#1571), and stops its image push: deploySaid's keys are the UID
// and a target, the others the UID alone.
func (r *UnitReconciler) forget(uid types.UID) {
	if push, ok := r.imagePushing.LoadAndDelete(uid); ok {
		push.(*imagePush).cancel()
	}
	r.imageSaid.Delete(uid)
	r.imagePushed.Delete(uid)
	r.agentsHeld.Delete(uid)
	prefix := string(uid) + "/"
	for _, m := range []*sync.Map{&r.deploySaid, &r.deploySources} {
		m.Range(func(key, _ any) bool {
			if k, ok := key.(string); ok && strings.HasPrefix(k, prefix) {
				m.Delete(key)
			}
			return true
		})
	}
}

// remember keeps the UID of the Unit by its name. A Unit deleted
// and made again under its name between two reconciles has a new UID, and
// the old one's entries go.
func (r *UnitReconciler) remember(name types.NamespacedName, uid types.UID) {
	if old, loaded := r.uids.Swap(name, uid); loaded && old.(types.UID) != uid {
		r.forget(old.(types.UID))
	}
}

// forgetName forgets the Unit last seen under name, whose Get is
// NotFound: it carries a finalizer only once its agents have access or while
// an outside account is listed, so no reconcile may have seen it being deleted
// (#1629).
func (r *UnitReconciler) forgetName(name types.NamespacedName) {
	if uid, ok := r.uids.LoadAndDelete(name); ok {
		r.forget(uid.(types.UID))
	}
}

// Reconcile adopts the Unit, resolves its references, checks its catalog
// choices and scaffolds its repository once.
func (r *UnitReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var unit factoryv1beta1.Unit
	if err := getNewest(ctx, &r.newest, r.Client, r.APIReader, req.NamespacedName, &unit); err != nil {
		if apierrors.IsNotFound(err) {
			r.forgetName(req.NamespacedName)
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	defer r.newest.saw(&unit)
	if !unit.DeletionTimestamp.IsZero() {
		r.uids.Delete(req.NamespacedName)
		r.forget(unit.UID)
		// Its finalizers hold it while its agents, or an outside account it
		// lists (#308), have access on the Git host.
		return r.release(ctx, &unit)
	}
	r.remember(req.NamespacedName, unit.UID)
	if err := r.holdAgentsFromBefore(ctx, &unit); err != nil {
		return ctrl.Result{}, err
	}
	// The waits for the host's checks stretch while its deliveries arrive (#1222).
	ctx = withHostEvents(ctx, r.Client, unit.Namespace, unit.Spec.GitProviderRef.Name)

	active, err := r.countSessions(ctx, &unit)
	if err != nil {
		return ctrl.Result{}, err
	}
	// observe starts the status this reconcile writes from the Unit as it
	// is now: after adopt, which reads it back newer than the cache (#1573).
	observe := func() *factoryv1beta1.UnitStatus {
		status := unit.Status.DeepCopy()
		status.ActiveSessions = int32(active)
		return status
	}

	var problem factoryv1beta1.Problem
	key := types.NamespacedName{Namespace: unit.Namespace, Name: unit.Spec.ProblemRef.Name}
	if unit.Status.Phase == factoryv1beta1.UnitReady {
		err = r.Get(ctx, key, &problem)
	} else {
		// A scaffold is never redone, so it reads the Problem's Domains
		// from the API server: a round writes them just before it makes
		// its Units, and the cache may not show them yet.
		err = r.APIReader.Get(ctx, key, &problem)
	}
	switch {
	case apierrors.IsNotFound(err):
		status := observe()
		// A scaffolded Unit stays Ready: its repository is still there, and
		// losing Ready would scaffold it again.
		if status.Phase != factoryv1beta1.UnitReady {
			status.Phase = factoryv1beta1.UnitPending
		}
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionReferencesResolved,
			metav1.ConditionFalse, factoryv1beta1.ReasonNotFound,
			notFoundMessage([]string{"Problem " + unit.Spec.ProblemRef.Name}))
		return ctrl.Result{}, r.writeStatus(ctx, &unit, status)
	case err != nil:
		return ctrl.Result{}, err
	}
	labels := projectLabels(unit.Namespace)
	labels[factoryv1beta1.LabelProblem] = problem.Name
	if err := adopt(ctx, r.Client, r.Scheme, &problem, &unit, labels); err != nil {
		return ctrl.Result{}, err
	}
	status := observe()

	if status.Phase == factoryv1beta1.UnitReady && status.ScaffoldedPlace == nil {
		// Made before the operator recorded the place: a move is seen from now on.
		status.ScaffoldedPlace = &factoryv1beta1.UnitPlace{Repository: madeIn(&unit), Path: unit.Path()}
	}
	// Scaffolding happens once per place: a move a Problem's round asked
	// for scaffolds the new place, as any new Unit's (docs/plans/done/reshape.md).
	if status.Phase == factoryv1beta1.UnitReady && movedSince(&unit, status) {
		status.Phase = factoryv1beta1.UnitScaffolding
		r.condition(&unit, status, factoryv1beta1.ConditionScaffolded, metav1.ConditionFalse,
			factoryv1beta1.ReasonMoving, fmt.Sprintf("Moved to %s by round %d of Problem %s; scaffolding the new place",
				unit.PlaceString(), reshapeRound(&unit), unit.Spec.ProblemRef.Name))
		log.Info("Scaffolding a moved Unit's new place", "place", unit.PlaceString())
		return ctrl.Result{RequeueAfter: time.Second}, r.writeStatus(ctx, &unit, status)
	}
	// Scaffolding happens once. After that the factory only reports.
	if status.Phase == factoryv1beta1.UnitReady {
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionReferencesResolved,
			metav1.ConditionTrue, factoryv1beta1.ReasonResolved, "")
		result := r.refreshChecks(ctx, &unit, status)
		live := r.liveUnit(ctx, &unit)
		answered := false
		if unit.Choices().Standard != "" {
			answered = r.updateStandard(ctx, &unit, status, live)
		} else {
			// #97: the pull request of a Standard the Unit names no more is
			// closed, and StandardUpdated goes with it.
			result = sooner(result, r.dropStandardAdoption(ctx, &unit, status, live))
		}
		r.reportBundleCurrent(ctx, &unit, status)
		reportDomainsApplied(&unit, status, &problem)
		reportConnectorsApplied(&unit, status)
		r.reportTestEnvironments(ctx, &unit, status)
		result = sooner(result, ctrl.Result{RequeueAfter: r.reportImageRunner(ctx, &unit, status)})
		result = sooner(result, ctrl.Result{RequeueAfter: r.reportImageBuildable(ctx, &unit, status)})
		functions, failed, err := r.connectAWSFunctions(ctx, &unit, status, live)
		if err != nil {
			return result, err
		}
		// A failed Crew list leaves status.image and status.deploys as they
		// were: the pass would act on a newest release it couldn't read (#1570, #1576).
		if poll := r.keepNewestRelease(ctx, &unit, status); poll > 0 {
			result = sooner(result, ctrl.Result{RequeueAfter: poll})
		} else {
			result = sooner(result, ctrl.Result{RequeueAfter: r.publishImage(ctx, &unit, status)})
			result = sooner(result, ctrl.Result{RequeueAfter: r.deploy(ctx, &unit, status, functions)})
		}
		result = r.recheckOperations(ctx, status, failed, result)
		// After the updates' steps, so it reads what the repository runs now.
		r.reportChecksApplied(ctx, &unit, status)
		// The accounts of the external Agents its Crews name get write access
		// to the repository, and lose it once none leads to them (#308).
		outside, err := r.outsideAccess(ctx, &unit, status)
		if err != nil {
			return result, err
		}
		result = sooner(result, outside)
		if err := r.writeStatus(ctx, &unit, status); err != nil || !answered {
			return result, err
		}
		return result, r.removeAnswers(ctx, &unit)
	}
	again := r.settleAddress(ctx, &unit, status, &problem)
	result, err := r.makeUnit(ctx, &unit, status, &problem)
	return soonerRequeue(result, again), err
}

// makeUnit resolves the references of a Unit that is not Ready, checks its
// catalog choices and scaffolds or adopts its repository.
func (r *UnitReconciler) makeUnit(ctx context.Context, unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus,
	problem *factoryv1beta1.Problem) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	r.reportChecksApplied(ctx, unit, status)
	reportConnectorsApplied(unit, status)

	res, missing, err := r.resolve(ctx, unit, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	// Until the scaffold the expansion follows the Bundle; the scaffold keeps
	// the last one, and from then on the Unit reads it.
	status.Bundle = res.Bundle
	if len(missing) > 0 {
		status.Phase = factoryv1beta1.UnitPending
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionReferencesResolved,
			metav1.ConditionFalse, factoryv1beta1.ReasonNotFound, notFoundMessage(missing))
		// Secrets aren't watched (they're read uncached), so look again for one.
		var result ctrl.Result
		if slices.ContainsFunc(missing, func(m string) bool { return strings.HasPrefix(m, "Secret ") }) {
			result.RequeueAfter = r.secretRecheck()
		}
		return result, r.writeStatus(ctx, unit, status)
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionReferencesResolved,
		metav1.ConditionTrue, factoryv1beta1.ReasonResolved, "")

	if err := modelfacts.Check(unit, res); err != nil {
		reason := factoryv1beta1.ReasonUnsupportedType
		if _, ok := errors.AsType[*model.FitError](err); ok {
			reason = factoryv1beta1.ReasonUnsupportedFramework
		}
		if _, ok := errors.AsType[*model.SelfDeployError](err); ok {
			reason = factoryv1beta1.ReasonDeploysItself
		}
		if _, ok := errors.AsType[*model.WiringError](err); ok {
			reason = factoryv1beta1.ReasonNotWired
		}
		status.Phase = factoryv1beta1.UnitFailed
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionChoicesValid,
			metav1.ConditionFalse, reason, err.Error())
		log.Info("Rejected catalog choices", "reason", err.Error())
		return ctrl.Result{}, r.writeStatus(ctx, unit, status)
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionChoicesValid,
		metav1.ConditionTrue, factoryv1beta1.ReasonValid, "")

	// #43: what is applied with the Unit may come after it,
	// and the scaffold reads its Connectors from them once. Resolving again
	// after the window counts every one created by then.
	if left := r.settleLeft(unit); left > 0 {
		status.Phase = factoryv1beta1.UnitPending
		r.condition(unit, status, factoryv1beta1.ConditionScaffolded, metav1.ConditionFalse, factoryv1beta1.ReasonSettling,
			fmt.Sprintf("Waiting %s after the Unit's creation for what is applied with it",
				left.Round(time.Second)))
		return ctrl.Result{RequeueAfter: left}, r.writeStatus(ctx, unit, status)
	}
	if askedToAdopt(unit, problem) {
		return r.adoptAsked(ctx, unit, res, status)
	}
	return r.scaffold(ctx, unit, res, status)
}

// settleLeft is how much longer the Unit waits before its scaffold.
func (r *UnitReconciler) settleLeft(unit *factoryv1beta1.Unit) time.Duration {
	if r.ScaffoldSettle == nil {
		return 0
	}
	return model.SettleLeft(unit.CreationTimestamp.Time, time.Now(), r.ScaffoldSettle())
}

func (r *UnitReconciler) countSessions(ctx context.Context, unit *factoryv1beta1.Unit) (int, error) {
	var sessions factoryv1beta1.SessionList
	if err := r.List(ctx, &sessions, client.InNamespace(unit.Namespace),
		client.MatchingFields{indexUnit: unit.Name}); err != nil {
		return 0, err
	}
	return countActive(sessions.Items), nil
}

// keepContext gives status the context unit has. The Problem writes it
// (recordContexts), and may between two writes of one reconcile: the answer to
// the first puts it into unit, and status, made before, would take it back (#1014).
func keepContext(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus) {
	status.Context = unit.Status.Context.DeepCopy()
}

// writeStatus patches unit's status to status when it differs from unit's,
// which Reconcile read no older than its own last write (getNewest).
func (r *UnitReconciler) writeStatus(ctx context.Context, unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus) error {
	status.ObservedGeneration = unit.Generation
	keepContext(unit, status)
	if equality.Semantic.DeepEqual(&unit.Status, status) {
		return nil
	}
	orig := unit.DeepCopy()
	unit.Status = *status
	return r.Status().Patch(ctx, unit, client.MergeFrom(orig))
}

// removeAnswers removes the person's answer to the Standard files behind once
// the status records what it did, unless someone changed the Unit since.
func (r *UnitReconciler) removeAnswers(ctx context.Context, unit *factoryv1beta1.Unit) error {
	orig := unit.DeepCopy()
	delete(unit.Annotations, factoryv1beta1.AnnotationStandardTake)
	delete(unit.Annotations, factoryv1beta1.AnnotationStandardKeep)
	return r.Patch(ctx, unit, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{}))
}

// SetupWithManager sets up the controller with the Manager.
func (r *UnitReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toUnit := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
		session, ok := obj.(*factoryv1beta1.Session)
		if !ok {
			return nil
		}
		return []reconcile.Request{requestFor(session.Namespace, session.Spec.UnitRef.Name)}
	})
	problemUnits := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		var units factoryv1beta1.UnitList
		if err := mgr.GetClient().List(ctx, &units, client.InNamespace(obj.GetNamespace()),
			client.MatchingFields{indexProblem: obj.GetName()}); err != nil {
			return nil
		}
		reqs := make([]reconcile.Request, 0, len(units.Items))
		for _, c := range units.Items {
			reqs = append(reqs, requestFor(c.Namespace, c.Name))
		}
		return reqs
	})
	// A catalog entry or GitProvider appearing or changing its spec can
	// unblock any Unit in the namespace that isn't scaffolded yet.
	waitingUnits := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		var units factoryv1beta1.UnitList
		if err := mgr.GetClient().List(ctx, &units, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		var reqs []reconcile.Request
		for _, c := range units.Items {
			if c.Status.Phase != factoryv1beta1.UnitReady {
				reqs = append(reqs, requestFor(c.Namespace, c.Name))
			}
		}
		return reqs
	})
	// A Standard changing its spec also moves the Ready Units on it to its
	// new ref.
	standardUnits := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		var units factoryv1beta1.UnitList
		if err := mgr.GetClient().List(ctx, &units, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		var reqs []reconcile.Request
		for _, c := range units.Items {
			if c.Status.Phase != factoryv1beta1.UnitReady ||
				c.Choices().Standard == obj.GetName() {
				reqs = append(reqs, requestFor(c.Namespace, c.Name))
			}
		}
		return reqs
	})
	// A Bundle changing, or going, is reported on the Ready Units naming
	// it, never applied (#1621).
	bundleUnits := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		var units factoryv1beta1.UnitList
		if err := mgr.GetClient().List(ctx, &units, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		var reqs []reconcile.Request
		for _, c := range units.Items {
			if c.Status.Phase != factoryv1beta1.UnitReady ||
				(c.Spec.BundleRef != nil && c.Spec.BundleRef.Name == obj.GetName()) {
				reqs = append(reqs, requestFor(c.Namespace, c.Name))
			}
		}
		return reqs
	})
	// A Crew's release whose runs succeeded ships, and a DeployTarget turning
	// ready lets its Units ship there.
	crewUnit := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
		crew, ok := obj.(*factoryv1beta1.Crew)
		if !ok {
			return nil
		}
		return []reconcile.Request{requestFor(crew.Namespace, crew.Spec.UnitRef.Name)}
	})
	targetUnits := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		var units factoryv1beta1.UnitList
		if err := mgr.GetClient().List(ctx, &units, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		var reqs []reconcile.Request
		for _, c := range units.Items {
			if slices.ContainsFunc(c.Spec.Deploy, func(d factoryv1beta1.UnitDeploy) bool {
				return d.Target == obj.GetName()
			}) {
				// A target's tokenIssuer, tier or region is also read by the
				// Units on the other side of its Units' calls (#817).
				reqs = append(append(reqs, requestFor(c.Namespace, c.Name)), callNeighbours(&c, units.Items)...)
			}
		}
		return reqs
	})
	r.imagePushEnded = make(chan event.GenericEvent, unitWorkers)
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Unit{}, specOrAsked()).
		WithOptions(controller.Options{MaxConcurrentReconciles: unitWorkers}).
		WatchesRawSource(source.Channel(r.imagePushEnded, &handler.EnqueueRequestForObject{})).
		// A function on AWS and its callers in a cluster read each other (#817).
		Watches(&factoryv1beta1.Unit{}, callNeighbourUnits(mgr.GetClient()), callsChanged()).
		Watches(&factoryv1beta1.Crew{}, crewUnit, lastReleaseChanges()).
		// An external Agent made, deleted or naming another account changes
		// whose access the Units of its namespace give (#308).
		Watches(&factoryv1beta1.Agent{}, handler.EnqueueRequestsFromMapFunc(namespaceUnits(mgr.GetClient())),
			agentCreateDeleteOrExternal()).
		Watches(&factoryv1beta1.DeployTarget{}, targetUnits, deployTargetReadyChanges()).
		Watches(&factoryv1beta1.Session{}, toUnit, sessionPhaseChanges()).
		// Its Problem's Domains are read at the scaffold and reported after.
		Watches(&factoryv1beta1.Problem{}, problemUnits, problemDomainsChanged()).
		Watches(&factoryv1beta1.GitProvider{}, waitingUnits, specChanged()).
		Watches(&factoryv1beta1.Framework{}, waitingUnits, specChanged()).
		Watches(&factoryv1beta1.Standard{}, standardUnits, specChanged()).
		Watches(&factoryv1beta1.Compute{}, waitingUnits, specChanged()).
		Watches(&factoryv1beta1.Deployment{}, waitingUnits, specChanged()).
		Watches(&factoryv1beta1.Connector{}, waitingUnits, specChanged()).
		Watches(&factoryv1beta1.Domain{}, waitingUnits, specChanged()).
		Watches(&factoryv1beta1.Bundle{}, bundleUnits, specChanged()).
		Watches(&factoryv1beta1.TestEnvironment{}, handler.EnqueueRequestsFromMapFunc(namespaceUnits(mgr.GetClient())),
			createOrDelete()).
		// A delivery of the Git host reconciles the Unit whose repository a delivery names at once
		// (docs/plans/done/git-events.md, decision 7).
		WatchesRawSource(r.GitEvents.Source(gitEventUnitRequest(mgr.GetClient()))).
		Named("unit").
		Complete(r)
}
