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
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"
)

// What an install used over a period, for its cost (#617,
// docs/plans/hosted-dedicated.md, decision 9). The cost itself is the cloud's
// bill, which only whoever pays it reads; this is what drives it, with no
// price and no cloud: the nodes' hours by instance type, the baseline the
// release requests with no work, the agents' sandbox hours, the CI runners'
// pod hours and the volumes' GiB. Given someone's own prices, it adds a
// month's estimate to set beside the bill. thopus-session report --usage
// reads the cluster; the arithmetic is here.

// HoursPerMonth is the month an estimate is for: 365 days × 24 hours / 12,
// the month cloud prices are quoted per.
const HoursPerMonth = 730

// usageNoInstanceType names the nodes that carry no
// node.kubernetes.io/instance-type label.
const usageNoInstanceType = "(no instance type)"

// UsageNode is one node: its instance type, the
// node.kubernetes.io/instance-type label, and when it was there. A zero
// Until means it is there still.
type UsageNode struct {
	Name, InstanceType string
	Since, Until       time.Time
}

// UsageRun is one agent run of a Task, from its pod's making to its end. A
// zero StartedAt is a run recorded before starts were, which no hour can be
// counted for; a zero EndedAt is a run going now.
type UsageRun struct {
	StartedAt, EndedAt time.Time
	// CostMilliUSD is what its model cost; nil when its agent said nothing.
	CostMilliUSD *int64
}

// UsagePod is a pod: when it was made, and what it requests.
type UsagePod struct {
	Since time.Time
	// MilliCPU and MemoryBytes are the pod's requests: its containers' summed,
	// or its largest init container's where that is more.
	MilliCPU, MemoryBytes int64
}

// UsageVolume is a persistent volume: when it was made and its size.
type UsageVolume struct {
	Since time.Time
	Bytes int64
}

// InstallUsageInput is what the command read of the cluster: what is there
// now, and the Tasks' record of their runs. A pod, volume or load balancer
// that is gone is not there to read, so their hours are a lower bound; a
// node that is gone is counted only when its Until is given.
type InstallUsageInput struct {
	From, To time.Time
	Nodes    []UsageNode
	// Baseline is the release's own pods: the operator, the UI, the Git host and the
	// rest, which run whether or not an agent does.
	Baseline  []UsagePod
	Runs      []UsageRun
	CIRunners []UsagePod
	Volumes   []UsageVolume
	// LoadBalancers is when each Service of type LoadBalancer was made.
	LoadBalancers []time.Time
}

// InstallUsage is what an install used over a period. Its JSON is part of
// the report's document; a pointer field that is absent has no value.
type InstallUsage struct {
	// Hours is the period's length.
	Hours float64 `json:"hours"`
	// Nodes are the node hours by instance type, the most hours first.
	Nodes []UsageNodeHours `json:"nodes"`
	// NodeHours is all of them.
	NodeHours float64 `json:"nodeHours"`
	// Baseline is what the release's own pods request now.
	Baseline UsageRequests `json:"baseline"`
	Sandbox  UsageSandbox  `json:"sandbox"`
	// CIRunners are the CI runners' pod hours, of the pods there now: a
	// lower bound, since a runner pod that ended is not there to read.
	CIRunners UsagePodHours `json:"ciRunners"`
	Volumes   UsageVolumes  `json:"volumes"`
	// LoadBalancers are the Services of type LoadBalancer there now, and
	// their hours in the period.
	LoadBalancers UsageCount `json:"loadBalancers"`
	// ModelMilliUSD is what the runs that ended in the period recorded their
	// model cost, on the key of whoever runs the install, and
	// RunsWithoutCost the ones whose agent said nothing of it.
	ModelMilliUSD   int64 `json:"modelMilliUSD"`
	RunsWithoutCost int   `json:"runsWithoutCost"`
	// Estimate is a month at the prices given; absent without them.
	Estimate *UsageEstimate `json:"estimate,omitempty"`
}

// UsageNodeHours is the hours of the nodes of one instance type.
type UsageNodeHours struct {
	InstanceType string  `json:"instanceType"`
	Nodes        int     `json:"nodes"`
	Hours        float64 `json:"hours"`
}

// UsageRequests is what some pods request, in CPU cores and GiB.
type UsageRequests struct {
	Pods      int     `json:"pods"`
	CPU       float64 `json:"cpu"`
	MemoryGiB float64 `json:"memoryGiB"`
}

