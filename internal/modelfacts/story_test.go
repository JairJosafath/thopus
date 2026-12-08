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

package modelfacts_test

import (
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/api/equality"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
)

func TestStoryObjectWritesOnlyThePlannedOperations(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		in   *model.OperationsChoices
		want *factoryv1beta1.OperationsSpec
	}{
		{"left out", nil, nil},
		{"one field", &model.OperationsChoices{RPO: "15m"},
			&factoryv1beta1.OperationsSpec{Recovery: &factoryv1beta1.OperationsRecovery{RPO: "15m"}}},
		{"a zero retention is a choice", &model.OperationsChoices{RetentionDays: new(int32(0)), Email: "a@b.io"},
			&factoryv1beta1.OperationsSpec{Backups: &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(0))},
				Alerts: &factoryv1beta1.OperationsAlerts{Email: "a@b.io"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			obj, err := modelfacts.StoryObject("shop", "core", model.PlanObject{Kind: model.KindUnit, Name: "api",
				Operations: tt.in})
			if err != nil {
				t.Fatal(err)
			}
			got := obj.(*factoryv1beta1.Unit).Spec.Operations
			if !equality.Semantic.DeepEqual(got, tt.want) {
				t.Errorf("spec.operations = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// #293: a plan's Unit, made into the API's and read back as a plan's, is
// the Unit it was: thopus plan and the Problem round write and read the
// Units through these two functions.
func TestStoryObjectsReadBackStoryObject293(t *testing.T) {
	t.Parallel()
	objects := []model.PlanObject{
		{Kind: model.KindUnit, Name: "web", Problem: "core", Type: model.TypeStaticSite,
			GitProvider: "forge", Framework: "astro", Standard: "ts", Checks: model.ChecksBeforeRelease,
			Operations: &model.OperationsChoices{RPO: "15m"}, Uses: []model.PlanUse{{Unit: "api", Bundles: true}}},
		{Kind: model.KindUnit, Name: "api", Problem: "core", Type: model.TypeService,
			GitProvider: "forge", Bundle: "go-service", Connectors: []string{"postgres"}},
	}
	var story modelfacts.Story
	for _, o := range objects {
		obj, err := modelfacts.StoryObject("shop", "core", o)
		if err != nil {
			t.Fatal(err)
		}
		if obj.GetNamespace() != "shop" || obj.GetName() != o.Name {
			t.Errorf("%s is %s/%s", o.Ref(), obj.GetNamespace(), obj.GetName())
		}
		story.Units = append(story.Units, *obj.(*factoryv1beta1.Unit))
	}
	if got := modelfacts.StoryObjects(story); !reflect.DeepEqual(got, objects) {
		t.Errorf("read back as\n%+v\nwant\n%+v", got, objects)
	}
	if _, err := modelfacts.StoryObject("shop", "core", model.PlanObject{Kind: "Crew", Name: "web"}); err == nil {
		t.Error("a Crew was made from a plan's object")
	}
	// A plan's Unit that names no Problem is the plan's Problem's.
	obj, err := modelfacts.StoryObject("shop", "core", model.PlanObject{Kind: model.KindUnit, Name: "cli"})
	if err != nil || obj.(*factoryv1beta1.Unit).Spec.ProblemRef.Name != "core" {
		t.Errorf("a Unit with no problemRef made %+v, %v", obj, err)
	}
}

// #293: CopyStoryText changes only the text, a set checks and the
// connectorRefs and uses a plan grows; a Unit's adopt, license,
// checkCommand, deploy and operations stay as they are.
func TestCopyStoryTextKeepsWhatAPlanCantWrite293(t *testing.T) {
	t.Parallel()
	ops := &factoryv1beta1.OperationsSpec{Alerts: &factoryv1beta1.OperationsAlerts{Email: "ops@shop.io"}}
	existing := &factoryv1beta1.Unit{Spec: factoryv1beta1.UnitSpec{DisplayName: "Web", Description: "old",
		Adopt: true, License: "MIT", CheckCommand: "make check", Checks: factoryv1beta1.ChecksMode(model.ChecksEveryChange),
		Deploy: []factoryv1beta1.UnitDeploy{{Target: "prod"}}, Operations: ops}}
	want := existing.DeepCopy()
	want.Spec.Description, want.Spec.Checks = "new", factoryv1beta1.ChecksMode(model.ChecksBeforeRelease)
	want.Spec.ConnectorRefs = []string{"postgres"}
	want.Spec.Uses = []factoryv1beta1.UnitUse{{Unit: "api"}}
	plan, err := modelfacts.StoryObject("shop", "core", model.PlanObject{Kind: model.KindUnit, Name: "web",
		DisplayName: "Web", Description: "new", Checks: model.ChecksBeforeRelease,
		Connectors: []string{"postgres"}, Uses: []model.PlanUse{{Unit: "api"}}})
	if err != nil {
		t.Fatal(err)
	}
	modelfacts.CopyStoryText(existing, plan)
	if !equality.Semantic.DeepEqual(existing, want) {
		t.Errorf("copied to\n%+v\nwant\n%+v", existing.Spec, want.Spec)
	}

	// A plan that leaves checks out leaves them alone.
	plan.(*factoryv1beta1.Unit).Spec.Checks = ""
	modelfacts.CopyStoryText(existing, plan)
	if existing.Spec.Checks != factoryv1beta1.ChecksMode(model.ChecksBeforeRelease) {
		t.Errorf("checks are %q", existing.Spec.Checks)
	}
}
