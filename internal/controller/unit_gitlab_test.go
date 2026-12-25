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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/adapters/gitlab"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// GitLab as a cluster's Git host (#299): a GitProvider of provider gitlab
// names a GitLab group, here the suite's fake GitLab, which the real GitLab
// adapter talks to as cmd/main.go builds it.

// gitlabProvider makes, in ns, the GitLab group ns, the GitProvider gitlab
// of provider gitlab on it, and its Secret, and returns the GitProvider.
func gitlabProvider(ns string) *factoryv1beta1.GitProvider {
	GinkgoHelper()
	if gitlabHostFake == nil {
		Skip("git has no git-http-backend: the fake GitLab can't serve Git")
	}
	gitlabHostFake.AddGroup(ns)
	mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "gitlab-credentials"),
		StringData: map[string]string{"username": gitlabHostLogin, "token": gitlabHostToken}})
	return &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "gitlab"),
		Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderGitLab, URL: gitlabHostFake.URL(), Owner: ns,
			CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "gitlab-credentials"}}}
}

// gitlabHostOf is the GitLab adapter's GitHost of ns's group.
func gitlabHostOf(ns string) gitlab.Host {
	GinkgoHelper()
	h, err := gitlab.Client{}.Host(ports.Config{Kind: "gitlab", URL: gitlabHostFake.URL(), Owner: ns,
		Credentials: ports.Credentials{Token: gitlabHostToken}})
	Expect(err).NotTo(HaveOccurred())
	return h
}

