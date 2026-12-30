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

package v1beta1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// ProjectSpec defines the desired state of Project.
type ProjectSpec struct {
	// displayName is a human-friendly name for the project.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// description tells what the project is about.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// license is the SPDX id of the license the project's Units are
	// scaffolded with: the operator writes its text as each repository's
	// LICENSE. A Unit's own spec.license overrides it. It is read at
	// scaffold only: changing it later rewrites nothing, and a Unit
	// already scaffolded gets its license by a commit. No default: with none
	// set, a Unit is scaffolded without a LICENSE.
	// +optional
	License License `json:"license,omitempty"`

	// layout is how the namespace's Problems lay their Units out in
	// repositories when a Problem sets none: monorepo, the default, or
	// multirepo.
	// +optional
	Layout Layout `json:"layout,omitempty"`

	// preferences are how the person likes solutions built, in plain
	// sentences, such as "TypeScript for anything with a UI": the planner of
	// each Problem that states none follows them.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=300
	// +listType=atomic
	// +optional
	Preferences []string `json:"preferences,omitempty"`

	// templateDrafts says whether a round that lacks a Framework has one drafted
	// by an agent and proven, for a person to accept: On, the default, or
	// Off, which stops the round with a question as before. On costs nothing
	// while the installed Frameworks fit, and at most three tries when
	// none does, in the Problem's daily budget.
	// +optional
	TemplateDrafts TemplateDrafts `json:"templateDrafts,omitempty"`

	// dailyBudgetUSD is the most that the agent runs of all the project's apps
	// may cost together in a UTC day, in US dollars: what a Problem's
	// dailyBudgetUSD counts, for every Problem of the project. Once they cost
	// that much no further run starts, reason OverProjectDailyBudget, until the
	// next day or until this is raised; a run under way goes on to its end, so
	// the day can cost more by the runs under way at that moment. A run whose
	// cost isn't known counts as free. A Problem's own budget holds beside it:
	// the one that is spent first stops the app. Unset means no limit.
	// +kubebuilder:validation:Minimum=1
	// +optional
	DailyBudgetUSD int32 `json:"dailyBudgetUSD,omitempty"`

	// starter has the install put in the project what a project needs to work:
	// Default is what the chart gives the projects its values name, an
	// organization on its Git host with the token for it, the GitProvider, the
	// catalog and the agents, or the catalog alone when the chart runs no Git host. A
	// Job of the install does it, once and again after every upgrade; the condition
	// Started says how far it is. Only for a project whose namespace was made for it, with the
	// label factory.thopus.io/made-in=ui. Unset does nothing, and taking it
	// away leaves what is there and ends the updates.
	// +optional
	Starter ProjectStarter `json:"starter,omitempty"`
}

// ProjectStarter is what the install puts in a new project.
// +kubebuilder:validation:Enum=Default
type ProjectStarter string

// ProjectStarterDefault is what the chart gives the projects of its values.
const ProjectStarterDefault ProjectStarter = "Default"

// TemplateDrafts turns the drafting of missing templates on or off.
// +kubebuilder:validation:Enum=On;Off
type TemplateDrafts string

// The values of a Project's templateDrafts.
const (
	TemplateDraftsOn  TemplateDrafts = "On"
	TemplateDraftsOff TemplateDrafts = "Off"
)

// Layout is how a Problem's Units are laid out in repositories.
// +kubebuilder:validation:Enum=monorepo;multirepo
type Layout string

// Layouts.
const (
	// LayoutMonorepo puts a Problem's Units in one repository, each in its
	// folder.
	LayoutMonorepo Layout = "monorepo"
	// LayoutMultirepo gives each Unit its own repository.
	LayoutMultirepo Layout = "multirepo"
)

// ConditionFenceEnforced says whether the cluster enforces the NetworkPolicies
// that fence agents (#778): True once a check found it, False when it ignores
// them, Unknown while thopus can't tell.
const ConditionFenceEnforced = "FenceEnforced"

// ProjectStatus rolls up the state of everything in the project.
type ProjectStatus struct {
	// factory is the operator that last reconciled the Project: its version
	// and the Helm chart's it was installed with. The UI compares them with
	// its own.
	// +optional
	Factory *FactoryVersions `json:"factory,omitempty"`

	// dailySpend is what the agent runs of all the project's apps cost today,
	// while spec.dailyBudgetUSD is set.
	// +optional
	DailySpend *ProblemDailySpend `json:"dailySpend,omitempty"`

	// starter is the operator's record of the Job that spec.starter asks for.
	// +optional
	Starter *ProjectStarterStatus `json:"starter,omitempty"`

	// conditions represent the current state of the Project. WithinDailyBudget
	// says whether today's agent runs may still start, while
	// spec.dailyBudgetUSD is set. Started says whether the install has put in
	// the project what spec.starter asks for, and what to do when it couldn't.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// ConditionStarted says how far the project's starter is (spec.starter): True
// once it was put in place, and from then on, also while an upgrade's is
// under way or after one failed. Absent without a starter.
const ConditionStarted = "Started"

// ProjectStarterStatus is the last Job of a project's starter.
type ProjectStarterStatus struct {
	// job is the Job's name, in the namespace where the install runs it. It is
	// written before the Job is made, so that a project never has two at once.
	// +optional
	Job string `json:"job,omitempty"`

	// result is how that Job ended: Succeeded or Failed. Empty while it hasn't.
	// +kubebuilder:validation:Enum=Succeeded;Failed
	// +optional
	Result string `json:"result,omitempty"`

	// startedAt is when a Job first succeeded: the project works since then.
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`
}

// How a starter's Job ended.
const (
	StarterSucceeded = "Succeeded"
	StarterFailed    = "Failed"
)

// FactoryVersions are the versions of the factory running in the cluster.
type FactoryVersions struct {
	// operatorVersion is the operator's release, "dev" for an unreleased build.
	// +optional
	OperatorVersion string `json:"operatorVersion,omitempty"`

	// chartVersion is the Helm chart's version the operator was installed
	// with, empty when it wasn't installed by the chart.
	// +optional
	ChartVersion string `json:"chartVersion,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories=thopus
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// Project is the whole story, one per namespace. Its name equals the namespace.
type Project struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Project
	// +optional
	Spec ProjectSpec `json:"spec"`

	// status defines the observed state of Project
	// +optional
	Status ProjectStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ProjectList contains a list of Project
type ProjectList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Project `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Project{}, &ProjectList{})
		return nil
	})
}
