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

package controller

import (
	"context"
	"crypto/rand"
	"slices"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// A repository counts as the project's once its Unit was scaffolded or
// adopted there: the lists the read credential, the jobs' token and the
// event hook are made from.
func TestRepositoriesCountOnceTheirUnitIsMade(t *testing.T) {
	t.Parallel()
	const host = "https://git.example.com/apps/"
	place := func(repo string) *factoryv1beta1.UnitPlace { return &factoryv1beta1.UnitPlace{Repository: repo} }
	for _, tt := range []struct {
		name   string
		place  *factoryv1beta1.UnitPlace
		status factoryv1beta1.UnitStatus
		want   []string
	}{
		{"no status yet", nil, factoryv1beta1.UnitStatus{}, nil},
		{"failed, never made", nil, factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitFailed,
			RepositoryURL: host + "web"}, nil},
		{"scaffolding, with an address", nil, factoryv1beta1.UnitStatus{
			Phase: factoryv1beta1.UnitScaffolding, RepositoryURL: host + "web"}, nil},
		{"ready", nil, factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitReady,
			RepositoryURL: host + "web", ScaffoldedPlace: place("web")}, []string{"web"}},
		{"ready, as a release before scaffoldedPlace wrote it", nil, factoryv1beta1.UnitStatus{
			Phase: factoryv1beta1.UnitReady, RepositoryURL: host + "web"}, []string{"web"}},
		{"moving", place("elsewhere"), factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitScaffolding,
			RepositoryURL: host + "elsewhere", ScaffoldedPlace: place("shop")}, []string{"shop"}},
		{"a move that failed", place("elsewhere"), factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitFailed,
			RepositoryURL: host + "elsewhere", ScaffoldedPlace: place("shop")}, []string{"shop"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "web"), Status: tt.status}
			unit.Spec.GitProviderRef.Name, unit.Spec.Place = "forge", tt.place
			gp := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta("apps", "forge")}
			c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(unit, gp).Build()
			read, err := projectRepositories(context.Background(), c, "apps", "forge")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(read, tt.want) {
				t.Errorf("projectRepositories() = %v, want %v", read, tt.want)
			}
			hooked, _, err := (&GitProviderReconciler{Client: c}).hookRepositories(context.Background(), gp)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(hooked, tt.want) {
				t.Errorf("hookRepositories() = %v, want %v", hooked, tt.want)
			}
		})
	}
}

// A Unit's address says where it was made; while
// it moves, that is the place it has.
func TestSettleAddressOfAMove(t *testing.T) {
	t.Parallel()
	unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "web")}
	unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "elsewhere"}
	unit.Status = factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitFailed,
		RepositoryURL:   "https://git.example.com/apps/elsewhere",
		ScaffoldedPlace: &factoryv1beta1.UnitPlace{Repository: "shop", Path: "web"}}
	status := unit.Status.DeepCopy()
	if again := (&UnitReconciler{}).settleAddress(context.Background(), unit, status, &factoryv1beta1.Problem{}); again != 0 {
		t.Errorf("settleAddress() asks again in %s, want not", again)
	}
	if want := "https://git.example.com/apps/shop"; status.RepositoryURL != want {
		t.Errorf("repositoryURL = %q, want %q", status.RepositoryURL, want)
	}
}

