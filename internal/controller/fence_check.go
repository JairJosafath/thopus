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
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/fenceprobe"
	"github.com/JairJosafath/thopus/internal/model"
)

// The check of the fence (docs/plans/done/fence-noticed.md, #778): the API server
// takes a NetworkPolicy whether or not the network plugin enforces it, so the
// operator looks. In its own namespace, on its own image, one pod listens and
// two dial it: the control, under no policy, and the fenced one, under the
// policy that fences the agents. model.JudgeFence reads what they found.

// LabelFenceCheck is on the check's pods and policies: the pod's part.
const LabelFenceCheck = "factory.thopus.io/fence-check"

// The parts of the check.
const (
	fenceListener = "listener"
	fenceControl  = "control"
	fenceFenced   = "fenced"
)

const (
	// fenceCheckTimeout bounds one check, an image pull included; its pods
	// end by themselves a little later, should the operator go.
	fenceCheckTimeout = 4 * time.Minute
	fencePodDeadline  = 5 * time.Minute
	// fenceTick is how often the checker looks whether a check is due.
	fenceTick = 15 * time.Second
	// fencePoll is how often a check reads its pods.
	fencePoll = 2 * time.Second
)

// eventFenceNotEnforced is the reason of a Task's Event when its agent runs in a
// cluster that ignores NetworkPolicies.
const eventFenceNotEnforced = "FenceNotEnforced"

// FenceChecker finds out whether the cluster enforces the agents'
// NetworkPolicy and remembers the answer: the Project reconciler writes it as
// each Project's FenceEnforced condition, and the Task reconciler reads it
// before it starts an agent. A nil one checks nothing and holds nothing.
type FenceChecker struct {
	// Client reads Projects and Nodes from the cache and makes the check's
	// pods; APIReader reads those pods live.
	Client    client.Client
	APIReader client.Reader
	// Namespace and PodName are the operator's own pod, whose image, pull
	// policy and pull Secrets the check's pods take.
	Namespace, PodName string
	// ClusterDNS and ClosedRanges are the agents' policy's (ProjectReconciler),
	// and Placement where agents run, so the check asks about those nodes.
	ClusterDNS   []networkingv1.NetworkPolicyPeer
	ClosedRanges []string
	Placement    SandboxPlacement
	// Off turns the check off (--fence-check=false).
	Off bool
	// Interval is how long an answer is good for (--fence-check-interval);
	// zero means model.DefaultFenceInterval.
	Interval time.Duration
	// HoldUnfenced starts no agent in the cluster until a check found the
	// policies enforced (--unfenced-agents=hold).
	HoldUnfenced bool
	// Poll is how often a check reads its pods; zero means 2 seconds.
	Poll time.Duration

	mu    sync.Mutex
	known bool // the last answer was read back, or a check ended
	check model.FenceCheck
	sinks []chan event.TypedGenericEvent[fenceChanged]
}

// fenceChanged is what the checker sends its reconcilers: look again.
type fenceChanged struct{}

var _ manager.LeaderElectionRunnable = (*FenceChecker)(nil)

// NeedLeaderElection is true: one operator checks, the one that reconciles.
func (f *FenceChecker) NeedLeaderElection() bool { return true }

