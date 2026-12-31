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
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

func problemScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := factoryv1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

// missingAgentSecret says where to give a shared-token Agent's Secret. With
// the model proxy (#1136) the source in the operator's namespace is enough
// and the project namespace needs only the label; without it nothing is
// shared, as nothing copies the token (#1137), and no message promises a copy
// (#922).
func TestMissingAgentSecretSaysWhereTheTokenGoes(t *testing.T) {
	t.Parallel()
	const (
		ns     = "shop"
		source = "thopus-system"
		secret = "claude-credentials"
		proxy  = "http://c4-model-proxy.thopus-system.svc:8080"
	)
	tests := []struct {
		name          string
		proxied       bool
		shared        bool
		labeled       bool
		sourcePresent bool
		want          string // "" wants nil
	}{
		{
			name: "a Secret the operator doesn't share is made in the project namespace",
			want: "Secret claude-credentials of Agent coder is missing: make it in namespace shop with the " +
				"Agents' token, so the Problem's planner can start",
		},
		{
			name: "a Secret the operator doesn't share, with the proxy set", proxied: true,
			want: "Secret claude-credentials of Agent coder is missing: make it in namespace shop with the " +
				"Agents' token, so the Problem's planner can start",
		},
		{
			name: "no label with the proxy: label the namespace", shared: true, proxied: true,
			want: "Agent coder is on the factory's shared Secret claude-credentials: label namespace shop " +
				"factory.thopus.io/shared-secrets=true, so its agents reach the factory's model proxy",
		},
		{
			name: "label and no source with the proxy: make the Secret the proxy uses", shared: true, labeled: true,
			proxied: true,
			want: "Secret claude-credentials of Agent coder is missing: make it in namespace thopus-system " +
				"with the Agents' token, which the factory's model proxy uses for every project",
		},
		{
			name: "no proxy, label and source: no copy is on its way (#922)", shared: true, labeled: true, sourcePresent: true,
			want: "Secret claude-credentials of Agent coder is missing: make it in namespace shop with the " +
				"Agents' token, so the Problem's planner can start",
		},
		{
			name: "label and source with the proxy: nothing is missing", shared: true, labeled: true,
			sourcePresent: true, proxied: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}
			if tt.labeled {
				namespace.Labels = map[string]string{factoryv1beta1.LabelSharedSecrets: sharedSecretsOptIn}
			}
			objs := []client.Object{namespace}
			if tt.sourcePresent {
				objs = append(objs, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: source, Name: secret}})
			}
			r := &ProblemReconciler{
				APIReader: fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(objs...).Build(),
			}
			if tt.shared {
				r.SharedSecrets = []string{secret}
				r.SourceNamespace = source
			}
			if tt.proxied {
				r.ModelProxyURL = proxy
			}
			err := r.missingAgentSecret(context.Background(), ns, secret, "coder", "planner")
			if tt.want == "" {
				if err != nil {
					t.Fatalf("missingAgentSecret = %v, want nil", err)
				}
				return
			}
			var needs errNeedsInput
			if !errors.As(err, &needs) {
				t.Fatalf("missingAgentSecret = %v, want errNeedsInput", err)
			}
			if needs.Error() != tt.want {
				t.Errorf("missingAgentSecret said\n  %s\nwant\n  %s", needs.Error(), tt.want)
			}
		})
	}
}

// A reconcile on a stale copy of the Problem must not start a round, nor write
// the stale status over the newer one.
func TestStartRoundOnAStaleProblemWritesNothing(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"),
		Spec: factoryv1beta1.ProblemSpec{Idea: "A linter.", Agents: factoryv1beta1.ProblemAgents{
			Planner: factoryv1beta1.LocalRef{Name: "planner"}}}}
	statusWrites := 0
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Problem{}).
		WithObjects(problem,
			&factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "planner")},
			&factoryv1beta1.Framework{ObjectMeta: objectMeta("apps", "python-fastapi")}).
		WithInterceptorFuncs(interceptor.Funcs{SubResourcePatch: func(ctx context.Context, c client.Client,
			sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			statusWrites++
			return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
		}}).Build()
	r := &ProblemReconciler{Client: c, Scheme: scheme}
	ctx := context.Background()

	var stale factoryv1beta1.Problem
	if err := c.Get(ctx, client.ObjectKeyFromObject(problem), &stale); err != nil {
		t.Fatal(err)
	}
	var current factoryv1beta1.Problem
	if err := c.Get(ctx, client.ObjectKeyFromObject(problem), &current); err != nil {
		t.Fatal(err)
	}
	current.Status.Round, current.Status.RoundPrompts = 1, 0
	if err := c.Status().Update(ctx, &current); err != nil {
		t.Fatal(err)
	}
	statusWrites = 0

	orig := stale.DeepCopy()
	err := r.startRound(ctx, &stale, orig, false)
	if !errors.Is(err, errStaleProblem) {
		t.Fatalf("startRound on a stale Problem = %v, want errStaleProblem", err)
	}
	result, err := r.finishReconcile(ctx, &stale, orig, ctrl.Result{}, err)
	if err != nil || result.RequeueAfter == 0 {
		t.Errorf("finishReconcile = %+v, %v; want a requeue and no error", result, err)
	}
	if statusWrites != 1 {
		t.Errorf("status writes = %d, want only startRound's refused one", statusWrites)
	}
	var tasks factoryv1beta1.TaskList
	if err := c.List(ctx, &tasks); err != nil || len(tasks.Items) != 0 {
		t.Errorf("Tasks = %d (%v), want none", len(tasks.Items), err)
	}
}

