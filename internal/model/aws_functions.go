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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A Unit in a cluster calls a function on AWS that it uses with no key: its
// pod's ServiceAccount token, issued for AWS, is traded for the credentials
// of a role that only that ServiceAccount may take and that may only invoke
// that function (docs/plans/done/kubernetes-aws.md). The function's stack makes
// the role from the callers rendered into infra/operations.ts; the caller
// gets the function's address and the role's name as configuration, at the
// deploy.

// AWSFunctionsFile is the manifest a Deployment renders for a Unit that calls
// functions on AWS: its ServiceAccount, the ConfigMap the addresses go in and
// its network rules. A Deployment that doesn't render it gives no login.
const AWSFunctionsFile = "deploy/k8s/aws-functions.yaml"

// CallerRoleOutput starts the name of the stack output that holds a caller's
// role; the caller's id ends it.
const CallerRoleOutput = "CallerRole"

// Caller is a Unit in a cluster that a function on AWS lets call it.
type Caller struct {
	// Unit is the calling Unit and Tier the tier it calls from: only the
	// function's stack of that tier has a role for it.
	Unit string `json:"unit"`
	Tier string `json:"tier"`
	// Issuer, Namespace and ServiceAccount are what the caller's token says.
	Issuer         string `json:"issuer"`
	Namespace      string `json:"namespace"`
	ServiceAccount string `json:"serviceAccount"`
}

// ID names the caller in a stack: the first 12 hex digits of the hash of who
// its token says it is, so it holds only what an output's name may.
func (c Caller) ID() string {
	sum := sha256.Sum256([]byte(c.Issuer + "\n" + c.Namespace + "\n" + c.ServiceAccount))
	return hex.EncodeToString(sum[:6])
}

// CallerSet is a set of Callers, written one way, so two sets with the same
// callers are equal with ==, as Operations needs.
type CallerSet string

// Callers is the set of callers, each once.
func Callers(callers []Caller) CallerSet {
	lines := make([]string, 0, len(callers))
	for _, c := range callers {
		line, err := json.Marshal(c)
		if err != nil { // never: a struct of strings
			panic(err)
		}
		lines = append(lines, string(line))
	}
	slices.Sort(lines)
	return CallerSet(strings.Join(slices.Compact(lines), "\n"))
}

// List is the set's callers, sorted by Unit, then tier.
func (s CallerSet) List() []Caller {
	if s == "" {
		return nil
	}
	var out []Caller
	for line := range strings.SplitSeq(string(s), "\n") {
		var c Caller
		if err := json.Unmarshal([]byte(line), &c); err != nil { // never: Callers wrote it
			panic(err)
		}
		out = append(out, c)
	}
	return out
}

// summary says the set in one line.
func (s CallerSet) summary() string {
	callers := s.List()
	out := make([]string, 0, len(callers))
	for _, c := range callers {
		out = append(out, fmt.Sprintf("%s in %s (%s)", c.Unit, c.Namespace, c.Tier))
	}
	return strings.Join(out, ", ")
}

// CallerRoles are the roles a function's running stack has for its callers,
// by the caller's id, written one way so a deploy's report stays comparable.
type CallerRoles string

// NewCallerRoles is the set of roles by caller id.
func NewCallerRoles(roles map[string]string) CallerRoles {
	lines := make([]string, 0, len(roles))
	for _, id := range slices.Sorted(maps.Keys(roles)) {
		lines = append(lines, id+" "+roles[id])
	}
	return CallerRoles(strings.Join(lines, "\n"))
}

// Map is the roles by caller id.
func (r CallerRoles) Map() map[string]string {
	out := map[string]string{}
	for line := range strings.SplitSeq(string(r), "\n") {
		if id, role, ok := strings.Cut(line, " "); ok {
			out[id] = role
		}
	}
	return out
}

// callerRoles are the roles among a stack's outputs.
func callerRoles(outputs map[string]string) map[string]string {
	roles := map[string]string{}
	for key, value := range outputs {
		if id, ok := strings.CutPrefix(key, CallerRoleOutput); ok && id != "" && value != "" {
			roles[id] = value
		}
	}
	return roles
}

// AWSFunctionsConfigMap is the name of the ConfigMap a Unit's manifests load
// the addresses of its functions from.
func AWSFunctionsConfigMap(unit string) string { return unit + "-aws-functions" }

