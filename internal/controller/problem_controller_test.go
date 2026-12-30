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
	"errors"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// newProblem makes a multirepo Problem whose autopilot is Off, so a handed-back issue starts
// no tending round in the specs of other things; problem_tend_test.go covers
// Ask, On and none set.
func newProblem(ns, name string, prompts ...string) *factoryv1beta1.Problem {
	return &factoryv1beta1.Problem{
		ObjectMeta: objectMeta(ns, name),
		Spec: factoryv1beta1.ProblemSpec{Idea: "A linter for CEL rules in CRDs.", Prompts: prompts,
			Autopilot: model.AutopilotOff,
			// A release per round, as before cadences: the specs written
			// then hold to it unchanged; the cadence's specs set their own
			// (docs/plans/done/release-cadence.md, step 5).
			ReleaseCadence: &factoryv1beta1.ReleaseCadence{Every: model.CadenceRelease},
			// The suite's GitProvider; the default is tested on its own.
			GitProviderRef: factoryv1beta1.LocalRef{Name: "forge"},
			// A repository per Unit, as the specs written before layouts
			// (#504) expect; problem_preferences_test.go covers monorepo,
			// the default.
			Layout: factoryv1beta1.LayoutMultirepo},
	}
}

var _ = Describe("Problem", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("waits for its planner Agent, with the default Agents and GitProvider", func() {
		createFactory(ns)
		// The default GitProvider, named after the default kind as the chart
		// names it: the suite's own forge, under that name.
		var forge factoryv1beta1.GitProvider
		Expect(k8sClient.Get(ctx, key(ns, "forge"), &forge)).To(Succeed())
		mustCreate(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, string(factoryv1beta1.GitProviderDefault)),
			Spec: forge.Spec})
		problem := newProblem(ns, "cel-lens")
		problem.Spec.GitProviderRef = factoryv1beta1.LocalRef{}
		mustCreate(problem)
		Expect(problem.Spec.Agents).To(Equal(factoryv1beta1.ProblemAgents{
			Planner:     factoryv1beta1.LocalRef{Name: "planner"},
			Implementer: factoryv1beta1.LocalRef{Name: "implementer"},
			Reviewer:    factoryv1beta1.LocalRef{Name: "reviewer"},
			// Unused, and kept as v1beta1 loses no default (#737).
			Designer: factoryv1beta1.LocalRef{Name: "designer"},
		}))
		Expect(problem.Spec.GitProviderRef.Name).To(Equal(string(factoryv1beta1.GitProviderDefault)))
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
			g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Message", HavePrefix("Agent planner is missing: make it in namespace "+ns)))
		}).Should(Succeed())
		Expect(problem.Status.Round).To(BeZero(), "no round starts without a planner")
	})

	It("keeps Agents it is given", func() {
		problem := newProblem(ns, "own-agents")
		problem.Spec.Agents.Planner.Name = "opus"
		mustCreate(problem)
		Expect(problem.Spec.Agents.Planner.Name).To(Equal("opus"))
		Expect(problem.Spec.Agents.Reviewer.Name).To(Equal("reviewer"))
	})

	Describe("repository", func() {
		const repo = "problem-cel-lens"
		file := func(name string) string { return string(gitFake.MainFiles(ns, repo)[name].Data) }

		It("gets the problem, the model, the catalog and the guide on main, once", func() {
			readyUnit(ns)
			gitFake.AddIssue(ns, "orders-api", "Add a health check", "", []string{"status/ready"})
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)

			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.RepositoryURL).To(Equal(
					"http://forge.forge.svc.cluster.local:3000/" + ns + "/" + repo))
			}).Should(Succeed())
			Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput), "it has no planner Agent")
			Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Message", HavePrefix("Agent planner is missing")))

			Expect(gitFake.CommitCount(ns, repo)).To(Equal(1))
			Expect(file(model.ProblemFile)).To(ContainSubstring("## Idea (**new**)\n\nA linter for CEL rules in CRDs.\n"))
			Expect(file(model.PlannerGuide)).To(ContainSubstring("Plan Units only."))
			Expect(file(model.WorkspaceModelFile)).To(And(
				ContainSubstring("The Problem's Units now"),
				Not(ContainSubstring("orders-api"))), "orders-api is another Problem's: units.yaml lists it")
			Expect(file(model.WorkspaceCatalogFile)).To(And(
				ContainSubstring("- name: python-fastapi"), ContainSubstring("- name: python-strict")))
			Expect(file(model.WorkspaceUnitsFile)).To(And(
				ContainSubstring("- name: orders-api\n  repository: http://forge.forge.svc.cluster.local:3000/"+ns+"/orders-api"),
				ContainSubstring("'#1 Add a health check'")))

			By("letting only the operator push main, and the bot write the repository")
			rule, _ := gitFake.BranchRule(ns, repo)
			Expect(rule.OperatorPushes).To(BeTrue())
			Expect(gitFake.AgentUser(ns, repo)).To(Equal(model.AgentUsername(ns, repo)))
			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, key(ns, "problem-cel-lens-git"), secret)).To(Succeed())
			Expect(controlledBy(secret, problem)).To(BeTrue())
			Expect(secret.Data["username"]).To(BeEquivalentTo(model.AgentUsername(ns, repo)))
			Expect(secret.Data["token"]).NotTo(BeEmpty())
			Expect(secret.Labels).To(HaveKeyWithValue(factoryv1beta1.LabelProblem, "cel-lens"))

			By("writing nothing new when nothing changed")
			token := string(secret.Data["token"])
			reads := gitFake.HistoryCount(ns, repo)
			mustCreate(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "another"), Spec: factoryv1beta1.GitProviderSpec{
				URL: "http://forge.invalid", Owner: ns, CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "none"}}})
			Eventually(func() int { return gitFake.HistoryCount(ns, repo) }).Should(BeNumerically(">", reads),
				"the Problem was not reconciled again")
			Consistently(func() int { return gitFake.CommitCount(ns, repo) }, "1s").Should(Equal(1))
			Expect(k8sClient.Get(ctx, key(ns, "problem-cel-lens-git"), secret)).To(Succeed())
			Expect(string(secret.Data["token"])).To(Equal(token), "the bot's token was rotated")

			By("writing a new prompt as one more commit")
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Support VAP files first."} })).To(Succeed())
			Eventually(func() int { return gitFake.CommitCount(ns, repo) }).Should(Equal(2))
			Expect(file(model.ProblemFile)).To(ContainSubstring("1. (**new**) Support VAP files first.\n"))
		})

		It("protects and gives its bot the repository on a GitProvider it moves to", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			Eventually(func() int { return gitFake.CommitCount(ns, repo) }).Should(Equal(1))

			moved := ns + "-moved"
			mustCreate(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "moved"), Spec: factoryv1beta1.GitProviderSpec{
				URL: "http://forge.forge.svc.cluster.local:3000", Owner: moved,
				CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "forge-credentials"}}})
			Expect(patch(problem, func() { problem.Spec.GitProviderRef.Name = "moved" })).To(Succeed())
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.RepositoryURL).To(HaveSuffix("/" + moved + "/" + repo))
			}).Should(Succeed())
			Expect(gitFake.CommitCount(moved, repo)).To(Equal(1))
			rule, _ := gitFake.BranchRule(moved, repo)
			Expect(rule.OperatorPushes).To(BeTrue())
			Expect(gitFake.AgentUser(moved, repo)).To(Equal(model.AgentUsername(ns, repo)))
			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, key(ns, "problem-cel-lens-git"), secret)).To(Succeed())
			Expect(string(secret.Data["repository"])).To(ContainSubstring("/" + moved + "/" + repo))
		})

		// own is the name of cel-lens's repository where another has the first.
		own := func() string { return model.ProblemRepositoryApart(ns, "cel-lens") }
		preparedIn := func(name string) {
			GinkgoHelper()
			problem := &factoryv1beta1.Problem{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.RepositoryURL).To(HaveSuffix("/" + ns + "/" + name))
			}).Should(Succeed())
			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, key(ns, "problem-cel-lens-git"), secret)).To(Succeed())
			Expect(string(secret.Data["repository"])).To(HaveSuffix("/" + ns + "/" + name + ".git"))
			Expect(gitFake.AgentUser(ns, name)).To(Equal(model.AgentUsername(ns, repo)))
			rule, _ := gitFake.BranchRule(ns, name)
			Expect(rule.OperatorPushes).To(BeTrue())
			Expect(gitFake.MainFiles(ns, name)).To(HaveKey(model.ProblemFile))
		}

		It("has a name of its own where the operator didn't make the repository of its name", func() {
			createFactory(ns)
			files := scaffold.Tree{"README.md": {Data: []byte("# Ours\n")}}
			gitFake.SeedRepoFiles(ns, repo, "Ours\n", files)
			mustCreate(newProblem(ns, "cel-lens"))
			preparedIn(own())
			Expect(gitFake.MainFiles(ns, repo)).To(Equal(files))
			Expect(gitFake.AgentUser(ns, repo)).To(BeEmpty())
			Expect(gitFake.HistoryCount(ns, repo)).To(BeZero(), "it isn't read either")

			By("staying there when the first name is free again")
			gitFake.RemoveRepo(ns, repo)
			problem := &factoryv1beta1.Problem{}
			Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Support VAP files first."} })).To(Succeed())
			Eventually(func() string { return string(gitFake.MainFiles(ns, own())[model.ProblemFile].Data) }).
				Should(ContainSubstring("Support VAP files first."))
			Expect(gitFake.CommitCount(ns, repo)).To(BeZero())
		})

		It("has a name of its own where another project's Problem has the repository", func() {
			createFactory(ns)
			gitFake.SeedRepoFiles(ns, repo, "Update\n", scaffold.Tree{})
			gitFake.Describe(ns, repo, model.ProblemRepositoryDescription("another", "cel-lens"))
			mustCreate(newProblem(ns, "cel-lens"))
			preparedIn(own())
			Expect(gitFake.CommitCount(ns, repo)).To(Equal(1))
		})

		It("asks a person where both names are taken, in the same words", func() {
			createFactory(ns)
			gitFake.SeedRepoFiles(ns, repo, "Ours\n", scaffold.Tree{})
			gitFake.SeedRepoFiles(ns, own(), "Ours\n", scaffold.Tree{})
			gitFake.Describe(ns, own(), model.ProblemRepositoryDescription("another", "cel-lens"))
			mustCreate(newProblem(ns, "cel-lens"))
			Eventually(func(g Gomega) {
				problem := &factoryv1beta1.Problem{}
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.RepositoryURL).To(BeEmpty())
				g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(HaveField("Message",
					ContainSubstring("Repositories "+repo+" and "+own()+" exist and weren't made for this Problem")))
			}).Should(Succeed())
			Expect(gitFake.CommitCount(ns, repo)).To(Equal(1))
			Expect(gitFake.CommitCount(ns, own())).To(Equal(1))
		})

		It("keeps the repository an earlier release made, whatever its description says now", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			preparedIn(repo)
			gitFake.Describe(ns, repo, "Where we plan the linter")
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Support VAP files first."} })).To(Succeed())
			Eventually(func() int { return gitFake.CommitCount(ns, repo) }).Should(Equal(2))
			preparedIn(repo)
		})

		It("leaves a repository the operator didn't make, and takes its bot along", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			preparedIn(repo)
			gitFake.SeedRepoFiles(ns, repo, "Ours\n", scaffold.Tree{})
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Support VAP files first."} })).To(Succeed())
			preparedIn(own())
			Expect(gitFake.CommitCount(ns, repo)).To(Equal(1))
			Expect(gitFake.AgentUser(ns, repo)).To(BeEmpty())
		})

		It("won't share a Unit's repository", func() {
			createFactory(ns)
			mustCreate(newHandProblem(ns, "webshop-core"),
				newUnit(ns, repo, "webshop-core", factoryv1beta1.UnitTypeService), newProblem(ns, "cel-lens"))
			problem := &factoryv1beta1.Problem{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
				g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
					To(HaveField("Message", HavePrefix("Unit "+repo+" has the repository the Problem needs")))
			}).Should(Succeed())
			Expect(gitFake.AgentUser(ns, repo)).To(BeEmpty())

			By("asking nobody once the Unit is being deleted (#922)")
			unit := &factoryv1beta1.Unit{}
			Expect(k8sClient.Get(ctx, key(ns, repo), unit)).To(Succeed())
			Expect(patch(unit, func() { controllerutil.AddFinalizer(unit, "example.com/held") })).To(Succeed())
			Expect(k8sClient.Delete(ctx, unit)).To(Succeed())
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.Phase).NotTo(Equal(factoryv1beta1.ProblemNeedsInput))
				g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
					HaveField("Status", metav1.ConditionFalse), HaveField("Reason", model.ReasonWaitsForRemoval)))
			}).Should(Succeed())

			By("going on by itself once it is gone")
			Expect(k8sClient.Get(ctx, key(ns, repo), unit)).To(Succeed())
			Expect(patch(unit, func() { controllerutil.RemoveFinalizer(unit, "example.com/held") })).To(Succeed())
			Eventually(func() string { return gitFake.AgentUser(ns, own()) }).ShouldNot(BeEmpty(),
				"what the Unit left isn't the Problem's")
		})

		It("deletes its bot when deleted, and keeps its repository (B16)", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			Eventually(func() string { return gitFake.AgentUser(ns, repo) }).Should(Equal(model.AgentUsername(ns, repo)))
			Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
			Expect(problem.Finalizers).To(ContainElement("factory.thopus.io/problem-bot"))

			Expect(k8sClient.Delete(ctx, problem)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{}))
			}).Should(BeTrue(), "the finalizer was not removed")
			Expect(gitFake.AgentUser(ns, repo)).To(BeEmpty(), "the bot is still there")
			Expect(gitFake.CommitCount(ns, repo)).To(Equal(1), "the repository went")
		})

		It("asks a person while the operator didn't make the account of its bot's name, and goes on after", func() {
			createFactory(ns)
			user := model.AgentUsername(ns, repo)
			gitFake.RefuseAgentAccount(user, notOurAccount(user))
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
				g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
					To(HaveField("Message", ContainSubstring("rename "+user)))
			}).Should(Succeed())
			Expect(gitFake.AgentUser(ns, repo)).To(BeEmpty(), "the account got the repository")

			By("going on once the name is free")
			gitFake.RefuseAgentAccount(user, nil)
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Go on."} })).To(Succeed())
			Eventually(func() string { return gitFake.AgentUser(ns, repo) }).Should(Equal(user))
		})

		It("leaves an account that isn't the operator's as it is when deleted", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			user := model.AgentUsername(ns, repo)
			Eventually(func() string { return gitFake.AgentUser(ns, repo) }).Should(Equal(user))
			gitFake.RefuseAgentAccount(user, notOurAccount(user))

			Expect(k8sClient.Delete(ctx, problem)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{}))
			}).Should(BeTrue(), "the finalizer held the Problem")
			Eventually(func(g Gomega) {
				g.Expect(problemEventNotes(g, ns, "BotLeft")).To(ContainElement(And(ContainSubstring(user),
					Not(ContainSubstring("Delete the user there by hand")))))
			}).Should(Succeed())
			Expect(gitFake.AgentUser(ns, repo)).To(Equal(user))
		})

		It("has an account of its own where a Unit of another project has the name, and deletes only that", func() {
			other := newProjectNamespaceNamed(ns + "-problem")
			readyUnit(other)
			shared := model.AgentUsername(other, "orders-api")
			Expect(shared).To(Equal(model.AgentUsername(ns, "problem-orders-api")))
			mustCreate(newAgent(other, 3), newTask(other, "add-crop", "Add crop"))
			Eventually(func(g Gomega) { sandboxExists(g, other, "add-crop-r1-implement") }).Should(Succeed())
			Expect(gitFake.AgentUser(other, "orders-api")).To(Equal(shared))

			createFactory(ns)
			problem := newProblem(ns, "orders-api")
			mustCreate(problem)
			own := model.AgentUsernames(ns, "problem-orders-api")[1]
			Eventually(func() string { return gitFake.AgentUser(ns, "problem-orders-api") }).Should(Equal(own))
			Eventually(func(g Gomega) {
				var secret corev1.Secret
				g.Expect(k8sClient.Get(ctx, key(ns, problemGitSecret("orders-api")), &secret)).To(Succeed())
				g.Expect(string(secret.Data["username"])).To(Equal(own))
			}).Should(Succeed())

			Expect(k8sClient.Delete(ctx, problem)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "orders-api"), &factoryv1beta1.Problem{}))
			}).Should(BeTrue(), "the finalizer held the Problem")
			Expect(gitFake.AgentUser(ns, "problem-orders-api")).To(BeEmpty(), "the Problem's bot is still there")
			Expect(gitFake.AgentUser(other, "orders-api")).To(Equal(shared), "the Unit's bot went")
		})

		It("goes without deleting its bot when its GitProvider is gone", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			Eventually(func() string { return gitFake.AgentUser(ns, repo) }).ShouldNot(BeEmpty())

			Expect(k8sClient.Delete(ctx, &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forge")})).To(Succeed())
			// The reconciler reads GitProviders from the cache, which may lag the
			// delete; with the GitProvider still in view, deleting the bot is right (#1300).
			Eventually(func() bool {
				return apierrors.IsNotFound(managerClient.Get(ctx, key(ns, "forge"), &factoryv1beta1.GitProvider{}))
			}).Should(BeTrue(), "the cache still holds the GitProvider")
			Expect(k8sClient.Delete(ctx, problem)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{}))
			}).Should(BeTrue(), "the finalizer held the Problem")
			Expect(gitFake.AgentUser(ns, repo)).To(Equal(model.AgentUsername(ns, repo)))
		})

		It("leaves its bot when the Git host fails the delete for too long, saying why", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			user := model.AgentUsername(ns, repo)
			Eventually(func() string { return gitFake.AgentUser(ns, repo) }).Should(Equal(user))
			gitFake.FailAgentRemoval(user, errors.New("connection refused"))

			deleted := time.Now()
			Expect(k8sClient.Delete(ctx, problem)).To(Succeed())
			Eventually(func(g Gomega) {
				g.Expect(problemEventNotes(g, ns, "BotNotDeleted")).To(ContainElement(
					And(ContainSubstring(user), ContainSubstring("connection refused"))))
			}).Should(Succeed())
			// The deletion timestamp has whole seconds, so the wait may end up
			// to a second early; past that, the Problem may rightly be gone.
			if time.Since(deleted) < testBotDeleteTimeout-2*time.Second {
				Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{})).To(Succeed(),
					"the Problem went before its wait was over")
			}

			// The wait runs from the deletion, then a requeue lets the Problem go.
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{}))
			}).Should(BeTrue(), "the finalizer held the Problem past its wait")
			Eventually(func(g Gomega) {
				g.Expect(problemEventNotes(g, ns, "BotLeft")).To(ContainElement(And(ContainSubstring(user),
					ContainSubstring("connection refused"), ContainSubstring("waited "+testBotDeleteTimeout.String()))))
			}).Should(Succeed())
			Expect(gitFake.AgentUser(ns, repo)).To(Equal(user))
		})

		It("leaves its bot at once when the Git host fails the delete in a terminating namespace", func() {
			createFactory(ns)
			problem := newProblem(ns, "cel-lens")
			mustCreate(problem)
			user := model.AgentUsername(ns, repo)
			Eventually(func() string { return gitFake.AgentUser(ns, repo) }).Should(Equal(user))
			gitFake.FailAgentRemoval(user, errors.New("500 Internal Server Error"))

			// envtest runs no namespace controller: the namespace stays
			// Terminating and its Problem is deleted by hand.
			Expect(k8sClient.Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
			Expect(k8sClient.Delete(ctx, problem)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{}))
			}).WithTimeout(3*time.Second).Should(BeTrue(), "the Problem waited out the timeout")
			Expect(gitFake.AgentUser(ns, repo)).To(Equal(user))
		})

		It("waits for a missing GitProvider, naming it", func() {
			problem := newProblem(ns, "cel-lens")
			problem.Spec.GitProviderRef.Name = "forgejo"
			mustCreate(problem)
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
				cond := condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)
				g.Expect(cond).NotTo(BeNil())
				g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
				g.Expect(cond.Message).To(HavePrefix("GitProvider forgejo is missing"))
			}).Should(Succeed())
			Expect(gitFake.CommitCount(ns, repo)).To(BeZero())

			By("going on once it exists, waiting for its Secret first")
			mustCreate(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forgejo"), Spec: factoryv1beta1.GitProviderSpec{
				URL: "http://forgejo.invalid", Owner: ns, CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "forgejo-token"}}})
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
					To(HaveField("Message", HavePrefix("Secret forgejo-token of GitProvider forgejo is missing")))
			}).Should(Succeed())
			mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "forgejo-token"),
				StringData: map[string]string{"username": "c4admin", "token": "t"}})
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
				g.Expect(problem.Status.RepositoryURL).To(Equal("http://forgejo.invalid/" + ns + "/" + repo))
				g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
					To(HaveField("Message", HavePrefix("Agent planner is missing")), "the next thing it needs")
			}).Should(Succeed())
			Expect(gitFake.CommitCount(ns, repo)).To(Equal(1))
		})
	})

	Describe("idea", func() {
		It("is optional: a Problem without one is written by hand, for good", func() {
			problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta(ns, "no-idea")}
			mustCreate(problem)
			Expect(patch(problem, func() { problem.Spec.Idea = "An app after all." })).
				To(MatchError(ContainSubstring("idea is set at creation or never")))
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Plan it."} })).
				To(MatchError(ContainSubstring("need an idea")))
		})

		It("takes 4000 characters and no more", func() {
			problem := newProblem(ns, "long")
			problem.Spec.Idea = strings.Repeat("a", 4000)
			mustCreate(problem)
			problem = newProblem(ns, "too-long")
			problem.Spec.Idea = strings.Repeat("a", 4001)
			Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring("spec.idea")))
		})

		It("can't change", func() {
			problem := newProblem(ns, "fixed")
			mustCreate(problem)
			Expect(patch(problem, func() { problem.Spec.Idea = "Another app." })).
				To(MatchError(ContainSubstring("idea is immutable")))
		})
	})

	Describe("prompts", func() {
		const appendOnly = "prompts are append-only"

		It("take an appended prompt", func() {
			problem := newProblem(ns, "first")
			mustCreate(problem)
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Support VAP files."} })).To(Succeed())
			Expect(patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "And a CLI.") })).To(Succeed())
			Expect(problem.Spec.Prompts).To(Equal([]string{"Support VAP files.", "And a CLI."}))
		})

		It("refuse a changed earlier prompt", func() {
			problem := newProblem(ns, "changed", "one", "two")
			mustCreate(problem)
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"one", "2", "three"} })).
				To(MatchError(ContainSubstring(appendOnly)))
		})

		It("refuse a removed or reordered prompt", func() {
			problem := newProblem(ns, "removed", "one", "two")
			mustCreate(problem)
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"one"} })).
				To(MatchError(ContainSubstring(appendOnly)))
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"two", "one"} })).
				To(MatchError(ContainSubstring(appendOnly)))
			Expect(patch(problem, func() { problem.Spec.Prompts = nil })).
				To(MatchError(ContainSubstring(appendOnly)))
		})

		It("refuse an empty prompt", func() {
			Expect(k8sClient.Create(ctx, newProblem(ns, "empty", ""))).
				To(MatchError(ContainSubstring("spec.prompts[0]")))
		})

		It("may drop an empty list", func() {
			problem := newProblem(ns, "empty-list")
			mustCreate(problem)
			Expect(k8sClient.Patch(ctx, problem, client.RawPatch(types.MergePatchType,
				[]byte(`{"spec":{"prompts":[]}}`)))).To(Succeed())
			Expect(k8sClient.Patch(ctx, problem, client.RawPatch(types.MergePatchType,
				[]byte(`{"spec":{"prompts":null}}`)))).To(Succeed())
		})

		It("take 50 prompts of 2000 characters and no more", func() {
			problem := newProblem(ns, "full", make50(strings.Repeat("p", 2000))...)
			mustCreate(problem)
			Expect(k8sClient.Create(ctx, newProblem(ns, "too-many", append(make50("p"), "p")...))).
				To(MatchError(ContainSubstring("spec.prompts")))
			Expect(k8sClient.Create(ctx, newProblem(ns, "too-long", strings.Repeat("p", 2001)))).
				To(MatchError(ContainSubstring("spec.prompts[0]")))
		})

		It("let the oldest go when promptsRetired counts them", func() {
			problem := newProblem(ns, "retired", "one", "two", "three")
			mustCreate(problem)
			promptsPlannedTo(problem, 3)
			Expect(patch(problem, func() {
				problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"three", "four"}, 2
			})).To(Succeed())
			Expect(patch(problem, func() {
				problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"four"}, 3
			})).To(Succeed())
		})

		It("refuse a retirement promptsRetired doesn't count right", func() {
			problem := newProblem(ns, "miscounted", "one", "two", "three")
			mustCreate(problem)
			promptsPlannedTo(problem, 3)
			for _, change := range []func(){
				func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"three"}, 1 },
				func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"two", "three"}, 2 },
				func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"one", "three"}, 1 },
				func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"two", "3"}, 1 },
				func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"x"}, 4 },
			} {
				Expect(patch(problem, change)).To(MatchError(ContainSubstring(appendOnly)))
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(problem), problem)).To(Succeed())
			}
		})

		It("refuse a promptsRetired that goes down", func() {
			problem := newProblem(ns, "unretired", "one", "two")
			mustCreate(problem)
			promptsPlannedTo(problem, 2)
			Expect(patch(problem, func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"two"}, 1 })).
				To(Succeed())
			Expect(patch(problem, func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"one", "two"}, 0 })).
				To(MatchError(ContainSubstring("promptsRetired only grows")))
		})

		It("refuse retiring a prompt no round planned (#859)", func() {
			const unplanned = "promptsRetired can't pass status.promptsPlanned"
			problem := newProblem(ns, "unplanned", "one", "two", "three")
			mustCreate(problem)
			Expect(patch(problem, func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"two", "three"}, 1 })).
				To(MatchError(ContainSubstring(unplanned)), "no round planned any")
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(problem), problem)).To(Succeed())
			promptsPlannedTo(problem, 1)
			Expect(patch(problem, func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"three"}, 2 })).
				To(MatchError(ContainSubstring(unplanned)), "the second prompt is unplanned")
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(problem), problem)).To(Succeed())
			Expect(patch(problem, func() { problem.Spec.Prompts, problem.Spec.PromptsRetired = []string{"two", "three"}, 1 })).
				To(Succeed(), "the planned prompt goes")
			Expect(patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "four") })).
				To(Succeed(), "a write that retires nothing passes")
		})

		It("take a Problem made with prompts retired", func() {
			problem := newProblem(ns, "made-retired", "six")
			problem.Spec.PromptsRetired = 5
			mustCreate(problem)
		})
	})
})

// planned records in problem's status that rounds planned n of its prompts, as
// an applied round does.
func promptsPlannedTo(problem *factoryv1beta1.Problem, n int32) {
	GinkgoHelper()
	orig := problem.DeepCopy()
	problem.Status.PromptsPlanned = n
	Expect(k8sClient.Status().Patch(ctx, problem, client.MergeFrom(orig))).To(Succeed())
}

// make50 returns 50 copies of prompt.
func make50(prompt string) []string {
	prompts := make([]string, 50)
	for i := range prompts {
		prompts[i] = prompt
	}
	return prompts
}
