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
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestStandInPlan(t *testing.T) {
	t.Parallel()
	withStandard := []CatalogEntry{
		{Side: SideFramework, Name: "zeta-service", SupportedTypes: []string{TypeService}},
		{Side: SideFramework, Name: "hello", SupportedTypes: []string{TypeWorker, TypeCLI}},
		{Side: SideStandard, Name: "a-standard", SupportedTypes: []string{TypeService},
			SupportedFrameworks: []string{"zeta-service"}},
		{Side: SideStandard, Name: "hello-standard", SupportedTypes: []string{TypeCLI},
			SupportedFrameworks: []string{"hello"}},
		{Side: SideCompute, Name: "small", SupportedTypes: []string{TypeCLI}},
	}
	noStandard := []CatalogEntry{{Side: SideFramework, Name: "go-cli", SupportedTypes: []string{TypeCLI}}}
	// #1760: two Domains are installed; an idea's words name one of them.
	withDomains := append(slices.Clone(noStandard), CatalogEntry{Side: SideDomain, Name: "webshop"},
		CatalogEntry{Side: SideDomain, Name: "payments"})
	// A Deployment ships worker and service, but a-cloud deploys itself, no
	// Standard fits b-bare, and c-tool's first type is cli: the stand-in takes
	// c-tool as a worker.
	withDeployment := []CatalogEntry{
		{Side: SideFramework, Name: "a-cloud", SupportedTypes: []string{TypeService}, DeploysItself: true},
		{Side: SideFramework, Name: "b-bare", SupportedTypes: []string{TypeWorker}},
		{Side: SideFramework, Name: "b-web", SupportedTypes: []string{TypeStaticSite}},
		{Side: SideFramework, Name: "c-tool", SupportedTypes: []string{TypeWorker, TypeCLI}},
		{Side: SideStandard, Name: "c-standard", SupportedTypes: []string{TypeWorker}, SupportedFrameworks: []string{"c-tool"}},
		{Side: SideDeployment, Name: "z-ship", SupportedTypes: []string{TypeService, TypeWorker}},
	}
	// #1622: a-web supports static-site only; c-ship supports worker, the type
	// the stand-in picks from withDeployment, so it takes c-ship over the sides.
	bundles := []Bundle{{Name: "c-ship", Framework: "c-tool", Standard: "c-standard", Deployment: "z-ship"},
		{Name: "a-web", Framework: "b-web"}}
	lend := PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
		GitProvider: "gitea", Framework: "go-cli"}
	other := PlanObject{Kind: KindUnit, Name: "api", Problem: "lend", Type: TypeCLI,
		GitProvider: "gitea", Framework: "go-cli"}

	cases := []struct {
		name string
		ws   ProblemWorkspace
		// created are the objects the plan adds, as Kind/name; container is the
		// one it adds, with its refs, when it adds one.
		created []string
		unit    PlanObject
		// domains are the Domains plan/domains.yaml names, when it picks some.
		domains []string
		// issues are Unit: title.
		issues []string
		// releases are the Units releases.yaml names.
		releases   []string
		needsInput bool
	}{
		{
			name:    "idea, on the first Framework and type a Deployment ships, released (#1083)",
			ws:      ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: withDeployment},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeWorker,
				GitProvider: "gitea", Framework: "c-tool", Standard: "c-standard", Deployment: "z-ship"},
			issues:   []string{"lend: Stand-in: start lend"},
			releases: []string{"lend"},
		},
		{
			name:    "idea, on the first Bundle that supports the type, released (#1622)",
			ws:      ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: withDeployment, Bundles: bundles},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeWorker,
				GitProvider: "gitea", Bundle: "c-ship"},
			issues:   []string{"lend: Stand-in: start lend"},
			releases: []string{"lend"},
		},
		{
			name:    "idea, on the sides when no Bundle supports the type (#1622)",
			ws:      ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: withDeployment, Bundles: bundles[1:]},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeWorker,
				GitProvider: "gitea", Framework: "c-tool", Standard: "c-standard", Deployment: "z-ship"},
			issues:   []string{"lend: Stand-in: start lend"},
			releases: []string{"lend"},
		},
		{
			name: "prompts, the Unit released already: nothing released again",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Catalog: withDeployment,
				Objects: []PlanObject{lend}, Prompts: []string{"Add a calendar."}},
			issues: []string{"lend: Stand-in: Add a calendar."},
		},
		{
			name:    "idea, with the first Standard that fits",
			ws:      ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: withStandard},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "hello", Standard: "hello-standard"},
			issues: []string{"lend: Stand-in: start lend"},
		},
		{
			name:    "idea, without a Standard",
			ws:      ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: noStandard},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			issues: []string{"lend: Stand-in: start lend"},
		},
		{
			name:    "idea, about the installed Domains the idea names (#1760)",
			ws:      ProblemWorkspace{Idea: "A Webshop for plants, no payments-provider yet.", Catalog: withDomains},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			domains: []string{"payments", "webshop"},
			issues:  []string{"lend: Stand-in: start lend"},
		},
		{
			name:    "idea, no installed Domain a word of the idea (#1760)",
			ws:      ProblemWorkspace{Idea: "A webshopping site.", Catalog: withDomains},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			issues: []string{"lend: Stand-in: start lend"},
		},
		{
			// The Namespace section names the namespace; it is not the idea.
			name:    "idea with no prompts, the namespace named like a Domain: no Domain (#1760)",
			ws:      ProblemWorkspace{Idea: "Neighbours lend tools.", Namespace: "webshop", Catalog: withDomains},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			issues: []string{"lend: Stand-in: start lend"},
		},
		{
			name: "idea naming a Domain, in an existing Problem: its Domains stay (#1760)",
			ws: ProblemWorkspace{Idea: "A webshop for plants.", Catalog: withDomains,
				Domains: []string{"payments"}},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			issues: []string{"lend: Stand-in: start lend"},
		},
		{
			name:    "idea, the Problem's name taken by a Unit",
			ws:      ProblemWorkspace{Idea: "Again.", Catalog: noStandard, Objects: []PlanObject{lend}},
			created: []string{"Unit/lend-2"},
			unit: PlanObject{Kind: KindUnit, Name: "lend-2", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			issues: []string{"lend-2: Stand-in: start lend"},
		},
		{
			name: "idea and prompts in one round",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: noStandard,
				Prompts: []string{"Add a calendar."}},
			created: []string{"Unit/lend"},
			unit: PlanObject{Kind: KindUnit, Name: "lend", Problem: "lend", Type: TypeCLI,
				GitProvider: "gitea", Framework: "go-cli"},
			issues: []string{"lend: Stand-in: start lend", "lend: Stand-in: Add a calendar."},
		},
		{
			name: "a prompt naming AGENTS.md, titled without it",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Catalog: noStandard,
				Objects: []PlanObject{lend}, Prompts: []string{
					"Add a note to `AGENTS.md` and docs/agents/reviewer.md: run make check as CI does.",
				}},
			issues: []string{"lend: Stand-in: Add a note to a protected file and a protected file: run make check as CI does."},
		},
		{
			name: "a prompt with criteria of its own naming AGENTS.md",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Catalog: noStandard,
				Objects: []PlanObject{lend}, Prompts: []string{
					"Tell the agents about CI.\n\n## Acceptance criteria\n\n- [ ] AGENTS.md says to run make check",
				}},
			issues: []string{"lend: Stand-in: Tell the agents about CI. ## Acceptance criteria - [ ] a protected file says to…"},
		},
		{
			name: "prompts, for the Problem's Unit",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Catalog: noStandard,
				Objects: []PlanObject{other, lend}, PromptsPlanned: 1, Prompts: []string{
					"Add a calendar.", "Support ValidatingAdmissionPolicy files first.",
					"A long prompt that goes on and on about what the people who lend their tools want next, " +
						"so its title is cut short",
				}},
			issues: []string{
				"lend: Stand-in: Support ValidatingAdmissionPolicy files first.",
				"lend: Stand-in: A long prompt that goes on and on about what the people who lend their tools…",
			},
		},
		{
			name: "prompts, for the first Unit when none is the Problem's",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Catalog: noStandard,
				Objects: []PlanObject{other}, Prompts: []string{"Add a calendar."}},
			issues: []string{"api: Stand-in: Add a calendar."},
		},
		{
			name: "prompts, and no Unit to file them for",
			ws: ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Catalog: noStandard,
				Prompts: []string{"Add a calendar."}},
		},
		{
			name:       "no Framework in the catalog",
			ws:         ProblemWorkspace{Idea: "Neighbours lend tools.", Catalog: []CatalogEntry{withStandard[2]}},
			needsInput: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.ws.Problem, tc.ws.GitProvider = "lend", "gitea"
			workspace, err := ProblemWorkspaceFiles(tc.ws)
			if err != nil {
				t.Fatal(err)
			}
			files, err := StandInPlan(workspace)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := ParsePlan(files)
			if err != nil {
				t.Fatalf("ParsePlan: %v\n%v", err, files)
			}
			if tc.needsInput {
				if plan.NeedsInput == "" {
					t.Fatalf("want needs-input.md, got %v", files)
				}
				return
			}
			current := CurrentModel{Problem: "lend", Objects: tc.ws.Objects, Catalog: tc.ws.Catalog,
				Bundles: tc.ws.Bundles, GitProvider: tc.ws.GitProvider, Domains: tc.ws.Domains, Said: []string{tc.ws.Idea}}
			if refusals := CheckPlan(plan, current); len(refusals) > 0 {
				t.Fatalf("CheckPlan refuses the stand-in's plan: %v\n%s", refusals, files[PlanModelFile])
			}
			created, changed := PlanDiff(plan, current)
			if len(changed) > 0 {
				t.Errorf("changed %v, want nothing changed", changed)
			}
			var gotCreated []string
			for _, o := range created {
				gotCreated = append(gotCreated, o.Ref().String())
				if o.Kind == KindUnit {
					o.APIVersion = ""
					if !reflect.DeepEqual(o, tc.unit) {
						t.Errorf("container\n got %+v\nwant %+v", o, tc.unit)
					}
				}
			}
			if !slices.Equal(plan.Domains, tc.domains) {
				t.Errorf("domains %q, want %q", plan.Domains, tc.domains)
			}
			for _, d := range tc.domains {
				if !strings.Contains(plan.Summary, d) {
					t.Errorf("summary %q doesn't name the Domain %s", plan.Summary, d)
				}
			}
			if !slices.Equal(gotCreated, tc.created) {
				t.Errorf("created %v, want %v", gotCreated, tc.created)
			}
			var gotIssues []string
			for _, i := range plan.Issues {
				gotIssues = append(gotIssues, i.Unit+": "+i.Title)
			}
			if !slices.Equal(gotIssues, tc.issues) {
				t.Errorf("issues\n got %q\nwant %q", gotIssues, tc.issues)
			}
			if !slices.Equal(plan.Releases, tc.releases) {
				t.Errorf("releases %q, want %q", plan.Releases, tc.releases)
			}
			if len(plan.Choices) == 0 || !strings.Contains(plan.Choices[0], "stand-in") {
				t.Errorf("choices %q, want the stand-in to say what it chose", plan.Choices)
			}
		})
	}
}