// An object in the way that is being removed is a wait that ends by itself:
// NeedsInput stays False with a reason of its own, so nothing asks a person
// (#922). One that nothing removes, or that is still there after
// model.RemovalTimeout, is a person's to clear.
func TestAnObjectOnItsWayOutAsksNobody(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *metav1.Time { return &metav1.Time{Time: now.Add(-d)} }
	ownedBy := func(problem, uid string) []metav1.OwnerReference {
		return []metav1.OwnerReference{{APIVersion: factoryv1beta1.GroupVersion.String(), Kind: "Problem",
			Name: problem, UID: types.UID(uid), Controller: new(true)}}
	}
	tests := []struct {
		name     string
		created  time.Duration // the Problem's age
		deleted  *metav1.Time
		owners   []metav1.OwnerReference
		question bool // the planner's question is open
		status   metav1.ConditionStatus
		reason   string
		phase    factoryv1beta1.ProblemPhase
		says     string
	}{
		{name: "the Plan Task of a deleted Problem of the same name", created: time.Minute,
			owners: ownedBy("cel-lens", "old"), status: metav1.ConditionFalse, reason: "WaitsForRemoval",
			phase: factoryv1beta1.ProblemPlanning, says: "is being removed"},
		{name: "a Task being deleted", created: time.Hour, deleted: ago(time.Minute),
			status: metav1.ConditionFalse, reason: "WaitsForRemoval", phase: factoryv1beta1.ProblemPlanning,
			says: "is being removed"},
		{name: "the old Plan Task that never goes", created: 12 * time.Minute, owners: ownedBy("cel-lens", "old"),
			status: metav1.ConditionTrue, reason: factoryv1beta1.ReasonNotFound, phase: factoryv1beta1.ProblemNeedsInput,
			says: "should have been removed more than 10 minutes ago"},
		{name: "a deletion that never ends", created: time.Hour, deleted: ago(10 * time.Minute),
			status: metav1.ConditionTrue, reason: factoryv1beta1.ReasonNotFound, phase: factoryv1beta1.ProblemNeedsInput,
			says: "take off the finalizer"},
		{name: "a Task nothing removes", created: time.Minute,
			status: metav1.ConditionTrue, reason: factoryv1beta1.ReasonNotFound, phase: factoryv1beta1.ProblemNeedsInput,
			says: "delete or rename it"},
		{name: "a Task of another Problem", created: time.Minute, owners: ownedBy("shop", "old"),
			status: metav1.ConditionTrue, reason: factoryv1beta1.ReasonNotFound, phase: factoryv1beta1.ProblemNeedsInput,
			says: "delete or rename it"},
		{name: "the planner's question stays open meanwhile", created: time.Hour, deleted: ago(time.Minute),
			question: true, status: metav1.ConditionTrue, reason: model.ReasonPlannerNeedsInput,
			phase: factoryv1beta1.ProblemNeedsInput, says: "Which CRDs first?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens")}
			problem.UID, problem.CreationTimestamp = "new", *ago(tt.created)
			problem.Status.Round = 1
			if tt.question {
				problem.Status.History = []factoryv1beta1.ProblemRound{{Round: 1,
					Outcome: model.ReasonPlannerNeedsInput, NeedsInput: "Which CRDs first?"}}
				meta.SetStatusCondition(&problem.Status.Conditions, metav1.Condition{Type: factoryv1beta1.ConditionPlanned,
					Status: metav1.ConditionFalse, Reason: model.ReasonPlannerNeedsInput})
			}
			task := &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", planTaskName("cel-lens", 1))}
			task.OwnerReferences = tt.owners
			if tt.deleted != nil {
				task.DeletionTimestamp, task.Finalizers = tt.deleted, []string{"example.com/held"}
			}
			scheme := problemScheme(t)
			r := &ProblemReconciler{Scheme: scheme, Now: func() time.Time { return now },
				Client: fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(problem).
					WithObjects(problem, task).Build()}
			if err := r.Get(context.Background(), client.ObjectKeyFromObject(problem), problem); err != nil {
				t.Fatal(err)
			}
			orig := problem.DeepCopy()
			_, err := r.roundTask(context.Background(), problem)
			result, err := r.finishReconcile(context.Background(), problem, orig, ctrl.Result{}, err)
			if err != nil || result.RequeueAfter == 0 {
				t.Fatalf("finishReconcile = %+v, %v; want a requeue and no error", result, err)
			}
			if problem.Status.Phase != tt.phase {
				t.Errorf("phase = %s, want %s", problem.Status.Phase, tt.phase)
			}
			cond := meta.FindStatusCondition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)
			if cond == nil || cond.Status != tt.status || cond.Reason != tt.reason || !strings.Contains(cond.Message, tt.says) {
				t.Errorf("NeedsInput = %+v, want %s %s saying %q", cond, tt.status, tt.reason, tt.says)
			}
		})
	}
}

// The operator's own wait shows over the planner's question; once it ends,
// the question is open again until a new round answers it.
func TestClearOperatorNeedsInputRestoresThePlannersQuestion(t *testing.T) {
	t.Parallel()
	problem := &factoryv1beta1.Problem{}
	problem.Status.Round = 2
	problem.Status.History = []factoryv1beta1.ProblemRound{
		{Round: 1, Outcome: model.ReasonApplied},
		{Round: 2, Outcome: model.ReasonPlannerNeedsInput, NeedsInput: "Which CRDs first?"},
	}
	operatorNeedsInput(problem, "GitProvider git is missing")
	clearOperatorNeedsInput(problem)
	cond := meta.FindStatusCondition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)
	if cond == nil || cond.Status != metav1.ConditionTrue || cond.Reason != model.ReasonPlannerNeedsInput ||
		cond.Message != "Which CRDs first?" {
		t.Errorf("NeedsInput = %+v, want the planner's question again", cond)
	}

	problem.Status.Round = 3 // a new round runs
	operatorNeedsInput(problem, "Agent planner is missing")
	clearOperatorNeedsInput(problem)
	cond = meta.FindStatusCondition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)
	if cond.Status != metav1.ConditionFalse || cond.Reason != factoryv1beta1.ReasonResolved {
		t.Errorf("NeedsInput = %+v, want resolved once a new round runs", cond)
	}
}

