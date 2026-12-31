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
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// #994 (docs/plans/done/everyday-settings-in-the-ui.md, step 12): a Problem names a
// repository somebody has, and the operator makes the Unit and the Crew.
var _ = Describe("Problem that adopts a repository", func() {
	const repo = "orders-api"
	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
	})

	adopting := func(name string, mutate func(*factoryv1beta1.Problem)) *factoryv1beta1.Problem {
		problem := newHandProblem(ns, name)
		problem.Spec.GitProviderRef.Name = "forge"
		problem.Spec.Adopt = &factoryv1beta1.ProblemAdopt{Repository: repo}
		if mutate != nil {
			mutate(problem)
		}
		return problem
	}
	// says waits for one of the Problem's conditions to have reason.
	says := func(name, kind string, status metav1.ConditionStatus, reason string) *factoryv1beta1.Problem {
		GinkgoHelper()
		problem := &factoryv1beta1.Problem{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, name), problem)).To(Succeed())
			g.Expect(condition(problem.Status.Conditions, kind)).To(And(Not(BeNil()),
				HaveField("Status", status), HaveField("Reason", reason)))
		}).Should(Succeed())
		return problem
	}
	waitsForFile := func(name string) *factoryv1beta1.Problem {
		GinkgoHelper()
		return says(name, factoryv1beta1.ConditionAdopted, metav1.ConditionFalse, factoryv1beta1.ReasonWaitingForFile)
	}
	code := func(identity string) scaffold.Tree {
		tree := scaffold.Tree{
			"Cargo.toml": {Data: []byte("[package]\nname = \"orders-api\"\n")},
			".github/workflows/ci.yml": {Data: []byte(
				"name: ci\non: [push, pull_request]\njobs:\n  test: {}\n  lint: {}\n")},
			".github/workflows/release.yml": {Data: []byte("name: release\non: push\njobs:\n  build: {}\n")},
		}
		if identity != "" {
			tree[scaffold.IdentityPath] = scaffold.File{Data: []byte(identity)}
		}
		return tree
	}
	get := func(name string, obj client.Object) {
		GinkgoHelper()
		Eventually(func() error { return k8sClient.Get(ctx, key(ns, name), obj) }).Should(Succeed())
	}

	It("waits for the file without a write to the repository, then works, and proposes the checks main reports", func() {
		gitFake.SeedRepoFiles(ns, repo, "Import\n", code(""))
		mustCreate(adopting("shop", func(b *factoryv1beta1.Problem) {
			b.Spec.Adopt.CheckCommand = "cargo test"
			b.Spec.Parallel = 2
			b.Spec.CrewDefaults.Approval = []factoryv1beta1.ApprovalRule{{Paths: []string{"docs/"},
				Require: factoryv1beta1.ApprovalPerson}}
		}))
		problem := waitsForFile("shop")
		Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemHandWritten))
		Expect(problem.Status.Adoption.RepositoryURL).To(HaveSuffix("/" + ns + "/" + repo))
		Expect(problem.Status.Adoption.Identity).To(Equal("project: " + ns +
			"\nproblem: shop\nunit: orders-api\ntype: service\nscaffoldedFrom: []\n"))
		Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionChecksProposed)).To(BeNil(),
			"nothing is said of a repository that hasn't said yes")
		Expect(problem.Status.Created).To(ConsistOf(factoryv1beta1.ProblemObject{Kind: "Unit", Name: repo},
			factoryv1beta1.ProblemObject{Kind: "Crew", Name: repo}))

		var unit factoryv1beta1.Unit
		get(repo, &unit)
		Expect(controlledBy(&unit, problem)).To(BeTrue())
		Expect(unit.Spec.Adopt).To(BeTrue())
		Expect(unit.Spec.CheckCommand).To(Equal("cargo test"))
		Expect(unit.Spec.GitProviderRef.Name).To(Equal("forge"))
		Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
		Expect(unit.Status.RepositoryURL).To(BeEmpty(), "no credential, hook or issue reaches a repository without it")
		var crew factoryv1beta1.Crew
		get(repo, &crew)
		Expect(crew.Spec.Approval).To(Equal([]factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalPerson}}),
			"every change waits for a person, whatever the Problem's defaults are")
		Expect(crew.Spec.Implementer.Name).To(Equal("implementer"))
		Expect(crew.Spec.Parallel).To(Equal(int32(2)))

		By("looking again and again, and never writing")
		looks := gitFake.HistoryCount(ns, repo)
		Eventually(func() int { return gitFake.HistoryCount(ns, repo) }).Should(BeNumerically(">", looks+1))
		Expect(gitFake.Writes(ns, repo)).To(BeEmpty())

		By("somebody who may write there committing the file")
		gitFake.SeedRepoFiles(ns, repo, "Import\n", code(problem.Status.Adoption.Identity))
		gitFake.SetCheckContexts(ns, repo, ports.DefaultBranch, "success", map[string]string{
			"ci / test (push)": "success", "release / build (push)": "success"})
		eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		says("shop", factoryv1beta1.ConditionAdopted, metav1.ConditionTrue, factoryv1beta1.ReasonAdopted)
		problem = says("shop", factoryv1beta1.ConditionChecksProposed, metav1.ConditionTrue,
			factoryv1beta1.ReasonChecksProposed)
		Expect(problem.Status.Adoption.CheckContexts).To(Equal([]string{"ci / test*"}),
			"not lint, which main doesn't report, nor release, which runs on no pull request")
		Expect(gitFake.ProtectedBranches(ns, repo)).NotTo(ContainElement("main"), "a proposal is no choice")

		By("a person taking the proposal")
		get(repo, &unit)
		Expect(patch(&unit, func() { unit.Spec.CheckContexts = problem.Status.Adoption.CheckContexts })).To(Succeed())
		problem = says("shop", factoryv1beta1.ConditionChecksProposed, metav1.ConditionFalse,
			factoryv1beta1.ReasonChecksFound)
		Expect(problem.Status.Adoption.CheckContexts).To(BeEmpty())
		Expect(gitFake.ProtectedBranches(ns, repo)).To(ContainElement("main"))
		Expect(gitFake.Repo(ns, repo).Commits).To(HaveLen(1), "an adopted repository is never written")
	})

	It("leaves even a secret of its own name in the repository until the file says yes", func() {
		provider := githubProvider(ns, true)
		mustCreate(provider)
		pushOther(ns, repo)
		host := githubHostOf(ns)
		secrets, ok := host.(ports.RepositoryActions)
		Expect(ok).To(BeTrue())
		Expect(secrets.SetRepositoryActionsSecret(ctx, host.Repository(repo), ActionsSecretReadToken, rand.Text())).
			To(Succeed())
		mustCreate(adopting("shop", func(b *factoryv1beta1.Problem) { b.Spec.GitProviderRef.Name = "github" }))
		waitsForFile("shop")

		By("the Unit's status naming the repository, which has settleAddress clean up there for any other Unit")
		var unit factoryv1beta1.Unit
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, repo), &unit)).To(Succeed())
			unit.Status.RepositoryURL = host.Repository(repo).WebURL
			g.Expect(k8sClient.Status().Update(ctx, &unit)).To(Succeed())
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, repo), &unit)).To(Succeed())
			g.Expect(unit.Status.RepositoryURL).To(BeEmpty())
		}).Should(Succeed())
		_, ok = githubHostFake.RepoSecret(ns, repo, ActionsSecretReadToken)
		Expect(ok).To(BeTrue(), "nothing is written there, a delete included")
		Expect(githubCommits(ns, repo)).To(Equal(1))
	})

	It("makes no repository, and says the same of one that is missing, empty or another project's", func() {
		mustCreate(adopting("shop", nil))
		message := func() string {
			return condition(waitsForFile("shop").Status.Conditions, factoryv1beta1.ConditionAdopted).Message
		}
		missing := message()
		looked := func() {
			GinkgoHelper()
			looks := gitFake.HistoryCount(ns, repo)
			Eventually(func() int { return gitFake.HistoryCount(ns, repo) }).Should(BeNumerically(">", looks+1))
		}
		looked()
		Expect(gitFake.Writes(ns, repo)).To(BeEmpty(), "the operator didn't make it")

		gitFake.ClearRepo(ns, repo)
		looked()
		Expect(message()).To(Equal(missing))

		gitFake.SeedRepoFiles(ns, repo, "Import\n", code(
			"project: secret-shop\nproblem: x\nunit: billing\ntype: service\nscaffoldedFrom: []\n"))
		looked()
		Expect(message()).To(Equal(missing), "whoever wrote the Problem may not be allowed to see it")

		gitFake.SeedRepoBranch(ns, repo, "master", "Import\n", code(""))
		looked()
		Expect(message()).To(Equal(missing))
		Expect(gitFake.Writes(ns, repo)).To(BeEmpty())
	})

	It("reads nothing for a Task made by hand before the file is there", func() {
		gitFake.SeedRepoFiles(ns, repo, "Import\n", code(""))
		mustCreate(newAgent(ns, 3), adopting("shop", nil))
		waitsForFile("shop")
		mustCreate(newTask(ns, "early", "Do it"))
		Eventually(func(g Gomega) {
			g.Expect(condition(getTask(g, ns, "early").Status.Conditions, ConditionProgressing)).To(And(Not(BeNil()),
				HaveField("Message", "Waiting for Unit orders-api to be Ready")))
		}).Should(Succeed())
		Expect(gitFake.Writes(ns, repo)).To(BeEmpty())
	})

	It("lets the first of two Problems keep the repository, and leaves another's Unit alone", func() {
		mustCreate(adopting("shop", nil))
		waitsForFile("shop")
		mustCreate(adopting("late", nil))
		late := says("late", factoryv1beta1.ConditionAdopted, metav1.ConditionFalse, factoryv1beta1.ReasonNameTaken)
		Expect(late.Status.Created).To(BeEmpty())
		var unit factoryv1beta1.Unit
		get(repo, &unit)
		Expect(unit.Spec.ProblemRef.Name).To(Equal("shop"))
		Expect(controlledBy(&unit, late)).To(BeFalse())
	})

	It("makes the Unit and the Crew once: a person's delete stays one", func() {
		mustCreate(adopting("shop", nil))
		waitsForFile("shop")
		Expect(k8sClient.Delete(ctx, &factoryv1beta1.Crew{ObjectMeta: objectMeta(ns, repo)})).To(Succeed())
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, repo), &factoryv1beta1.Crew{}))
		}).WithTimeout(3 * time.Second).Should(BeTrue())
		Expect(k8sClient.Delete(ctx, &factoryv1beta1.Unit{ObjectMeta: objectMeta(ns, repo)})).To(Succeed())
		says("shop", factoryv1beta1.ConditionAdopted, metav1.ConditionFalse, factoryv1beta1.ReasonUnitDeleted)
	})

	It("pauses the Crew with the Problem", func() {
		problem := adopting("shop", func(b *factoryv1beta1.Problem) { b.Spec.Paused = true })
		mustCreate(problem)
		waitsForFile("shop")
		paused := func(want bool) {
			GinkgoHelper()
			Eventually(func(g Gomega) {
				var crew factoryv1beta1.Crew
				g.Expect(k8sClient.Get(ctx, key(ns, repo), &crew)).To(Succeed())
				g.Expect(crew.Spec.Paused).To(Equal(want))
			}).Should(Succeed())
		}
		paused(true)
		Expect(k8sClient.Get(ctx, key(ns, "shop"), problem)).To(Succeed())
		Expect(patch(problem, func() { problem.Spec.Paused = false })).To(Succeed())
		paused(false)
	})

	// #1046: its page has Pause, a budget per day, a cost per attempt and parallel work, so each must hold for the
	// one Crew the operator made, also when it is set long after.
	It("holds its pause, budgets and parallel work for a Crew that works already (#1046)", func() {
		problemAgents(ns, 3)
		gitFake.SeedRepoFiles(ns, repo, "Import\n", code("project: "+ns+
			"\nproblem: shop\nunit: orders-api\ntype: service\nscaffoldedFrom: []\n"))
		gitFake.SetCheckContexts(ns, repo, ports.DefaultBranch, "success", map[string]string{"ci / test (push)": "success"})
		mustCreate(adopting("shop", func(b *factoryv1beta1.Problem) {
			b.Spec.Adopt.CheckContexts = []string{"ci / test*"}
		}))
		// Its main is guarded, so nothing but what is set below keeps its agents from starting.
		says("shop", factoryv1beta1.ConditionChecksProposed, metav1.ConditionFalse, factoryv1beta1.ReasonChecksFound)
		set := func(mutate func(*factoryv1beta1.ProblemSpec)) {
			GinkgoHelper()
			var problem factoryv1beta1.Problem
			Expect(k8sClient.Get(ctx, key(ns, "shop"), &problem)).To(Succeed())
			Expect(patch(&problem, func() { mutate(&problem.Spec) })).To(Succeed())
		}
		ready := func(title string) string {
			return fmt.Sprintf("%s-%d", repo, gitFake.AddIssue(ns, repo, title, clearIssue, []string{model.LabelReady}))
		}
		none := func(name string, obj client.Object) {
			GinkgoHelper()
			Consistently(func() bool { return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, name), obj)) }).
				WithTimeout(3 * time.Second).Should(BeTrue())
		}

		By("pausing it: a ready issue starts no Task")
		set(func(s *factoryv1beta1.ProblemSpec) { s.Paused = true })
		Eventually(func(g Gomega) { g.Expect(getCrew(g, ns).Spec.Paused).To(BeTrue()) }).Should(Succeed())
		first := ready("Validate orders")
		none(first, &factoryv1beta1.Task{})

		By("setting parallel work and a cost per attempt, which reach the Crew")
		set(func(s *factoryv1beta1.ProblemSpec) { s.Parallel, s.CrewDefaults.TaskBudgetUSD = 4, 5 })
		Eventually(func(g Gomega) {
			crew := getCrew(g, ns)
			g.Expect(crew.Spec.Parallel).To(Equal(int32(4)))
			g.Expect(crew.Spec.TaskBudgetUSD).To(Equal(int32(5)))
			g.Expect(crew.Spec.Approval).To(Equal([]factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalPerson}}),
				"every change still waits for a person")
		}).Should(Succeed())

		// The Crew files its onboarding issue once it may work, which takes one of the four places.
		By("resuming it: the issue starts, and its run costs a dollar")
		set(func(s *factoryv1beta1.ProblemSpec) { s.Paused = false })
		finishSandboxPushing(ns, first, 1000)

		By("a budget of one dollar a day: the next issue starts no run")
		set(func(s *factoryv1beta1.ProblemSpec) { s.DailyBudgetUSD = 1 })
		says("shop", factoryv1beta1.ConditionWithinDailyBudget, metav1.ConditionFalse, model.ReasonOverDailyBudget)
		second := ready("Report invalid orders")
		Eventually(func(g Gomega) {
			g.Expect(condition(getTask(g, ns, second).Status.Conditions, ConditionProgressing)).To(And(Not(BeNil()),
				HaveField("Reason", model.ReasonOverDailyBudget)))
		}).Should(Succeed())
		none(second+"-r1-implement", newSandbox())

		By("raising it: the run starts")
		set(func(s *factoryv1beta1.ProblemSpec) { s.DailyBudgetUSD = 2 })
		Eventually(func(g Gomega) { sandboxExists(g, ns, second+"-r1-implement") }).Should(Succeed())
	})

	It("takes adopt at creation or never, without an idea, and only a repository of the GitProvider's owner", func() {
		refused := func(mutate func(*factoryv1beta1.Problem), why string) {
			GinkgoHelper()
			Expect(k8sClient.Create(ctx, adopting("refused", mutate))).To(MatchError(ContainSubstring(why)))
		}
		refused(func(b *factoryv1beta1.Problem) { b.Spec.Idea = "A shop" }, "adopt is for a Problem without an idea")
		for _, name := range []string{"other/orders-api", "Orders", "-x", "a.b", ".."} {
			refused(func(b *factoryv1beta1.Problem) { b.Spec.Adopt.Repository = name }, "repository must be a DNS label")
		}
		refused(func(b *factoryv1beta1.Problem) { b.Spec.Adopt.Repository = "problem-shop" }, "can't start with problem-")
		refused(func(b *factoryv1beta1.Problem) { b.Spec.Adopt.Repository = strings.Repeat("a", 64) }, "may not be more than 63")
		refused(func(b *factoryv1beta1.Problem) { b.Spec.Adopt.CheckCommand = " make" }, "starts and ends with a word")
		refused(func(b *factoryv1beta1.Problem) { b.Spec.Adopt.CheckContexts = []string{""} }, "checkContexts[0]")

		hand := newHandProblem(ns, "hand")
		mustCreate(hand)
		Expect(patch(hand, func() { hand.Spec.Adopt = &factoryv1beta1.ProblemAdopt{Repository: repo} })).
			To(MatchError(ContainSubstring("adopt is set at creation or never")))
		problem := adopting("shop", nil)
		mustCreate(problem)
		Expect(patch(problem, func() { problem.Spec.Adopt.Repository = "billing" })).
			To(MatchError(ContainSubstring("adopt is immutable")))
		Expect(patch(problem, func() { problem.Spec.Adopt = nil })).
			To(MatchError(ContainSubstring("adopt is set at creation or never")))
	})
})