// UsageSandbox is the agents' sandbox time: the runs counted, how many of
// them go on now, their hours in the period, and the runs that ended in it
// with no start recorded, whose hours are left out.
type UsageSandbox struct {
	Runs         int     `json:"runs"`
	Running      int     `json:"running"`
	Hours        float64 `json:"hours"`
	WithoutStart int     `json:"withoutStart"`
}

// UsagePodHours is pods and their hours in the period.
type UsagePodHours struct {
	Pods  int     `json:"pods"`
	Hours float64 `json:"hours"`
}

// UsageVolumes is the volumes there now: their GiB, and the GiB-hours they
// held in the period.
type UsageVolumes struct {
	Count    int     `json:"count"`
	GiB      float64 `json:"gib"`
	GiBHours float64 `json:"gibHours"`
}

// UsageCount is things and their hours in the period.
type UsageCount struct {
	Count int     `json:"count"`
	Hours float64 `json:"hours"`
}

const gib = 1 << 30

// overlap is the hours of [since, until) that lie in [from, to]; a zero
// until runs to to.
func overlap(since, until, from, to time.Time) float64 {
	if until.IsZero() || until.After(to) {
		until = to
	}
	if since.Before(from) {
		since = from
	}
	if !until.After(since) {
		return 0
	}
	return until.Sub(since).Hours()
}

// round3 rounds to thousandths, so a document's numbers don't carry a
// float's noise.
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// ComputeInstallUsage is what in says an install used from in.From to
// in.To.
func ComputeInstallUsage(in InstallUsageInput) InstallUsage {
	from, to := in.From, in.To
	u := InstallUsage{Hours: round3(to.Sub(from).Hours()), Nodes: []UsageNodeHours{}}

	byType := map[string]*UsageNodeHours{}
	for _, n := range in.Nodes {
		h := overlap(n.Since, n.Until, from, to)
		if h == 0 {
			continue
		}
		t := cmp.Or(n.InstanceType, usageNoInstanceType)
		if byType[t] == nil {
			byType[t] = &UsageNodeHours{InstanceType: t}
		}
		byType[t].Nodes++
		byType[t].Hours += h
		u.NodeHours += h
	}
	for _, n := range byType {
		n.Hours = round3(n.Hours)
		u.Nodes = append(u.Nodes, *n)
	}
	slices.SortFunc(u.Nodes, func(a, b UsageNodeHours) int {
		return cmp.Or(cmp.Compare(b.Hours, a.Hours), cmp.Compare(a.InstanceType, b.InstanceType))
	})
	u.NodeHours = round3(u.NodeHours)

	var cpu, memory int64
	for _, p := range in.Baseline {
		cpu += p.MilliCPU
		memory += p.MemoryBytes
	}
	u.Baseline = UsageRequests{Pods: len(in.Baseline), CPU: round3(float64(cpu) / 1000),
		MemoryGiB: round3(float64(memory) / gib)}

	for _, r := range in.Runs {
		endedIn := !r.EndedAt.IsZero() && r.EndedAt.After(from) && !r.EndedAt.After(to)
		if endedIn {
			if r.CostMilliUSD == nil {
				u.RunsWithoutCost++
			} else {
				u.ModelMilliUSD += *r.CostMilliUSD
			}
		}
		if r.StartedAt.IsZero() {
			if endedIn {
				u.Sandbox.WithoutStart++
			}
			continue
		}
		h := overlap(r.StartedAt, r.EndedAt, from, to)
		if h == 0 {
			continue
		}
		u.Sandbox.Runs++
		u.Sandbox.Hours += h
		if r.EndedAt.IsZero() {
			u.Sandbox.Running++
		}
	}
	u.Sandbox.Hours = round3(u.Sandbox.Hours)

	for _, p := range in.CIRunners {
		if h := overlap(p.Since, time.Time{}, from, to); h > 0 {
			u.CIRunners.Pods++
			u.CIRunners.Hours += h
		}
	}
	u.CIRunners.Hours = round3(u.CIRunners.Hours)

	var volumeBytes int64
	for _, v := range in.Volumes {
		u.Volumes.Count++
		volumeBytes += v.Bytes
		u.Volumes.GiBHours += float64(v.Bytes) / gib * overlap(v.Since, time.Time{}, from, to)
	}
	u.Volumes.GiB, u.Volumes.GiBHours = round3(float64(volumeBytes)/gib), round3(u.Volumes.GiBHours)

	for _, since := range in.LoadBalancers {
		u.LoadBalancers.Count++
		u.LoadBalancers.Hours += overlap(since, time.Time{}, from, to)
	}
	u.LoadBalancers.Hours = round3(u.LoadBalancers.Hours)
	return u
}

