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

package gitea

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// TestGiteaSharedRepositoryIntegration scaffolds two Units into folders of
// one repository on a real Gitea, as the Unit reconciler does (#270): the
// first Unit's render as the repository's first commit, main protected with
// the check every pull request needs and each Unit's release tags kept to
// the operator, then the second Unit's render as a pull request the
// operator's account merges past those checks, which never ran. main ends
// with both folders and the root naming both Units, and a Unit's release
// tag in its folder is the operator's to push. Skipped unless
// THOPUS_GITEA_URL is set (make test-gitea).
func TestGiteaSharedRepositoryIntegration(t *testing.T) {
	t.Parallel()
	base := os.Getenv("THOPUS_GITEA_URL")
	if base == "" {
		t.Skip("THOPUS_GITEA_URL not set")
	}
	creds := ports.Credentials{Username: os.Getenv("THOPUS_GITEA_USERNAME"), Token: os.Getenv("THOPUS_GITEA_TOKEN")}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	p, err := Client{}.Provider(ports.Config{URL: base, Owner: "webshop", Credentials: creds})
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("it-shared-%d", time.Now().UnixNano())
	t.Cleanup(func() { deleteRepo(t, base, "webshop", name, creds.Token) })
	repo, err := p.EnsureRepository(ctx, name, "integration test")
	if err != nil {
		t.Fatal(err)
	}

	ci, err := model.CIByName(model.CIGiteaActions)
	if err != nil {
		t.Fatal(err)
	}
	layers := []scaffold.Layer{
		{Side: model.SideFramework, Name: "app", Ref: "v1.0.0", Files: scaffold.Tree{
			"app.txt.tmpl": {Data: []byte("{{ .Unit }} in {{ .Path }}\n")}}},
		{Side: model.SideStandard, Name: "std", Ref: "v1.0.0", Files: scaffold.Tree{
			"Makefile": {Data: []byte("check:\n\ttrue\n")},
			".thopus/ci/giteaActions/.gitea/workflows/check.yaml": {Data: []byte(
				"on: pull_request\njobs:\n  check:\n    runs-on: no-such-runner\n    steps:\n      - run: \"true\"\n")}}},
	}
	in := func(unit, path string) scaffold.Input {
		return scaffold.Input{Project: "webshop", Problem: "shop", Unit: unit, Path: path, Type: "service",
			Framework: "app", Standard: "std", CI: ci}
	}
	orders := scaffold.RepositoryUnit{Name: "orders-api", Path: "orders"}
	first, err := scaffold.BuildInFolder(in("orders-api", "orders"), layers, scaffold.Options{},
		[]scaffold.RepositoryUnit{orders}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.PushInitialCommit(ctx, repo, first.Files, "Scaffold orders-api\n\nthopus-Unit: webshop/orders-api\n",
		testAuthor); err != nil {
		t.Fatal(err)
	}
	if err := p.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{StatusContexts: ci.CheckContexts,
		ProtectedPaths: []string{scaffold.UnitIdentityPath("orders"), scaffold.UnitIdentityPath("catalog")}}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"orders", "catalog"} {
		if err := p.ProtectTags(ctx, repo, model.UnitReleaseTags(u)); err != nil {
			t.Fatalf("protecting %s's tags: %v", u, err)
		}
	}

	onMain, mainHead, err := p.ReadFiles(ctx, repo, ports.DefaultBranch, []string{scaffold.IdentityPath})
	if err != nil {
		t.Fatal(err)
	}
	root, err := scaffold.SharedRoot(onMain, "webshop", "shop")
	if err != nil {
		t.Fatal(err)
	}
	later, err := scaffold.BuildInFolder(in("catalog-api", "catalog"), layers, scaffold.Options{},
		append(root.Units, scaffold.RepositoryUnit{Name: "catalog-api", Path: "catalog"}), false)
	if err != nil {
		t.Fatal(err)
	}
	branch := scaffold.ScaffoldBranch("catalog-api")
	head, err := p.PushBranch(ctx, repo, mainHead, branch, later.Files, nil, "Scaffold catalog-api\n", testAuthor)
	if err != nil {
		t.Fatal(err)
	}
	title, body := scaffold.ScaffoldPullRequest(in("catalog-api", "catalog"))
	pr, err := p.OpenPullRequest(ctx, repo, branch, ports.DefaultBranch, title, body)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ForceMergePullRequest(ctx, repo, pr.Number, head, title, "Scaffold catalog-api\n"); err != nil {
		t.Fatalf("the operator merging the scaffold past checks that never ran: %v", err)
	}

	files, _, err := p.ReadFiles(ctx, repo, ports.DefaultBranch, []string{scaffold.IdentityPath, "orders/app.txt",
		"catalog/app.txt", "catalog/.thopus.yaml", "orders/Makefile", "catalog/Makefile", scaffold.SharedMakefilePath})
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{"orders/app.txt": "orders-api in orders\n",
		"catalog/app.txt": "catalog-api in catalog\n", "orders/Makefile": "check:\n\ttrue\n",
		"catalog/Makefile": "check:\n\ttrue\n"} {
		if got := string(files[p].Data); got != want {
			t.Errorf("main's %s = %q, want %q", p, got, want)
		}
	}
	id, err := scaffold.ParseIdentity(files[scaffold.IdentityPath].Data)
	if err != nil || !slices.Equal(id.Units, []scaffold.RepositoryUnit{
		{Name: "catalog-api", Path: "catalog", OwnStandard: true}, {Name: "orders-api", Path: "orders", OwnStandard: true}}) {
		t.Errorf("main's root names %+v, %v; want both Units", id.Units, err)
	}
	if _, ok := files[scaffold.SharedMakefilePath]; !ok {
		t.Errorf("main has no %s", scaffold.SharedMakefilePath)
	}

	merged, err := p.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	tag := model.UnitTag("orders", "v1.0.0")
	if err := p.CreateTag(ctx, repo, tag, merged, "Release "+tag); err != nil {
		t.Fatalf("the operator tagging %s: %v", tag, err)
	}
	if got, err := p.GetTag(ctx, repo, tag); err != nil || got != merged {
		t.Errorf("GetTag(%s) = %q, %v; want %s", tag, got, err, merged)
	}
	if got, err := p.GetTag(ctx, repo, "v1.0.0"); err != nil || got != "" {
		t.Errorf("GetTag(v1.0.0) = %q, %v; want none: the Unit's tag is in its folder", got, err)
	}
}