// #540: a reconcile on a copy of the Problem from before its round was applied
// must not fail the round again, over the newer status that says it applied.
func TestEndingARoundOnAStaleProblemWritesNothing(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"),
		Spec: factoryv1beta1.ProblemSpec{Idea: "A linter."}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Problem{}).
		WithObjects(problem).Build()
	r := &ProblemReconciler{Client: c, Scheme: scheme}
	ctx := context.Background()

	var stale factoryv1beta1.Problem
	if err := c.Get(ctx, client.ObjectKeyFromObject(problem), &stale); err != nil {
		t.Fatal(err)
	}
	stale.Status.Round = 1
	if err := c.Status().Update(ctx, &stale); err != nil {
		t.Fatal(err)
	}
	var current factoryv1beta1.Problem
	if err := c.Get(ctx, client.ObjectKeyFromObject(problem), &current); err != nil {
		t.Fatal(err)
	}
	current.Status.History = []factoryv1beta1.ProblemRound{{Round: 1, Outcome: model.ReasonApplied}}
	setCondition(&current.Status.Conditions, current.Generation, factoryv1beta1.ConditionPlanned,
		metav1.ConditionTrue, model.ReasonApplied, "Round 1 applied")
	if err := c.Status().Update(ctx, &current); err != nil {
		t.Fatal(err)
	}

	orig := stale.DeepCopy()
	r.endRoundFailed(ctx, &stale, &factoryv1beta1.Task{}, "the plan no longer fits the namespace: "+
		model.RefusalText([]model.Refusal{{Subject: "Unit/orders-api", Reason: "is in the namespace"}}))
	result, err := r.finishReconcile(ctx, &stale, orig, ctrl.Result{}, nil)
	if err != nil || result.RequeueAfter == 0 {
		t.Errorf("finishReconcile = %+v, %v; want a requeue and no error", result, err)
	}
	var got factoryv1beta1.Problem
	if err := c.Get(ctx, client.ObjectKeyFromObject(problem), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Status.History) != 1 || got.Status.History[0].Outcome != model.ReasonApplied {
		t.Errorf("history = %+v, want round 1 applied", got.Status.History)
	}
	if cond := meta.FindStatusCondition(got.Status.Conditions, factoryv1beta1.ConditionPlanned); cond == nil ||
		cond.Reason != model.ReasonApplied {
		t.Errorf("Planned = %+v, want reason %s", cond, model.ReasonApplied)
	}
}

// readProblem reads the Problem from the API server.
func readProblem(t *testing.T, c client.Client, key client.ObjectKey) *factoryv1beta1.Problem {
	t.Helper()
	var b factoryv1beta1.Problem
	if err := c.Get(context.Background(), key, &b); err != nil {
		t.Fatal(err)
	}
	return &b
}

// requestInNeedsYou says whether the Problem's needsYou lists a request.
func requestInNeedsYou(b *factoryv1beta1.Problem) bool {
	return slices.ContainsFunc(b.Status.NeedsYou, func(n factoryv1beta1.ProblemNeedsYou) bool {
		return n.Kind == model.AttentionRequest
	})
}

// staleRequestsOff is #199's Problem: a round's start writes a waiting request,
// a reconcile lists it in needsYou, and a person turns requests Off. It
// returns the reconcile for that change: the copy from before needsYou listed
// the request, with the new spec and requests read Off, and the copy its
// status patches are made from.
func staleRequestsOff(t *testing.T) (c client.Client, r *ProblemReconciler, stale, orig *factoryv1beta1.Problem) {
	t.Helper()
	scheme := problemScheme(t)
	const repository = "ada/cel-lens"
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"),
		Spec: factoryv1beta1.ProblemSpec{Idea: "A linter.", Releases: []factoryv1beta1.ProblemRelease{{Unit: "linter",
			CrewPublishReleases: factoryv1beta1.CrewPublishReleases{GitHub: factoryv1beta1.CrewPublishGitHub{
				Repository: repository, TokenSecretRef: factoryv1beta1.LocalRef{Name: "cel-lens-github"}}},
			Requests: &factoryv1beta1.ProblemRequests{Mode: model.RequestsAsk, Authors: []string{"ada"}}}}}}
	c = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Problem{}).
		WithObjects(problem).Build()
	r = &ProblemReconciler{Client: c, Scheme: scheme}
	ctx := context.Background()
	key := client.ObjectKeyFromObject(problem)

	// A round's start writes the waiting request; the cache keeps this copy.
	waiting := readProblem(t, c, key)
	waiting.Status.Round = 1
	waiting.Status.Requests = []factoryv1beta1.ProblemRequest{{Repository: repository, Number: 1, Author: "ada",
		Title: "Dark theme", Stage: model.RequestWaiting}}
	if err := c.Status().Update(ctx, waiting); err != nil {
		t.Fatal(err)
	}
	stale = readProblem(t, c, key)
	// The reconcile then tends the Problem and lists the request in needsYou.
	current := readProblem(t, c, key)
	n := model.RequestNeedsYou(modelRequests(current.Status.Requests)[0])
	current.Status.NeedsYou = []factoryv1beta1.ProblemNeedsYou{{Kind: n.Kind, Name: n.Name, Question: n.Question,
		Recommend: n.Recommend}}
	current.Status.NeedsYouWaiting = 1
	if err := c.Status().Update(ctx, current); err != nil {
		t.Fatal(err)
	}
	// A person turns requests Off.
	current = readProblem(t, c, key)
	current.Spec.Releases[0].Requests.Mode = model.RequestsOff
	if err := c.Update(ctx, current); err != nil {
		t.Fatal(err)
	}

	// The reconcile for that change reads the new spec over the older status.
	stale.Spec = *current.Spec.DeepCopy()
	orig = stale.DeepCopy()
	r.syncRequests(ctx, stale)
	if len(stale.Status.Requests) != 0 {
		t.Fatalf("requests = %+v, want none read with requests Off", stale.Status.Requests)
	}
	return c, r, stale, orig
}

