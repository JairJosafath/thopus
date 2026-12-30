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
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

// laggingCache is a fake API server and an operator's cache of it that can
// stop at one object's version: every read of that object through manager
// gives the held copy, while writes and apiReader's reads reach the API
// server.
type laggingCache struct {
	t         *testing.T
	live      client.Client
	manager   client.Client
	apiReader *countingReader
	held      client.Object
	// writes counts the status writes.
	writes int
}

// countingReader counts the reads of each object made through it.
type countingReader struct {
	client.Reader
	gets map[client.ObjectKey]int
}

func (r *countingReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object,
	opts ...client.GetOption) error {
	r.gets[key]++
	return r.Reader.Get(ctx, key, obj, opts...)
}

func newLaggingCache(t *testing.T, objects ...client.Object) *laggingCache {
	t.Helper()
	l := &laggingCache{t: t}
	// The builder stamps its objects with a version, and the caller makes some again.
	for i, obj := range objects {
		objects[i] = obj.DeepCopyObject().(client.Object)
	}
	l.live = fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(objects...).
		WithStatusSubresource(&factoryv1beta1.Unit{}, &factoryv1beta1.Problem{}, &factoryv1beta1.Chat{},
			&factoryv1beta1.DeployTarget{}, &factoryv1beta1.AlertSource{}, &factoryv1beta1.Agent{}).
		WithIndex(&factoryv1beta1.Session{}, indexUnit, func(o client.Object) []string {
			return []string{o.(*factoryv1beta1.Session).Spec.UnitRef.Name}
		}).
		WithInterceptorFuncs(interceptor.Funcs{SubResourcePatch: func(ctx context.Context, c client.Client,
			sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			l.writes++
			return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
		}}).Build()
	l.apiReader = &countingReader{Reader: l.live, gets: map[client.ObjectKey]int{}}
	l.manager = interceptor.NewClient(l.live.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object,
			opts ...client.GetOption) error {
			if l.held == nil || client.ObjectKeyFromObject(l.held) != key || !copyHeld(l.held, obj) {
				return c.Get(ctx, key, obj, opts...)
			}
			return nil
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, list, opts...); err != nil {
				return err
			}
			if units, ok := list.(*factoryv1beta1.UnitList); ok && l.held != nil {
				for i := range units.Items {
					if units.Items[i].Name == l.held.GetName() {
						copyHeld(l.held, &units.Items[i])
					}
				}
			}
			return nil
		}})
	return l
}

// copyHeld copies held into obj when both are of one kind.
func copyHeld(held, obj client.Object) bool {
	switch h := held.(type) {
	case *factoryv1beta1.Unit:
		if o, ok := obj.(*factoryv1beta1.Unit); ok {
			h.DeepCopyInto(o)
			return true
		}
	case *factoryv1beta1.Problem:
		if o, ok := obj.(*factoryv1beta1.Problem); ok {
			h.DeepCopyInto(o)
			return true
		}
	case *factoryv1beta1.Chat:
		if o, ok := obj.(*factoryv1beta1.Chat); ok {
			h.DeepCopyInto(o)
			return true
		}
	case *factoryv1beta1.DeployTarget:
		if o, ok := obj.(*factoryv1beta1.DeployTarget); ok {
			h.DeepCopyInto(o)
			return true
		}
	case *factoryv1beta1.Agent:
		if o, ok := obj.(*factoryv1beta1.Agent); ok {
			h.DeepCopyInto(o)
			return true
		}
	case *factoryv1beta1.AlertSource:
		if o, ok := obj.(*factoryv1beta1.AlertSource); ok {
			h.DeepCopyInto(o)
			return true
		}
	}
	return false
}

// read reads obj from the API server and returns it.
func (l *laggingCache) read(obj client.Object) client.Object {
	l.t.Helper()
	if err := l.live.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
		l.t.Fatal(err)
	}
	return obj
}

