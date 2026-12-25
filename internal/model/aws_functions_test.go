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
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	devIssuer  = "https://oidc.example.com/id/dev"
	prodIssuer = "https://oidc.example.com/id/prod"
)

var (
	devCluster  = ClusterTarget{Name: "dev", Tier: DeployTierDevelopment, Issuer: devIssuer, Namespace: "shop-dev"}
	prodCluster = ClusterTarget{Name: "prod", Tier: DeployTierProduction, Issuer: prodIssuer, Namespace: "shop"}
)

// roleAt is the roles of a stack that lets web in from t.
func roleAt(t ClusterTarget) CallerRoles {
	id := CallersAt("web", []ClusterTarget{t})[0].ID()
	return NewCallerRoles(map[string]string{id: "arn:aws:iam::000000000000:role/" + t.Name})
}

// webFacts are those of web, which calls orders-api from dev and prod, all of
// it in place.
func webFacts() AWSFunctionsFacts {
	return AWSFunctionsFacts{Unit: "web", Type: TypeService, Login: []string{"orders-api"},
		Functions: []AWSFunction{{Name: "orders-api", TakesCallers: true, Deploys: []AWSFunctionDeploy{
			{Tier: DeployTierDevelopment, Region: "eu-west-1", URL: "https://dev.example.com", Roles: roleAt(devCluster)},
			{Tier: DeployTierProduction, Region: "eu-central-1", URL: "https://prod.example.com",
				Roles: roleAt(prodCluster)}}}},
		Targets: []ClusterTarget{devCluster, prodCluster}}
}

// A set of callers is the same however it was put together, and each caller's
// id holds only what the name of a stack's output may (#817).
func TestCallers817(t *testing.T) {
	t.Parallel()
	callers := CallersAt("web", []ClusterTarget{devCluster, prodCluster, {Name: "lab", Tier: DeployTierDevelopment}})
	if len(callers) != 2 {
		t.Fatalf("CallersAt() = %v, want none for the target without a token issuer", callers)
	}
	set := Callers(callers)
	if other := Callers([]Caller{callers[1], callers[0], callers[1]}); other != set {
		t.Errorf("Callers() = %q in another order, want %q", other, set)
	}
	if got := Callers(set.List()); got != set || len(set.List()) != 2 {
		t.Errorf("List() doesn't give back what Callers() took: %v", set.List())
	}
	if Callers(nil) != "" || CallerSet("").List() != nil {
		t.Error("no callers isn't the zero set")
	}
	ids := map[string]bool{}
	for _, c := range callers {
		ids[c.ID()] = true
		if len(c.ID()) != 12 || strings.Trim(c.ID(), "0123456789abcdef") != "" {
			t.Errorf("ID() = %q, want 12 hex digits", c.ID())
		}
	}
	if len(ids) != 2 {
		t.Error("two callers share an id")
	}
}

func TestAWSFunctionsConfig817(t *testing.T) {
	t.Parallel()
	const env = "AWS_FUNCTION_ORDERS_API"
	tests := []struct {
		name   string
		change func(*AWSFunctionsFacts)
		target ClusterTarget
		url    string
		region string
		none   bool
	}{
		{name: "development gets the development function", target: devCluster, url: "https://dev.example.com",
			region: "eu-west-1"},
		{name: "production gets the production function", target: prodCluster, url: "https://prod.example.com",
			region: "eu-central-1"},
		{name: "a tier the function doesn't run in gets nothing, never the other's", target: prodCluster,
			change: func(f *AWSFunctionsFacts) { f.Functions[0].Deploys = f.Functions[0].Deploys[:1] }},
		{name: "a release that doesn't let the caller in gives no address", target: devCluster,
			change: func(f *AWSFunctionsFacts) { f.Functions[0].Deploys[0].Roles = "" }},
		{name: "a function that never ran gives no address", target: devCluster,
			change: func(f *AWSFunctionsFacts) { f.Functions[0].Deploys[0].URL = "" }},
		{name: "a cluster AWS can't trust gets no address, so no other way in",
			target: ClusterTarget{Name: "dev", Tier: DeployTierDevelopment, Namespace: "shop-dev"}},
		{name: "a function no longer used is emptied", target: devCluster,
			change: func(f *AWSFunctionsFacts) { f.Functions = nil }},
		{name: "a Unit without the login gets no ConfigMap", target: devCluster, none: true,
			change: func(f *AWSFunctionsFacts) { f.Login = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := webFacts()
			if tt.change != nil {
				tt.change(&f)
			}
			got := AWSFunctionsConfig(f, tt.target)
			if tt.none {
				if got != nil || ConfigHash(got) != "" {
					t.Errorf("AWSFunctionsConfig() = %v, want none", got)
				}
				return
			}
			role := ""
			if tt.url != "" {
				role = "arn:aws:iam::000000000000:role/" + tt.target.Name
			}
			want := map[string]string{env + "_URL": tt.url, env + "_ROLE_ARN": role, env + "_REGION": tt.region}
			if !maps.Equal(got, want) {
				t.Errorf("AWSFunctionsConfig() = %v, want %v", got, want)
			}
			if ConfigHash(got) == "" || ConfigHash(got) != ConfigHash(want) {
				t.Errorf("ConfigHash() = %q, want the same for the same configuration", ConfigHash(got))
			}
		})
	}
}