// UsagePrices are someone's own prices, in one currency: an hour of each
// instance type, a GiB of volume for a month, a load balancer for a month.
// The open code holds none: whoever runs the install writes their own
// (deploy/dedicated/prices.example.yaml shows the form, with made-up numbers).
type UsagePrices struct {
	Currency          string             `json:"currency"`
	InstanceHour      map[string]float64 `json:"instanceHour"`
	VolumeGiBMonth    *float64           `json:"volumeGiBMonth,omitempty"`
	LoadBalancerMonth *float64           `json:"loadBalancerMonth,omitempty"`
}

// Check is the error of prices no estimate can be made with: no currency, or
// a price below zero.
func (p UsagePrices) Check() error {
	if p.Currency == "" {
		return fmt.Errorf("the prices name no currency")
	}
	for t, v := range p.InstanceHour {
		if v < 0 || math.IsNaN(v) {
			return fmt.Errorf("the price of an hour of %s is %v, below zero", t, v)
		}
	}
	for name, v := range map[string]*float64{"volumeGiBMonth": p.VolumeGiBMonth, "loadBalancerMonth": p.LoadBalancerMonth} {
		if v != nil && (*v < 0 || math.IsNaN(*v)) {
			return fmt.Errorf("%s is %v, below zero", name, *v)
		}
	}
	return nil
}

// UsageEstimate is what the usage would cost over a month at the prices
// given: the period's cost, scaled from its hours to HoursPerMonth. What has
// no price is named in Missing and left out of Total, which is then less
// than the month's: it is never counted as costing nothing.
type UsageEstimate struct {
	Currency      string   `json:"currency"`
	Nodes         float64  `json:"nodes"`
	Volumes       float64  `json:"volumes"`
	LoadBalancers float64  `json:"loadBalancers"`
	Total         float64  `json:"total"`
	Missing       []string `json:"missing"`
	// NodeHour is what a node hour cost on average, over the nodes with a
	// price; absent with none priced. Set beside the sandbox hours and the
	// baseline, it is what a price per sandbox hour is worked out from.
	NodeHour *float64 `json:"nodeHour,omitempty"`
}

// MonthAt is the month's estimate of u at prices.
func (u InstallUsage) MonthAt(prices UsagePrices) UsageEstimate {
	e := UsageEstimate{Currency: prices.Currency, Missing: []string{}}
	if u.Hours <= 0 {
		return e
	}
	scale := HoursPerMonth / u.Hours
	var pricedHours, nodeCost float64
	for _, n := range u.Nodes {
		price, ok := prices.InstanceHour[n.InstanceType]
		if !ok {
			e.Missing = append(e.Missing, "instance type "+n.InstanceType)
			continue
		}
		nodeCost += price * n.Hours
		pricedHours += n.Hours
	}
	e.Nodes = round2(nodeCost * scale)
	if pricedHours > 0 {
		e.NodeHour = new(round3(nodeCost / pricedHours))
	}
	switch {
	case u.Volumes.GiBHours == 0:
	case prices.VolumeGiBMonth == nil:
		e.Missing = append(e.Missing, "volumes (volumeGiBMonth)")
	default:
		e.Volumes = round2(*prices.VolumeGiBMonth * u.Volumes.GiBHours / HoursPerMonth * scale)
	}
	switch {
	case u.LoadBalancers.Hours == 0:
	case prices.LoadBalancerMonth == nil:
		e.Missing = append(e.Missing, "load balancers (loadBalancerMonth)")
	default:
		e.LoadBalancers = round2(*prices.LoadBalancerMonth * u.LoadBalancers.Hours / HoursPerMonth * scale)
	}
	e.Total = round2(e.Nodes + e.Volumes + e.LoadBalancers)
	return e
}

// round2 rounds money to hundredths.
func round2(v float64) float64 { return math.Round(v*100) / 100 }