// put makes obj on the API server, a copy, so it can be made again.
func (l *laggingCache) put(obj client.Object) {
	l.t.Helper()
	if err := l.live.Create(context.Background(), obj.DeepCopyObject().(client.Object)); err != nil {
		l.t.Fatal(err)
	}
}

func (l *laggingCache) remove(obj client.Object) {
	l.t.Helper()
	if err := l.live.Delete(context.Background(), obj.DeepCopyObject().(client.Object)); err != nil {
		l.t.Fatal(err)
	}
}

// staleStatusCase is a reconciler whose object goes from a first state to a
// second and back, faster than the cache follows.
type staleStatusCase struct {
	name string
	// objects are on the API server from the start, obj the one reconciled.
	objects []client.Object
	obj     client.Object
	// reconciler is built on the lagging cache.
	reconciler func(l *laggingCache) reconciler
	// second brings about the second state, first the first one again.
	second, first func(l *laggingCache)
	// said is the condition of obj the states differ in.
	said func(obj client.Object) *metav1.Condition
	// inFirst and inSecond are in that condition's reason and message then.
	inFirst, inSecond string
	// liveReads are the live reads of obj each reconcile makes anyway.
	liveReads int
}

type reconciler interface {
	Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error)
}

// #969: a reconciler compares the status it decided with the one in the
// operator's cache, and its own status write starts no reconcile. Its object
// goes from a first state to a second and back before the cache shows the
// second one's status: compared with the cache nothing changed, while the API
// server still says the second. The status must say the first state again at
// that reconcile, for one live read more; once the cache follows, no reconcile
// reads the object live for it.
func TestAStatusIsRightWhileTheCacheIsBehindItsOwnWrite(t *testing.T) {
	t.Parallel()
	const ns = "shop"
	secret := func(name string, keys ...string) *corev1.Secret {
		s := &corev1.Secret{ObjectMeta: objectMeta(ns, name), Data: map[string][]byte{}}
		for _, k := range keys {
			s.Data[k] = []byte(rand.Text())
		}
		return s
	}
	home := newHandProblem(ns, "webshop")
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta(ns, "webshop"), Spec: factoryv1beta1.ProblemSpec{
		Idea: "A webshop.", GitProviderRef: factoryv1beta1.LocalRef{Name: "git"}}}
	provider := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "git"), Spec: factoryv1beta1.GitProviderSpec{
		URL: "https://git.example", Owner: ns, CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "git-credentials"}}}
	chat := &factoryv1beta1.Chat{ObjectMeta: objectMeta(ns, "chat"), Spec: factoryv1beta1.ChatSpec{
		Host: factoryv1beta1.ChatHostMatrix, Homeserver: "https://matrix.example",
		CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "chat-bot"}}}
	deploySecret := secret("staging-github", "token")
	alertSecret := secret("alerts-webhook", model.AlertSecretKeyToken)
	alerts := &factoryv1beta1.AlertSource{ObjectMeta: objectMeta(ns, "alerts"), Spec: factoryv1beta1.AlertSourceSpec{
		Type: factoryv1beta1.AlertSourceGeneric, SecretRef: factoryv1beta1.LocalRef{Name: alertSecret.Name}}}

	for _, tc := range []staleStatusCase{
		{
			name: "Unit", obj: newUnit(ns, "orders-api", home.Name, factoryv1beta1.UnitTypeService),
			reconciler: func(l *laggingCache) reconciler {
				return &UnitReconciler{Client: l.manager, APIReader: l.apiReader, Scheme: l.live.Scheme()}
			},
			second: func(l *laggingCache) { l.put(home) }, first: func(l *laggingCache) { l.remove(home) },
			said: func(o client.Object) *metav1.Condition {
				return condition(o.(*factoryv1beta1.Unit).Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
			},
			inFirst: "Problem webshop not found", inSecond: "Framework python-fastapi",
		},
		{
			name: "Problem", obj: problem,
			reconciler: func(l *laggingCache) reconciler {
				return &ProblemReconciler{Client: l.manager, APIReader: l.apiReader, Scheme: l.live.Scheme(),
					Git: fakeGitClient{portsfake.New()}}
			},
			second: func(l *laggingCache) { l.put(provider) }, first: func(l *laggingCache) { l.remove(provider) },
			said: func(o client.Object) *metav1.Condition {
				return condition(o.(*factoryv1beta1.Problem).Status.Conditions, factoryv1beta1.ConditionNeedsInput)
			},
			inFirst: "GitProvider git is missing: make it in namespace shop", inSecond: "Secret git-credentials of GitProvider git is missing",
		},
		{
			name: "Chat", obj: chat,
			reconciler: func(l *laggingCache) reconciler {
				return &ChatReconciler{Client: l.manager, APIReader: l.apiReader, Scheme: l.live.Scheme(),
					ChatHosts: map[string]ports.ChatHosts{model.ChatMatrix: nil}}
			},
			second: func(l *laggingCache) { l.put(secret("chat-bot")) },
			first:  func(l *laggingCache) { l.remove(secret("chat-bot")) },
			said: func(o client.Object) *metav1.Condition {
				return condition(o.(*factoryv1beta1.Chat).Status.Conditions, factoryv1beta1.ConditionChatReady)
			},
			inFirst: model.ChatSecretMissing, inSecond: model.ChatSecretIncomplete,
		},
		{
			// Before the fix the third reconcile wrote a new checkedTime and
			// left the condition out: half a status.
			name: "DeployTarget", obj: newDeployTarget(ns, "staging", deploySecret.Name),
			objects: []client.Object{deploySecret},
			reconciler: func(l *laggingCache) reconciler {
				return &DeployTargetReconciler{Client: l.manager, APIReader: l.apiReader, Scheme: l.live.Scheme(),
					Deployers: ports.Deployers{model.DeployMemberGitHub: &portsfake.Deployer{}}}
			},
			second: func(l *laggingCache) { l.remove(deploySecret) }, first: func(l *laggingCache) { l.put(deploySecret) },
			said: func(o client.Object) *metav1.Condition {
				return condition(o.(*factoryv1beta1.DeployTarget).Status.Conditions,
					factoryv1beta1.ConditionDeployTargetReady)
			},
			inFirst: model.DeployTargetReady, inSecond: model.DeployTargetSecretMissing,
		},
		{
			name: "AlertSource", obj: alerts, objects: []client.Object{alertSecret},
			reconciler: func(l *laggingCache) reconciler {
				return &AlertSourceReconciler{Client: l.manager, APIReader: l.apiReader, Scheme: l.live.Scheme(),
					Receiver: &AlertReceiver{Client: l.manager, APIReader: l.apiReader}}
			},
			second: func(l *laggingCache) { l.remove(alertSecret) }, first: func(l *laggingCache) { l.put(alertSecret) },
			said: func(o client.Object) *metav1.Condition {
				return condition(o.(*factoryv1beta1.AlertSource).Status.Conditions,
					factoryv1beta1.ConditionAlertSourceReady)
			},
			inFirst: factoryv1beta1.ReasonAlertSourceReceiving, inSecond: factoryv1beta1.ReasonAlertSourceSecretMissing,
			// The drain reads the source live.
			liveReads: 1,
		},
	} {
		t.Run(tc.name+" (#969)", func(t *testing.T) {
			t.Parallel()
			l := newLaggingCache(t, append(slices.Clone(tc.objects), tc.obj)...)
			r := tc.reconciler(l)
			key := client.ObjectKeyFromObject(tc.obj)
			live := func() client.Object { return l.read(tc.obj.DeepCopyObject().(client.Object)) }
			reconcile := func() {
				t.Helper()
				if _, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: key}); err != nil {
					t.Fatal(err)
				}
			}
			says := func(want string) {
				t.Helper()
				if c := tc.said(live()); c == nil || !strings.Contains(c.Reason+": "+c.Message, want) {
					t.Fatalf("the API server's status says %+v, want %q", c, want)
				}
			}
			reconcile()
			says(tc.inFirst)

			// The cache stops here, at the first state's status.
			l.held = live()
			tc.second(l)
			reconcile()
			says(tc.inSecond)
			tc.first(l)
			reconcile()
			says(tc.inFirst)

			// What a reconcile that changes nothing costs.
			cost := func(when string, wantReads int) {
				t.Helper()
				l.writes, l.apiReader.gets = 0, map[client.ObjectKey]int{}
				reconcile()
				if reads := l.apiReader.gets[key]; l.writes != 0 || reads != wantReads {
					t.Errorf("with the cache %s, a reconcile that changes nothing made %d status writes and %d live "+
						"reads of its object, want 0 and %d", when, l.writes, reads, wantReads)
				}
			}
			cost("behind", tc.liveReads+1)
			l.held = nil
			cost("current", tc.liveReads)
		})
	}
}

