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

package cloudformation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The fixture aws-lambda-ts-copy: price-fn in the target's region, and
// price-fn-backup-copy, which it depends on, in copyRegion.
const (
	copyFramework = "aws-lambda-ts-copy"
	copyRegion    = "eu-central-1"
	mainStack     = "price-fn"
	copyStack     = "price-fn-backup-copy"
)

// copying is a bootstrapped account, its copyRegion bootstrapped too, and a
// production target of a Unit that copies its backups there.
func (w *world) copying() (*fakeAccount, ports.Target) {
	a, tt := w.bootstrapped()
	w.aws.bootstrap(a.in(copyRegion), w.aws.bootstrapVersion, nil)
	tt.Settings[model.CloudFormationSettingCopyRegions] = copyRegion
	return a, tt
}

// loop runs the deploy loop of the Unit's reconciler for s, State then
// model.NextDeploy then Ship, until the entry settles, and returns its
// report. Every version it ships is in shipped.
func (w *world) loop(t *testing.T, tt ports.Target, s ports.Shipment, approved string) (r model.DeployReport,
	shipped []string) {
	t.Helper()
	ctx := context.Background()
	for range 20 {
		run, err := w.d.State(ctx, tt, s.App, s.Version)
		if err != nil {
			t.Fatalf("State(%s) = %v", s.Version, err)
		}
		f := model.DeployFacts{Unit: mainStack, Target: "prod", Tool: "AWS", TargetFound: true, TargetChecked: true,
			TargetReady: true, Version: s.Version, Approval: model.DeployApprovalRequired, Approved: approved,
			Run: &model.DeployRun{Version: run.Version, Phase: run.Phase, Health: run.Health, URL: run.URL,
				Reason: run.Reason, Message: run.Message}}
		step := model.NextDeploy(f)
		if step.Ship == "" {
			return step.Report, shipped
		}
		if !slices.Contains(shipped, step.Ship) {
			shipped = append(shipped, step.Ship)
		}
		next := s
		next.Version = step.Ship
		if err := w.d.Ship(ctx, tt, next); err != nil {
			t.Fatalf("Ship(%s) = %v", step.Ship, err)
		}
	}
	t.Fatalf("%s hasn't settled after 20 polls", s.Version)
	return r, shipped
}

// With backups.copyToRegion the copy's stack ships to its own region first,
// with that region's bootstrap roles and bucket, and the service stack only
// once it stands (#757).
func TestShipCopyRegion(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, tt := w.copying()
	b := a.in(copyRegion)
	s := shipment(copyFramework, "v1.0.0", fixtureFiles(t, copyFramework))
	ctx := context.Background()
	if err := w.d.Ship(ctx, tt, s); err != nil {
		t.Fatalf("Ship() = %v", err)
	}
	if b.stacks[copyStack] == nil || a.stacks[mainStack] != nil {
		t.Fatal("want the copy's stack started, and the service stack not made yet")
	}
	// The copy's stack finishes on this read; alone it runs nothing.
	st, err := w.d.State(ctx, tt, testApp, s.Version)
	if err != nil || st.Phase == ports.PhaseDeployed || st.Version != "" {
		t.Errorf("State() = %+v, %v with only the copy's stack; want nothing that runs", st, err)
	}
	st = shipUntilDeployed(t, w.d, tt, s)
	if st.URL != "http://price-fn.example" || st.Health != ports.HealthHealthy {
		t.Errorf("State() = %+v, want the service stack's URL and Healthy", st)
	}
	if a.stacks[copyStack] != nil || b.stacks[mainStack] != nil {
		t.Error("a stack is in the other's region")
	}
	inCopy := func(kind string) string { return strings.TrimSuffix(role(a, kind), testRegion) + copyRegion }
	sets := b.appChangeSets()
	if len(sets) != 1 || sets[0].Caller != inCopy("deploy") ||
		aws.ToString(sets[0].In.RoleARN) != inCopy("cfn-exec") ||
		!strings.HasPrefix(aws.ToString(sets[0].In.TemplateURL),
			"https://cdk-hnb659fds-assets-"+a.id+"-"+copyRegion+".s3."+copyRegion+".amazonaws.com/") {
		t.Errorf("change sets in %s = %+v, want one by and as that region's roles, from its bucket", copyRegion, sets)
	}
	if len(b.puts) != 1 || b.puts[0].Caller != inCopy("file-publishing") {
		t.Errorf("puts in %s = %+v, want the copy's template", copyRegion, b.puts)
	}
	for _, st := range []*fakeStack{a.stacks[mainStack], b.stacks[copyStack]} {
		if got := st.tags[model.CloudFormationTagRegions]; got != copyRegion+" "+testRegion {
			t.Errorf("stack %s tag %s = %q, want both regions", st.name, model.CloudFormationTagRegions, got)
		}
		if !st.protected {
			t.Errorf("stack %s has no termination protection", st.name)
		}
	}
	// Shipping it again starts nothing in either region.
	if err := w.d.Ship(ctx, tt, s); err != nil || len(a.appChangeSets()) != 1 || len(b.appChangeSets()) != 1 {
		t.Errorf("Ship() again = %v, %d and %d change sets; want one each", err, len(a.appChangeSets()),
			len(b.appChangeSets()))
	}
}

