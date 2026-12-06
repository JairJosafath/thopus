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

package modelfacts

import (
	"cmp"
	"fmt"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// A plan's objects there and back (docs/plans/no-cluster.md, decision 4;
// #293): the Problem reconciler and thopus plan read a Problem's Units
// as model.PlanObjects with StoryObjects, and turn a plan's object into the
// API's with StoryObject and CopyStoryText, so a plan applied without a
// cluster changes what the operator's round would.

// APIObject is one of the API's objects: the method set of
// controller-runtime's client.Object, which this package does not import.
type APIObject interface {
	metav1.Object
	runtime.Object
}

// Story is a Problem's Units, the kind a plan writes, as the caller read
// them.
type Story struct {
	Units []factoryv1beta1.Unit
}

// StoryObjects are the story's Units as a plan's objects, in the order the
// story lists them.
func StoryObjects(s Story) []model.PlanObject {
	out := make([]model.PlanObject, 0, len(s.Units))
	for i := range s.Units {
		o := &s.Units[i]
		spec, picked := o.Spec, o.Choices()
		obj := model.PlanObject{Kind: model.KindUnit, Name: o.Name,
			DisplayName: spec.DisplayName, Description: spec.Description, Problem: spec.ProblemRef.Name,
			Type: string(spec.Type), GitProvider: spec.GitProviderRef.Name, Bundle: picked.Bundle,
			Framework: picked.Framework, Standard: picked.Standard, Compute: picked.Compute, Deployment: picked.Deployment,
			Checks: string(spec.Checks), Operations: PlannedOperations(spec.Operations),
			Connectors: slices.Clone(spec.ConnectorRefs)}
		for _, u := range spec.Uses {
			obj.Uses = append(obj.Uses, model.PlanUse{Unit: u.Unit, Bundles: u.Bundles})
		}
		if p := spec.Place; p != nil {
			obj.Place = &model.PlanPlace{Repository: p.Repository, Path: p.Path}
		}
		out = append(out, obj)
	}
	return out
}

// StoryObject is a plan's Unit as the API's, in namespace ns, part of
// Problem problem when the plan names none.
func StoryObject(ns, problem string, o model.PlanObject) (APIObject, error) {
	if o.Kind != model.KindUnit {
		return nil, fmt.Errorf("a plan doesn't write %s", o.Kind)
	}
	unit := &factoryv1beta1.Unit{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: o.Name},
		Spec: factoryv1beta1.UnitSpec{
			ProblemRef:     factoryv1beta1.LocalRef{Name: cmp.Or(o.Problem, problem)},
			DisplayName:    o.DisplayName,
			Description:    o.Description,
			Type:           factoryv1beta1.UnitType(o.Type),
			GitProviderRef: factoryv1beta1.LocalRef{Name: o.GitProvider},
			BundleRef:      optionalLocalRef(o.Bundle),
			FrameworkRef:   factoryv1beta1.LocalRef{Name: o.Framework},
			StandardRef:    optionalLocalRef(o.Standard),
			ComputeRef:     optionalLocalRef(o.Compute),
			DeploymentRef:  optionalLocalRef(o.Deployment),
			Checks:         factoryv1beta1.ChecksMode(o.Checks),
			Operations:     OperationsSpec(o.Operations),
			ConnectorRefs:  slices.Clone(o.Connectors),
			Uses:           unitUses(o.Uses),
		}}
	if p := o.Place; p != nil {
		unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: p.Repository, Path: p.Path}
	}
	return unit, nil
}

func unitUses(uses []model.PlanUse) []factoryv1beta1.UnitUse {
	if len(uses) == 0 {
		return nil
	}
	out := make([]factoryv1beta1.UnitUse, 0, len(uses))
	for _, u := range uses {
		out = append(out, factoryv1beta1.UnitUse{Unit: u.Unit, Bundles: u.Bundles})
	}
	return out
}

func optionalLocalRef(name string) *factoryv1beta1.LocalRef {
	if name == "" {
		return nil
	}
	return &factoryv1beta1.LocalRef{Name: name}
}

// CopyStoryText copies what a plan may change of an existing Unit from src
// to dst: displayName and description, its checks when the plan sets them,
// and its connectorRefs and uses, which a plan only grows (CheckPlan). Every
// other field of dst, such as a Unit's adopt, license, checkCommand and
// deploy, stays as it is.
func CopyStoryText(dst, src APIObject) {
	d, ok := dst.(*factoryv1beta1.Unit)
	s, ok2 := src.(*factoryv1beta1.Unit)
	if !ok || !ok2 {
		return
	}
	d.Spec.DisplayName, d.Spec.Description = s.Spec.DisplayName, s.Spec.Description
	if s.Spec.Checks != "" {
		d.Spec.Checks = s.Spec.Checks
	}
	d.Spec.ConnectorRefs, d.Spec.Uses = slices.Clone(s.Spec.ConnectorRefs), slices.Clone(s.Spec.Uses)
}