// A Problem named problem-x plans its idea as Unit x; a later prompt round
// files the prompt for x, not for the model's first Unit.
func TestStandInPlanProblemNamedProblem(t *testing.T) {
	t.Parallel()
	catalog := []CatalogEntry{{Side: SideFramework, Name: "go-cli", SupportedTypes: []string{TypeCLI}}}
	objects := []PlanObject{
		{Kind: KindUnit, Name: "api", Problem: "lend", Type: TypeCLI, GitProvider: "forge", Framework: "go-cli"},
	}
	round := func(ws ProblemWorkspace) Plan {
		t.Helper()
		ws.Problem, ws.GitProvider, ws.Catalog = ProblemRepository("x"), "forge", catalog
		workspace, err := ProblemWorkspaceFiles(ws)
		if err != nil {
			t.Fatal(err)
		}
		files, err := StandInPlan(workspace)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := ParsePlan(files)
		if err != nil {
			t.Fatalf("ParsePlan: %v\n%v", err, files)
		}
		return plan
	}

	idea := round(ProblemWorkspace{Idea: "Neighbours lend tools.", Objects: objects})
	if len(idea.Issues) != 1 || idea.Issues[0].Unit != "x" {
		t.Fatalf("idea round issues %+v, want one for Unit x", idea.Issues)
	}
	prompt := round(ProblemWorkspace{Idea: "Neighbours lend tools.", IdeaPlanned: true, Objects: idea.Objects,
		Prompts: []string{"Add a calendar."}})
	got := make([]string, 0, len(prompt.Issues))
	for _, i := range prompt.Issues {
		got = append(got, i.Unit+": "+i.Title)
	}
	if want := []string{"x: Stand-in: Add a calendar."}; !slices.Equal(got, want) {
		t.Errorf("prompt round issues %q, want %q", got, want)
	}
}