func TestAWSFunctionsCondition817(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		change  func(*AWSFunctionsFacts)
		reason  string
		message string
	}{
		{name: "everything in place", reason: AWSFunctionsConnected, message: "web has the address and the role"},
		{name: "a page can't sign", change: func(f *AWSFunctionsFacts) { f.Type = TypeStaticSite },
			reason: AWSFunctionsCannotSign, message: "orders-api takes only signed requests"},
		{name: "a function used since the scaffold", change: func(f *AWSFunctionsFacts) { f.Login = nil },
			reason: AWSFunctionsAddedAfterScaffold, message: "has no AWS login for orders-api"},
		{name: "a function scaffolded before roles", reason: AWSFunctionsTakesNoCallers,
			change:  func(f *AWSFunctionsFacts) { f.Functions[0].TakesCallers = false },
			message: "The stack of orders-api makes no role"},
		{name: "no cluster", change: func(f *AWSFunctionsFacts) { f.Targets = nil },
			reason: AWSFunctionsNoClusterTarget, message: "ships to no argoCD target"},
		{name: "a cluster AWS can't trust", change: func(f *AWSFunctionsFacts) { f.Targets[0].Issuer = "" },
			reason: AWSFunctionsTokenIssuerMissing, message: "DeployTarget dev names no argoCD.tokenIssuer"},
		{name: "a tier the function isn't in",
			change: func(f *AWSFunctionsFacts) { f.Functions[0].Deploys = f.Functions[0].Deploys[:1] },
			reason: AWSFunctionsNotDeployed, message: "ships to no production target on AWS"},
		{name: "a release without the caller",
			change: func(f *AWSFunctionsFacts) { f.Functions[0].Deploys[0].Roles = "" },
			reason: AWSFunctionsWaiting, message: "lets web in from dev"},
	}
	seen := map[string]bool{}
	for _, tt := range tests {
		seen[tt.reason] = true
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := webFacts()
			if tt.change != nil {
				tt.change(&f)
			}
			ok, reason, message := AWSFunctionsCondition(f)
			if ok != (tt.reason == AWSFunctionsConnected) || reason != tt.reason || !strings.Contains(message, tt.message) {
				t.Errorf("AWSFunctionsCondition() = %v, %q, %q; want %q with %q", ok, reason, message, tt.reason, tt.message)
			}
		})
	}
	for _, reason := range AWSFunctionsReasons {
		if !seen[reason] {
			t.Errorf("no case for %s", reason)
		}
	}
	// What AWS can't do is said without offering a key in its place.
	f := webFacts()
	f.Targets[0].Issuer = ""
	if _, _, message := AWSFunctionsCondition(f); !strings.Contains(message, "No key is used instead") {
		t.Errorf("message = %q, want it to say that no key is used instead", message)
	}
}

// Another caller makes another update, on a branch of its own, and a Unit
// without callers keeps the branch and the words it always had (#817).
func TestOperationsUpdateCallers817(t *testing.T) {
	t.Parallel()
	from := ResolveOperations(OperationsChoices{})
	to := from
	to.Callers = Callers(CallersAt("web", []ClusterTarget{devCluster}))
	if from == to || OperationsUpdateBranch(from) == OperationsUpdateBranch(to) {
		t.Error("a new caller changes nothing")
	}
	if got := OperationsSummary(from); strings.Contains(got, "callers") {
		t.Errorf("OperationsSummary() = %q without callers", got)
	}
	body := OperationsUpdateBody(from, to)
	for _, want := range []string{"the Units in a cluster that use this one", "callers web in shop-dev (development)"} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %q, want %q in it", body, want)
		}
	}
	if body := OperationsUpdateBody(from, ResolveOperations(OperationsChoices{RPO: "5m"})); !strings.Contains(body,
		"the Unit's `spec.operations` changed") {
		t.Errorf("body = %q, want the block named", body)
	}
}

// The chart says signedCalls on every Framework whose stack makes roles for
// callers, and on no other: the operator renders callers into those alone.
func TestChartFrameworksWithCallersTakeSignedCalls817(t *testing.T) {
	t.Parallel()
	var signed []string
	for _, entry := range chartCatalog(t) {
		if entry.Side != SideFramework {
			continue
		}
		_, err := os.Stat(filepath.Join("..", "..", "templates", entry.Name, "infra", "callers.ts"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if entry.SignedCalls != (err == nil) {
			t.Errorf("Framework %s: signedCalls %v in %s, but templates/%s/infra/callers.ts exists: %v", entry.Name,
				entry.SignedCalls, chartValues, entry.Name, err == nil)
		}
		if entry.SignedCalls {
			signed = append(signed, entry.Name)
		}
	}
	slices.Sort(signed)
	if want := []string{"aws-lambda-go", "aws-lambda-py", "aws-lambda-ts"}; !slices.Equal(signed, want) {
		t.Errorf("signedCalls on %v, want %v", signed, want)
	}
}