// Nothing ships to either region before a person approves the version, and a
// new version ships to both (#757).
func TestShipCopyRegionWaitsForApproval(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, tt := w.copying()
	b := a.in(copyRegion)
	files := fixtureFiles(t, copyFramework)
	for i, v := range []string{"v1.0.0", "v1.1.0"} {
		r, shipped := w.loop(t, tt, shipment(copyFramework, v, files), "")
		if r.Reason != model.DeployWaitingForApproval || len(shipped) != 0 || len(b.appChangeSets()) != i ||
			len(a.appChangeSets()) != i {
			t.Fatalf("unapproved %s: %+v, shipped %v; want it to wait and nothing made", v, r, shipped)
		}
		r, shipped = w.loop(t, tt, shipment(copyFramework, v, files), v)
		if r.Phase != model.DeployPhaseDeployed || r.Version != v || !slices.Equal(shipped, []string{v}) {
			t.Fatalf("approved %s: %+v, shipped %v; want it Deployed", v, r, shipped)
		}
	}
}

// The copy region's bootstrap is checked before anything is made anywhere,
// and named with its command when it is missing or too old. The factory
// never makes one there, though the credential may (#757).
func TestShipCopyRegionBootstrapMissing(t *testing.T) {
	t.Parallel()
	files := fixtureFiles(t, copyFramework)
	for name, version := range map[string]int{"missing": 0, "outdated": 5} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			a, tt := w.account("AKIAUSER", "production", true)
			tt.Settings[model.CloudFormationSettingCopyRegions] = copyRegion
			b := a.in(copyRegion)
			if version > 0 {
				w.aws.bootstrap(b, version, nil)
			}
			s := shipment(copyFramework, "v1.0.0", files)
			err := w.d.Ship(context.Background(), tt, s)
			if !errors.Is(err, ports.ErrPrerequisiteMissing) ||
				!strings.Contains(err.Error(), "cdk bootstrap aws://"+a.id+"/"+copyRegion) ||
				!strings.Contains(err.Error(), "copyToRegion") {
				t.Errorf("Ship() = %v, want ErrPrerequisiteMissing with the command and the setting", err)
			}
			if len(a.changeSets)+len(b.changeSets)+len(a.puts)+len(b.puts) != 0 {
				t.Error("Ship made something before the copy region was bootstrapped")
			}
			// Its owner runs the command: the next poll goes on.
			w.aws.bootstrap(b, w.aws.bootstrapVersion, nil)
			shipUntilDeployed(t, w.d, tt, s)
		})
	}
}

// A copy stack that fails is the deploy's failure, its region named, and
// the service stack keeps what it runs (#757).
func TestShipCopyRegionStackFails(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, tt := w.copying()
	b := a.in(copyRegion)
	shipUntilDeployed(t, w.d, tt, shipment("aws-lambda-ts", "v1.0.0", fixtureFiles(t, "aws-lambda-ts")))
	b.fail[copyStack] = true
	s := shipment(copyFramework, "v1.1.0", fixtureFiles(t, copyFramework))
	r, _ := w.loop(t, tt, s, s.Version)
	if r.Phase != model.DeployPhaseFailed || r.Reason != model.DeployReasonRolledBack ||
		!strings.Contains(r.Message, copyStack+" in "+copyRegion) {
		t.Errorf("report = %+v, want RolledBack naming the stack and its region", r)
	}
	if got := a.stacks[mainStack].tags[model.CloudFormationTagVersion]; got != "v1.0.0" {
		t.Errorf("the service stack runs %s, want v1.0.0 left alone", got)
	}
	// Going back to the version that runs is done: it has no copy stack.
	r, shipped := w.loop(t, tt, shipment("aws-lambda-ts", "v1.0.0", fixtureFiles(t, "aws-lambda-ts")), "v1.0.0")
	if r.Phase != model.DeployPhaseDeployed || len(shipped) != 0 {
		t.Errorf("back at v1.0.0: %+v, shipped %v; want Deployed at once", r, shipped)
	}
}