var _ = Describe("A GitProvider of provider gitlab (#299)", func() {
	It("scaffolds a Unit as a project of the group, its pipeline file and a protected main", func() {
		ns := newProjectNamespace()
		provider := gitlabProvider(ns)
		service := factoryv1beta1.UnitTypeService
		unit := newUnit(ns, "orders-api", "webshop-core", service)
		unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "gitlab"}
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(provider, newStandard(ns, "python-strict", "python-fastapi"),
			&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
				Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", service)},
			&factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
				Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)},
			&factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
				Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.17.0", service)},
			newHandProblem(ns, "webshop-core"), unit)

		ready := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(ready.Status.RepositoryURL).To(Equal(gitlabHostFake.URL() + "/" + ns + "/orders-api"))
		h := gitlabHostOf(ns)
		repo := h.Repository("orders-api")
		files, _, err := h.ReadFiles(ctx, repo, ports.DefaultBranch, []string{".gitlab-ci.yml", ".gitlab/"})
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(HaveKey(".gitlab-ci.yml"), "GitLab CI's entry, which the scaffold writes")
		Expect(files).To(HaveKey(".gitlab/workflows/image.yaml"), "k8s-manifests' image workflow, for GitLab CI")
		Eventually(func() []string {
			return gitlabHostFake.ProtectedBranches(ns + "/orders-api")
		}).Should(ContainElement(ports.DefaultBranch))
	})

	It("adopts a repository that exists on GitLab, pushing nothing", func() {
		ns := newProjectNamespace()
		provider := gitlabProvider(ns)
		service := factoryv1beta1.UnitTypeService
		unit := newUnit(ns, "orders-api", "webshop-core", service)
		unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "gitlab"}
		unit.Spec.DisplayName = "Orders API"
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		problem := newHandProblem(ns, "webshop-core")
		framework := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", service)}
		compute := &factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
			Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)}
		deployment := &factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
			Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.17.0", service)}
		standard := newStandard(ns, "python-strict", "python-fastapi")
		h := gitlabHostOf(ns)
		pushRendered(h, unit, problem, modelfacts.Objects{Project: project,
			GitProviders: []factoryv1beta1.GitProvider{*provider}, Frameworks: []factoryv1beta1.Framework{*framework},
			Standards: []factoryv1beta1.Standard{*standard}, Computes: []factoryv1beta1.Compute{*compute},
			Deployments: []factoryv1beta1.Deployment{*deployment},
			Secrets:     map[string]ports.Credentials{provider.Spec.CredentialsSecretRef.Name: {Username: gitlabHostLogin, Token: gitlabHostToken}}})
		repo := h.Repository("orders-api")
		history, err := h.History(ctx, repo, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(history).To(HaveLen(1))
		unit.Spec.Adopt = true
		mustCreate(provider, framework, compute, deployment, standard, problem, unit)

		ready := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		cond := condition(ready.Status.Conditions, factoryv1beta1.ConditionScaffolded)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		Expect(cond.Message).To(Equal("Adopted repository " + ready.Status.RepositoryURL))
		Expect(ready.Status.Standard).NotTo(BeNil(), "main holds the Standard's files as it renders them")
		Expect(ready.Status.Standard.Name).To(Equal("python-strict"))
		Consistently(func(g Gomega) {
			history, err := h.History(ctx, repo, 10)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(history).To(HaveLen(1), "nothing pushed")
			g.Expect(gitlabHostFake.MergeRequests(ns+"/orders-api")).To(BeZero(), "no merge request opened")
		}, 3*time.Second, 200*time.Millisecond).Should(Succeed())
	})

	It("says in a Task's status that GitLab refuses the agents' project access token, and starts it once it doesn't (#685)", func() {
		ns := newProjectNamespace()
		provider := gitlabProvider(ns)
		gitlabHostFake.RefuseProjectTokens(ns, true)
		service := factoryv1beta1.UnitTypeService
		unit := newUnit(ns, "orders-api", "webshop-core", service)
		unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "gitlab"}
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(provider, newStandard(ns, "python-strict", "python-fastapi"),
			&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
				Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", service)},
			&factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
				Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)},
			&factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
				Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.17.0", service)},
			newHandProblem(ns, "webshop-core"), unit)
		eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))

		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, "add-crop").Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(gitlab.ReasonNeedsProjectAccessTokens))
			g.Expect(cond.Message).To(And(ContainSubstring("GitProvider gitlab gives agents no credential"),
				ContainSubstring("project access token for "+ns+"/orders-api"),
				Not(ContainSubstring(gitlabHostToken))))
		}).Should(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, agentGitSecret("orders-api")), &corev1.Secret{})).
			To(Satisfy(apierrors.IsNotFound), "no agent Git Secret is made")

		gitlabHostFake.RefuseProjectTokens(ns, false)
		task := getTask(Default, ns, "add-crop")
		Expect(patch(task, func() {
			task.Annotations = map[string]string{"test.thopus.io/poke": "token"}
		})).To(Succeed())
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())
	})

	It("takes a Task to a merged merge request, which the operator opens: the agents' token may not (#369)", func() {
		ns := newProjectNamespace()
		service := factoryv1beta1.UnitTypeService
		unit := newUnit(ns, "orders-api", "webshop-core", service)
		unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "gitlab"}
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(gitlabProvider(ns), newStandard(ns, "python-strict", "python-fastapi"),
			&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
				Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", service)},
			&factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
				Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)},
			&factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
				Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.17.0", service)},
			newHandProblem(ns, "webshop-core"), unit)
		eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())

		By("opening a merge request for the branch the agent pushed with its own token")
		var secret corev1.Secret
		Expect(k8sClient.Get(ctx, key(ns, agentGitSecret("orders-api")), &secret)).To(Succeed())
		h := gitlabHostOf(ns)
		repo := h.Repository("orders-api")
		base, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
		Expect(err).NotTo(HaveOccurred())
		agent := ports.Credentials{Username: string(secret.Data["username"]), Token: string(secret.Data["token"])}
		Expect(agent.Token).NotTo(Equal(gitlabHostToken), "never the operator's token")
		sha, err := git.PushBranch(ctx, repo.CloneURL, &agent, base, "task/add-crop",
			scaffold.Tree{"crop.py": {Data: []byte("def crop():\n    pass\n")}}, nil, "Add crop",
			ports.Signature{Name: agent.Username, Email: model.AgentEmail(agent.Username), When: time.Now()})
		Expect(err).NotTo(HaveOccurred())
		finishSandbox(ns, "add-crop-r1-implement", "add-crop",
			&agentrunner.Result{Role: "implement", Commit: sha, Summary: "Added crop."}, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "add-crop")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
			g.Expect(task.Status.PullRequest).NotTo(BeZero())
		}).Should(Succeed())

		By("reviewing once GitLab CI's check passed, and merging")
		gitlabHostFake.SetStatus(ns+"/orders-api", sha, "check", "success")
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-review-a1") }).Should(Succeed())
		finishSandbox(ns, "add-crop-r1-review-a1", "add-crop",
			&agentrunner.Result{Role: "review", Verdict: "approve", Summary: "Complete."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "add-crop").Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		}).Should(Succeed())
		files, _, err := h.ReadFiles(ctx, repo, ports.DefaultBranch, []string{"crop.py"})
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(HaveKey("crop.py"), "main holds the agent's change")
	})

	It("is a kind the CRD takes, and bitbucket is not", func() {
		ns := newProjectNamespace()
		provider := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "gitlab"),
			Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderGitLab, URL: "https://gitlab.com",
				Owner: "acme/web", CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "gitlab-credentials"}}}
		Expect(k8sClient.Create(ctx, provider)).To(Succeed())
		other := provider.DeepCopy()
		other.ObjectMeta = objectMeta(ns, "other")
		other.Spec.Provider = "bitbucket"
		err := k8sClient.Create(ctx, other)
		Expect(err).To(HaveOccurred(), "a kind the factory has no adapter for")
		Expect(err.Error()).To(ContainSubstring(`"gitlab"`))
	})
})
