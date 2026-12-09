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

// unitContext gathers what a Unit's agents are told of it: the Unit, and the
// Units it uses with their repositories. A used Unit that can't be read is
// named alone: the context informs, it doesn't gate. It reads no Problem.
func unitContext(ctx context.Context, c client.Client, unit *factoryv1beta1.Unit) model.UnitContext {
	out := model.UnitContext{Unit: contextUnit(unit)}
	uses := slices.SortedFunc(slices.Values(unit.Spec.Uses), func(a, b factoryv1beta1.UnitUse) int {
		return strings.Compare(a.Unit, b.Unit)
	})
	for _, use := range uses {
		u := model.ContextUse{Unit: model.ContextUnit{Name: use.Unit}, Bundles: use.Bundles}
		var used factoryv1beta1.Unit
		if err := c.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: use.Unit}, &used); err == nil {
			u.Unit, u.RepositoryURL = contextUnit(&used), used.Status.RepositoryURL
		}
		out.Uses = append(out.Uses, u)
	}
	// A reshape names where the code it takes comes from: the Unit's own
	// field, never its Problem's (docs/plans/done/reshape.md).
	if r := unit.Spec.Reshape; r != nil {
		out.Reshape = &model.ContextReshape{Kind: r.Kind, From: r.From.Unit,
			Place:  model.PlanPlace{Repository: r.From.Repository, Path: r.From.Path},
			Shared: r.From.Repository == unit.Repository(), RepositoryURL: r.From.RepositoryURL}
	}
	return out
}

func contextUnit(unit *factoryv1beta1.Unit) model.ContextUnit {
	return model.ContextUnit{Name: unit.Name, DisplayName: unit.Spec.DisplayName,
		Description: unit.Spec.Description, Type: string(unit.Spec.Type)}
}
