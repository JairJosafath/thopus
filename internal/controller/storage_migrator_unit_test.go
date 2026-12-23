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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// #1616, #1884: a CRD that converts by the webhook has its objects rewritten
// only once the webhook serves, since each rewrite converts through it; one at
// strategy None converts in the API server and never waits. The envtest spec
// rewrites a CRD at strategy None against a real API server; with every kind
// at v1beta1 alone (#1963), envtest has no conversion webhook to wait on.
func TestStorageMigratorWaitsForTheWebhookOnlyWhereItConverts(t *testing.T) {
	t.Parallel()
	for strategy, wantAsked := range map[apiextensionsv1.ConversionStrategyType]int{
		apiextensionsv1.WebhookConverter: 3, apiextensionsv1.NoneConverter: 0,
	} {
		t.Run(string(strategy), func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			crd := personCRD(strategy)

			asked, rewritten := 0, 0
			c := fake.NewClientBuilder().WithScheme(webhookCertScheme(t)).WithObjects(crd, person("ada")).
				WithStatusSubresource(crd).
				WithInterceptorFuncs(interceptor.Funcs{Patch: func(ctx context.Context, cl client.WithWatch,
					obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					if strategy == apiextensionsv1.WebhookConverter && asked < wantAsked {
						t.Errorf("%s rewritten before the webhook served", obj.GetName())
					}
					if rewritten++; rewritten > 1 {
						return nil // stored at the storage version: nothing to write
					}
					return cl.Patch(ctx, obj, patch, opts...)
				}}).Build()
			m := &StorageMigrator{Client: c, CRDs: []string{crd.Name}, ReadyPoll: time.Millisecond, Settle: time.Millisecond,
				Ready: func(*http.Request) error {
					if asked++; asked < 3 {
						return errors.New("not yet")
					}
					return nil
				}}
			if err := m.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			if asked != wantAsked {
				t.Errorf("asked the webhook %d time(s), want %d", asked, wantAsked)
			}
			// Once to rewrite it, once to find nothing left to write (#650).
			if rewritten != 2 {
				t.Errorf("patched the object %d time(s), want 2", rewritten)
			}
			var got apiextensionsv1.CustomResourceDefinition
			if err := c.Get(ctx, client.ObjectKey{Name: crd.Name}, &got); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Status.StoredVersions, []string{"v1"}) {
				t.Errorf("storedVersions = %v, want [v1]", got.Status.StoredVersions)
			}
		})
	}
}