// PlannedOperations is an existing Unit's block as a plan's object
// carries it, nil when spec has none, so a plan applied again matches it.
func PlannedOperations(spec *factoryv1beta1.OperationsSpec) *model.OperationsChoices {
	if spec == nil {
		return nil
	}
	c := OperationsChoices(spec)
	return &c
}

// OperationsSpec is a plan's block as spec.operations writes it: only the
// fields the plan set, so the factory's defaults stay its own; nil is nil.
func OperationsSpec(c *model.OperationsChoices) *factoryv1beta1.OperationsSpec {
	if c == nil {
		return nil
	}
	spec := &factoryv1beta1.OperationsSpec{}
	if c.RetentionDays != nil || c.CopyToRegion != "" {
		spec.Backups = &factoryv1beta1.OperationsBackups{RetentionDays: c.RetentionDays, CopyToRegion: c.CopyToRegion}
	}
	if c.RPO != "" || c.RTO != "" {
		spec.Recovery = &factoryv1beta1.OperationsRecovery{RPO: c.RPO, RTO: c.RTO}
	}
	if c.Email != "" {
		spec.Alerts = &factoryv1beta1.OperationsAlerts{Email: c.Email}
	}
	return spec
}

// Catalog is every catalog entry of objs, side by side in layer order.
func Catalog(objs Objects) []model.CatalogEntry {
	out := make([]model.CatalogEntry, 0, len(objs.Frameworks)+len(objs.Standards)+len(objs.Computes)+
		len(objs.Deployments)+len(objs.Connectors)+len(objs.Domains))
	for i := range objs.Frameworks {
		out = append(out, CatalogEntry(model.SideFramework, &objs.Frameworks[i]))
	}
	for i := range objs.Standards {
		out = append(out, CatalogEntry(model.SideStandard, &objs.Standards[i]))
	}
	for i := range objs.Computes {
		out = append(out, CatalogEntry(model.SideCompute, &objs.Computes[i]))
	}
	for i := range objs.Deployments {
		out = append(out, CatalogEntry(model.SideDeployment, &objs.Deployments[i]))
	}
	for i := range objs.Connectors {
		out = append(out, CatalogEntry(model.SideConnector, &objs.Connectors[i]))
	}
	for i := range objs.Domains {
		out = append(out, CatalogEntry(model.SideDomain, &objs.Domains[i]))
	}
	return out
}

// Bundles are the Bundles as the entry names each picks, the way the
// operator expands a Unit's bundleRef.
func Bundles(bundles []factoryv1beta1.Bundle) []model.Bundle {
	out := make([]model.Bundle, 0, len(bundles))
	for _, b := range bundles {
		out = append(out, model.Bundle{Name: b.Name, Description: b.Spec.Description, Framework: b.Spec.FrameworkRef.Name,
			Standard: refName(b.Spec.StandardRef), Compute: refName(b.Spec.ComputeRef),
			Deployment: refName(b.Spec.DeploymentRef)})
	}
	return out
}

// planLabelColor is the color of a label a plan asks for that the factory
// doesn't define.
const planLabelColor = "#ededed"

// IssueLabels are the factory's labels, as a repository's issues need them.
func IssueLabels() []ports.Label {
	labels := append(model.StatusLabels(), model.UrgentLabel(), model.RiskLabel())
	out := make([]ports.Label, 0, len(labels))
	for _, l := range labels {
		out = append(out, ports.Label{Name: l.Name, Color: l.Color, Description: l.Description, Exclusive: l.Exclusive})
	}
	return out
}

// PlanIssueLabels are the labels a plan's issues need: the factory's, and
// any other the plan asked for.
func PlanIssueLabels(issues []model.PlanIssue) []ports.Label {
	labels := IssueLabels()
	for _, issue := range issues {
		for _, name := range model.ProblemIssueLabels(issue.Labels) {
			switch {
			case slices.ContainsFunc(labels, func(l ports.Label) bool { return l.Name == name }):
			case name == model.LabelByHand:
				l := model.ByHandLabel()
				labels = append(labels,
					ports.Label{Name: l.Name, Color: l.Color, Description: l.Description, Exclusive: l.Exclusive})
			default:
				labels = append(labels, ports.Label{Name: name, Color: planLabelColor})
			}
		}
	}
	return labels
}
