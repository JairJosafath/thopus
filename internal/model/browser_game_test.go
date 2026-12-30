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
)

// #958: on the chart's own catalog, a game in the browser is served from the
// cluster or released as an archive to host elsewhere, and every other
// Framework's website that doesn't deploy itself is only served.
func TestBrowserGameIsReleasedAsAnArchive958(t *testing.T) {
	t.Parallel()
	var games, websites []string
	for _, e := range chartCatalog(t) {
		if e.Side != SideFramework || !e.Supports(TypeStaticSite) || e.DeploysItself {
			continue
		}
		if err := CheckDeploysItself(e, TypeStaticSite, "", DeploymentK8sManifests); err != nil {
			t.Errorf("%s can't be served from the cluster: %v", e.Name, err)
		}
		if err := CheckDeploysItself(e, TypeStaticSite, "", filesRelease); err != nil {
			websites = append(websites, e.Name)
		} else {
			games = append(games, e.Name)
		}
	}
	if !slices.Equal(games, []string{"godot-web"}) || !slices.Contains(websites, "react-vite") {
		t.Errorf("released as files: %v, refused: %v; want godot-web alone released, and react-vite refused", games, websites)
	}
}

// #958: releasesFiles reaches the rule through the catalog a planner reads, so
// what checks a plan's parts there says the same as the Unit's check.
func TestReleasesFilesReachesTheWorkspace958(t *testing.T) {
	t.Parallel()
	files := map[bool]Need{}
	for _, releases := range []bool{true, false} {
		catalog := []CatalogEntry{
			{Side: SideFramework, Name: "our-game", SupportedTypes: []string{TypeStaticSite}, ReleasesFiles: releases},
			{Side: SideDeployment, Name: filesRelease, SupportedTypes: []string{TypeStaticSite}},
		}
		out := workspaceCatalog(catalog, nil)
		if got := standInDeployment(out, out.Frameworks[0], TypeStaticSite) == filesRelease; got != releases {
			t.Errorf("releasesFiles %v: the stand-in planner picks %s = %v", releases, filesRelease, got)
		}
		written, err := ProblemWorkspaceFiles(ProblemWorkspace{Problem: "game", Namespace: "games", GitProvider: ProviderGitHub,
			Catalog: catalog})
		if err != nil {
			t.Fatal(err)
		}
		have, err := ReadInstalled(written)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range releaseNeeds(Part{Name: "game", Type: TypeStaticSite, Framework: "our-game", Deployment: filesRelease}, have) {
			files[releases] = n
		}
	}
	if files[true].Status != NeedExists || files[false].Status == NeedExists ||
		!strings.Contains(files[false].What, "releasesFiles") {
		t.Errorf("a part released as files: %+v with releasesFiles, %+v without", files[true], files[false])
	}
}
