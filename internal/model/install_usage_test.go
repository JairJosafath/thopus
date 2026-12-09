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
	"reflect"
	"testing"
	"time"
)

var (
	usageFrom = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	usageTo   = usageFrom.Add(10 * 24 * time.Hour) // 240 hours
)

func usageAt(hours float64) time.Time {
	return usageFrom.Add(time.Duration(hours * float64(time.Hour)))
}

// #617: what an install used over a period, case by case.
func TestComputeInstallUsage617(t *testing.T) {
	t.Parallel()
	cost := func(v int64) *int64 { return &v }
	for name, c := range map[string]struct {
		in    InstallUsageInput
		check func(t *testing.T, u InstallUsage)
	}{
		"a node there the whole period, and one from before it": {
			in: InstallUsageInput{Nodes: []UsageNode{
				{Name: "a", InstanceType: "m.large", Since: usageAt(-100)},
				{Name: "b", InstanceType: "m.large", Since: usageAt(0)},
			}},
			check: func(t *testing.T, u InstallUsage) {
				want := []UsageNodeHours{{InstanceType: "m.large", Nodes: 2, Hours: 480}}
				if !reflect.DeepEqual(u.Nodes, want) || u.NodeHours != 480 || u.Hours != 240 {
					t.Errorf("nodes %+v, %v hours of %v; want %+v, 480 of 240", u.Nodes, u.NodeHours, u.Hours, want)
				}
			},
		},
		"a node that came and went in the period": {
			in: InstallUsageInput{Nodes: []UsageNode{
				{Name: "a", InstanceType: "m.large", Since: usageAt(-1)},
				{Name: "spot", InstanceType: "c.xlarge", Since: usageAt(10), Until: usageAt(16)},
				{Name: "gone", InstanceType: "c.xlarge", Since: usageAt(-50), Until: usageAt(-1)},
				{Name: "bare", Since: usageAt(230)},
			}},
			check: func(t *testing.T, u InstallUsage) {
				want := []UsageNodeHours{{InstanceType: "m.large", Nodes: 1, Hours: 240},
					{InstanceType: "(no instance type)", Nodes: 1, Hours: 10},
					{InstanceType: "c.xlarge", Nodes: 1, Hours: 6}}
				if !reflect.DeepEqual(u.Nodes, want) || u.NodeHours != 256 {
					t.Errorf("nodes %+v, %v hours; want %+v, 256", u.Nodes, u.NodeHours, want)
				}
			},
		},
		"runs: ended, going on, from before the period, and with no start": {
			in: InstallUsageInput{Runs: []UsageRun{
				{StartedAt: usageAt(1), EndedAt: usageAt(2.5), CostMilliUSD: cost(1200)},
				// A run with no end goes on now: it counts to the period's end.
				{StartedAt: usageAt(238)},
				// Began before the period: only its part in it counts, and
				// its cost, since it ended in it.
				{StartedAt: usageAt(-2), EndedAt: usageAt(1), CostMilliUSD: cost(300)},
				// Recorded before starts were: no hour, but its cost.
				{EndedAt: usageAt(5), CostMilliUSD: cost(50)},
				{EndedAt: usageAt(6)},
				// Ended before the period: none of it.
				{StartedAt: usageAt(-10), EndedAt: usageAt(-9), CostMilliUSD: cost(9999)},
				{EndedAt: usageAt(-9)},
			}},
			check: func(t *testing.T, u InstallUsage) {
				want := UsageSandbox{Runs: 3, Running: 1, Hours: 4.5, WithoutStart: 2}
				if u.Sandbox != want {
					t.Errorf("sandbox %+v; want %+v", u.Sandbox, want)
				}
				if u.ModelMilliUSD != 1550 || u.RunsWithoutCost != 1 {
					t.Errorf("model %d milli-USD, %d runs without cost; want 1550 and 1", u.ModelMilliUSD, u.RunsWithoutCost)
				}
			},
		},
		"the baseline, the CI runners, the volumes and the load balancers": {
			in: InstallUsageInput{
				Baseline: []UsagePod{{MilliCPU: 1500, MemoryBytes: 2 * gib}, {MilliCPU: 600, MemoryBytes: gib + gib/2}},
				CIRunners: []UsagePod{{Since: usageAt(-5)}, {Since: usageAt(230)},
					{Since: usageAt(240)}},
				Volumes:       []UsageVolume{{Since: usageAt(-1), Bytes: 10 * gib}, {Since: usageAt(120), Bytes: 2 * gib}},
				LoadBalancers: []time.Time{usageAt(-1), usageAt(200)},
			},
			check: func(t *testing.T, u InstallUsage) {
				if want := (UsageRequests{Pods: 2, CPU: 2.1, MemoryGiB: 3.5}); u.Baseline != want {
					t.Errorf("baseline %+v; want %+v", u.Baseline, want)
				}
				if want := (UsagePodHours{Pods: 2, Hours: 250}); u.CIRunners != want {
					t.Errorf("CI runners %+v; want %+v", u.CIRunners, want)
				}
				if want := (UsageVolumes{Count: 2, GiB: 12, GiBHours: 2640}); u.Volumes != want {
					t.Errorf("volumes %+v; want %+v", u.Volumes, want)
				}
				if want := (UsageCount{Count: 2, Hours: 280}); u.LoadBalancers != want {
					t.Errorf("load balancers %+v; want %+v", u.LoadBalancers, want)
				}
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.in.From, c.in.To = usageFrom, usageTo
			c.check(t, ComputeInstallUsage(c.in))
		})
	}
}