// #199: a reconcile that reads requests turned Off on a copy from before an
// earlier reconcile listed the waiting request in needsYou must not clear
// status.requests over the newer status and leave the request in needsYou;
// it writes nothing and reads the Problem again, and that read drops both.
func TestTurningRequestsOffOnAStaleProblemLeavesNoRequestInNeedsYou(t *testing.T) {
	t.Parallel()
	c, r, stale, orig := staleRequestsOff(t)
	ctx := context.Background()
	key := client.ObjectKeyFromObject(stale)
	result, err := r.finishReconcile(ctx, stale, orig, ctrl.Result{}, nil)
	if err != nil || result.RequeueAfter == 0 {
		t.Errorf("finishReconcile on the stale copy = %+v, %v; want a requeue and no error", result, err)
	}
	if got := readProblem(t, c, key); len(got.Status.Requests) == 0 && requestInNeedsYou(got) {
		t.Fatalf("status.requests is empty but needsYou lists %+v: a stale write half applied", got.Status.NeedsYou)
	}

	// The next reconcile reads the Problem as it is.
	fresh := readProblem(t, c, key)
	orig = fresh.DeepCopy()
	r.syncRequests(ctx, fresh)
	if _, err := r.finishReconcile(ctx, fresh, orig, ctrl.Result{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := readProblem(t, c, key); len(got.Status.Requests) != 0 || requestInNeedsYou(got) {
		t.Errorf("requests = %+v, needsYou = %+v; want the request in neither", got.Status.Requests,
			got.Status.NeedsYou)
	}
}

// #199: recording a filed issue writes the status at once; on a stale copy
// that write would carry the rest of what the reconcile computed (requests
// cleared) over the newer status, and hand writeStatus a version that already
// holds it, so the lock there let the half-write through. It writes nothing.
func TestRecordingAnIssueOnAStaleProblemWritesNothing(t *testing.T) {
	t.Parallel()
	c, r, stale, orig := staleRequestsOff(t)
	ctx := context.Background()
	run := &roundApply{problem: stale, orig: orig}
	err := r.recordIssue(ctx, run, "apps/linter", model.PlanIssue{N: 1}, ports.Issue{Number: 7, Title: "Lint rule 1",
		URL: "http://git.example/apps/linter/issues/7"})
	if !errors.Is(err, errStaleProblem) {
		t.Fatalf("recordIssue on a stale Problem = %v, want errStaleProblem", err)
	}
	result, err := r.finishReconcile(ctx, stale, orig, ctrl.Result{}, err)
	if err != nil || result.RequeueAfter == 0 {
		t.Errorf("finishReconcile = %+v, %v; want a requeue and no error", result, err)
	}
	got := readProblem(t, c, client.ObjectKeyFromObject(stale))
	if len(got.Status.Requests) == 0 && requestInNeedsYou(got) {
		t.Fatalf("status.requests is empty but needsYou lists %+v: a stale write half applied", got.Status.NeedsYou)
	}
	if len(got.Status.Issues) != 0 {
		t.Errorf("issues = %+v, want none recorded from the stale copy", got.Status.Issues)
	}
}

// issueRound is a Problem in round 1 whose plan files one issue in Unit
// linter, on a fake Git host; funcs intercept the fake client's calls.
func issueRound(t *testing.T, funcs interceptor.Funcs) (c client.Client, r *ProblemReconciler, git *portsfake.Git,
	key client.ObjectKey, ready map[string]*factoryv1beta1.Unit, issues []model.PlanIssue) {
	t.Helper()
	scheme := problemScheme(t)
	const ns = "apps"
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta(ns, "cel-lens"), Spec: factoryv1beta1.ProblemSpec{Idea: "A linter."}}
	linter := &factoryv1beta1.Unit{ObjectMeta: objectMeta(ns, "linter"),
		Status: factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitReady},
		Spec:   factoryv1beta1.UnitSpec{GitProviderRef: factoryv1beta1.LocalRef{Name: "git"}}}
	c = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Problem{}).
		WithObjects(problem, linter,
			&corev1.Secret{ObjectMeta: objectMeta(ns, "git-credentials"),
				Data: map[string][]byte{"username": []byte("thopus"), "token": []byte("t")}},
			&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "git"), Spec: factoryv1beta1.GitProviderSpec{
				Provider: factoryv1beta1.GitProviderDefault, URL: "http://git.example:3000", Owner: ns,
				CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "git-credentials"}}}).
		WithInterceptorFuncs(funcs).Build()
	git = portsfake.New()
	r = &ProblemReconciler{Client: c, APIReader: c, Scheme: scheme, Git: fakeGitClient{git}}
	key = client.ObjectKeyFromObject(problem)
	started := readProblem(t, c, key)
	started.Status.Round = 1
	if err := c.Status().Update(context.Background(), started); err != nil {
		t.Fatal(err)
	}
	return c, r, git, key, map[string]*factoryv1beta1.Unit{"linter": linter},
		[]model.PlanIssue{{N: 1, Unit: "linter", Title: "Lint rule 1", Body: "Lint rule 1."}}
}

// #199: a round whose Problem the API server holds newer than the reconcile
// read files nothing: the newer status may have ended or cancelled the round,
// and an issue filed from the stale copy could not be recorded, so it would
// stay open and ready, unrecorded.
func TestARoundOnAStaleProblemFilesNoIssue(t *testing.T) {
	t.Parallel()
	c, r, git, key, ready, issues := issueRound(t, interceptor.Funcs{})
	ctx := context.Background()
	stale := readProblem(t, c, key)
	newer := readProblem(t, c, key)
	newer.Status.Phase = factoryv1beta1.ProblemFailed
	if err := c.Status().Update(ctx, newer); err != nil {
		t.Fatal(err)
	}
	err := r.fileIssues(ctx, &roundApply{problem: stale, orig: stale.DeepCopy(), round: "1"}, ready, issues)
	if !errors.Is(err, errStaleProblem) {
		t.Fatalf("fileIssues on a stale Problem = %v, want errStaleProblem", err)
	}
	if all := git.AllIssues(key.Namespace, "linter"); len(all) != 0 {
		t.Errorf("issues on the Git host = %+v, want none filed from the stale copy", all)
	}
}

// #813: a round applied again from a stale copy of its Problem leaves the
// Units alone: the round may be over, and a person may have set a Unit's
// checks since, which the old plan would write over.
func TestARoundOnAStaleProblemLeavesItsUnits813(t *testing.T) {
	t.Parallel()
	c, r, _, key, ready, _ := issueRound(t, interceptor.Funcs{})
	ctx := context.Background()
	unit := &factoryv1beta1.Unit{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ready["linter"]), unit); err != nil {
		t.Fatal(err)
	}
	unit.Spec.Checks = factoryv1beta1.ChecksEveryChange
	if err := c.Update(ctx, unit); err != nil {
		t.Fatal(err)
	}
	plan := model.Plan{Objects: []model.PlanObject{{Kind: model.KindUnit, Name: "linter",
		Checks: string(factoryv1beta1.ChecksBeforeRelease)}}}
	apply := func(problem *factoryv1beta1.Problem) (factoryv1beta1.ChecksMode, error) {
		_, err := r.applyUnits(ctx, &roundApply{problem: problem, orig: problem.DeepCopy(), round: "1"},
			plan, model.CurrentModel{})
		if getErr := c.Get(ctx, client.ObjectKeyFromObject(unit), unit); getErr != nil {
			t.Fatal(getErr)
		}
		return unit.Spec.Checks, err
	}
	stale, newer := readProblem(t, c, key), readProblem(t, c, key)
	newer.Status.Phase = factoryv1beta1.ProblemPlanned
	if err := c.Status().Update(ctx, newer); err != nil {
		t.Fatal(err)
	}
	if checks, err := apply(stale); !errors.Is(err, errStaleProblem) || checks != factoryv1beta1.ChecksEveryChange {
		t.Errorf("a stale Problem's round: checks = %s, err = %v; want EveryChange kept and errStaleProblem", checks, err)
	}
	if checks, err := apply(readProblem(t, c, key)); err != nil || checks != factoryv1beta1.ChecksBeforeRelease {
		t.Errorf("a current Problem's round: checks = %s, err = %v; want BeforeRelease", checks, err)
	}
}