// Start checks the fence whenever a check is due, until ctx ends.
func (f *FenceChecker) Start(ctx context.Context) error {
	ctx = logf.IntoContext(ctx, logf.FromContext(ctx).WithName("fence-check"))
	if err := f.recall(ctx); err != nil {
		return err
	}
	if f.Off {
		return nil
	}
	ticker := time.NewTicker(fenceTick)
	defer ticker.Stop()
	for {
		if err := f.checkIfDue(ctx); err != nil && ctx.Err() == nil {
			logf.FromContext(ctx).Error(err, "Failed to look whether the fence needs a check")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// recall reads the last answer back from the Projects' conditions, so a restart
// forgets no open fence and holds no agent on an enforced one. An open one
// among them wins.
func (f *FenceChecker) recall(ctx context.Context) error {
	var projects factoryv1beta1.ProjectList
	if err := f.Client.List(ctx, &projects); err != nil {
		return err
	}
	state := model.FenceUnknown
	for i := range projects.Items {
		cond := meta.FindStatusCondition(projects.Items[i].Status.Conditions, factoryv1beta1.ConditionFenceEnforced)
		switch {
		case cond == nil:
		case cond.Reason == model.ReasonFenceOpen:
			state = model.FenceOpen
		case cond.Reason == model.ReasonFenceEnforced && state == model.FenceUnknown:
			state = model.FenceEnforced
		}
	}
	f.set(model.FenceCheck{State: state})
	return nil
}

// checkIfDue checks the fence when model.FenceCheck says that it is time.
func (f *FenceChecker) checkIfDue(ctx context.Context) error {
	var nodes corev1.NodeList
	if err := f.Client.List(ctx, &nodes); err != nil {
		return err
	}
	// The nodes an agent may run on, and their kubelets' versions: a new node
	// or an upgraded one may come with another network plugin.
	var fit []string
	for i := range nodes.Items {
		if n := &nodes.Items[i]; f.Placement.fits(n) {
			fit = append(fit, n.Name+"@"+n.Status.NodeInfo.KubeletVersion)
		}
	}
	slices.Sort(fit)
	print := strings.Join(fit, " ")
	interval := f.Interval
	if interval <= 0 {
		interval = model.DefaultFenceInterval
	}
	f.mu.Lock()
	check := f.check
	f.mu.Unlock()
	if !check.Due(time.Now(), interval, print, len(fit) > 0) {
		return nil
	}
	state, why := f.probe(ctx)
	if ctx.Err() != nil {
		return nil // the operator stops: this check tells nothing
	}
	next := check.After(state, why, time.Now(), print)
	logf.FromContext(ctx).Info("Checked whether the cluster enforces NetworkPolicies", "answer", next.FenceReason(),
		"why", why)
	f.set(next)
	return nil
}

// set remembers check and, when what it says changed, has the reconcilers look
// again.
func (f *FenceChecker) set(check model.FenceCheck) {
	f.mu.Lock()
	defer f.mu.Unlock()
	changed := !f.known || f.message(f.check) != f.message(check)
	f.known, f.check = true, check
	if !changed {
		return
	}
	for _, ch := range f.sinks {
		select {
		case ch <- event.TypedGenericEvent[fenceChanged]{}:
		default: // one is waiting already, and its reconciles read this answer
		}
	}
}

// Source reconciles what requests lists each time the answer changes; on a nil
// checker, never. Call it before the manager starts.
func (f *FenceChecker) Source(requests func(context.Context) []reconcile.Request) source.Source {
	ch := make(chan event.TypedGenericEvent[fenceChanged], 1)
	if f != nil {
		f.mu.Lock()
		f.sinks = append(f.sinks, ch)
		f.mu.Unlock()
	}
	return source.Channel(ch, handler.TypedEnqueueRequestsFromMapFunc(
		func(ctx context.Context, _ fenceChanged) []reconcile.Request { return requests(ctx) }))
}

// reason is the condition's reason for check.
func (f *FenceChecker) reason(check model.FenceCheck) string {
	if f.Off {
		return model.ReasonFenceCheckOff
	}
	return check.FenceReason()
}

// message is the condition's message for check.
func (f *FenceChecker) message(check model.FenceCheck) string {
	return model.FenceMessage(f.reason(check), check.Why, f.HoldUnfenced)
}

// setProjectCondition writes the answer as the Project's FenceEnforced
// condition. Until the last answer is read back it leaves what is there.
func (f *FenceChecker) setProjectCondition(project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.known {
		return
	}
	reason, value := f.reason(f.check), metav1.ConditionUnknown
	switch reason {
	case model.ReasonFenceEnforced:
		value = metav1.ConditionTrue
	case model.ReasonFenceOpen:
		value = metav1.ConditionFalse
	}
	setCondition(&status.Conditions, project.Generation, factoryv1beta1.ConditionFenceEnforced, value, reason,
		f.message(f.check))
}

// hold is why no agent may start in the cluster now; empty when they may.
func (f *FenceChecker) hold() string {
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.HoldUnfenced || f.reason(f.check) == model.ReasonFenceEnforced {
		return ""
	}
	return f.message(f.check)
}

// open reports whether a check found that the cluster ignores the policies.
func (f *FenceChecker) open() bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.Off && f.check.State == model.FenceOpen
}

// probe asks the cluster once. FenceUnknown comes with why it couldn't tell.
func (f *FenceChecker) probe(ctx context.Context) (model.FenceState, string) {
	log := logf.FromContext(ctx)
	ctx, cancel := context.WithTimeout(ctx, fenceCheckTimeout)
	defer cancel()
	// What an earlier operator left goes first, and this check's own last.
	if err := f.sweep(ctx); err != nil {
		return model.FenceUnknown, "its earlier pods couldn't be deleted: " + reasonOf(err)
	}
	defer func() {
		// Also when the operator stops in the middle of a check.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := f.sweep(ctx); err != nil {
			log.Error(err, "Failed to delete the fence check's pods; the next check does")
		}
	}()
	control, fenced, err := f.dial(ctx)
	if err != nil {
		return model.FenceUnknown, reasonOf(err)
	}
	return model.JudgeFence(control, fenced)
}

// reasonOf is an error as a part of a condition's message.
func reasonOf(err error) string { return strings.TrimRight(err.Error(), ". \n") }

// dial makes the check's pods and returns what the control and the fenced pod
// found.
func (f *FenceChecker) dial(ctx context.Context) (control, fenced model.DialResult, err error) {
	if f.Namespace == "" || f.PodName == "" {
		return "", "", errors.New("the operator doesn't know its own pod (POD_NAMESPACE and POD_NAME)")
	}
	var self corev1.Pod
	if err := f.APIReader.Get(ctx, client.ObjectKey{Namespace: f.Namespace, Name: f.PodName}, &self); err != nil {
		return "", "", fmt.Errorf("the operator couldn't read its own pod: %w", err)
	}
	// The policy before its pod, as an agent's is.
	run := rand.String(5)
	policy := &networkingv1.NetworkPolicy{ObjectMeta: f.fenceMeta(run, fenceFenced),
		Spec: fencePolicySpec(map[string]string{LabelFenceCheck: fenceFenced}, fenceEgress(f.ClusterDNS, f.ClosedRanges, nil))}
	if err := f.create(ctx, &self, policy); err != nil {
		return "", "", err
	}

	listener := f.fencePod(&self, run, fenceListener, fenceprobe.Listen,
		"--addr="+net.JoinHostPort("", strconv.Itoa(fenceprobe.Port)))
	if err := f.create(ctx, &self, listener); err != nil {
		return "", "", err
	}
	if err := f.await(ctx, listener, "listening", func() bool {
		return listener.Status.Phase == corev1.PodRunning && listener.Status.PodIP != ""
	}); err != nil {
		return "", "", err
	}
	addr := "--addr=" + net.JoinHostPort(listener.Status.PodIP, strconv.Itoa(fenceprobe.Port))

	controlPod := f.fencePod(&self, run, fenceControl, fenceprobe.Dial, addr)
	if err := f.create(ctx, &self, controlPod); err != nil {
		return "", "", err
	}
	if err := f.await(ctx, controlPod, "unfenced", func() bool { return controlPod.Spec.NodeName != "" }); err != nil {
		return "", "", err
	}
	// On the control's node: from another one, a broken network between nodes
	// would look like a policy.
	fencedPod := f.fencePod(&self, run, fenceFenced, fenceprobe.Dial, addr)
	fencedPod.Spec.Affinity = onNode(controlPod.Spec.NodeName)
	if err := f.create(ctx, &self, fencedPod); err != nil {
		return "", "", err
	}
	if err := f.await(ctx, controlPod, "unfenced", func() bool { return ended(controlPod) }); err != nil {
		return "", "", err
	}
	if err := f.await(ctx, fencedPod, "fenced", func() bool { return ended(fencedPod) }); err != nil {
		return "", "", err
	}
	control, fenced = dialResult(controlPod), dialResult(fencedPod)
	if fenced == model.DialReached {
		return control, fenced, nil
	}
	// A refusal counts only while somebody listened.
	if err := f.APIReader.Get(ctx, client.ObjectKeyFromObject(listener), listener); err != nil {
		return "", "", fmt.Errorf("the listening pod couldn't be read: %w", err)
	}
	if listener.Status.Phase != corev1.PodRunning || !listener.DeletionTimestamp.IsZero() {
		return "", "", errors.New("the listening pod ended before the check did")
	}
	return control, fenced, nil
}

// fenceMeta names a part of a check. The run and the part both stand before the
// last hyphen: the Amazon VPC CNI's network policy agent leaves out what comes
// after it and gives the pods of one node that are then alike each other's
// policies, so the control would be fenced too (#914).
func (f *FenceChecker) fenceMeta(run, part string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Namespace: f.Namespace, Name: "thopus-fence-" + run + "-" + part + "-check",
		Labels: map[string]string{LabelFenceCheck: part}}
}