// When the service stack's update rolls back after the copy's went through,
// the deploy failed; wanting the old version again brings the copy's stack
// back to it, and the failed version is never shipped again (#757).
func TestCopyRegionRollback(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, tt := w.copying()
	b := a.in(copyRegion)
	files := fixtureFiles(t, copyFramework)
	w.loop(t, tt, shipment(copyFramework, "v1.0.0", files), "v1.0.0")
	a.fail[mainStack] = true
	r, _ := w.loop(t, tt, shipment(copyFramework, "v1.1.0", files), "v1.1.0")
	if r.Phase != model.DeployPhaseFailed || r.Reason != model.DeployReasonRolledBack {
		t.Fatalf("v1.1.0: %+v, want RolledBack", r)
	}
	if got := b.stacks[copyStack].tags[model.CloudFormationTagVersion]; got != "v1.1.0" {
		t.Fatalf("the copy's stack is at %s, want v1.1.0: this test rolls it back", got)
	}
	r, shipped := w.loop(t, tt, shipment(copyFramework, "v1.0.0", files), "v1.0.0")
	if r.Phase != model.DeployPhaseDeployed || r.Version != "v1.0.0" || !slices.Equal(shipped, []string{"v1.0.0"}) {
		t.Errorf("back to v1.0.0: %+v, shipped %v; want only v1.0.0 shipped and Deployed", r, shipped)
	}
	if got := b.stacks[copyStack].tags[model.CloudFormationTagVersion]; got != "v1.0.0" {
		t.Errorf("the copy's stack is at %s, want v1.0.0", got)
	}
}

// A copy stack an earlier release left, which the factory never deletes,
// doesn't hold a release without one; while the service stack still names
// its region, State reads it with the setting gone (#757).
func TestCopyRegionDropped(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, tt := w.copying()
	b := a.in(copyRegion)
	w.loop(t, tt, shipment(copyFramework, "v1.0.0", fixtureFiles(t, copyFramework)), "v1.0.0")
	for _, setting := range []string{"", copyRegion} {
		tt.Settings[model.CloudFormationSettingCopyRegions] = setting
		if st, err := w.d.State(context.Background(), tt, testApp, "v1.0.0"); err != nil ||
			st.Phase != ports.PhaseDeployed {
			t.Errorf("State(v1.0.0) with setting %q = %+v, %v; want Deployed", setting, st, err)
		}
	}
	r, _ := w.loop(t, tt, shipment("aws-lambda-ts", "v1.1.0", fixtureFiles(t, "aws-lambda-ts")), "v1.1.0")
	if r.Phase != model.DeployPhaseDeployed || r.Version != "v1.1.0" {
		t.Errorf("v1.1.0 without a copy: %+v, want Deployed", r)
	}
	// Its version is no deploy under way: going back to it takes an approval.
	r, shipped := w.loop(t, tt, shipment(copyFramework, "v1.0.0", fixtureFiles(t, copyFramework)), "v1.1.0")
	if r.Reason != model.DeployWaitingForApproval || len(shipped) != 0 {
		t.Errorf("back to v1.0.0 unapproved: %+v, shipped %v; want it to wait", r, shipped)
	}
	if b.stacks[copyStack] == nil {
		t.Error("the copy's stack was deleted")
	}
	if _, ok := a.stacks[mainStack].tags[model.CloudFormationTagRegions]; ok {
		t.Error("a release in one region carries the regions tag")
	}
}

// A region the account can't use is said by name, by State and Ship (#757).
func TestCopyRegionClosed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, tt := w.copying()
	a.in(copyRegion).closed = true
	s := shipment(copyFramework, "v1.0.0", fixtureFiles(t, copyFramework))
	_, err := w.d.State(context.Background(), tt, testApp, s.Version)
	if !errors.Is(err, ports.ErrCredentialRefused) || !strings.Contains(err.Error(), copyRegion) {
		t.Errorf("State() = %v, want ErrCredentialRefused naming the region", err)
	}
	err = w.d.Ship(context.Background(), tt, s)
	if !errors.Is(err, ports.ErrCredentialRefused) || !strings.Contains(err.Error(), copyRegion) {
		t.Errorf("Ship() = %v, want ErrCredentialRefused naming the region", err)
	}
	if len(a.changeSets) != 0 {
		t.Error("Ship made something in the target's region")
	}
}
