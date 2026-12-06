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
	"slices"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// +kubebuilder:rbac:groups=factory.thopus.io,resources=people;relationships;datastores,verbs=get;list;watch

// c4Context gathers a Unit's place in the story for its agents: its system,
// the system's users, and the Unit's Relationships with their other ends.
// Missing elements are left out: the context informs, it doesn't gate.
func c4Context(ctx context.Context, c client.Client, unit *factoryv1beta1.Unit) model.C4Context {
	ns := unit.Namespace
	out := model.C4Context{Unit: model.C4Element{Kind: "Unit", Name: unit.Name,
		DisplayName: unit.Spec.DisplayName, Description: unit.Spec.Description, Type: string(unit.Spec.Type)}}

	var system factoryv1beta1.SoftwareSystem
	if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: unit.Spec.SoftwareSystemRef.Name}, &system); err == nil {
		out.System = model.C4Element{Kind: "SoftwareSystem", Name: system.Name,
			DisplayName: system.Spec.DisplayName, Description: system.Spec.Description}
		out.Needs, out.KPIs = system.Spec.Needs, system.Spec.KPIs
		var rels factoryv1beta1.RelationshipList
		if err := c.List(ctx, &rels, client.InNamespace(ns),
			client.MatchingFields{indexElement: elementKey(factoryv1beta1.ElementSoftwareSystem, system.Name)}); err == nil {
			for _, rel := range sortedRelationships(rels.Items) {
				if rel.Spec.Source.Kind == factoryv1beta1.ElementPerson && rel.Spec.Target.Name == system.Name {
					out.Users = append(out.Users, storyElement(ctx, c, ns, rel.Spec.Source))
				}
			}
		}
	}

	var rels factoryv1beta1.RelationshipList
	if err := c.List(ctx, &rels, client.InNamespace(ns),
		client.MatchingFields{indexElement: elementKey(factoryv1beta1.ElementUnit, unit.Name)}); err != nil {
		return out
	}
	for _, rel := range sortedRelationships(rels.Items) {
		outgoing := rel.Spec.Source.Kind == factoryv1beta1.ElementUnit && rel.Spec.Source.Name == unit.Name
		other := rel.Spec.Source
		if outgoing {
			other = rel.Spec.Target
		}
		link := model.C4Link{Outgoing: outgoing, Other: storyElement(ctx, c, ns, other), Description: rel.Spec.Description}
		if other.Kind == factoryv1beta1.ElementUnit {
			var related factoryv1beta1.Unit
			if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: other.Name}, &related); err == nil {
				link.RepositoryURL = related.Status.RepositoryURL
			}
		}
		out.Links = append(out.Links, link)
	}
	return out
}

// storyElement describes one end of a Relationship; just its kind and name when it
// can't be read.
func storyElement(ctx context.Context, c client.Client, ns string, ref factoryv1beta1.ElementRef) model.C4Element {
	e := model.C4Element{Kind: string(ref.Kind), Name: ref.Name}
	key := client.ObjectKey{Namespace: ns, Name: ref.Name}
	switch ref.Kind {
	case factoryv1beta1.ElementPerson:
		var p factoryv1beta1.Person
		if c.Get(ctx, key, &p) == nil {
			e.DisplayName, e.Description = p.Spec.DisplayName, p.Spec.Description
		}
	case factoryv1beta1.ElementSoftwareSystem:
		var s factoryv1beta1.SoftwareSystem
		if c.Get(ctx, key, &s) == nil {
			e.DisplayName, e.Description = s.Spec.DisplayName, s.Spec.Description
		}
	case factoryv1beta1.ElementUnit:
		var other factoryv1beta1.Unit
		if c.Get(ctx, key, &other) == nil {
			e.DisplayName, e.Description, e.Type = other.Spec.DisplayName, other.Spec.Description, string(other.Spec.Type)
		}
	case factoryv1beta1.ElementDataStore:
		var d factoryv1beta1.DataStore
		if c.Get(ctx, key, &d) == nil {
			e.DisplayName, e.Description = d.Spec.DisplayName, d.Spec.Description
		}
	}
	return e
}

func sortedRelationships(rels []factoryv1beta1.Relationship) []factoryv1beta1.Relationship {
	return slices.SortedFunc(slices.Values(rels), func(a, b factoryv1beta1.Relationship) int {
		return strings.Compare(a.Name, b.Name)
	})
}
