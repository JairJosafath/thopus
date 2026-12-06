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

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// Field indexes the reconcilers use to find related objects in the cache.
const (
	// indexSoftwareSystem indexes Units and DataStores by their SoftwareSystem.
	indexSoftwareSystem = ".spec.softwareSystemRef.name"
	// indexUnit indexes Sessions by their Unit.
	indexUnit = ".spec.unitRef.name"
	// indexTaskUnit indexes Tasks by their Unit.
	indexTaskUnit = indexUnit
	// indexTaskRepository indexes Tasks by the repository they work in (a
	// Unit's, or a Plan Task's Problem's), and by their issue,
	// Standard-change issue and pull request as <repository>#<number> and
	// their branches as <repository>@<branch>, for the host's deliveries
	// (docs/plans/done/git-events.md, decision 7).
	indexTaskRepository = ".taskRepository"
	// indexElement indexes Relationships by both ends, as "Kind/name".
	indexElement = ".spec.elements"
	// indexSource indexes Relationships by their source, as "Kind/name".
	indexSource = ".spec.source"
)

// elementKey is how Relationship ends appear in the indexes.
func elementKey(kind factoryv1beta1.ElementKind, name string) string {
	return string(kind) + "/" + name
}

// SetupIndexes registers the field indexes. Call it once, before the reconcilers.
func SetupIndexes(ctx context.Context, mgr manager.Manager) error {
	indexer := mgr.GetFieldIndexer()
	if err := indexer.IndexField(ctx, &factoryv1beta1.Unit{}, indexSoftwareSystem,
		func(o client.Object) []string {
			return []string{o.(*factoryv1beta1.Unit).Spec.SoftwareSystemRef.Name}
		}); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &factoryv1beta1.DataStore{}, indexSoftwareSystem,
		func(o client.Object) []string {
			return []string{o.(*factoryv1beta1.DataStore).Spec.SoftwareSystemRef.Name}
		}); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &factoryv1beta1.Session{}, indexUnit,
		func(o client.Object) []string {
			return []string{o.(*factoryv1beta1.Session).Spec.UnitRef.Name}
		}); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &factoryv1beta1.Crew{}, indexUnit,
		func(o client.Object) []string {
			return []string{o.(*factoryv1beta1.Crew).Spec.UnitRef.Name}
		}); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &factoryv1beta1.Task{}, indexTaskUnit,
		func(o client.Object) []string {
			// A Plan Task names a Problem, not a Unit.
			if name := o.(*factoryv1beta1.Task).Spec.UnitRef.Name; name != "" {
				return []string{name}
			}
			return nil
		}); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &factoryv1beta1.Task{}, indexTaskRepository,
		func(o client.Object) []string { return taskRepositoryKeys(o.(*factoryv1beta1.Task)) }); err != nil {
		return err
	}
	if err := indexer.IndexField(ctx, &factoryv1beta1.Relationship{}, indexSource,
		func(o client.Object) []string {
			rel := o.(*factoryv1beta1.Relationship)
			return []string{elementKey(rel.Spec.Source.Kind, rel.Spec.Source.Name)}
		}); err != nil {
		return err
	}
	return indexer.IndexField(ctx, &factoryv1beta1.Relationship{}, indexElement,
		func(o client.Object) []string {
			rel := o.(*factoryv1beta1.Relationship)
			return []string{
				elementKey(rel.Spec.Source.Kind, rel.Spec.Source.Name),
				elementKey(rel.Spec.Target.Kind, rel.Spec.Target.Name),
			}
		})
}