// In a tending round the stand-in decides nothing, and the plan is a tending
// round's.
func TestStandInPlanTending(t *testing.T) {
	t.Parallel()
	workspace, err := ProblemWorkspaceFiles(ProblemWorkspace{Problem: "lens", GitProvider: "gitea", Idea: "A linter.",
		IdeaPlanned: true, Tending: true,
		Failed: []FailedIssue{{Unit: "cli", Number: 1, Title: "Flags", Kind: FailedTask, Tries: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	files, err := StandInPlan(workspace)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := ParseTendPlan(files)
	if err != nil {
		t.Fatalf("ParseTendPlan: %v\n%v", err, files)
	}
	if len(plan.FailedAnswers) != 0 || plan.Summary != StandInTendSummary {
		t.Errorf("plan = %+v, want no answers and the stand-in's summary", plan)
	}
}

// #502: the stand-in starts lean. The first-app idea (the first-app sample's
// one Unit, orders-cli, said as an idea) becomes one Unit; the webshop idea
// (config/samples/webshop/problem.yaml) becomes several, one per deployable
// part it names, each on the catalog's choice for its type, each with its own
// first issue, and each released when a Deployment ships it.
func TestStandInPlanFitsTheSetupToTheProblem(t *testing.T) {
	t.Parallel()
	// The webshop sample's catalog (config/samples/webshop/factory.yaml), and a
	// worker Framework that deploys itself, which the stand-in never takes for a
	// part. The workspace sorts it, so the first Unit is python-cli's first
	// type a Deployment ships, a job, as before #502.
	catalog := []CatalogEntry{
		{Side: SideFramework, Name: "python-fastapi", SupportedTypes: []string{TypeService}},
		{Side: SideFramework, Name: "react-vite", SupportedTypes: []string{TypeStaticSite}},
		{Side: SideFramework, Name: "python-cli", SupportedTypes: []string{TypeCLI, TypeWorker, TypeJob}},
		{Side: SideFramework, Name: "aws-queue-ts", SupportedTypes: []string{TypeWorker}, DeploysItself: true},
		{Side: SideStandard, Name: "ts-standard", SupportedTypes: []string{TypeStaticSite, TypeCLI},
			SupportedFrameworks: []string{"react-vite"}},
		{Side: SideStandard, Name: "python-standard", SupportedTypes: []string{TypeService, TypeCLI, TypeWorker, TypeJob},
			SupportedFrameworks: []string{"python-fastapi", "python-cli"}},
		{Side: SideDeployment, Name: "k8s-manifests",
			SupportedTypes: []string{TypeService, TypeWorker, TypeJob, TypeStaticSite}},
	}
	unit := func(name, kind, framework, standard string) PlanObject {
		return PlanObject{Kind: KindUnit, Name: name, Problem: "shop", Type: kind, GitProvider: "forge",
			Framework: framework, Standard: standard, Deployment: "k8s-manifests"}
	}
	// #820: the chart's release Deployment, sorted before k8s-manifests, says it
	// supports these types, but ships only a cli for a Framework that doesn't
	// deploy itself.
	release := CatalogEntry{Side: SideDeployment, Name: DeploymentGiteaRelease,
		SupportedTypes: []string{TypeCLI, TypeService, TypeStaticSite, TypeWorker, TypeJob}}
	released := func(u PlanObject) PlanObject {
		u.Deployment = DeploymentGiteaRelease
		return u
	}
	const firstApp = "A command-line tool for the shop's staff to work with orders."
	const webshop = "Webshop is an online shop for a small business that sells home goods. A customer " +
		"browses the products by category or by searching, and sees each one's price and whether it is in " +
		"stock. They put products in a cart, change the amounts, and check out as a guest or signed in. They " +
		"pay by card through an external payment provider, on the provider's own page, so the shop never " +
		"sees a card number."
	cases := []struct {
		name    string
		idea    string
		catalog []CatalogEntry
		units   []PlanObject
	}{
		{name: "the first-app idea: one Unit", idea: firstApp, catalog: catalog,
			units: []PlanObject{unit("shop", TypeJob, "python-cli", "python-standard")}},
		{name: "the webshop idea: a Unit per deployable part", idea: webshop, catalog: catalog,
			units: []PlanObject{
				unit("shop", TypeJob, "python-cli", "python-standard"),
				unit("shop-web", TypeStaticSite, "react-vite", "ts-standard"),
				unit("shop-worker", TypeWorker, "python-cli", "python-standard"),
			}},
		{
			// A part the catalog can't build as another type stays in the first
			// Unit: lean, not refused.
			name: "the webshop idea, a catalog with no screen and no worker: one Unit", idea: webshop,
			catalog: []CatalogEntry{catalog[0], catalog[3], catalog[5], catalog[6]},
			units:   []PlanObject{unit("shop", TypeService, "python-fastapi", "python-standard")},
		},
		{
			name: "the webshop idea, two Deployments: each part on a Deployment that ships it (#820)",
			idea: webshop, catalog: append(slices.Clone(catalog), release),
			units: []PlanObject{
				released(unit("shop", TypeCLI, "python-cli", "python-standard")),
				unit("shop-web", TypeStaticSite, "react-vite", "ts-standard"),
				unit("shop-worker", TypeWorker, "python-cli", "python-standard"),
			},
		},
		{
			name: "two Deployments: the first Unit on a Deployment that ships it (#820)", idea: firstApp,
			catalog: []CatalogEntry{catalog[0], catalog[5], catalog[6], release},
			units:   []PlanObject{unit("shop", TypeService, "python-fastapi", "python-standard")},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ws := ProblemWorkspace{Problem: "shop", GitProvider: "forge", Idea: tc.idea, Catalog: tc.catalog}
			workspace, err := ProblemWorkspaceFiles(ws)
			if err != nil {
				t.Fatal(err)
			}
			files, err := StandInPlan(workspace)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := ParsePlan(files)
			if err != nil {
				t.Fatalf("ParsePlan: %v\n%v", err, files)
			}
			current := CurrentModel{Problem: "shop", Catalog: tc.catalog, GitProvider: "forge", NewPrompt: true, Said: []string{tc.idea}}
			if refusals := CheckPlan(plan, current); len(refusals) > 0 {
				t.Fatalf("CheckPlan refuses the stand-in's plan: %v\n%s", refusals, files[PlanModelFile])
			}
			created, _ := PlanDiff(plan, current)
			var got, names, issues []string
			for _, o := range created {
				o.APIVersion = ""
				got = append(got, fmt.Sprintf("%+v", o))
			}
			var want []string
			for _, u := range tc.units {
				want = append(want, fmt.Sprintf("%+v", u))
				names = append(names, u.Name)
				issues = append(issues, u.Name+": Stand-in: start shop")
			}
			if !slices.Equal(got, want) {
				t.Errorf("Units\n got %v\nwant %v", got, want)
			}
			for _, i := range plan.Issues {
				got := i.Unit + ": " + i.Title
				if !slices.Contains(issues, got) {
					t.Errorf("issue %q, want one start issue per Unit %q", got, issues)
				}
			}
			if len(plan.Issues) != len(tc.units) {
				t.Errorf("%d issues, want one per Unit", len(plan.Issues))
			}
			if !slices.Equal(plan.Releases, names) {
				t.Errorf("releases %q, want every Unit, %q", plan.Releases, names)
			}
			if lean := len(tc.units) == 1; lean != slices.ContainsFunc(plan.Choices, func(c string) bool {
				return strings.Contains(c, "starts the Problem lean, with one Unit")
			}) {
				t.Errorf("choices %q: want them to say it starts lean exactly when it makes one Unit", plan.Choices)
			}
		})
	}
}
