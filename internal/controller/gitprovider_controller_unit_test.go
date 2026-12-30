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
	"testing"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

// #963: a forged delivery right after a verified one, before the operator's
// cache has seen the status the verified one wrote. The cache still says
// DeliveryRefused, which is what the reconcile decides again: compared with
// the cache nothing changed, while the API server says Receiving, and no
// status change starts another reconcile. Events must follow the last
// delivery all the same, and a reconcile that changes nothing writes nothing.
func TestARefusedDeliveryShowsWhileTheCacheIsStale(t *testing.T) {
	t.Parallel()
	const ns, name = "apps", "git"
	scheme := problemScheme(t)
	var statusWrites, liveReads int
	live := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&factoryv1beta1.GitProvider{}).
		WithObjects(
			&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, name), Spec: factoryv1beta1.GitProviderSpec{
				URL: "https://git.example", Owner: ns,
				CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "git-credentials"}}},
			&corev1.Secret{ObjectMeta: objectMeta(ns, "git-credentials"),
				Data: map[string][]byte{"username": []byte("thopus-admin"), "token": []byte(rand.Text())}}).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object,
				opts ...client.GetOption) error {
				if _, ok := obj.(*factoryv1beta1.GitProvider); ok {
					liveReads++
				}
				return c.Get(ctx, key, obj, opts...)
			},
			SubResourcePatch: func(ctx context.Context, c client.Client, sub string, obj client.Object,
				patch client.Patch, opts ...client.SubResourcePatchOption) error {
				statusWrites++
				return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
			}}).
		Build()
	// The manager's client: it reads the GitProvider from a cache that stays
	// at cached while that is set, and writes to the API server.
	var cached *factoryv1beta1.GitProvider
	manager := interceptor.NewClient(live, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object,
			opts ...client.GetOption) error {
			if gp, ok := obj.(*factoryv1beta1.GitProvider); ok && cached != nil {
				cached.DeepCopyInto(gp)
				return nil
			}
			return c.Get(ctx, key, obj, opts...)
		}})

	events := &GitEventsReceiver{}
	r := &GitProviderReconciler{Client: manager, Scheme: scheme, APIReader: live,
		Git: fakeGitClient{portsfake.New()}, GitEventsURL: testGitEventsURL, GitEvents: events}
	ctx := context.Background()
	req := ctrl.Request{NamespacedName: client.ObjectKey{Namespace: ns, Name: name}}
	reconcile := func(want string) {
		t.Helper()
		if _, err := r.Reconcile(ctx, req); err != nil {
			t.Fatal(err)
		}
		var gp factoryv1beta1.GitProvider
		if err := live.Get(ctx, req.NamespacedName, &gp); err != nil {
			t.Fatal(err)
		}
		cond := apimeta.FindStatusCondition(gp.Status.Conditions, factoryv1beta1.ConditionGitProviderEvents)
		if cond == nil || cond.Reason != want {
			t.Fatalf("Events on the API server = %+v, want reason %s (#963)", cond, want)
		}
	}

	reconcile(factoryv1beta1.ReasonEventsRegistered)
	events.record(req.NamespacedName, false)
	reconcile(factoryv1beta1.ReasonEventsRefused)

	// The cache stops here, at DeliveryRefused.
	seen := &factoryv1beta1.GitProvider{}
	if err := live.Get(ctx, req.NamespacedName, seen); err != nil {
		t.Fatal(err)
	}
	cached = seen
	events.record(req.NamespacedName, true)
	reconcile(factoryv1beta1.ReasonEventsReceiving)
	events.record(req.NamespacedName, false)
	reconcile(factoryv1beta1.ReasonEventsRefused)

	// What it costs: a reconcile that changes nothing reads the GitProvider
	// once and writes nothing.
	statusWrites, liveReads = 0, 0
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if statusWrites != 0 || liveReads != 1 {
		t.Errorf("a reconcile that changes nothing made %d status writes and %d live reads of the GitProvider, "+
			"want 0 and 1 (#963)", statusWrites, liveReads)
	}
}
