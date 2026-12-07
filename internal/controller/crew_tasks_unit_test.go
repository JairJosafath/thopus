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
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// #332: the operator's TaskStore, Task objects read live, keeps the
// contract internal/engine relies on, as the fake does. A Triage Task on
// the Unit is not among its Tasks: the Crew reads them apart.
func TestCrewTaskStoreContract(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	var c client.Client
	contract.TaskStore(t, contract.TaskStoreEnv{
		New: func(t *testing.T) (ports.TaskStore, string, string) {
			crew := &factoryv1beta1.Crew{ObjectMeta: objectMeta("apps", "orders-crew"), Spec: factoryv1beta1.CrewSpec{
				UnitRef:     factoryv1beta1.LocalRef{Name: "orders-api"},
				Implementer: factoryv1beta1.LocalRef{Name: "implementer"},
				Reviewer:    factoryv1beta1.LocalRef{Name: "reviewer"},
				SpecWriter:  &factoryv1beta1.LocalRef{Name: "spec-writer"}}}
			unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "orders-api")}
			triage := &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "orders-api-triage-1"), Spec: factoryv1beta1.TaskSpec{
				Kind: factoryv1beta1.TaskTriage, UnitRef: factoryv1beta1.LocalRef{Name: "orders-api"},
				AgentRef: factoryv1beta1.LocalRef{Name: "triager"}, Issue: 1}}
			c = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Task{}).
				WithObjects(crew, unit, triage).Build()
			return &crewTaskStore{reader: c, writer: c, crew: crew, unit: unit}, "orders-api", "web"
		},
		Finish: func(t *testing.T, _, task string, failed bool) {
			var got factoryv1beta1.Task
			if err := c.Get(context.Background(), client.ObjectKey{Namespace: "apps", Name: task}, &got); err != nil {
				t.Fatal(err)
			}
			got.Status.Phase = factoryv1beta1.TaskMerged
			if failed {
				got.Status.Phase = factoryv1beta1.TaskFailed
			}
			if err := c.Status().Update(context.Background(), &got); err != nil {
				t.Fatal(err)
			}
		},
	})
}
