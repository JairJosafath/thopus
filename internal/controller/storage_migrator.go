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
	"net/http"
	"slices"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// StorageMigratorPageSize is how many objects one list page of the migrator
// holds.
const StorageMigratorPageSize = 500

// StorageMigratorRetry is how long the migrator waits after a failed pass
// before the next.
const StorageMigratorRetry = 30 * time.Second

// StorageMigratorReadyPoll is how often the migrator asks Ready before the
// pass.
const StorageMigratorReadyPoll = time.Second

// StorageMigratorSettle is how long the migrator waits between two walks over
// a kind's objects, for the API server to move to the storage version (#650).
const StorageMigratorSettle = 10 * time.Second

// storageMigratorWalks is how many walks one pass takes over a kind's objects
// before it gives up, for the next pass to try again: something that changes
// the objects on every write would keep it walking.
const storageMigratorWalks = 5

// storageMigratorConflicts is how often one object is read again because
// someone else wrote it between the read and the patch.
const storageMigratorConflicts = 5

// +kubebuilder:rbac:groups=factory.thopus.io,resources=agents;alertsources;benchmarks;bundles;chats;computes;connectors;crews;deployments;deploytargets;domains;frameworks;gitproviders;problems;projects;scorers;sessions;standards;tasks;testenvironments;units,verbs=list;patch
// +kubebuilder:rbac:groups=apiextensions.k8s.io,resources=customresourcedefinitions/status,verbs=patch,resourceNames=agents.factory.thopus.io;alertsources.factory.thopus.io;benchmarks.factory.thopus.io;bundles.factory.thopus.io;chats.factory.thopus.io;computes.factory.thopus.io;connectors.factory.thopus.io;crews.factory.thopus.io;deployments.factory.thopus.io;deploytargets.factory.thopus.io;domains.factory.thopus.io;frameworks.factory.thopus.io;gitproviders.factory.thopus.io;problems.factory.thopus.io;projects.factory.thopus.io;scorers.factory.thopus.io;sessions.factory.thopus.io;standards.factory.thopus.io;tasks.factory.thopus.io;testenvironments.factory.thopus.io;units.factory.thopus.io

// StorageMigrator rewrites what etcd holds at a version other than the
// storage one (docs/plans/done/api-versions.md, decision 4). For each CRD in CRDs
// whose status.storedVersions names a version besides the storage version, it
// lists the objects at the storage version, page by page, issues a patch per
// object that changes nothing, so the API server writes each back at the
// storage version, and then patches storedVersions down to the storage version
// alone, once a later walk over them finds nothing left to write (#650).
// An object that won't rewrite is logged and skipped, and its CRD keeps its
// storedVersions, so the next pass tries it again; the other CRDs go on. It
// is idempotent: a CRD already storing one version is skipped, so a start
// after the pass does nothing. As a manager Runnable it runs under leader
// election, whatever the webhook setting, and tries again every Retry until a
// pass succeeds; a CRD that converts by the webhook (strategy Webhook) waits
// for Ready before its objects are rewritten, one at strategy None does not
// (#1884).
type StorageMigrator struct {
	// Client reads and writes without a cache: the pass is one pull, and the
	// caches of the kinds it rewrites may not be started.
	Client client.Client
	// CRDs defaults to WebhookCRDs.
	CRDs []string
	// Ready, when set, is waited on before a CRD at strategy Webhook is
	// rewritten (the webhook server's started check): conversion of its
	// stored objects needs it. A CRD at strategy None never waits; nil, with
	// the webhook off, means no CRD does.
	Ready func(*http.Request) error
	// PageSize defaults to StorageMigratorPageSize.
	PageSize int64
	// Retry defaults to StorageMigratorRetry.
	Retry time.Duration
	// ReadyPoll defaults to StorageMigratorReadyPoll.
	ReadyPoll time.Duration
	// Settle defaults to StorageMigratorSettle.
	Settle time.Duration
}

// NeedLeaderElection is true: the leader rewrites the objects; without leader
// election every replica does, idempotently.
func (m *StorageMigrator) NeedLeaderElection() bool { return true }