// #199: a record refused because the Problem changed after the round checked
// it does not file the issue twice: the next reconcile finds the filed issue
// by its marker and records it.
func TestARefusedIssueRecordFilesTheIssueOnce(t *testing.T) {
	t.Parallel()
	changed := false
	c, r, git, key, ready, issues := issueRound(t, interceptor.Funcs{SubResourcePatch: func(ctx context.Context,
		c client.Client, sub string, obj client.Object, patch client.Patch,
		opts ...client.SubResourcePatchOption) error {
		if !changed {
			// Another writer, between the check and the record.
			changed = true
			newer := &factoryv1beta1.Problem{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(obj), newer); err != nil {
				return err
			}
			newer.Status.NeedsYouWaiting = 1
			if err := c.Status().Update(ctx, newer); err != nil {
				return err
			}
		}
		return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
	}})
	ctx := context.Background()
	stale := readProblem(t, c, key)
	err := r.fileIssues(ctx, &roundApply{problem: stale, orig: stale.DeepCopy(), round: "1"}, ready, issues)
	if !errors.Is(err, errStaleProblem) {
		t.Fatalf("fileIssues on a Problem changed meanwhile = %v, want errStaleProblem", err)
	}
	if got := readProblem(t, c, key); len(got.Status.Issues) != 0 || got.Status.NeedsYouWaiting != 1 {
		t.Fatalf("issues = %+v, needsYouWaiting = %d; want none recorded and the newer status kept",
			got.Status.Issues, got.Status.NeedsYouWaiting)
	}
	if open := git.OpenIssues(key.Namespace, "linter"); len(open) != 1 {
		t.Fatalf("open issues = %+v, want the one filed before the refused record", open)
	}

	fresh := readProblem(t, c, key)
	if err := r.fileIssues(ctx, &roundApply{problem: fresh, orig: fresh.DeepCopy(), round: "1"}, ready,
		issues); err != nil {
		t.Fatal(err)
	}
	open := git.OpenIssues(key.Namespace, "linter")
	if len(open) != 1 {
		t.Fatalf("open issues = %+v, want the one filed once", open)
	}
	if got := readProblem(t, c, key).Status.Issues; len(got) != 1 || int(got[0].Number) != open[0].Number {
		t.Errorf("issues = %+v, want issue %d recorded", got, open[0].Number)
	}
}

// #956: an issue is filed, and its record refused because someone else wrote the
// Problem between the two (the Project that adopts it, a person's prompt). Main
// has moved on when the next reconcile finds the issue by its marker. The record
// holds the commit the issue's text names, not the newer one.
func TestARefusedIssueRecordKeepsTheCommitItWasCutFrom956(t *testing.T) {
	t.Parallel()
	const cutAt, movedTo = "5a01", "5a02"
	changed := false
	c, r, git, key, ready, issues := issueRound(t, interceptor.Funcs{SubResourcePatch: func(ctx context.Context,
		c client.Client, sub string, obj client.Object, patch client.Patch,
		opts ...client.SubResourcePatchOption) error {
		if !changed {
			changed = true
			adopted := &factoryv1beta1.Problem{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(obj), adopted); err != nil {
				return err
			}
			adopted.Labels = map[string]string{factoryv1beta1.LabelProject: adopted.Namespace}
			if err := c.Update(ctx, adopted); err != nil {
				return err
			}
		}
		return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
	}})
	issues[0].About, issues[0].Check = []string{"lint"}, "make check passes"
	reading := model.ReadContext(model.ReadContextDir(map[string]string{model.ContextDir + "/lint.md": lintAction},
		model.ContextDir), []ontology.Unit{{Name: "linter"}})
	file := func(commit string) error {
		problem := readProblem(t, c, key)
		orig := problem.DeepCopy()
		problem.Status.ContextCommit = commit
		return r.fileIssues(t.Context(), &roundApply{problem: problem, orig: orig, round: "1", context: reading}, ready, issues)
	}
	if err := file(cutAt); !errors.Is(err, errStaleProblem) {
		t.Fatalf("fileIssues on a Problem adopted meanwhile = %v, want errStaleProblem", err)
	}
	if err := file(movedTo); err != nil {
		t.Fatal(err)
	}
	open := git.OpenIssues(key.Namespace, "linter")
	if len(open) != 1 || !strings.Contains(open[0].Body, " at commit "+cutAt+".") {
		t.Fatalf("open issues = %+v, want one, cut at %s", open, cutAt)
	}
	got := readProblem(t, c, key).Status.Issues
	if len(got) != 1 || got[0].Cut == nil {
		t.Fatalf("issues = %+v, want the one, with its cut", got)
	}
	if got[0].Cut.Context != cutAt || got[0].Cut.Compared != cutAt {
		t.Errorf("recorded as cut from %s and compared with %s; the issue says %s", got[0].Cut.Context,
			got[0].Cut.Compared, cutAt)
	}
}

