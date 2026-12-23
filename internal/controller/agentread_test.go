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
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// taskAgentReads runs a spec's step inside the Task reconciler, right after
// it reads a chosen Agent: what a reconcile already under way when the step
// happens sees (#533).
var taskAgentReads = &agentReads{after: map[client.ObjectKey]agentReadStep{}}

type agentReadStep struct {
	step func(context.Context) error
	done chan error
}

type agentReads struct {
	mu    sync.Mutex
	after map[client.ObjectKey]agentReadStep
}

// afterNext runs step once, in the reconcile that next reads the Agent key,
// after that read returned; the channel gets step's error.
func (f *agentReads) afterNext(key client.ObjectKey, step func(context.Context) error) <-chan error {
	done := make(chan error, 1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.after[key] = agentReadStep{step: step, done: done}
	return done
}

func (f *agentReads) take(key client.ObjectKey) (agentReadStep, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.after[key]
	delete(f.after, key)
	return s, ok
}

// wrap is c with its Agent reads followed by the steps.
func (f *agentReads) wrap(c client.Client) client.Client {
	return agentReadClient{Client: c, reads: f}
}

type agentReadClient struct {
	client.Client
	reads *agentReads
}

func (c agentReadClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object,
	opts ...client.GetOption) error {
	err := c.Client.Get(ctx, key, obj, opts...)
	if _, ok := obj.(*factoryv1beta1.Agent); ok && err == nil {
		if s, ok := c.reads.take(key); ok {
			s.done <- s.step(ctx)
		}
	}
	return err
}

// untilCached polls the operator's cache until seen says it has what a step
// just wrote.
func untilCached(ctx context.Context, seen func(context.Context) (bool, error)) error {
	return wait.PollUntilContextTimeout(ctx, 20*time.Millisecond, 10*time.Second, true, seen)
}

// agentCached is seen for the Agent key once the operator's cache has it as
// want says.
func agentCached(key client.ObjectKey, want func(*factoryv1beta1.Agent) bool) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		var agent factoryv1beta1.Agent
		if err := managerClient.Get(ctx, key, &agent); err != nil {
			return false, err
		}
		return want(&agent), nil
	}
}

// inCache is seen once the operator's cache has obj.
func inCache(obj client.Object) func(context.Context) (bool, error) {
	cached := obj.DeepCopyObject().(client.Object)
	return func(ctx context.Context) (bool, error) {
		err := managerClient.Get(ctx, client.ObjectKeyFromObject(obj), cached)
		return err == nil, client.IgnoreNotFound(err)
	}
}

// goneFromCache is seen once the operator's cache no longer has obj.
func goneFromCache(obj client.Object) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		err := managerClient.Get(ctx, client.ObjectKeyFromObject(obj), obj)
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	}
}