// Start runs Migrate until a pass succeeds or ctx ends. It returns nil either
// way: a pass that keeps failing is logged, and the manager runs on with the
// stored objects as they are, converted on read.
func (m *StorageMigrator) Start(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName("storage-migrator")
	retry := m.Retry
	if retry <= 0 {
		retry = StorageMigratorRetry
	}
	for {
		err := m.Migrate(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return nil
		}
		log.Error(err, "Failed to migrate the stored objects; trying again", "after", retry.String())
		if !sleep(ctx, retry) {
			return nil
		}
	}
}

// sleep waits d, or until ctx ends; it is true when d passed.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// waitReady waits, every ReadyPoll, until Ready passes or ctx ends; it
// returns ctx's error in the latter case.
func (m *StorageMigrator) waitReady(ctx context.Context) error {
	poll := m.ReadyPoll
	if poll <= 0 {
		poll = StorageMigratorReadyPoll
	}
	for m.Ready != nil && m.Ready(nil) != nil {
		if !sleep(ctx, poll) {
			return ctx.Err()
		}
	}
	return nil
}

// Migrate runs one pass over CRDs, as described on StorageMigrator. A CRD
// that fails doesn't stop the others; the errors come back joined.
func (m *StorageMigrator) Migrate(ctx context.Context) error {
	names := m.CRDs
	if names == nil {
		names = WebhookCRDs
	}
	var errs []error
	for _, name := range names {
		if err := m.migrateCRD(ctx, name); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(errs...)
}

// migrateCRD rewrites the objects of the CRD name when its storedVersions
// lists a version besides the storage one, and patches storedVersions down
// when they are all done.
func (m *StorageMigrator) migrateCRD(ctx context.Context, name string) error {
	log := logf.FromContext(ctx).WithName("storage-migrator").WithValues("crd", name)
	var crd apiextensionsv1.CustomResourceDefinition
	if err := m.Client.Get(ctx, client.ObjectKey{Name: name}, &crd); err != nil {
		return fmt.Errorf("read CRD %s: %w", name, err)
	}
	i := slices.IndexFunc(crd.Spec.Versions, func(v apiextensionsv1.CustomResourceDefinitionVersion) bool {
		return v.Storage
	})
	if i < 0 {
		return fmt.Errorf("CRD %s has no storage version", name)
	}
	storage := crd.Spec.Versions[i].Name
	if !slices.ContainsFunc(crd.Status.StoredVersions, func(v string) bool { return v != storage }) {
		return nil
	}
	if crd.Spec.Conversion != nil && crd.Spec.Conversion.Strategy == apiextensionsv1.WebhookConverter {
		// Rewriting goes through the conversion webhook: not before it serves.
		// A CRD at strategy None converts in the API server and never waits
		// (#1884).
		if err := m.waitReady(ctx); err != nil {
			return fmt.Errorf("wait for the conversion webhook before rewriting %s: %w", crd.Spec.Names.Plural, err)
		}
	}
	log.Info("Rewriting the stored objects at the storage version",
		"storedVersions", crd.Status.StoredVersions, "storage", storage)

	gvk := schema.GroupVersionKind{Group: crd.Spec.Group, Version: storage, Kind: crd.Spec.Names.Kind}
	rewritten, err := m.rewrite(ctx, gvk, crd.Spec.Names)
	if err != nil {
		return err
	}

	// The CRD read at the top is the base, with its resourceVersion: a CRD
	// changed since (a version added, storedVersions touched) refuses the
	// patch, and the next pass reads it again. What stays open is an API
	// server that writes an object at the old version after the list
	// snapshot, before it sees the new storage version; upstream's migrator
	// accepts the same window, and a later pass can't see it either.
	base := crd.DeepCopy()
	crd.Status.StoredVersions = []string{storage}
	if err := m.Client.Status().Patch(ctx, &crd, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{})); err != nil {
		return fmt.Errorf("set CRD %s storedVersions to %s: %w", name, storage, err)
	}
	log.Info("Rewrote the stored objects at the storage version", "objects", rewritten, "storage", storage)
	return nil
}

// walk is what one pass over a kind's objects found.
type walk struct {
	// objects is how many there are, failed how many wouldn't rewrite and
	// wrote how many the API server wrote.
	objects, failed, wrote int
}