// #956: an issue that waited for what it uses is written anew when that is
// published, with the commit main is at by then, so its record takes that one.
// An issue whose lines are there already keeps its text, and the commit in it.
func TestPinningWhatAnIssueUsesSaysTheTextItHas956(t *testing.T) {
	t.Parallel()
	_, r, git, key, _, _ := issueRound(t, interceptor.Funcs{})
	repo := ports.Repository{Owner: key.Namespace, Name: "linter"}
	uses := []model.UsedPackage{{Ecosystem: model.EcosystemNpm, Name: "rules", Version: "1.2.0"}}
	const text = "Cut from `lint`, in `context/` of `problem-cel-lens` at commit "
	number := git.AddIssue(repo.Owner, repo.Name, "Lint", text+"5a01.", nil)
	for _, tc := range []struct{ name, cutAt string }{
		{"not pinned yet", "5a02"}, {"pinned, and main moved on", "5a03"},
	} {
		filed, err := git.GetIssue(t.Context(), repo, number)
		if err != nil {
			t.Fatal(err)
		}
		body, err := r.pinUses(t.Context(), git, repo, filed, text+tc.cutAt+".\n\n"+model.UsesLine(uses[0]), uses)
		if err != nil {
			t.Fatal(err)
		}
		has := git.Issue(repo.Owner, repo.Name, number).Body
		if body != has || model.CutCommit(has) != "5a02" {
			t.Errorf("%s: pinUses() = %q, want what the issue has, cut at 5a02: %q", tc.name, body, has)
		}
	}
}

// #791: a tending round whose last status write is refused is applied again.
// The answer it gave is not given twice: the issue's next Task may have failed
// meanwhile, and another retry would try the issue once more than the plan
// says, and forget that the round answered it. An answer that is remembered
// but didn't reach the Git host is still given.
func TestATendingRoundAppliedAgainRetriesOnce791(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		// failed is what the second try lists, comments how many retries say so.
		failed   []factoryv1beta1.ProblemFailedIssue
		comments int
	}{
		"the issue failed again after the list was read": {nil, 1},
		"the list has the issue's second failure": {
			[]factoryv1beta1.ProblemFailedIssue{{Unit: "linter", Number: 1, Tries: 2}}, 1},
		"the issue had no new Task, so the answer didn't get through": {
			[]factoryv1beta1.ProblemFailedIssue{{Unit: "linter", Number: 1, Tries: 1}}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, r, git, key, _, _ := issueRound(t, interceptor.Funcs{})
			ctx := context.Background()
			git.AddIssue(key.Namespace, "linter", "Lint rule 1", "Lint rule 1.", []string{model.LabelNeedsHuman})
			answer := func(failed []factoryv1beta1.ProblemFailedIssue) {
				t.Helper()
				p := readProblem(t, c, key)
				orig := p.DeepCopy()
				p.Status.Failed = failed
				if _, _, _, err := r.answerFailedRemembering(ctx, p, orig, []model.FailedAnswer{
					{Unit: "linter", Issue: 1, Answer: model.AnswerRetry, Why: "It can now."}}); err != nil {
					t.Fatal(err)
				}
			}
			// The first try ends without its last status write.
			answer([]factoryv1beta1.ProblemFailedIssue{{Unit: "linter", Number: 1, Tries: 1}})
			if got := git.Issue(key.Namespace, "linter", 1).Labels; !slices.Contains(got, model.LabelReady) {
				t.Fatalf("labels = %v, want the issue ready for its next Task", got)
			}
			if err := errors.Join(git.RemoveIssueLabel(ctx, ports.Repository{Owner: key.Namespace, Name: "linter"}, 1,
				model.LabelReady), git.LabelIssue(key.Namespace, "linter", 1, model.LabelNeedsHuman)); err != nil {
				t.Fatal(err)
			}
			answer(tc.failed)
			if got := git.Issue(key.Namespace, "linter", 1).Comments; len(got) != tc.comments {
				t.Errorf("comments = %q, want %d", got, tc.comments)
			}
			tended := readProblem(t, c, key).Status.Tended
			if len(tended) != 1 || tended[0].Tries != 1 || tended[0].Round != 1 {
				t.Errorf("tended = %+v, want the answer remembered with the one try it was given at", tended)
			}
		})
	}
}

// #791: a round on a stale Problem answers no failed issue, as it files none
// (#199).
func TestARoundOnAStaleProblemAnswersNoFailedIssue791(t *testing.T) {
	t.Parallel()
	c, r, git, key, _, _ := issueRound(t, interceptor.Funcs{})
	ctx := context.Background()
	git.AddIssue(key.Namespace, "linter", "Lint rule 1", "Lint rule 1.", []string{model.LabelNeedsHuman})
	stale := readProblem(t, c, key)
	newer := readProblem(t, c, key)
	newer.Status.NeedsYouWaiting = 1
	if err := c.Status().Update(ctx, newer); err != nil {
		t.Fatal(err)
	}
	orig := stale.DeepCopy()
	stale.Status.Failed = []factoryv1beta1.ProblemFailedIssue{{Unit: "linter", Number: 1, Tries: 1}}
	_, _, _, err := r.answerFailedRemembering(ctx, stale, orig,
		[]model.FailedAnswer{{Unit: "linter", Issue: 1, Answer: model.AnswerRetry, Why: "It can now."}})
	if !errors.Is(err, errStaleProblem) {
		t.Fatalf("answerFailedRemembering on a stale Problem = %v, want errStaleProblem", err)
	}
	if issue := git.Issue(key.Namespace, "linter", 1); !slices.Contains(issue.Labels, model.LabelNeedsHuman) ||
		len(issue.Comments) != 0 {
		t.Errorf("issue = %+v, want it left as it was", issue)
	}
}

// heldProblem is a Problem whose reconcile put the finalizer on (holdForBot), which
// moves problem's version on and not orig's.
func heldProblem(t *testing.T, objs ...client.Object) (c client.Client, r *ProblemReconciler, problem,
	orig *factoryv1beta1.Problem) {
	t.Helper()
	scheme := problemScheme(t)
	b := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"),
		Spec: factoryv1beta1.ProblemSpec{Idea: "A linter.", GitProviderRef: factoryv1beta1.LocalRef{Name: "forge"},
			Agents: factoryv1beta1.ProblemAgents{Planner: factoryv1beta1.LocalRef{Name: "planner"}}}}
	c = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Problem{}).
		WithObjects(append(objs, b)...).Build()
	r = &ProblemReconciler{Client: c, Scheme: scheme}
	problem = readProblem(t, c, client.ObjectKeyFromObject(b))
	orig = problem.DeepCopy()
	if err := r.holdForBot(context.Background(), problem); err != nil {
		t.Fatal(err)
	}
	if problem.ResourceVersion == orig.ResourceVersion {
		t.Fatal("holdForBot left problem's version as it was")
	}
	return c, r, problem, orig
}