// #650: the API server moves to a CRD's new storage version some time after
// the CRD says so, and until then it answers a patch that changes nothing
// with success and writes nothing. storedVersions comes down only once every
// object is stored at the storage version. The fake API server here keeps the
// version each object is stored at, and moves after some patches.
func TestStorageMigratorLowersStoredVersionsOnlyOnceTheAPIServerWrites650(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		// movesAfter is how many patches the API server answers before it
		// serves the new storage version.
		movesAfter int
		// already are the objects an earlier pass rewrote.
		already []string
		// touched is an object someone else writes just before its first patch.
		touched string
		// wantPatches is how many patches the pass takes.
		wantPatches int
	}{
		"it moved before the pass":                     {movesAfter: 0, wantPatches: 6},
		"it moves in the middle of a walk":             {movesAfter: 1, wantPatches: 9},
		"it moves once a walk has gone by":             {movesAfter: 3, wantPatches: 9},
		"an earlier pass rewrote one, and it lags":     {movesAfter: 3, already: []string{"ada"}, wantPatches: 9},
		"an earlier pass rewrote them all":             {movesAfter: 0, already: []string{"ada", "bob", "cy"}, wantPatches: 6},
		"someone else's write isn't taken for its own": {movesAfter: 4, touched: "ada", wantPatches: 10},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			crd := personCRD(apiextensionsv1.NoneConverter)
			objects := []client.Object{crd}
			stored := map[string]string{}
			for _, n := range []string{"ada", "bob", "cy"} {
				objects = append(objects, person(n))
				stored[n] = "v1beta1"
				if slices.Contains(tc.already, n) {
					stored[n] = "v1"
				}
			}
			patches, touched := 0, false
			c := fake.NewClientBuilder().WithScheme(webhookCertScheme(t)).WithObjects(objects...).
				WithStatusSubresource(crd).
				WithInterceptorFuncs(interceptor.Funcs{Patch: func(ctx context.Context, cl client.WithWatch,
					obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					serves := "v1beta1"
					if patches >= tc.movesAfter {
						serves = "v1"
					}
					patches++
					if obj.GetName() == tc.touched && !touched {
						// Another client's write, through the same API server.
						touched = true
						other := person(obj.GetName())
						if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), other); err != nil {
							return err
						}
						other.SetLabels(map[string]string{"touched": "yes"})
						if err := cl.Update(ctx, other); err != nil {
							return err
						}
						stored[obj.GetName()] = serves
					}
					if stored[obj.GetName()] != serves {
						stored[obj.GetName()] = serves
						return cl.Patch(ctx, obj, patch, opts...)
					}
					// The bytes are what etcd holds: nothing is written, though a
					// resourceVersion that is out of date is still refused.
					read := obj.GetResourceVersion()
					if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
						return err
					}
					data, err := patch.Data(obj)
					if err != nil {
						return err
					}
					if strings.Contains(string(data), "resourceVersion") && obj.GetResourceVersion() != read {
						return apierrors.NewConflict(schema.GroupResource{Resource: "people"}, obj.GetName(),
							errors.New("the object has been modified"))
					}
					return nil
				}}).Build()
			m := &StorageMigrator{Client: c, CRDs: []string{crd.Name}, PageSize: 2, Settle: time.Millisecond}
			if err := m.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			var got apiextensionsv1.CustomResourceDefinition
			if err := c.Get(ctx, client.ObjectKey{Name: crd.Name}, &got); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Status.StoredVersions, []string{"v1"}) {
				t.Errorf("storedVersions = %v, want [v1]", got.Status.StoredVersions)
			}
			for n, version := range stored {
				if version != "v1" {
					t.Errorf("storedVersions is down to v1 and %s is still stored at %s", n, version)
				}
			}
			if patches != tc.wantPatches {
				t.Errorf("took %d patches, want %d", patches, tc.wantPatches)
			}
		})
	}
}

// #650: objects something changes on every write are never found with nothing
// left to write: the pass gives up and storedVersions stays, for the next one.
func TestStorageMigratorGivesUpOnObjectsWrittenEveryTime650(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	crd := personCRD(apiextensionsv1.NoneConverter)
	// The fake client writes on every patch.
	c := fake.NewClientBuilder().WithScheme(webhookCertScheme(t)).WithObjects(crd, person("ada")).
		WithStatusSubresource(crd).Build()
	m := &StorageMigrator{Client: c, CRDs: []string{crd.Name}, Settle: time.Millisecond}
	err := m.Migrate(ctx)
	if err == nil || !strings.Contains(err.Error(), "1 of 1 were still written on walk 5") {
		t.Fatalf("Migrate = %v, want it to give up", err)
	}
	var got apiextensionsv1.CustomResourceDefinition
	if err := c.Get(ctx, client.ObjectKey{Name: crd.Name}, &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Status.StoredVersions, []string{"v1beta1", "v1"}) {
		t.Errorf("storedVersions = %v, want it as it was", got.Status.StoredVersions)
	}
}

// personCRD is a CRD served at v1beta1 and v1, stored at v1, that has objects
// stored at both.
func personCRD(strategy apiextensionsv1.ConversionStrategyType) *apiextensionsv1.CustomResourceDefinition {
	return &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "people.factory.thopus.io"},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: "factory.thopus.io",
			Names: apiextensionsv1.CustomResourceDefinitionNames{Kind: "Person", ListKind: "PersonList",
				Plural: "people"},
			Scope: apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{Name: "v1beta1", Served: true}, {Name: "v1", Served: true, Storage: true}},
			Conversion: &apiextensionsv1.CustomResourceConversion{Strategy: strategy},
		},
		Status: apiextensionsv1.CustomResourceDefinitionStatus{StoredVersions: []string{"v1beta1", "v1"}},
	}
}

// person is one of its objects.
func person(name string) *unstructured.Unstructured {
	p := &unstructured.Unstructured{}
	p.SetAPIVersion("factory.thopus.io/v1")
	p.SetKind("Person")
	p.SetNamespace("shop")
	p.SetName(name)
	return p
}
