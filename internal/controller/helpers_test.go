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
	"reflect"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/resourceversion"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// newProjectNamespace creates a fresh namespace with a Project named after it, so
// every test has its own story.
func newProjectNamespace() string {
	GinkgoHelper()
	return projectIn(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "story-"}})
}

// newNamespace creates a uniquely named namespace with no Project, for a spec
// that only asks whether the API server takes an object: a Project there would
// be work for the operator that no spec looks at, and that later ones wait
// behind (#992).
func newNamespace() string {
	GinkgoHelper()
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "story-"}}
	Expect(k8sClient.Create(ctx, ns)).To(Succeed())
	return ns.Name
}

// newProjectNamespaceNamed is newProjectNamespace with the namespace named
// name, for a spec whose Unit's name must join with it to a given one.
func newProjectNamespaceNamed(name string) string {
	GinkgoHelper()
	return projectIn(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}})
}

// projectIn creates ns and a Project in it, and returns the namespace's name.
func projectIn(ns *corev1.Namespace) string {
	GinkgoHelper()
	Expect(k8sClient.Create(ctx, ns)).To(Succeed())
	Expect(k8sClient.Create(ctx, &factoryv1beta1.Project{
		ObjectMeta: metav1.ObjectMeta{Name: ns.Name, Namespace: ns.Name},
		Spec:       factoryv1beta1.ProjectSpec{DisplayName: "Test story"},
	})).To(Succeed())
	DeferCleanup(stopPolling, ns.Name)
	return ns.Name
}

// stopPolling deletes the kinds that requeue on a timer once a test is done.
// Envtest never deletes a namespace's objects, and each one left behind would
// keep polling on its controller's few workers, every second, for the rest
// of the suite; on a loaded machine they crowd out the running test's reconciles.
// Problems go first, so none makes a Crew or a Plan Task again, then Crews, so
// none makes a Task again after its Tasks are gone.
func stopPolling(ns string) {
	GinkgoHelper()
	for _, obj := range []client.Object{
		&factoryv1beta1.Problem{}, &factoryv1beta1.Crew{}, &factoryv1beta1.Task{}, &factoryv1beta1.Session{}, &factoryv1beta1.Unit{},
		&factoryv1beta1.Chat{}, &factoryv1beta1.Scorer{}, &factoryv1beta1.Benchmark{}, &factoryv1beta1.TestEnvironment{},
		&factoryv1beta1.AlertSource{},
	} {
		Expect(k8sClient.DeleteAllOf(ctx, obj, client.InNamespace(ns))).To(Succeed())
	}
}

func key(ns, name string) types.NamespacedName {
	return types.NamespacedName{Namespace: ns, Name: name}
}

// mustCreate creates objs one after another, and goes on from one of the
// catalog only once the operator's cache has it. A plan that reaches the
// operator before what it names is refused, and a spec pushes no second one, so
// it failed now and then, on changes that had nothing to do with it (#875).
func mustCreate(objs ...client.Object) {
	GinkgoHelper()
	for _, obj := range objs {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		Expect(catalogCached(obj)).To(Succeed(), "caching %T %s", obj, obj.GetName())
	}
}

// catalogKinds are the kinds a person installs and other kinds name.
func catalogKinds() []client.Object {
	return []client.Object{&factoryv1beta1.GitProvider{}, &factoryv1beta1.Agent{}, &factoryv1beta1.Framework{},
		&factoryv1beta1.Compute{}, &factoryv1beta1.Deployment{}, &factoryv1beta1.Connector{},
		&factoryv1beta1.Standard{}, &factoryv1beta1.Bundle{}, &factoryv1beta1.Domain{}, &factoryv1beta1.DeployTarget{}}
}

// catalogCached waits until the operator's cache has obj, just written, or a
// later version of it. It returns at once for a kind that is none of the
// catalog.
func catalogCached(obj client.Object) error {
	if !slices.ContainsFunc(catalogKinds(), func(kind client.Object) bool {
		return reflect.TypeOf(kind) == reflect.TypeOf(obj)
	}) {
		return nil
	}
	cached, _ := obj.DeepCopyObject().(client.Object)
	return untilCached(ctx, func(ctx context.Context) (bool, error) {
		if err := managerClient.Get(ctx, client.ObjectKeyFromObject(obj), cached); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		// Not the generation, which a change to the annotations leaves alone.
		order, err := resourceversion.CompareResourceVersion(cached.GetResourceVersion(), obj.GetResourceVersion())
		return order >= 0, err
	})
}

func objectMeta(ns, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Namespace: ns, Name: name}
}

// newHandProblem is a Problem written by hand, with no idea: the home of
// hand-written Units.
func newHandProblem(ns, name string) *factoryv1beta1.Problem {
	return &factoryv1beta1.Problem{
		ObjectMeta: objectMeta(ns, name),
		Spec:       factoryv1beta1.ProblemSpec{DisplayName: name},
	}
}

func newUnit(ns, name, problem string, typ factoryv1beta1.UnitType) *factoryv1beta1.Unit {
	return &factoryv1beta1.Unit{
		ObjectMeta: objectMeta(ns, name),
		Spec: factoryv1beta1.UnitSpec{
			ProblemRef:     factoryv1beta1.LocalRef{Name: problem},
			Type:           typ,
			GitProviderRef: factoryv1beta1.LocalRef{Name: "forge"},
			FrameworkRef:   factoryv1beta1.LocalRef{Name: "python-fastapi"},
			ComputeRef:     &factoryv1beta1.LocalRef{Name: "small"},
			DeploymentRef:  &factoryv1beta1.LocalRef{Name: "k8s-manifests"},
		},
	}
}

func newSession(ns, name, unit string) *factoryv1beta1.Session {
	return &factoryv1beta1.Session{
		ObjectMeta: objectMeta(ns, name),
		Spec: factoryv1beta1.SessionSpec{
			UnitRef: factoryv1beta1.LocalRef{Name: unit},
			Actor:   factoryv1beta1.ActorAgent,
			Summary: "Adding order validation",
		},
	}
}

func newFrameworkSpec(url, ref string, supported ...factoryv1beta1.UnitType) factoryv1beta1.FrameworkSpec {
	return factoryv1beta1.FrameworkSpec{CatalogEntrySpec: newCatalogSpec(url, ref, supported...)}
}

func newCatalogSpec(url, ref string, supported ...factoryv1beta1.UnitType) factoryv1beta1.CatalogEntrySpec {
	return factoryv1beta1.CatalogEntrySpec{
		SupportedTypes: supported,
		Template:       factoryv1beta1.TemplateSource{URL: url, Ref: ref},
	}
}

// patch applies mutate to obj and sends the change as a merge patch, so a test's
// write can't collide with the operator adopting or labelling the object meanwhile.
// Like mustCreate, it returns once the operator's cache has a change to the
// catalog: a Unit scaffolded from the Framework as it was stays so (#875).
func patch(obj client.Object, mutate func()) error {
	orig, _ := obj.DeepCopyObject().(client.Object)
	mutate()
	if err := k8sClient.Patch(ctx, obj, client.MergeFrom(orig)); err != nil {
		return err
	}
	return catalogCached(obj)
}

// controlledBy asserts that obj's controller ownerReference points at owner.
func controlledBy(obj, owner client.Object) bool {
	return metav1.IsControlledBy(obj, owner)
}

// condition returns the condition of a type, or nil.
func condition(conds []metav1.Condition, typ string) *metav1.Condition {
	return meta.FindStatusCondition(conds, typ)
}
