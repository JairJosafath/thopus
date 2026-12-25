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
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Where a Unit runs (#812; docs/design.md, "How it is built"): the operator's
// own cluster, AWS, or with whoever uses it. What the questions tell decides
// it by a table, so the same idea with another fact can go another way, and
// a test can say which without a model.

// DefaultClusterPeople is how many people at the same moment one cluster is
// good for when the operator isn't told (--cluster-people, the chart's
// clusterPeople). It is an estimate, not a measurement: the cluster is often a
// single machine that somebody runs beside the factory. Above it, what grows by
// itself is worth an account.
const DefaultClusterPeople = 10_000

// clusterPeople is a setting of it, where 0 is none.
func clusterPeople(set int) int {
	if set > 0 {
		return set
	}
	return DefaultClusterPeople
}

// RouteAdvice is where a Unit best runs, as far as the questions tell.
type RouteAdvice struct {
	// Picks is one of ontology.Routes.
	Picks string
	// Why is the reason in one sentence.
	Why string
	// On are the questions it follows from: a choice rests on them too.
	On []string
	// Never is the route that the person's answers rule out, and Not why.
	Never, Not string
	// Ask is what the person should be asked, as another answer changes it.
	Ask string
}

// String is the advice as an agent reads it.
func (a RouteAdvice) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", a.Picks, a.Why)
	if len(a.On) > 0 {
		fmt.Fprintf(&b, "it follows from: %s\n", strings.Join(a.On, ", "))
	}
	if a.Never != "" {
		fmt.Fprintf(&b, "never %s: %s\n", a.Never, a.Not)
	}
	if a.Ask != "" {
		fmt.Fprintf(&b, "ask: %s\n", a.Ask)
	}
	return b.String()
}

// onDevice are the Unit types that run with whoever uses them.
var onDevice = []string{TypeCLI, TypeExtension, TypeMobileApp}

// AdviseRoute says where a Unit of a type best runs. told is what the
// questions tell (ontology.Graph.Told), and account says the project has an AWS
// account to ship to. An account is never assumed: it is the person's to say.
// people is how many at the same moment one cluster is good for; 0 means
// DefaultClusterPeople.
func AdviseRoute(typ string, told map[string]ontology.Told, account bool, people int) RouteAdvice {
	if slices.Contains(onDevice, typ) {
		return RouteAdvice{Picks: ontology.RouteDevice, Why: "a " + typ + " runs with whoever uses it"}
	}
	var on []string
	says := func(fact, want string) bool {
		t, ok := told[fact]
		if !ok || yesNo(t.Value) != want {
			return false
		}
		on = append(on, t.By)
		return true
	}
	cluster := func(why string) RouteAdvice {
		return RouteAdvice{Picks: ontology.RouteKubernetes, Why: why, On: on}
	}
	never := func(a RouteAdvice, fact, route, not string) RouteAdvice {
		if !told[fact].Assumed {
			a.Never, a.Not = route, not
		}
		return a
	}
	if says(ontology.TellsInside, answerYes) {
		return never(cluster("something in it may not leave the person's own cluster"), ontology.TellsInside,
			ontology.RouteAWS, "it may not leave the cluster")
	}
	if !account && says(ontology.TellsAccount, answerNo) {
		return never(cluster("there is no AWS account"), ontology.TellsAccount, ontology.RouteAWS, "there is no AWS account")
	}
	if t, ok := told[ontology.TellsAccount]; ok && !t.Assumed && yesNo(t.Value) == answerYes {
		account, on = true, append(on, t.By)
	}
	crowd, many := told[ontology.TellsPeople], false
	if n, ok := peopleIn(crowd.Value); ok {
		many, on = n > float64(clusterPeople(people)), append(on, crowd.By)
	}
	switch {
	case !account && many:
		a := cluster("nobody said there is an AWS account")
		a.Ask = fmt.Sprintf("whether there is an AWS account: %s people at once is more than one cluster is good for", crowd.Value)
		return a
	case !account:
		return cluster("it needs no account and costs nothing more")
	case says(ontology.TellsCluster, answerNo):
		return never(RouteAdvice{Picks: ontology.RouteAWS, Why: "there is an AWS account and no cluster", On: on},
			ontology.TellsCluster, ontology.RouteKubernetes, "there is no cluster")
	case many:
		return RouteAdvice{Picks: ontology.RouteAWS, On: on,
			Why: fmt.Sprintf("%s people at once is more than one cluster is good for, and there is an AWS account", crowd.Value)}
	}
	return cluster("one cluster is enough for it, and costs nothing more")
}

const (
	answerYes = "yes"
	answerNo  = "no"
)

// yesNo is the yes or no an answer starts with, or "".
func yesNo(s string) string {
	word := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r < 'a' || r > 'z' })
	if len(word) > 0 && (word[0] == answerYes || word[0] == answerNo) {
		return word[0]
	}
	return ""
}

var (
	number = regexp.MustCompile(`(?i)(\d[\d.,_]*)\s*(k|m|thousand|million|billion)?\b`)
	// inWords are the numbers people write out for a crowd.
	inWords = []struct {
		word string
		n    float64
	}{{"billion", 1e9}, {"million", 1e6}, {"thousand", 1e3}, {"hundred", 100}, {"dozen", 12}, {"ten", 10}, {"one", 1}}
)

// peopleIn is how many people a text says: the largest number in it, such as
// 200, 1,000,000, 1.5 million or "a million"; false when it says none.
func peopleIn(s string) (float64, bool) {
	most, found := 0.0, false
	for _, m := range number.FindAllStringSubmatch(s, -1) {
		digits := strings.TrimRight(m[1], ".,_")
		if thousands.MatchString(digits) {
			digits = strings.NewReplacer(",", "", ".", "", "_", "").Replace(digits)
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(digits, ",", "."), 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(m[2]) {
		case "k", "thousand":
			n *= 1e3
		case "m", "million":
			n *= 1e6
		case "billion":
			n *= 1e9
		}
		most, found = max(most, n), true
	}
	if found {
		return most, true
	}
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r < 'a' || r > 'z' })
	for _, w := range inWords {
		if slices.Contains(words, w.word) || slices.Contains(words, w.word+"s") {
			return w.n, true
		}
	}
	return 0, false
}

// thousands is a number whose separators set thousands apart.
var thousands = regexp.MustCompile(`^\d{1,3}([.,_]\d{3})+$`)

// unitRoute is where a plan's Unit runs, by its type and Framework: a
// Framework that deploys itself does so on AWS. "" when the catalog doesn't say.
func unitRoute(o PlanObject, current CurrentModel) string {
	if slices.Contains(onDevice, o.Type) {
		return ontology.RouteDevice
	}
	framework := planFramework(o, current.Bundles)
	i := slices.IndexFunc(current.Catalog, func(e CatalogEntry) bool { return e.Side == SideFramework && e.Name == framework })
	switch {
	case i < 0:
		return ""
	case current.Catalog[i].DeploysItself:
		return ontology.RouteAWS
	}
	return ontology.RouteKubernetes
}