// rewrite walks the kind's objects, Settle apart, until a walk after the first
// writes nothing, and returns how many there are.
//
// One walk isn't enough: the API server moves to a CRD's new storage version
// some time after the CRD says so. Its handler for the kind is replaced when
// its own watch delivers the change, and later still while it builds other
// kinds' handlers. Until then it encodes a patch at the old version, finds the
// bytes etcd already holds, writes nothing and answers with success (#650).
// An object stored at the old version is written by the first walk after the
// API server moved, so a walk that writes nothing leaves two cases: all are
// at the storage version, or the API server still hasn't moved. The API
// doesn't tell them apart (discovery's storageVersionHash moves before the
// handler does), so the wait before the walk does: an API server that takes
// longer than Settle, or another one behind the same load balancer that is
// behind, can still leave an object at the old version.
func (m *StorageMigrator) rewrite(ctx context.Context, gvk schema.GroupVersionKind,
	names apiextensionsv1.CustomResourceDefinitionNames) (int, error) {
	settle := m.Settle
	if settle <= 0 {
		settle = StorageMigratorSettle
	}
	for n := 1; ; n++ {
		w, err := m.walk(ctx, gvk, names)
		switch {
		case err != nil:
			return 0, err
		case w.failed > 0:
			return 0, fmt.Errorf("rewrite %d of %d %s at %s", w.failed, w.objects, names.Plural, gvk.Version)
		case w.objects == 0, n > 1 && w.wrote == 0:
			return w.objects, nil
		case n == storageMigratorWalks:
			return 0, fmt.Errorf("rewrite %s at %s: %d of %d were still written on walk %d",
				names.Plural, gvk.Version, w.wrote, w.objects, n)
		case !sleep(ctx, settle):
			return 0, fmt.Errorf("wait for the API server to store %s at %s: %w", names.Plural, gvk.Version, ctx.Err())
		}
	}
}

// walk patches every object of the kind once, page by page.
func (m *StorageMigrator) walk(ctx context.Context, gvk schema.GroupVersionKind,
	names apiextensionsv1.CustomResourceDefinitionNames) (walk, error) {
	log := logf.FromContext(ctx).WithName("storage-migrator").WithValues("crd", names.Plural+"."+gvk.Group)
	size := m.PageSize
	if size <= 0 {
		size = StorageMigratorPageSize
	}
	var w walk
	for token := ""; ; {
		var list unstructured.UnstructuredList
		list.SetGroupVersionKind(gvk.GroupVersion().WithKind(names.ListKind))
		err := m.Client.List(ctx, &list, client.Limit(size), client.Continue(token))
		if apierrors.IsResourceExpired(err) && token != "" {
			// The continue token outlived etcd's compaction window: start the
			// list over; the objects already rewritten are patched again,
			// which changes nothing.
			log.Info("The list's continue token expired; listing again from the start")
			token = ""
			continue
		}
		if err != nil {
			return w, fmt.Errorf("list %s at %s: %w", names.Plural, gvk.Version, err)
		}
		for i := range list.Items {
			obj := &list.Items[i]
			wrote, err := m.touch(ctx, obj)
			if apierrors.IsNotFound(err) {
				continue
			}
			w.objects++
			switch {
			case err != nil && ctx.Err() != nil:
				return w, fmt.Errorf("rewrite %s %s/%s: %w", names.Kind, obj.GetNamespace(), obj.GetName(), err)
			case err != nil:
				w.failed++
				log.Error(err, "Failed to rewrite a stored object; carrying on with the others",
					"kind", names.Kind, "namespace", obj.GetNamespace(), "name", obj.GetName())
			case wrote:
				w.wrote++
			}
		}
		if token = list.GetContinue(); token == "" {
			return w, nil
		}
	}
}

// touch patches obj with its own resourceVersion, which changes nothing, and
// says whether the API server wrote it. The resourceVersion refuses the patch
// when someone else wrote the object since it was read, so their write isn't
// taken for this one's; the object is then read again.
func (m *StorageMigrator) touch(ctx context.Context, obj *unstructured.Unstructured) (bool, error) {
	for try := 0; ; try++ {
		read := obj.GetResourceVersion()
		patch := fmt.Appendf(nil, `{"metadata":{"resourceVersion":%q}}`, read)
		err := m.Client.Patch(ctx, obj, client.RawPatch(types.MergePatchType, patch))
		if err == nil {
			return obj.GetResourceVersion() != read, nil
		}
		if !apierrors.IsConflict(err) || try == storageMigratorConflicts {
			return false, err
		}
		if err := m.Client.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
			return false, err
		}
	}
}
