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
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

const (
	// DefaultUISecretKept is how long a Secret made with the settings grant stays
	// once nothing names it, and how old it is at least when it goes.
	DefaultUISecretKept = 24 * time.Hour
	// uiSecretLook is how often a Project that lists such Secrets looks again
	// whether something names them.
	uiSecretLook = time.Hour
	// eventUISecretRemoved is the reason of the event that says which one went.
	eventUISecretRemoved = "UnusedSecretRemoved"
)

// uiSecretNames are the names config/policy/settings_secret_policy.yaml lets a Secret of
// the grant have. Any other text that starts with ui-, such as a display name, is none.
var uiSecretNames = regexp.MustCompile(`^` + factoryv1beta1.UISecretPrefix + `[a-z0-9]{8,40}([.][a-z0-9.-]+)?$`)

// UISecretReconciler removes the Secrets that people made with the settings grant
// and that nothing names any more: a token that was replaced, or one whose form was
// never finished (docs/plans/done/settings-in-the-ui.md, "Credentials in a project").
//
// The operator may not list Secrets, and this gives it no such right. So the Project
// lists them, in annotations (AnnotationUISecretPrefix): the UI adds one before it
// makes a Secret, and the reconciler adds one that it finds named without. A person
// can write these, so an entry decides nothing: a Secret goes only if it has the
// label that only the grant's policy gives, is old enough, and no object names it,
// asked of the API server at that moment.
type UISecretReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// APIReader reads the Secret's metadata, and what may name it, uncached.
	APIReader client.Reader
	Recorder  events.EventRecorder
	// Kept is how long an unused Secret stays; DefaultUISecretKept when zero.
	Kept time.Duration
}

// uiSecretEntry is one annotation: a Secret, and since when nothing names it.
type uiSecretEntry struct {
	name  string
	since time.Time
}

// uiSecretKey is the annotation that lists Secret name.
func uiSecretKey(name string) string {
	id, _, _ := strings.Cut(name, ".")
	return factoryv1beta1.AnnotationUISecretPrefix + id
}

func (e uiSecretEntry) String() string {
	if e.since.IsZero() {
		return e.name
	}
	return e.name + " " + e.since.UTC().Format(time.RFC3339)
}

// uiSecretEntries reads the Project's list by annotation. An entry whose key isn't
// its Secret's, or that names no ui- Secret, reads as one without a name.
func uiSecretEntries(annotations map[string]string) map[string]uiSecretEntry {
	out := map[string]uiSecretEntry{}
	for key, value := range annotations {
		if !strings.HasPrefix(key, factoryv1beta1.AnnotationUISecretPrefix) {
			continue
		}
		name, since, _ := strings.Cut(value, " ")
		var e uiSecretEntry
		if uiSecretNames.MatchString(name) && uiSecretKey(name) == key {
			e.name = name
			// A time that can't be read is none: the wait starts again.
			e.since, _ = time.Parse(time.RFC3339, since)
		}
		out[key] = e
	}
	return out
}

// Reconcile brings the Project's list up to date and removes what is due.
func (r *UISecretReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var project factoryv1beta1.Project
	if err := r.Get(ctx, req.NamespacedName, &project); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if project.Name != project.Namespace || !project.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}
	entries := uiSecretEntries(project.Annotations)
	named, err := uiSecretsNamed(ctx, r.Client, r.Scheme, project.Namespace, len(entries) > 0)
	if err != nil {
		return ctrl.Result{}, err
	}
	for name := range named {
		if _, listed := entries[uiSecretKey(name)]; !listed {
			entries[uiSecretKey(name)] = uiSecretEntry{name: name}
		}
	}
	now := time.Now()
	next := time.Duration(0)
	for _, key := range slices.Sorted(maps.Keys(entries)) {
		e := entries[key]
		wait := uiSecretLook
		switch {
		case e.name == "":
			delete(entries, key)
			continue
		case named[e.name]:
			e.since = time.Time{}
		case e.since.IsZero() || e.since.After(now):
			e.since = now
			wait = min(wait, r.kept())
		default:
			left, err := r.removeUnused(ctx, &project, e, now)
			if err != nil {
				return ctrl.Result{}, err
			}
			if left == 0 {
				delete(entries, key)
				continue
			}
			wait = min(wait, left)
		}
		entries[key] = e
		// A second more, as the annotation's time has no fraction.
		next = soonestRecheck(next, wait+time.Second)
	}
	return ctrl.Result{RequeueAfter: next}, r.writeEntries(ctx, &project, entries)
}