// #199: the status patch locks on the version this reconcile last wrote:
// putting the finalizer on is the reconcile's own write, not a stale copy.
func TestWriteStatusLocksOnTheVersionTheReconcileLastWrote(t *testing.T) {
	t.Parallel()
	c, r, problem, orig := heldProblem(t)
	problem.Status.Phase = factoryv1beta1.ProblemPlanning
	if err := r.writeStatus(context.Background(), problem, orig); err != nil {
		t.Fatalf("writeStatus after holdForBot = %v, want the status written", err)
	}
	if got := readProblem(t, c, client.ObjectKeyFromObject(problem)); got.Status.Phase != factoryv1beta1.ProblemPlanning ||
		!controllerutil.ContainsFinalizer(got, problemBotFinalizer) {
		t.Errorf("phase = %q, finalizers = %v; want the status and the finalizer", got.Status.Phase, got.Finalizers)
	}
}

// #199: starting a round locks on the version this reconcile last wrote too,
// so the first reconcile of a Problem doesn't conflict with its own finalizer.
func TestStartRoundLocksOnTheVersionTheReconcileLastWrote(t *testing.T) {
	t.Parallel()
	c, r, problem, orig := heldProblem(t, append(forgeObjects("apps"),
		&factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "planner")},
		&factoryv1beta1.Framework{ObjectMeta: objectMeta("apps", "python-fastapi")})...)
	r.APIReader, r.Git = c, fakeGitClient{portsfake.New()}
	if err := r.startRound(context.Background(), problem, orig, false); err != nil {
		t.Fatalf("startRound after holdForBot = %v, want round 1 started", err)
	}
	if got := readProblem(t, c, client.ObjectKeyFromObject(problem)); got.Status.Round != 1 {
		t.Errorf("round = %d, want 1", got.Status.Round)
	}
}

// #956: the write that starts a round says it is planning. The phase came only
// with the reconcile's last write, so a Problem whose new round had begun said
// Planned until then, or for longer when that write was refused.
func TestStartingARoundSaysItIsPlanning956(t *testing.T) {
	t.Parallel()
	for name, tend := range map[string]bool{"a prompt's round": false, "a tending round": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			framework := &factoryv1beta1.Framework{ObjectMeta: objectMeta("apps", "python-fastapi")}
			planner := &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "planner")}
			problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"), Spec: factoryv1beta1.ProblemSpec{
				Idea: "A linter.", Agents: factoryv1beta1.ProblemAgents{Planner: factoryv1beta1.LocalRef{Name: "planner"}}}}
			problem.Status.Round, problem.Status.Phase = 1, factoryv1beta1.ProblemPlanned
			problem.Status.History = []factoryv1beta1.ProblemRound{{Round: 1, Outcome: model.ReasonApplied}}
			var first *factoryv1beta1.ProblemStatus
			scheme := problemScheme(t)
			c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(problem).
				WithObjects(framework, planner, problem).
				WithInterceptorFuncs(interceptor.Funcs{SubResourcePatch: func(ctx context.Context, c client.Client,
					sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
					err := c.SubResource(sub).Patch(ctx, obj, patch, opts...)
					if b, ok := obj.(*factoryv1beta1.Problem); ok && first == nil {
						first = b.Status.DeepCopy()
					}
					return err
				}}).Build()
			r := &ProblemReconciler{Client: c, APIReader: c, Scheme: scheme, Git: fakeGitClient{portsfake.New()}}
			read := readProblem(t, c, client.ObjectKeyFromObject(problem))
			err := r.startRound(t.Context(), read, read.DeepCopy(), tend)
			if first == nil {
				t.Fatalf("startRound() = %v and wrote no status", err)
			}
			if first.Round != 2 || first.Phase != factoryv1beta1.ProblemPlanning {
				t.Errorf("the write that starts the round says round %d, %s; want round 2, Planning", first.Round, first.Phase)
			}
		})
	}
}

// #199: putting the finalizer on a stale Problem writes nothing: the version it
// would hand the status patch would hold changes the reconcile never saw.
func TestHoldForBotOnAStaleProblemWritesNothing(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"), Spec: factoryv1beta1.ProblemSpec{Idea: "A linter."}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Problem{}).
		WithObjects(problem).Build()
	r := &ProblemReconciler{Client: c, Scheme: scheme}
	ctx := context.Background()
	key := client.ObjectKeyFromObject(problem)
	stale := readProblem(t, c, key)
	newer := readProblem(t, c, key)
	newer.Status.Round = 1
	if err := c.Status().Update(ctx, newer); err != nil {
		t.Fatal(err)
	}

	orig := stale.DeepCopy()
	err := r.holdForBot(ctx, stale)
	if !errors.Is(err, errStaleProblem) {
		t.Fatalf("holdForBot on a stale Problem = %v, want errStaleProblem", err)
	}
	stale.Status.Phase = factoryv1beta1.ProblemPlanning
	result, err := r.finishReconcile(ctx, stale, orig, ctrl.Result{}, err)
	if err != nil || result.RequeueAfter == 0 {
		t.Errorf("finishReconcile = %+v, %v; want a requeue and no error", result, err)
	}
	got := readProblem(t, c, key)
	if controllerutil.ContainsFinalizer(got, problemBotFinalizer) || got.Status.Round != 1 || got.Status.Phase != "" {
		t.Errorf("finalizers = %v, round = %d, phase = %q; want the newer Problem as it was", got.Finalizers,
			got.Status.Round, got.Status.Phase)
	}
}

// A Problem round takes what its Plan Task used, and the Problem adds its rounds up.
func TestRecordRoundAddsUpTheTokens(t *testing.T) {
	t.Parallel()
	status := &factoryv1beta1.ProblemStatus{Round: 1}
	plan := func(tokens *factoryv1beta1.TokenUsage) *factoryv1beta1.Task {
		return &factoryv1beta1.Task{Status: factoryv1beta1.TaskStatus{Tokens: tokens}}
	}
	recordRound(status, plan(&factoryv1beta1.TokenUsage{Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4,
		LargestSession: 120000, RunsWithout: 1}), factoryv1beta1.ProblemRound{Outcome: model.ReasonApplied})
	status.Round = 2
	recordRound(status, plan(&factoryv1beta1.TokenUsage{Input: 10, Output: 20, CacheRead: 30, CacheWrite: 40,
		LargestSession: 80000}), factoryv1beta1.ProblemRound{Outcome: model.ReasonApplied})
	status.Round = 3
	recordRound(status, plan(nil), factoryv1beta1.ProblemRound{Outcome: model.ReasonApplied})

	want := factoryv1beta1.TokenUsage{Input: 11, Output: 22, CacheRead: 33, CacheWrite: 44, LargestSession: 120000,
		RunsWithout: 1}
	if status.Tokens == nil || *status.Tokens != want {
		t.Errorf("the Problem's tokens = %+v, want %+v", status.Tokens, want)
	}
	if got := status.History[1].Tokens; got == nil || got.LargestSession != 80000 || got.Input != 10 {
		t.Errorf("round 2's tokens = %+v, want its Plan Task's", got)
	}
	if got := status.History[2].Tokens; got != nil {
		t.Errorf("round 3's tokens = %+v, want none: its Plan Task ran no agent", got)
	}
}

