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
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
)

// scaffoldedDomains are the Domains the scaffold wrote, as it passed them to
// the templates: status.scaffoldedDomains, sorted and unique. They are
// recorded, never inferred from scaffoldedFrom: a changed choice or a Domain
// sharing a name with a Connector would otherwise be misread (#1757). An
// adopted Unit has the ones its Standard's files were found rendered
// with (#42).
func scaffoldedDomains(status *factoryv1beta1.UnitStatus) []string {
	names := slices.Clone(status.ScaffoldedDomains)
	slices.Sort(names)
	return slices.Compact(names)
}

// reportDomainsApplied sets DomainsApplied on a Ready Unit: True when its
// Problem names the Domains it was scaffolded with, False with
// AddedAfterScaffold when they differ (a Domain is written once, at the
// scaffold), absent when the Problem names none and none was scaffolded.
func reportDomainsApplied(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus,
	problem *factoryv1beta1.Problem) {
	have, wanted := scaffoldedDomains(status), modelfacts.DomainNames(problem)
	if len(have) == 0 && len(wanted) == 0 {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionDomainsApplied)
		return
	}
	added, removed := model.DomainsDiff(have, wanted)
	if len(added) == 0 && len(removed) == 0 {
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionDomainsApplied,
			metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold, "")
		return
	}
	var parts []string
	if len(added) > 0 {
		parts = append(parts, "added after the scaffold: "+strings.Join(added, ", "))
	}
	if len(removed) > 0 {
		parts = append(parts, "removed since the scaffold: "+strings.Join(removed, ", "))
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionDomainsApplied,
		metav1.ConditionFalse, factoryv1beta1.ReasonAddedAfterScaffold,
		fmt.Sprintf("Domains %s; scaffolding happens once", strings.Join(parts, "; ")))
}

// reportConnectorsApplied sets Applied on a Unit that names Connectors:
// Unknown until it is scaffolded, then True when its scaffold applied each,
// False with AddedAfterScaffold naming the ones it didn't (a Connector is
// applied once, at the scaffold). It is absent when the Unit names none.
func reportConnectorsApplied(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus) {
	named := modelfacts.ConnectorNames(unit)
	if len(named) == 0 {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionApplied)
		return
	}
	scaffolded := status.Phase == factoryv1beta1.UnitReady
	if !scaffolded {
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionApplied, metav1.ConditionUnknown,
			factoryv1beta1.ReasonWaiting, "the Connectors are applied when the Unit is scaffolded")
		return
	}
	added := model.ConnectorsAddedAfterScaffold(scaffolded, named, status.AppliedConnectors)
	if len(added) == 0 {
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionApplied, metav1.ConditionTrue,
			factoryv1beta1.ReasonAppliedAtScaffold, "the Connectors were part of the scaffold")
		return
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionApplied, metav1.ConditionFalse,
		factoryv1beta1.ReasonAddedAfterScaffold,
		fmt.Sprintf("Connectors added after the scaffold: %s; scaffolding happens once", strings.Join(added, ", ")))
}