// removeUnused deletes the entry's Secret when it is due. It returns how long to
// wait when it isn't, and 0 when the entry is done with: the Secret is gone, or was
// never one that the grant made.
func (r *UISecretReconciler) removeUnused(ctx context.Context, project *factoryv1beta1.Project, e uiSecretEntry,
	now time.Time) (time.Duration, error) {
	if left := e.since.Add(r.kept()).Sub(now); left > 0 {
		return left, nil
	}
	// The metadata alone: the operator has no use for the token here.
	secret := &metav1.PartialObjectMetadata{}
	secret.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Secret"))
	if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: project.Namespace, Name: e.name}, secret); err != nil {
		return 0, client.IgnoreNotFound(err)
	}
	if secret.Labels[factoryv1beta1.LabelMadeIn] != factoryv1beta1.MadeInUI {
		return 0, nil
	}
	// The annotation's time is whatever somebody wrote: a Secret made a moment ago,
	// whose form is still being sent, isn't unused.
	if left := secret.CreationTimestamp.Add(r.kept()).Sub(now); left > 0 {
		return left, nil
	}
	named, err := uiSecretsNamed(ctx, r.APIReader, r.Scheme, project.Namespace, true)
	if err != nil {
		return 0, err
	}
	if named[e.name] {
		// The cache was behind: look again soon, and the entry's time goes.
		return time.Second, nil
	}
	uid, version := secret.UID, secret.ResourceVersion
	if err := r.Delete(ctx, secret, client.Preconditions{UID: &uid, ResourceVersion: &version}); err != nil {
		return 0, client.IgnoreNotFound(err)
	}
	logf.FromContext(ctx).Info("Removed unused Secret", "secret", e.name)
	if r.Recorder != nil {
		r.Recorder.Eventf(project, nil, corev1.EventTypeNormal, eventUISecretRemoved, "RemoveSecret",
			"Removed Secret %s, which was made in the UI: nothing has named it since %s", e.name,
			e.since.UTC().Format(time.RFC3339))
	}
	return 0, nil
}

// writeEntries patches the list where it differs from the Project's.
func (r *UISecretReconciler) writeEntries(ctx context.Context, project *factoryv1beta1.Project,
	entries map[string]uiSecretEntry) error {
	orig := project.DeepCopy()
	for key := range project.Annotations {
		if _, ok := entries[key]; !ok && strings.HasPrefix(key, factoryv1beta1.AnnotationUISecretPrefix) {
			delete(project.Annotations, key)
		}
	}
	for key, e := range entries {
		metav1.SetMetaDataAnnotation(&project.ObjectMeta, key, e.String())
	}
	if maps.Equal(orig.Annotations, project.Annotations) {
		return nil
	}
	return client.IgnoreNotFound(r.Patch(ctx, project, client.MergeFrom(orig)))
}

// uiSecretsNamed is every ui- name that a string anywhere in the spec or status of
// an object in the namespace is. all looks in each kind of the factory and in the
// pods; otherwise only in the kinds a form points at a Secret, which tells a Project
// without a list whether it needs one. It compares whole strings and knows no
// field, so a kind or a field that comes later counts too.
func uiSecretsNamed(ctx context.Context, c client.Reader, scheme *runtime.Scheme, namespace string,
	all bool) (map[string]bool, error) {
	lists := []client.ObjectList{&factoryv1beta1.GitProviderList{}, &factoryv1beta1.DeployTargetList{},
		&factoryv1beta1.ChatList{}, &factoryv1beta1.AgentList{}, &factoryv1beta1.ProblemList{},
		&factoryv1beta1.AlertSourceList{}}
	if all {
		lists = []client.ObjectList{&corev1.PodList{}}
		for kind := range scheme.KnownTypes(factoryv1beta1.SchemeGroupVersion) {
			if !strings.HasSuffix(kind, "List") {
				continue
			}
			obj, err := scheme.New(factoryv1beta1.SchemeGroupVersion.WithKind(kind))
			if err != nil {
				return nil, err
			}
			if list, ok := obj.(client.ObjectList); ok {
				lists = append(lists, list)
			}
		}
	}
	named := map[string]bool{}
	for _, list := range lists {
		if err := c.List(ctx, list, client.InNamespace(namespace)); err != nil {
			return nil, fmt.Errorf("look for what names a Secret: %w", err)
		}
		items, err := metaItems(list)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			fields, err := runtime.DefaultUnstructuredConverter.ToUnstructured(item)
			if err != nil {
				return nil, err
			}
			uiNamesIn(fields["spec"], named)
			uiNamesIn(fields["status"], named)
		}
	}
	return named, nil
}

func uiNamesIn(v any, named map[string]bool) {
	switch v := v.(type) {
	case string:
		if uiSecretNames.MatchString(v) {
			named[v] = true
		}
	case []any:
		for _, e := range v {
			uiNamesIn(e, named)
		}
	case map[string]any:
		for _, e := range v {
			uiNamesIn(e, named)
		}
	}
}

func (r *UISecretReconciler) kept() time.Duration {
	if r.Kept > 0 {
		return r.Kept
	}
	return DefaultUISecretKept
}

// SetupWithManager sets up the controller with the Manager: a Project's own list, and
// the kinds that a form points at a Secret.
func (r *UISecretReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toProject := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
		return []reconcile.Request{requestFor(obj.GetNamespace(), obj.GetNamespace())}
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Project{}, builder.WithPredicates(predicate.AnnotationChangedPredicate{})).
		Watches(&factoryv1beta1.GitProvider{}, toProject, specChanged()).
		Watches(&factoryv1beta1.DeployTarget{}, toProject, specChanged()).
		Watches(&factoryv1beta1.Chat{}, toProject, specChanged()).
		Watches(&factoryv1beta1.Agent{}, toProject, specChanged()).
		Watches(&factoryv1beta1.Problem{}, toProject, specChanged()).
		Watches(&factoryv1beta1.AlertSource{}, toProject, specChanged()).
		Named("ui-secrets").
		Complete(r)
}