// fencePod is a pod of the check: the operator's image, placed as agents are,
// with no rights in the cluster or on its node.
func (f *FenceChecker) fencePod(self *corev1.Pod, run, part, command string, args ...string) *corev1.Pod {
	own := self.Spec.Containers[0]
	for _, c := range self.Spec.Containers {
		if c.Name == "manager" {
			own = c
		}
	}
	pod := &corev1.Pod{ObjectMeta: f.fenceMeta(run, part), Spec: corev1.PodSpec{
		RestartPolicy:                 corev1.RestartPolicyNever,
		ActiveDeadlineSeconds:         new(int64(fencePodDeadline / time.Second)),
		TerminationGracePeriodSeconds: new(int64(1)),
		AutomountServiceAccountToken:  new(false),
		EnableServiceLinks:            new(false),
		ImagePullSecrets:              self.Spec.ImagePullSecrets,
		SecurityContext: &corev1.PodSecurityContext{
			RunAsNonRoot:   new(true),
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		Containers: []corev1.Container{{
			Name:            fenceprobe.Command,
			Image:           own.Image,
			ImagePullPolicy: own.ImagePullPolicy,
			Command:         []string{"/manager"},
			// The word is the check's own, so no other listener passes for its.
			Args: append([]string{fenceprobe.Command, command, "--word=thopus-" + run}, args...),
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"),
					corev1.ResourceMemory: resource.MustParse("32Mi")},
				Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"),
					corev1.ResourceMemory: resource.MustParse("64Mi")},
			},
			SecurityContext: &corev1.SecurityContext{
				AllowPrivilegeEscalation: new(false),
				ReadOnlyRootFilesystem:   new(true),
				Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
			},
		}},
	}}
	f.Placement.apply(&pod.Spec)
	return pod
}