// #617: the month's estimate at someone's prices. A thing with no price is
// named as missing and left out, never counted as costing nothing.
func TestInstallUsageEstimate617(t *testing.T) {
	t.Parallel()
	price := func(v float64) *float64 { return &v }
	// 73 hours: a tenth of HoursPerMonth, so the month is the period × 10.
	tenth := time.Duration(HoursPerMonth/10) * time.Hour
	u := ComputeInstallUsage(InstallUsageInput{From: usageFrom, To: usageFrom.Add(tenth),
		Nodes: []UsageNode{{InstanceType: "m.large", Since: usageAt(-1)}, {InstanceType: "m.large", Since: usageAt(-1)},
			{InstanceType: "odd.type", Since: usageAt(-1)}},
		Volumes:       []UsageVolume{{Since: usageAt(-1), Bytes: 100 * gib}},
		LoadBalancers: []time.Time{usageAt(-1)},
	})
	for name, c := range map[string]struct {
		prices UsagePrices
		want   UsageEstimate
	}{
		"every price given but one instance type's": {
			prices: UsagePrices{Currency: "EUR", InstanceHour: map[string]float64{"m.large": 0.1},
				VolumeGiBMonth: price(0.08), LoadBalancerMonth: price(20)},
			want: UsageEstimate{Currency: "EUR", Nodes: 146, Volumes: 8, LoadBalancers: 20, Total: 174,
				Missing: []string{"instance type odd.type"}, NodeHour: price(0.1)},
		},
		"no volume or load balancer price, and no node priced": {
			prices: UsagePrices{Currency: "USD"},
			want: UsageEstimate{Currency: "USD", Missing: []string{"instance type m.large", "instance type odd.type",
				"volumes (volumeGiBMonth)", "load balancers (loadBalancerMonth)"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := u.MonthAt(c.prices); !reflect.DeepEqual(got, c.want) {
				t.Errorf("MonthAt = %+v; want %+v", got, c.want)
			}
		})
	}
}

func TestUsagePricesCheck617(t *testing.T) {
	t.Parallel()
	below := -1.0
	for name, c := range map[string]struct {
		prices UsagePrices
		ok     bool
	}{
		"fine":                      {prices: UsagePrices{Currency: "USD", InstanceHour: map[string]float64{"a": 0}}, ok: true},
		"no currency":               {prices: UsagePrices{}},
		"an hour below zero":        {prices: UsagePrices{Currency: "USD", InstanceHour: map[string]float64{"a": -0.1}}},
		"a volume price below zero": {prices: UsagePrices{Currency: "USD", VolumeGiBMonth: &below}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := c.prices.Check(); (err == nil) != c.ok {
				t.Errorf("Check() = %v; want ok %v", err, c.ok)
			}
		})
	}
}
