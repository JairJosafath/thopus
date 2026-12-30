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

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced,categories=thopus;c4catalog
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Display Name",type=string,JSONPath=".spec.displayName"
// +kubebuilder:printcolumn:name="Types",type=string,JSONPath=".spec.supportedTypes"
// +kubebuilder:printcolumn:name="Ref",type=string,JSONPath=".spec.template.ref"
// +kubebuilder:printcolumn:name="Deploys Itself",type=boolean,JSONPath=".spec.deploysItself",priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// Framework is a catalog entry: the language, framework and tooling of a Unit.
// It is owned by the Project.
type Framework struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the template and the Unit types it supports
	// +required
	Spec FrameworkSpec `json:"spec"`
}

// FrameworkSpec is a catalog entry that can also be its Unit's deployment.
type FrameworkSpec struct {
	CatalogEntrySpec `json:",inline"`

	// deploysItself says the template carries its own deployment, such as a
	// CDK app that builds and runs the Unit on AWS. A Unit with this
	// Framework takes no Compute and no Deployment but gitea-release, which
	// ships its cloud assembly; the operator fails one that names another.
	// +optional
	DeploysItself bool `json:"deploysItself,omitempty"`

	// readsOperations says the template at spec.template.ref renders
	// infra/operations.ts from a Unit's spec.operations. A Unit with
	// a Framework that doesn't gets no OperationsApplied condition, and with a
	// block set reports it False, NotReadByFramework; a Problem's planner
	// refuses operations on such a Unit.
	// +optional
	ReadsOperations bool `json:"readsOperations,omitempty"`

	// signedCalls says a Unit of this Framework runs on AWS and takes only
	// requests signed with AWS credentials, and that the template renders the
	// Units in a cluster that use it into infra/operations.ts, from which its
	// stack makes each an IAM role that may call it and nothing else. It needs
	// readsOperations.
	// +optional
	SignedCalls bool `json:"signedCalls,omitempty"`

	// releasesFiles says that what the template builds is also worth
	// downloading, such as a game in the browser that people host elsewhere. A
	// Unit with this Framework may name the Deployment that releases files
	// whatever its type, and its release then holds what its make dist writes.
	// Without it, that Deployment refuses a Unit of a type that is served or
	// run, unless the Framework deploys itself.
	// +optional
	ReleasesFiles bool `json:"releasesFiles,omitempty"`

	// testEnvironments names the TestEnvironments, such as browser, that
	// the runs of its Units' Tasks get when the project has them
	// (docs/plans/done/test-environments.md, T2). One the project lacks gives the
	// Unit TestEnvironments=False, NotInProject, and the runs go on
	// without it; an issue labelled env/<name> asks for one it can't do
	// without.
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:Pattern=`^[a-z]([-a-z0-9]{0,30}[a-z0-9])?$`
	// +listType=set
	// +optional
	TestEnvironments []string `json:"testEnvironments,omitempty"`
}

// +kubebuilder:object:root=true

// FrameworkList contains a list of Framework
type FrameworkList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Framework `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Framework{}, &FrameworkList{})
		return nil
	})
}
