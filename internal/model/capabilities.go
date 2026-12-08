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

// Capabilities is what a runtime that runs the engine's loops does
// (internal/engine): the operator merges an approved Task itself. A
// runtime that merges nothing leaves each approved pull request to a
// person, and the Task waits, ReasonPersonMerges; the engine's tests run
// it so to stop a Task before its merge.
type Capabilities struct {
	// Merges means the runtime merges an approved Task (else PersonMerges).
	Merges bool
}

// ReasonPersonMerges: the runtime merges nothing; a person merges each
// approved pull request.
const ReasonPersonMerges = "PersonMerges"

// OperatorCapabilities are the operator's: it merges.
func OperatorCapabilities() Capabilities {
	return Capabilities{Merges: true}
}