// Only the status write that starts the operator's own wait reconciles a
// Problem again (#783), not the planner's question nor the wait ending.
func TestStartsOperatorWaitPassesOnlyTheWaitStarting(t *testing.T) {
	t.Parallel()
	problem := func(reason string) *factoryv1beta1.Problem {
		b := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens")}
		if reason != "" {
			meta.SetStatusCondition(&b.Status.Conditions, metav1.Condition{
				Type: factoryv1beta1.ConditionNeedsInput, Status: metav1.ConditionTrue, Reason: reason})
		}
		return b
	}
	pred := startsOperatorWait()
	for _, tc := range []struct {
		name     string
		old, new string
		want     bool
	}{
		{"the planner's question gives way to the wait", model.ReasonPlannerNeedsInput, factoryv1beta1.ReasonNotFound, true},
		{"nothing asked, then the wait", "", factoryv1beta1.ReasonNotFound, true},
		{"the wait goes on", factoryv1beta1.ReasonNotFound, factoryv1beta1.ReasonNotFound, false},
		{"the wait ends", factoryv1beta1.ReasonNotFound, model.ReasonPlannerNeedsInput, false},
		{"the planner asks", "", model.ReasonPlannerNeedsInput, false},
	} {
		got := pred.Update(event.UpdateEvent{ObjectOld: problem(tc.old), ObjectNew: problem(tc.new)})
		if got != tc.want {
			t.Errorf("%s: passed %v, want %v", tc.name, got, tc.want)
		}
	}
	if pred.Create(event.CreateEvent{Object: problem(factoryv1beta1.ReasonNotFound)}) {
		t.Error("a creation passed; the spec predicate passes those")
	}
}

// A round's apply split over two reconciles: the second one's create of an
// object the first made meets AlreadyExists while the cache's list doesn't
// show it yet. Status.Created still names the object (#1870).
func TestCreatedNamesAnObjectAnEarlierReconcileMade(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens")}
	c := fake.NewClientBuilder().WithScheme(scheme).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object,
				opts ...client.GetOption) error {
				return apierrors.NewNotFound(factoryv1beta1.GroupVersion.WithResource("units").GroupResource(), key.Name)
			},
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				return apierrors.NewAlreadyExists(factoryv1beta1.GroupVersion.WithResource("units").GroupResource(),
					obj.GetName())
			},
		}).Build()
	r := &ProblemReconciler{Client: c, Scheme: scheme}
	ctx := context.Background()
	run := &roundApply{problem: problem, orig: problem.DeepCopy(), round: "1"}

	isNew, err := r.applyObject(ctx, run, model.PlanObject{Kind: model.KindUnit, Name: "rule-author", Type: "cli"})
	if err != nil || !isNew {
		t.Fatalf("applyObject = %v, %v; want new and no error", isNew, err)
	}
	created, err := r.createdObjects(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	want := factoryv1beta1.ProblemObject{Kind: model.KindUnit, Name: "rule-author"}
	if !slices.Contains(created, want) {
		t.Errorf("Status.Created = %v, want %v in it", created, want)
	}
}

// How many people the cluster is good for reaches the planner and the check of
// its plan alike, so a plan isn't refused for what the planner was told (#812).
func TestClusterPeopleReachesThePlannerAndTheCheck(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens"), Spec: factoryv1beta1.ProblemSpec{Idea: "A linter.",
		GitProviderRef: factoryv1beta1.LocalRef{Name: "forge"}}}
	provider := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta("apps", "forge"),
		Spec: factoryv1beta1.GitProviderSpec{Provider: "github"}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(problem, provider).Build()
	r := &ProblemReconciler{Client: c, APIReader: c, Scheme: scheme, ClusterPeople: 500}
	ws, err := r.gatherWorkspace(t.Context(), problem)
	if err != nil {
		t.Fatal(err)
	}
	current, err := r.currentModel(t.Context(), problem)
	if err != nil {
		t.Fatal(err)
	}
	if ws.ClusterPeople != 500 || current.ClusterPeople != 500 {
		t.Errorf("the planner reads %d and the check %d, want 500 for both", ws.ClusterPeople, current.ClusterPeople)
	}
}

// #922: the operator's cache can lag, so roundTask finds no Task and making the
// round's Plan Task meets that of a deleted Problem of the same name. Passing
// over it left the Problem saying it had what it needs, with nothing to wake it.
func TestMakingThePlanTaskMeetsOneInTheWay922(t *testing.T) {
	t.Parallel()
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens")}
	problem.UID, problem.CreationTimestamp = "new", metav1.Now()
	problem.Status.Round = 1
	for _, tt := range []struct {
		name, owner string
		waits       bool
	}{
		{"of a deleted Problem of the same name", "old", true},
		{"its own, made a moment ago", "new", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			task := &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "cel-lens-plan-1")}
			task.OwnerReferences = []metav1.OwnerReference{{APIVersion: factoryv1beta1.GroupVersion.String(),
				Kind: "Problem", Name: "cel-lens", UID: types.UID(tt.owner), Controller: new(true)}}
			scheme := problemScheme(t)
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(task).Build()
			r := &ProblemReconciler{Client: c, APIReader: c, Scheme: scheme}
			err := r.ensureRoundTask(t.Context(), problem.DeepCopy(), problem.DeepCopy())
			if _, waits := errors.AsType[errWaitsForRemoval](err); waits != tt.waits || (!tt.waits && err != nil) {
				t.Errorf("ensureRoundTask() = %v, want a wait for its removal: %v", err, tt.waits)
			}
		})
	}
}