// Work starts at the place a Unit's spec names, once it was made there.
func TestMadeWhereNamed(t *testing.T) {
	t.Parallel()
	place := func(repo, path string) *factoryv1beta1.UnitPlace {
		return &factoryv1beta1.UnitPlace{Repository: repo, Path: path}
	}
	for _, tt := range []struct {
		name        string
		phase       factoryv1beta1.UnitPhase
		url         string
		named, made *factoryv1beta1.UnitPlace
		want        bool
	}{
		{"ready", factoryv1beta1.UnitReady, "", place("shop", "web"), place("shop", "web"), true},
		{"ready before the place was recorded", factoryv1beta1.UnitReady, "https://git.example.com/apps/web", nil, nil, true},
		{"failed", factoryv1beta1.UnitFailed, "", nil, nil, false},
		{"sent to another repository", factoryv1beta1.UnitReady, "", place("new", ""), place("shop", ""), false},
		{"sent to another folder", factoryv1beta1.UnitReady, "", place("shop", "b"), place("shop", "a"), false},
		{"sent elsewhere before the place was recorded", factoryv1beta1.UnitReady, "https://git.example.com/apps/web",
			place("new", ""), nil, false},
	} {
		unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "web")}
		unit.Spec.Place = tt.named
		unit.Status = factoryv1beta1.UnitStatus{Phase: tt.phase, RepositoryURL: tt.url, ScaffoldedPlace: tt.made}
		if got := madeWhereNamed(unit); got != tt.want {
			t.Errorf("%s: madeWhereNamed() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// pushOther makes repository name of ns's organization on the fake GitHub,
// with one commit thopus didn't make.
func pushOther(ns, name string) {
	GinkgoHelper()
	host := githubHostOf(ns)
	repo, err := host.EnsureRepository(ctx, name, "")
	Expect(err).NotTo(HaveOccurred())
	_, err = host.PushInitialCommit(ctx, repo, scaffold.Tree{"README.md": {Data: []byte("# Ledger\n")}},
		"First commit", ports.Signature{Name: "ada", Email: "ada@example.com"})
	Expect(err).NotTo(HaveOccurred())
}

// githubCommits is how many commits the main of repository name has, up to 5.
func githubCommits(ns, name string) int {
	GinkgoHelper()
	host := githubHostOf(ns)
	commits, err := host.History(ctx, host.Repository(name), 5)
	Expect(err).NotTo(HaveOccurred())
	return len(commits)
}

var _ = Describe("The repositories that count as a project's", func() {
	It("counts a repository once its Unit was scaffolded there", func() {
		ns := newProjectNamespace()
		provider := githubProvider(ns, true)
		pushOther(ns, "ledger")
		ledger := newUnit(ns, "ledger", "webshop-core", factoryv1beta1.UnitTypeService)
		ledger.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "github"}
		ledger.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(ledger)
		githubOrdersAPI(ns, provider)
		Eventually(func(g Gomega) {
			var unit factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "ledger"), &unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
		}).Should(Succeed())
		eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Eventually(func() bool {
			_, ok := githubHostFake.RepoSecret(ns, "orders-api", ActionsSecretReadToken)
			return ok
		}).Should(BeTrue())
		_, ok := githubHostFake.RepoSecret(ns, "ledger", ActionsSecretReadToken)
		Expect(ok).To(BeFalse())
		var unit factoryv1beta1.Unit
		Expect(k8sClient.Get(ctx, key(ns, "ledger"), &unit)).To(Succeed())
		Expect(unit.Status.RepositoryURL).To(BeEmpty())
	})

	It("keeps the operator's own secret where a Unit was made, whatever release made it, and only there", func() {
		ns := newProjectNamespace()
		provider := githubProvider(ns, true)
		pushOther(ns, "ledger")
		githubOrdersAPI(ns, provider)
		orders := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		pushed := githubCommits(ns, "orders-api")

		By("reading a made Unit's status without the place, as releases before it wrote it")
		Eventually(func(g Gomega) {
			// Read again: the operator may write it in between.
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), orders)).To(Succeed())
			orders.Status.ScaffoldedPlace = nil
			g.Expect(madeIn(orders)).To(Equal("orders-api"))
			g.Expect(k8sClient.Status().Update(ctx, orders)).To(Succeed())
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			var unit factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(unit.Status.ScaffoldedPlace).To(Equal(&factoryv1beta1.UnitPlace{Repository: "orders-api"}))
			g.Expect(unit.Status.RepositoryURL).To(HaveSuffix("/" + ns + "/orders-api"))
		}).Should(Succeed())
		Expect(githubCommits(ns, "orders-api")).To(Equal(pushed), "it is not scaffolded again")

		By("keeping none where no Unit was made, and leaving the repository's own secrets")
		ledger := newUnit(ns, "ledger", "webshop-core", factoryv1beta1.UnitTypeService)
		ledger.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "github"}
		ledger.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(ledger)
		var unit factoryv1beta1.Unit
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "ledger"), &unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
		}).Should(Succeed())
		host := githubHostOf(ns)
		secrets, ok := host.(ports.RepositoryActions)
		Expect(ok).To(BeTrue())
		for _, name := range []string{ActionsSecretReadToken, "DEPLOY_KEY"} {
			Expect(secrets.SetRepositoryActionsSecret(ctx, host.Repository("ledger"), name, rand.Text())).To(Succeed())
		}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "ledger"), &unit)).To(Succeed())
			unit.Status.RepositoryURL = host.Repository("ledger").WebURL
			g.Expect(k8sClient.Status().Update(ctx, &unit)).To(Succeed())
		}).Should(Succeed())
		Expect(patch(&unit, func() {
			unit.Annotations = map[string]string{factoryv1beta1.AnnotationRetry: "again"}
		})).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "ledger"), &unit)).To(Succeed())
			g.Expect(unit.Status.RepositoryURL).To(BeEmpty())
			_, ok := githubHostFake.RepoSecret(ns, "ledger", ActionsSecretReadToken)
			g.Expect(ok).To(BeFalse())
		}).Should(Succeed())
		_, ok = githubHostFake.RepoSecret(ns, "ledger", "DEPLOY_KEY")
		Expect(ok).To(BeTrue(), "the repository's own secrets stay")
		_, ok = githubHostFake.RepoSecret(ns, "orders-api", ActionsSecretReadToken)
		Expect(ok).To(BeTrue())
	})

	It("reads the repository a move left while main names the Unit there", func() {
		ns := newProjectNamespace()
		githubProvider(ns, true)
		pushOther(ns, "ledger")
		host := githubHostOf(ns)
		old, err := host.EnsureRepository(ctx, "old-home", "")
		Expect(err).NotTo(HaveOccurred())
		_, err = host.PushInitialCommit(ctx, old, scaffold.Tree{"services/orders/.thopus.yaml": bareIdentity(ns)},
			"Import", ports.Signature{Name: "ada", Email: "ada@example.com"})
		Expect(err).NotTo(HaveOccurred())
		for _, tt := range []struct {
			from factoryv1beta1.UnitReshapeSource
			want bool
		}{
			{factoryv1beta1.UnitReshapeSource{Unit: "orders-api", Repository: "old-home", Path: "services/orders"}, true},
			{factoryv1beta1.UnitReshapeSource{Unit: "orders-api", Repository: "old-home"}, false},
			{factoryv1beta1.UnitReshapeSource{Unit: "cart", Repository: "old-home", Path: "services/orders"}, false},
			{factoryv1beta1.UnitReshapeSource{Unit: "ledger", Repository: "ledger"}, false},
		} {
			got, err := leftByUnit(ctx, host, ns, tt.from)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(tt.want), "%+v", tt.from)
		}
		got, err := leftByUnit(ctx, host, "another-project",
			factoryv1beta1.UnitReshapeSource{Unit: "orders-api", Repository: "old-home", Path: "services/orders"})
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(BeFalse())
	})
})