// onNode places a pod on one node through the scheduler, which still finds it
// room there.
func onNode(name string) *corev1.Affinity {
	return &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
			NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchFields: []corev1.NodeSelectorRequirement{{
				Key: metav1.ObjectNameField, Operator: corev1.NodeSelectorOpIn, Values: []string{name}}}}}}}}
}

// create makes a part of the check, which goes with the operator's own pod.
func (f *FenceChecker) create(ctx context.Context, self *corev1.Pod, obj client.Object) error {
	if err := controllerutil.SetOwnerReference(self, obj, f.Client.Scheme()); err != nil {
		return err
	}
	if err := f.Client.Create(ctx, obj); err != nil {
		return fmt.Errorf("the operator couldn't make %s: %w", obj.GetName(), err)
	}
	return nil
}

// await reads pod until done says so. A pod that ends before, or never gets
// there, is an error that says what held it.
func (f *FenceChecker) await(ctx context.Context, pod *corev1.Pod, what string, done func() bool) error {
	poll := f.Poll
	if poll <= 0 {
		poll = fencePoll
	}
	var gone error
	err := wait.PollUntilContextCancel(ctx, poll, true, func(ctx context.Context) (bool, error) {
		var now corev1.Pod
		if err := f.APIReader.Get(ctx, client.ObjectKeyFromObject(pod), &now); err != nil {
			if client.IgnoreNotFound(err) == nil {
				gone = fmt.Errorf("somebody deleted its %s pod", what)
				return false, gone
			}
			return false, nil // the API server is away for a moment
		}
		*pod = now
		if done() {
			return true, nil
		}
		if pod.Status.Phase == corev1.PodFailed || pod.Status.Phase == corev1.PodSucceeded {
			gone = fmt.Errorf("its %s pod ended: %s", what, podHeldBy(pod))
			return false, gone
		}
		return false, nil
	})
	if gone != nil {
		return gone
	}
	if err != nil {
		return fmt.Errorf("its %s pod didn't get there in time: %s", what, podHeldBy(pod))
	}
	return nil
}

