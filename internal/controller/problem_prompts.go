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
	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// problemPrompts returns the Problem's prompts where its status counts them:
// every prompt written, the retired ones empty (model.PlacedPrompts).
func problemPrompts(problem *factoryv1beta1.Problem) []string {
	return model.PlacedPrompts(int(problem.Spec.PromptsRetired), problem.Spec.Prompts)
}

// takenPrompts returns the prompts the running or last round took that the
// last applied round hadn't planned.
func takenPrompts(problem *factoryv1beta1.Problem) []string {
	prompts := problemPrompts(problem)
	return model.RoundPrompts(prompts[:min(max(int(problem.Status.RoundPrompts), 0), len(prompts))],
		int(problem.Status.PromptsPlanned))
}