// #969, a Unit's slice: the Problem's reconcile names it in the Unit's status
// after a round or a person's change to the context, and not again until the
// next one. A slice the cache doesn't show yet must still be taken away.
func TestAUnitsSliceIsRightWhileTheCacheIsBehind(t *testing.T) {
	t.Parallel()
	problem := newHandProblem("shop", "webshop")
	unit := newUnit("shop", "orders-api", problem.Name, factoryv1beta1.UnitTypeService)
	l := newLaggingCache(t, problem, unit)
	r := &ProblemReconciler{Client: l.manager, APIReader: l.apiReader, Scheme: l.live.Scheme()}
	l.held = l.read(unit.DeepCopy())
	for _, unitSlices := range []map[string]string{{unit.Name: "# orders-api"}, {}} {
		if err := r.recordContexts(t.Context(), problem, unitSlices); err != nil {
			t.Fatal(err)
		}
		got := l.read(unit.DeepCopy()).(*factoryv1beta1.Unit).Status.Context
		if (got != nil) != (len(unitSlices) > 0) {
			t.Errorf("status.context = %+v on the API server, want it for %d slices", got, len(unitSlices))
		}
	}
}

// decodingReader answers each Get as the API server's client does: it decodes
// the object over what obj holds.
type decodingReader struct {
	client.Reader
	json string
}