// ended reports whether the probe in pod did, whatever a sidecar still does.
func ended(pod *corev1.Pod) bool {
	return probeState(pod).Terminated != nil || pod.Status.Phase == corev1.PodSucceeded ||
		pod.Status.Phase == corev1.PodFailed
}

func probeState(pod *corev1.Pod) corev1.ContainerState {
	for _, c := range pod.Status.ContainerStatuses {
		if c.Name == fenceprobe.Command {
			return c.State
		}
	}
	return corev1.ContainerState{}
}

// dialResult is what an ended dialing pod found, "" when it ended without
// saying.
func dialResult(pod *corev1.Pod) model.DialResult {
	if t := probeState(pod).Terminated; t != nil && t.ExitCode == 0 {
		return model.DialResult(strings.TrimSpace(t.Message))
	}
	return ""
}

// podHeldBy is why a pod is where it is, as short as Kubernetes says it.
func podHeldBy(pod *corev1.Pod) string {
	state := probeState(pod)
	switch {
	case state.Waiting != nil && state.Waiting.Reason != "":
		return state.Waiting.Reason
	case pod.Status.Reason != "":
		return pod.Status.Reason // Evicted, DeadlineExceeded
	case state.Terminated != nil && state.Terminated.Reason != "":
		return state.Terminated.Reason
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
			return strings.TrimSpace(c.Reason + ": " + c.Message)
		}
	}
	if pod.Status.Phase == "" {
		return string(corev1.PodPending)
	}
	return string(pod.Status.Phase)
}

// sweep deletes the pods and policies of any check.
func (f *FenceChecker) sweep(ctx context.Context) error {
	if f.Namespace == "" {
		return nil
	}
	for _, list := range []client.ObjectList{&corev1.PodList{}, &networkingv1.NetworkPolicyList{}} {
		if err := f.APIReader.List(ctx, list, client.InNamespace(f.Namespace),
			client.HasLabels{LabelFenceCheck}); err != nil {
			return err
		}
		items, err := metaItems(list)
		if err != nil {
			return err
		}
		for _, obj := range items {
			if err := client.IgnoreNotFound(f.Client.Delete(ctx, obj)); err != nil {
				return err
			}
		}
	}
	return nil
}

// noteFence records on the Task that its agent runs, or is about to, in a
// cluster that ignores NetworkPolicies: its Fenced condition, which stays as a
// record, and an Event. A run outside the cluster has no fence to miss.
func (t *taskTurn) noteFence(step model.TaskStep) {
	if !t.r.Fence.open() {
		return
	}
	run := t.facts.Run
	runs := run.Started && !run.Done && !run.Suspended
	outside := t.outside != nil && t.facts.Phase == model.TaskImplementing
	switch {
	case offers(t.step.Action):
		runs = step.Action == t.step.Action && t.status.Sandbox != ""
		outside = t.outside != nil && outsideRole(startRole(t.step.Action))
	case t.step.Action == model.ActionResumeRun:
		runs = step.Action == t.step.Action && t.workers.resumed != ""
	}
	if !runs || outside ||
		meta.IsStatusConditionFalse(t.status.Conditions, factoryv1beta1.ConditionFenced) {
		return
	}
	const message = "An agent of this Task ran in a cluster that ignores NetworkPolicies, so it could reach the " +
		"cluster's own services; the Project's FenceEnforced condition says what to do"
	setCondition(&t.status.Conditions, t.task.Generation, factoryv1beta1.ConditionFenced, metav1.ConditionFalse,
		model.ReasonFenceNotEnforced, message)
	if t.r.Recorder != nil {
		t.r.Recorder.Eventf(t.task, nil, corev1.EventTypeWarning, eventFenceNotEnforced, "Check", "%s", message)
	}
}
