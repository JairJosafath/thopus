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
	"strings"
	"testing"
)

// filesRelease is the Deployment that releases a Unit as files.
const filesRelease = DeploymentGiteaRelease

// browserExtensionPlan is a plan for the fact checker as a browser extension:
// the extension, released as files, beside the service it asks. It is the
// recorded plan of that idea (hack/baseline/results/2026-12-25-1b64ab47f.json,
// run 6), shortened, with its page as an extension: that planner weighed one
// and chose a page, since nobody had asked for an extension.
const browserExtensionPlan = `apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: extension
spec:
  problemRef: {name: fact-checker}
  description: Shows beside a YouTube video whether its statements are true
  type: extension
  gitProviderRef: {name: git}
  frameworkRef: {name: react-vite}
  standardRef: {name: ts-standard}
  deploymentRef: {name: ` + filesRelease + `}
  uses: [{unit: api}]
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: api
spec:
  problemRef: {name: fact-checker}
  description: Reads a video's captions and checks each statement
  type: service
  gitProviderRef: {name: git}
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
`

// browserExtensionServiceApart is why that plan has a second part, as recorded.
const browserExtensionServiceApart = `---
kind: Choice
core: rule
name: service-apart
decides: [unit api]
picks: a part of its own
over: ["extension alone: it can't keep the checks for the next viewer, and would show the checker's key to everyone"]
said: "When someone watches a YouTube video, it checks whether the statements are true."
units: [api]
---
A service behind the extension has the claims judged and keeps them for every
later viewer.
`

// #929: a plan for a browser extension in React ends in choices that the
// chart's own catalog takes, and a website still gets no release of files.
func TestBrowserExtensionPlansOnReactVite929(t *testing.T) {
	t.Parallel()
	current := CurrentModel{Namespace: "fact-checker", Problem: "fact-checker", Catalog: chartCatalog(t), GitProvider: "git",
		Said: []string{"A browser extension. When someone watches a YouTube video, it checks whether the statements are true."}}
	check := func(model string) []Refusal {
		plan, err := ParsePlan(map[string]string{
			PlanModelFile:                   model,
			"plan/context/service-apart.md": browserExtensionServiceApart,
			PlanChoicesFile:                 "- extension is a browser extension on react-vite; api is the service it asks\n",
			PlanSummaryFile:                 "Planned the fact checker as a browser extension.\n",
		})
		if err != nil {
			t.Fatal(err)
		}
		return CheckPlan(plan, current)
	}
	if got := check(browserExtensionPlan); got != nil {
		t.Errorf("the browser extension plan is refused: %v", got)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"a website released as files": {"type: extension", "type: static-site", "is type extension with " + filesRelease},
		"an extension on Kubernetes":  {"{name: " + filesRelease + "}", "{name: k8s-manifests}", "k8s-manifests"},
	} {
		refusals := check(strings.Replace(browserExtensionPlan, c.old, c.new, 1))
		if len(refusals) != 1 || !strings.Contains(refusals[0].Reason, c.want) {
			t.Errorf("%s: refusals %v, want one saying %q", name, refusals, c.want)
		}
	}
	for _, e := range current.Catalog {
		if e.Side == SideFramework && e.Name == "react-vite" && !strings.Contains(e.Description, "browser extension") {
			t.Errorf("react-vite's description doesn't tell a planner of browser extensions: %q", e.Description)
		}
	}
}

// #929: a website stays refused a release of files, and the refusal says what
// to pick instead: always a Deployment that serves it, and type extension only
// where the Framework makes one.
func TestWebsiteReleasedAsFilesNamesWhatToPick929(t *testing.T) {
	t.Parallel()
	reactVite := CatalogEntry{Side: SideFramework, Name: "react-vite", SupportedTypes: []string{TypeStaticSite, TypeExtension}}
	godot := CatalogEntry{Side: SideFramework, Name: "godot-web", SupportedTypes: []string{TypeStaticSite}}
	if err := CheckDeploysItself(reactVite, TypeExtension, "", filesRelease); err != nil {
		t.Errorf("a browser extension is refused: %v", err)
	}
	for _, c := range []struct {
		framework CatalogEntry
		end       string
	}{
		{reactVite, "react-vite doesn't, so pick the Deployment that deploys it, such as k8s-manifests; " +
			"a browser extension, released as files that a person loads, is type extension with " + filesRelease},
		{godot, "godot-web doesn't, so pick the Deployment that deploys it, such as k8s-manifests"},
	} {
		if err := CheckDeploysItself(c.framework, TypeStaticSite, "", filesRelease); err == nil || !strings.HasSuffix(err.Error(), c.end) {
			t.Errorf("%s: %v, want one ending %q", c.framework.Name, err, c.end)
		}
	}
}