func (r decodingReader) Get(_ context.Context, _ client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	return json.Unmarshal([]byte(r.json), obj)
}

// #969: a field the API server's object has no more must not stay from the
// cached copy that was read first, and a version seen earlier must not take
// the place of a newer one.
func TestGetNewestKeepsNothingOfTheStaleCopy(t *testing.T) {
	t.Parallel()
	cached := decodingReader{json: `{"metadata":{"namespace":"shop","name":"chat","resourceVersion":"9"},
		"status":{"bot":"@old:matrix.example"}}`}
	live := decodingReader{json: `{"metadata":{"namespace":"shop","name":"chat","resourceVersion":"10"}}`}
	key := client.ObjectKey{Namespace: "shop", Name: "chat"}
	at := func(version string) *factoryv1beta1.Chat {
		return &factoryv1beta1.Chat{ObjectMeta: metav1.ObjectMeta{Namespace: key.Namespace, Name: key.Name,
			ResourceVersion: version}}
	}
	for _, tc := range []struct {
		name, want string
		seen       []string
	}{
		{"nothing seen", "9", nil},
		{"the cached version seen", "9", []string{"9"}},
		{"a newer version seen", "10", []string{"10"}},
		{"an older version seen after it", "10", []string{"10", "9"}},
		{"a version that can't be ordered seen", "10", []string{"x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var n newestSeen
			for _, version := range tc.seen {
				n.saw(at(version))
			}
			var got factoryv1beta1.Chat
			if err := getNewest(t.Context(), &n, cached, live, key, &got); err != nil {
				t.Fatal(err)
			}
			if got.ResourceVersion != tc.want || (got.Status.Bot == "") != (tc.want == "10") {
				t.Errorf("read version %s with bot %q, want version %s with its own status", got.ResourceVersion,
					got.Status.Bot, tc.want)
			}
		})
	}
}
