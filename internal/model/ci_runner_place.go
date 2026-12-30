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

package model

import "time"

// How long a CI pool's pod may hold its place without a runner that takes
// jobs. A pod that never starts, or whose runner the Git host dropped, never
// ends, and held its project's one place for good.
const (
	// DefaultRunnerStartLimit is how long a pod may take to start its runner.
	// It pulls an image of some GB first and may copy a build cache of 3 GB:
	// minutes on a slow line, and a pod replaced halfway begins again.
	DefaultRunnerStartLimit = 30 * time.Minute
	// RunnerUnlistedLimit is how long the Git host may not list a started
	// runner. It drops a single-job runner when its job ends, a moment before
	// the pod does, and a runner registers a moment before it is listed.
	RunnerUnlistedLimit = 5 * time.Minute
	// RunnerCheckEvery is how often a started runner is looked for in the
	// host's list: nothing in the cluster changes when the host drops it.
	RunnerCheckEvery = 5 * time.Minute
	// runnerStartQuiet is how long a pod starts before the pool says it waits.
	runnerStartQuiet = 2 * time.Minute
)

// How a pool pod failed that held its place without a runner that takes jobs.
const (
	RunnerNotStarted = "NotStarted"
	RunnerNotListed  = "NotListed"
)

// RunnerPlace is a CI pool's pod that hasn't ended, and what the Git host
// says of its runner.
type RunnerPlace struct {
	// Created is when the pod was made, and Started whether its runner's
	// container has started.
	Created time.Time
	Started bool
	// Reason is what the pod waits for before that, such as ImagePullBackOff.
	Reason string
	// Listed is whether the host lists the runner, and Busy whether it gave
	// it a job.
	Listed, Busy bool
	// UnlistedSince is when the started runner was first found missing from
	// the host's list; zero when it wasn't, or was listed since.
	UnlistedSince time.Time
}

// RunnerPlaceStep is what the pool does with the pod.
type RunnerPlaceStep struct {
	// Failed, when set, is why the pod is replaced: RunnerNotStarted or
	// RunnerNotListed.
	Failed string
	// UnlistedSince is what to remember for the next look.
	UnlistedSince time.Time
	// Waits says what the pool waits for, "" when for nothing worth saying.
	Waits string
	// Recheck is when to look again, zero for not before something changes.
	Recheck time.Duration
}

// Step decides whether the pod keeps its place. A runner with a job always
// does. Call it only with a list the host gave: a list that couldn't be read
// says nothing about a runner.
func (p RunnerPlace) Step(startLimit time.Duration, now time.Time) RunnerPlaceStep {
	switch {
	case p.Busy:
		return RunnerPlaceStep{Recheck: RunnerCheckEvery}
	case !p.Started:
		age := now.Sub(p.Created)
		if age >= startLimit {
			return RunnerPlaceStep{Failed: RunnerNotStarted}
		}
		if age < runnerStartQuiet {
			return RunnerPlaceStep{Recheck: min(runnerStartQuiet, startLimit) - age}
		}
		waits := "not started since " + clock(p.Created)
		if p.Reason != "" {
			waits += ": " + p.Reason
		}
		return RunnerPlaceStep{Waits: waits, Recheck: startLimit - age}
	case p.Listed:
		return RunnerPlaceStep{Recheck: RunnerCheckEvery}
	case p.UnlistedSince.IsZero():
		return RunnerPlaceStep{UnlistedSince: now, Recheck: RunnerUnlistedLimit}
	}
	left := RunnerUnlistedLimit - now.Sub(p.UnlistedSince)
	if left <= 0 {
		return RunnerPlaceStep{Failed: RunnerNotListed}
	}
	return RunnerPlaceStep{UnlistedSince: p.UnlistedSince, Recheck: left}
}
