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

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPlaceConflict(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	stack := func(name, repo, path string, at time.Duration) PlacedUnit {
		return PlacedUnit{Name: name, Repository: repo, Path: path, Created: t0.Add(at),
			Problem: "shop", GitProvider: "forge", Standard: "python-standard", Deployment: "k8s-manifests"}
	}
	cases := []struct {
		name   string
		self   PlacedUnit
		others []PlacedUnit
		reason string
		names  []string
	}{
		{name: "alone", self: stack("orders", "shop", "orders", 0)},
		{name: "two folders share one repository", self: stack("orders", "shop", "orders", time.Second),
			others: []PlacedUnit{stack("catalog", "shop", "catalog", 0)}},
		{name: "another repository", self: stack("orders", "orders", "", time.Second),
			others: []PlacedUnit{stack("catalog", "shop", "", 0)}},
		{name: "the same folder", self: stack("orders", "shop", "api", time.Second),
			others: []PlacedUnit{stack("catalog", "shop", "api", 0)}, reason: PlaceOverlaps,
			names: []string{"orders", "catalog", "folder api"}},
		{name: "inside another's folder", self: stack("orders", "shop", "api/orders", time.Second),
			others: []PlacedUnit{stack("catalog", "shop", "api", 0)}, reason: PlaceOverlaps},
		{name: "a root Unit holds every folder", self: stack("orders", "shop", "orders", time.Second),
			others: []PlacedUnit{stack("catalog", "shop", "", 0)}, reason: PlaceOverlaps, names: []string{"the root"}},
		{name: "a later root Unit", self: stack("orders", "shop", "", time.Second),
			others: []PlacedUnit{stack("catalog", "shop", "catalog", 0)}, reason: PlaceOverlaps},
		{name: "the first keeps its place", self: stack("catalog", "shop", "api", 0),
			others: []PlacedUnit{stack("orders", "shop", "api", time.Second)}},
		{name: "same second, the name that sorts first keeps it", self: stack("b", "shop", "api", 0),
			others: []PlacedUnit{stack("a", "shop", "api", 0)}, reason: PlaceOverlaps},
		{name: "a scaffolded Unit keeps its place against one created before it", self: stack("a", "shop", "api", 0),
			others: []PlacedUnit{func() PlacedUnit {
				u := stack("b", "shop", "api", time.Second)
				u.Scaffolded = true
				return u
			}()}, reason: PlaceOverlaps},
		{name: "another Standard", self: func() PlacedUnit {
			u := stack("storefront", "shop", "web", time.Second)
			u.Standard = "ts-standard"
			return u
		}(), others: []PlacedUnit{stack("catalog", "shop", "catalog", 0)}, reason: StackDiffers,
			names: []string{"storefront", "catalog", "Standard ts-standard", "python-standard"}},
		{name: "another Problem", self: func() PlacedUnit {
			u := stack("orders", "shop", "orders", time.Second)
			u.Problem = "billing"
			return u
		}(), others: []PlacedUnit{stack("catalog", "shop", "catalog", 0)}, reason: StackDiffers,
			names: []string{"Problem billing"}},
		{name: "no Deployment where the first has one", self: func() PlacedUnit {
			u := stack("orders", "shop", "orders", time.Second)
			u.Deployment = ""
			return u
		}(), others: []PlacedUnit{stack("catalog", "shop", "catalog", 0)}, reason: StackDiffers,
			names: []string{"Deployment none"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reason, message := PlaceConflict(tc.self, tc.others)
			if reason != tc.reason {
				t.Fatalf("PlaceConflict() = %q, %q; want reason %q", reason, message, tc.reason)
			}
			for _, n := range tc.names {
				if !strings.Contains(message, n) {
					t.Errorf("message %q doesn't name %q", message, n)
				}
			}
		})
	}
}

