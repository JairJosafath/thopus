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
	"sync"

	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// planProblems records main's problem.md of a Problem's workspace when the Problem
// reconciler makes a Plan Task: what its planner clones, before any later
// reconcile writes the workspace again.
var planProblems = &planWorkspaces{problems: map[client.ObjectKey]string{}}

type planWorkspaces struct {
	mu       sync.Mutex
	problems map[client.ObjectKey]string
	// refused are the namespaces whose Plan Task creates fail, as an API
	// server that refuses them would.
	refused map[string]bool
}

// errPlanCreateFault is the error a refused Plan Task create returns.
var errPlanCreateFault = errors.New("plan Task create refused by the test")

// refuseCreates makes the Plan Task creates in namespace ns fail while
// refuse is set.
func (p *planWorkspaces) refuseCreates(ns string, refuse bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refused == nil {
		p.refused = map[string]bool{}
	}
	p.refused[ns] = refuse
}

func (p *planWorkspaces) refuses(ns string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.refused[ns]
}

// problemAt returns main's problem.md when Plan Task key was made.
func (p *planWorkspaces) problemAt(key client.ObjectKey) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	problem, ok := p.problems[key]
	return problem, ok
}

// wrap is c with its Plan Task creates recorded.
func (p *planWorkspaces) wrap(c client.Client) client.Client {
	return planRecordingClient{Client: c, plans: p}
}

type planRecordingClient struct {
	client.Client
	plans *planWorkspaces
}

func (c planRecordingClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	task, ok := obj.(*factoryv1beta1.Task)
	if !ok || task.Spec.Kind != factoryv1beta1.TaskPlan || task.Spec.ProblemRef == nil {
		return c.Client.Create(ctx, obj, opts...)
	}
	if c.plans.refuses(task.Namespace) {
		return errPlanCreateFault
	}
	problem := string(gitFake.Repo(task.Namespace, model.ProblemRepository(task.Spec.ProblemRef.Name)).Files[model.ProblemFile].Data)
	err := c.Client.Create(ctx, obj, opts...)
	if err == nil {
		c.plans.mu.Lock()
		c.plans.problems[client.ObjectKeyFromObject(task)] = problem
		c.plans.mu.Unlock()
	}
	return err
}