// AWSFunctionEnv starts the names of the settings of function name:
// AWS_FUNCTION_ORDERS_API for orders-api. The scaffold's awsFunctionEnv and
// the caller's code make the same.
func AWSFunctionEnv(name string) string {
	return "AWS_FUNCTION_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name))
}

// Reasons of AWSFunctionsConnected, in the order the first that holds is the
// condition's.
const (
	// AWSFunctionsCannotSign: a page in a browser holds no login.
	AWSFunctionsCannotSign = "CannotSign"
	// AWSFunctionsAddedAfterScaffold: the repository has no login for it.
	AWSFunctionsAddedAfterScaffold = "AddedAfterScaffold"
	// AWSFunctionsTakesNoCallers: the function's repository makes no roles.
	AWSFunctionsTakesNoCallers = "FunctionTakesNoCallers"
	// AWSFunctionsNoClusterTarget: the Unit ships to no argoCD target.
	AWSFunctionsNoClusterTarget = "NoClusterTarget"
	// AWSFunctionsTokenIssuerMissing: AWS can't trust the target's cluster.
	AWSFunctionsTokenIssuerMissing = "TokenIssuerMissing"
	// AWSFunctionsNotDeployed: the function ships to no AWS target of the tier.
	AWSFunctionsNotDeployed = "FunctionNotDeployed"
	// AWSFunctionsWaiting: no release that lets the Unit in runs yet.
	AWSFunctionsWaiting = "WaitingForFunction"
	// AWSFunctionsConnected: the Unit has every address and role.
	AWSFunctionsConnected = "Connected"
)

// AWSFunctionsReasons are the reasons of a condition that is False, in order.
var AWSFunctionsReasons = []string{AWSFunctionsCannotSign, AWSFunctionsAddedAfterScaffold,
	AWSFunctionsTakesNoCallers, AWSFunctionsNoClusterTarget, AWSFunctionsTokenIssuerMissing,
	AWSFunctionsNotDeployed, AWSFunctionsWaiting}

// ClusterTarget is an argoCD target a calling Unit ships to.
type ClusterTarget struct {
	Name, Tier, Issuer, Namespace string
}

// AWSFunctionDeploy is where a function runs, as its status.deploys says.
type AWSFunctionDeploy struct {
	Tier, Region string
	// URL is its address, "" until a release runs, and Roles its callers'.
	URL   string
	Roles CallerRoles
}

// AWSFunction is a function on AWS that a Unit in a cluster uses.
type AWSFunction struct {
	Name string
	// TakesCallers says its repository makes a role for each caller.
	TakesCallers bool
	// Deploys are its cloudFormation targets, in spec.deploy's order.
	Deploys []AWSFunctionDeploy
}

// AWSFunctionsFacts are what decides how a Unit in a cluster reaches the
// functions it uses.
type AWSFunctionsFacts struct {
	// Unit and Type are the caller's.
	Unit, Type string
	// Login names the functions its scaffold wrote the login for.
	Login []string
	// Functions are the ones it uses, and Targets the clusters it ships to.
	Functions []AWSFunction
	Targets   []ClusterTarget
}

// CallersAt are the Unit as a function lets it in: once for each target whose
// cluster AWS can trust.
func CallersAt(unit string, targets []ClusterTarget) []Caller {
	var out []Caller
	for _, t := range targets {
		if t.Issuer != "" {
			out = append(out, Caller{Unit: unit, Tier: t.Tier, Issuer: t.Issuer, Namespace: t.Namespace,
				ServiceAccount: unit})
		}
	}
	return out
}

// deployFor is the function's first deploy of t's tier that has a role for
// caller, else its first of that tier, else nil.
func (f AWSFunction) deployFor(t ClusterTarget, caller string) *AWSFunctionDeploy {
	var first *AWSFunctionDeploy
	for i := range f.Deploys {
		d := &f.Deploys[i]
		switch {
		case d.Tier != t.Tier:
		case d.URL != "" && d.Roles.Map()[caller] != "":
			return d
		case first == nil:
			first = d
		}
	}
	return first
}

