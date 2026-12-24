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
	"testing"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// A cloudFormation target may ship to the region the Unit copies its backups
// to, as its spec asks and as its repository still has it, in production
// only (#757).
func TestUnitTargetCopyRegions(t *testing.T) {
	t.Parallel()
	operations := func(region string) *factoryv1beta1.OperationsSpec {
		return &factoryv1beta1.OperationsSpec{Backups: &factoryv1beta1.OperationsBackups{CopyToRegion: region}}
	}
	for _, tt := range []struct {
		name         string
		tier         factoryv1beta1.DeployTier
		spec, status *factoryv1beta1.OperationsSpec
		want         string
	}{
		{"asked for", model.DeployTierProduction, operations("eu-central-1"), nil, "eu-central-1"},
		{"changed, its update not merged yet", model.DeployTierProduction, operations("us-east-1"),
			operations("eu-central-1"), "eu-central-1 us-east-1"},
		{"no copy", model.DeployTierProduction, nil, nil, ""},
		{"development", model.DeployTierDevelopment, operations("eu-central-1"), operations("eu-central-1"), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dt := newCloudFormationTarget("webshop", "prod", "prod-aws", "")
			dt.Spec.Tier = tt.tier
			unit := &factoryv1beta1.Unit{Spec: factoryv1beta1.UnitSpec{Operations: tt.spec},
				Status: factoryv1beta1.UnitStatus{Operations: tt.status}}
			got := unitTarget(dt, unit).Settings
			if got[model.CloudFormationSettingCopyRegions] != tt.want || got[model.CloudFormationSettingRegion] != "eu-west-1" {
				t.Errorf("settings = %v, want copyRegions %q", got, tt.want)
			}
		})
	}
}