func TestWaitsFor(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	at := func(name, path string, d time.Duration, scaffolded bool) PlacedUnit {
		return PlacedUnit{Name: name, Repository: "shop", Path: path, Created: t0.Add(d), Scaffolded: scaffolded}
	}
	for _, tc := range []struct {
		name   string
		self   PlacedUnit
		others []PlacedUnit
		want   string
	}{
		{"alone", at("b", "b", 0, false), nil, ""},
		{"an earlier Unit still scaffolding", at("b", "b", time.Second, false),
			[]PlacedUnit{at("a", "a", 0, false)}, "a"},
		{"the earliest of two", at("c", "c", 2*time.Second, false),
			[]PlacedUnit{at("b", "b", time.Second, false), at("a", "a", 0, false)}, "a"},
		{"an earlier Unit already scaffolded", at("b", "b", time.Second, false),
			[]PlacedUnit{at("a", "a", 0, true)}, ""},
		{"a later Unit", at("a", "a", 0, false), []PlacedUnit{at("b", "b", time.Second, false)}, ""},
		{"same second: the name first", at("b", "b", 0, false), []PlacedUnit{at("a", "a", 0, false)}, "a"},
	} {
		if got := WaitsFor(tc.self, tc.others); got != tc.want {
			t.Errorf("%s: WaitsFor = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestUnitTags(t *testing.T) {
	t.Parallel()
	if got := UnitTag("", "v1.2.0"); got != "v1.2.0" {
		t.Errorf("UnitTag(root) = %q", got)
	}
	if got := UnitTag("services/orders", "v1.2.0"); got != "services/orders/v1.2.0" {
		t.Errorf("UnitTag(folder) = %q", got)
	}
	if got := UnitReleaseTags("orders"); got != "orders/v*" {
		t.Errorf("UnitReleaseTags = %q", got)
	}
	for _, tc := range []struct {
		path, tag, version string
		ok                 bool
	}{
		{"", "v1.0.0", "v1.0.0", true},
		{"", "orders/v1.0.0", "", false},
		{"orders", "orders/v1.0.0", "v1.0.0", true},
		{"orders", "v1.0.0", "", false},
		{"orders", "orders/api/v1.0.0", "", false},
		{"orders/api", "orders/api/v1.0.0", "v1.0.0", true},
	} {
		version, ok := UnitTagVersion(tc.path, tc.tag)
		if version != tc.version || ok != tc.ok {
			t.Errorf("UnitTagVersion(%q, %q) = %q, %v; want %q, %v", tc.path, tc.tag, version, ok, tc.version, tc.ok)
		}
	}
}

func TestForUnit(t *testing.T) {
	t.Parallel()
	if !ForUnit("orders", false, nil) {
		t.Error("a repository of its own: every issue is the Unit's")
	}
	if ForUnit("orders", true, []string{LabelReady}) {
		t.Error("a shared repository: an issue without unit/orders isn't orders'")
	}
	if ForUnit("orders", true, []string{UnitLabel("catalog")}) {
		t.Error("a shared repository: catalog's issue isn't orders'")
	}
	if !ForUnit("orders", true, []string{LabelReady, UnitLabel("orders")}) {
		t.Error("a shared repository: unit/orders is orders'")
	}
	if got := IssueUnits([]string{"unit/a", "status/ready", "unit/", "unit/b"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("IssueUnits = %v", got)
	}
}

func TestOutsidePlace(t *testing.T) {
	t.Parallel()
	changed := []string{"orders/app/main.py", "catalog/app/main.py", "Makefile", "orders"}
	if got := OutsidePlace(changed, "", nil); got != nil {
		t.Errorf("a root Unit has no fence by path, got %v", got)
	}
	if got := OutsidePlace(changed, "orders", []string{"Makefile", "catalog/"}); !slices.Equal(got, []string{"orders"}) {
		t.Errorf("a Standard change's allowed paths pass the fence, got %v", got)
	}
	got := OutsidePlace(changed, "orders", nil)
	if want := []string{"catalog/app/main.py", "Makefile", "orders"}; !slices.Equal(got, want) {
		t.Errorf("OutsidePlace = %v; want %v", got, want)
	}
	msg := PlaceRefusal(got, "orders")
	if !IsScopeRefusal(msg) || !strings.Contains(msg, "catalog/app/main.py") || !strings.Contains(msg, "orders/") {
		t.Errorf("PlaceRefusal = %q", msg)
	}
}

func TestUnitsAtPaths(t *testing.T) {
	t.Parallel()
	units := map[string]string{"orders": "orders", "catalog": "catalog"}
	for _, tc := range []struct {
		paths []string
		want  []string
	}{
		{[]string{"orders/app/main.py"}, []string{"orders"}},
		{[]string{"orders/a", "catalog/b"}, []string{"catalog", "orders"}},
		{[]string{"Makefile"}, []string{"catalog", "orders"}},
		{[]string{"ordersx/a"}, []string{"catalog", "orders"}},
		{nil, nil},
	} {
		if got := UnitsAtPaths(units, tc.paths); !slices.Equal(got, tc.want) {
			t.Errorf("UnitsAtPaths(%v) = %v; want %v", tc.paths, got, tc.want)
		}
	}
	if got := UnitsAtPaths(map[string]string{"solo": ""}, []string{"x"}); !slices.Equal(got, []string{"solo"}) {
		t.Errorf("a root Unit = %v", got)
	}
}