// AWSFunctionsConfig is what the Unit's ConfigMap holds at target t: for each
// function it has the login for, the address, the role and the region, all
// three empty while the function doesn't let it in there. nil without a login.
func AWSFunctionsConfig(f AWSFunctionsFacts, t ClusterTarget) map[string]string {
	if len(f.Login) == 0 {
		return nil
	}
	config := map[string]string{}
	for _, name := range f.Login {
		env := AWSFunctionEnv(name)
		config[env+"_URL"], config[env+"_ROLE_ARN"], config[env+"_REGION"] = "", "", ""
		i := slices.IndexFunc(f.Functions, func(fn AWSFunction) bool { return fn.Name == name })
		if i < 0 || t.Issuer == "" {
			continue
		}
		caller := CallersAt(f.Unit, []ClusterTarget{t})[0].ID()
		d := f.Functions[i].deployFor(t, caller)
		if d == nil || d.URL == "" {
			continue
		}
		if role := d.Roles.Map()[caller]; role != "" {
			config[env+"_URL"], config[env+"_ROLE_ARN"], config[env+"_REGION"] = d.URL, role, d.Region
		}
	}
	return config
}

// ConfigHash names config, so a deploy says which one it runs; "" for none.
func ConfigHash(config map[string]string) string {
	if len(config) == 0 {
		return ""
	}
	var b strings.Builder
	for _, key := range slices.Sorted(maps.Keys(config)) {
		fmt.Fprintf(&b, "%q=%q\n", key, config[key])
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}

// SignsCalls says whether a Unit of unitType can sign a request to AWS: a page
// can't, it runs in its reader's browser, where any login would be public.
func SignsCalls(unitType string) bool { return unitType != TypeStaticSite }

// AWSFunctionsCondition is the Unit's AWSFunctionsConnected: whether it can
// reach every function it uses from every cluster it ships to, else the first
// reason in AWSFunctionsReasons and what to do about it. f names a function.
func AWSFunctionsCondition(f AWSFunctionsFacts) (ok bool, reason, message string) {
	found := map[string][]string{}
	add := func(reason, message string) { found[reason] = append(found[reason], message) }
	if !SignsCalls(f.Type) {
		names := make([]string, 0, len(f.Functions))
		for _, fn := range f.Functions {
			names = append(names, fn.Name)
		}
		return false, AWSFunctionsCannotSign, fmt.Sprintf("%s runs in its visitors' browsers, which hold no AWS "+
			"login, and %s takes only signed requests; call it from a service that this page uses", f.Unit,
			strings.Join(names, ", "))
	}
	for _, fn := range f.Functions {
		switch {
		case !slices.Contains(f.Login, fn.Name):
			add(AWSFunctionsAddedAfterScaffold, fmt.Sprintf("The repository of %s has no AWS login for %s: it is "+
				"written once, at the scaffold, by a Deployment that renders %s; add it by a Task", f.Unit, fn.Name,
				AWSFunctionsFile))
			continue
		case !fn.TakesCallers:
			add(AWSFunctionsTakesNoCallers, fmt.Sprintf("The stack of %s makes no role for a caller: it was "+
				"scaffolded before its Framework did; add it by a Task", fn.Name))
			continue
		}
		for _, t := range f.Targets {
			if t.Issuer == "" {
				continue
			}
			caller := CallersAt(f.Unit, []ClusterTarget{t})[0].ID()
			d := fn.deployFor(t, caller)
			switch {
			case d == nil:
				add(AWSFunctionsNotDeployed, fmt.Sprintf("%s ships to no %s target on AWS, so %s can't call it from "+
					"%s; a caller reaches only its own tier", fn.Name, t.Tier, f.Unit, t.Name))
			case d.URL == "" || d.Roles.Map()[caller] == "":
				add(AWSFunctionsWaiting, fmt.Sprintf("No release of %s that lets %s in from %s runs yet: once its "+
					"%s names the caller, its next release does", fn.Name, f.Unit, t.Name, OperationsFile))
			}
		}
	}
	if len(f.Targets) == 0 {
		add(AWSFunctionsNoClusterTarget, fmt.Sprintf("%s ships to no argoCD target, so nothing gives it the "+
			"addresses of the functions it uses", f.Unit))
	}
	for _, t := range f.Targets {
		if t.Issuer == "" {
			add(AWSFunctionsTokenIssuerMissing, fmt.Sprintf("DeployTarget %s names no argoCD.tokenIssuer, so AWS "+
				"can't trust its cluster and %s can't log in from there; set it to the public address that issues "+
				"the cluster's ServiceAccount tokens. No key is used instead", t.Name, f.Unit))
		}
	}
	for _, reason := range AWSFunctionsReasons {
		if m := found[reason]; len(m) > 0 {
			return false, reason, strings.Join(m, ". ")
		}
	}
	return true, AWSFunctionsConnected, fmt.Sprintf("%s has the address and the role of each function it uses", f.Unit)
}
