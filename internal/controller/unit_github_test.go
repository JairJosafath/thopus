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
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strconv"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/features"
	"github.com/JairJosafath/thopus/internal/adapters/git"
	githubdeploy "github.com/JairJosafath/thopus/internal/adapters/github"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// GitHub as a cluster's Git host (#81, step 8 of docs/plans/done/github-host.md):
// a GitProvider of provider github names an organization, here on the
// suite's fake GitHub, which the real GitHub adapter talks to as
// cmd/main.go builds it.

// githubAppKey is the private key of the suite's GitHub App, made once.
var githubAppKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// githubProvider makes, in ns, the organization ns on the fake GitHub, the
// GitProvider github of provider github on it, and its Secret: the
// operator's token and, withApp, a GitHub App installed on the organization
// that mints the agents' tokens. It returns the GitProvider.
func githubProvider(ns string, withApp bool) *factoryv1beta1.GitProvider {
	GinkgoHelper()
	if githubHostFake == nil {
		Skip("git has no git-http-backend: the fake GitHub can't serve Git")
	}
	githubHostFake.AddOrg(ns)
	data := map[string]string{"username": githubHostLogin, "token": githubHostToken}
	if withApp {
		id, _ := githubHostFake.AddApp("agents-"+ns, ns, &githubAppKey().PublicKey,
			map[string]string{"contents": "write", "pull_requests": "write", "issues": "read"})
		data[model.GitHubSecretAppID] = strconv.FormatInt(id, 10)
		data[model.GitHubSecretPrivateKey] = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(githubAppKey())}))
	}
	mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "github-credentials"), StringData: data})
	return &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "github"),
		Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderGitHub, URL: githubHostFake.URL(), Owner: ns,
			CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "github-credentials"}}}
}

// pushRendered pushes, as the initial commit of unit's repository on host,
// the files the factory renders for unit from objs: a repository that
// exists before its Unit, for the Unit to adopt.
func pushRendered(host ports.GitHost, unit *factoryv1beta1.Unit, problem *factoryv1beta1.Problem,
	objs modelfacts.Objects) {
	GinkgoHelper()
	res, missing := modelfacts.Resolve(unit, problem, objs)
	Expect(missing).To(BeEmpty())
	repo, err := host.EnsureRepository(ctx, unit.Repository(), modelfacts.RepoDescription(unit))
	Expect(err).NotTo(HaveOccurred())
	layers, err := modelfacts.FetchLayers(ctx, gitFake, res)
	Expect(err).NotTo(HaveOccurred())
	ci, err := modelfacts.CI(res.Provider)
	Expect(err).NotTo(HaveOccurred())
	opts, err := features.ScaffoldOptions("", "")
	Expect(err).NotTo(HaveOccurred())
	render, err := modelfacts.Build(unit, res, layers, ci, repo, modelfacts.License(unit, objs.Project, time.Now()),
		modelfacts.Settings{Options: opts})
	Expect(err).NotTo(HaveOccurred())
	_, err = host.PushInitialCommit(ctx, repo, render.Result.Files, render.Message,
		ports.Signature{Name: scaffold.AuthorName, Email: scaffold.AuthorEmail, When: time.Now()})
	Expect(err).NotTo(HaveOccurred())
}

// githubHostOf is the GitHub adapter's GitHost of ns's organization.
func githubHostOf(ns string) githubdeploy.Host {
	GinkgoHelper()
	h, err := githubdeploy.Client{}.Host(ports.Config{Kind: "github", URL: githubHostFake.URL(), Owner: ns,
		Credentials: ports.Credentials{Username: githubHostLogin, Token: githubHostToken}})
	Expect(err).NotTo(HaveOccurred())
	return h
}

// githubOrdersAPI makes, in ns, what the Unit orders-api on the
// GitProvider github needs, and the Unit.
func githubOrdersAPI(ns string, provider *factoryv1beta1.GitProvider) {
	GinkgoHelper()
	service := factoryv1beta1.UnitTypeService
	unit := newUnit(ns, "orders-api", "webshop-core", service)
	unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "github"}
	unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
	mustCreate(provider, newStandard(ns, "python-strict", "python-fastapi"),
		&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.8.0", service)},
		&factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
			Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)},
		&factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
			Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.14.0", service)},
		newHandProblem(ns, "webshop-core"), unit)
}

// gitProviderCondition is the GitProvider github's condition kind, once set.
func gitProviderCondition(g Gomega, ns, kind string) *metav1.Condition {
	var gp factoryv1beta1.GitProvider
	g.Expect(k8sClient.Get(ctx, key(ns, "github"), &gp)).To(Succeed())
	cond := condition(gp.Status.Conditions, kind)
	g.Expect(cond).NotTo(BeNil(), "GitProvider github has no condition %s", kind)
	return cond
}

var _ = Describe("A GitProvider of provider github (#81)", func() {
	It("scaffolds a Unit as a repository of the organization, its workflows under .github/workflows/", func() {
		ns := newProjectNamespace()
		githubOrdersAPI(ns, githubProvider(ns, true))

		ready := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(ready.Status.RepositoryURL).To(Equal(githubHostFake.URL() + "/" + ns + "/orders-api"))
		h := githubHostOf(ns)
		files, _, err := h.ReadFiles(ctx, h.Repository("orders-api"), ports.DefaultBranch, []string{".github/"})
		Expect(err).NotTo(HaveOccurred())
		var workflows []string
		for path := range files {
			if strings.HasPrefix(path, ".github/workflows/") {
				workflows = append(workflows, path)
			}
		}
		Expect(workflows).NotTo(BeEmpty(), "the scaffold writes GitHub Actions' workflows, of %v", files)
		Eventually(func() []string {
			rulesets := githubHostFake.Rulesets(ns, "orders-api")
			names := make([]string, 0, len(rulesets))
			for _, rs := range rulesets {
				names = append(names, rs.Name)
			}
			return names
		}).Should(ContainElement(HavePrefix("thopus: main")), "main is fenced by a ruleset")

		Eventually(func(g Gomega) {
			cond := gitProviderCondition(g, ns, factoryv1beta1.ConditionGitProviderAgentAccess)
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
			g.Expect(cond.Reason).To(Equal(ports.ReasonAgentAccessAvailable))
			caps := gitProviderCondition(g, ns, factoryv1beta1.ConditionGitProviderCapabilities)
			g.Expect(caps.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(caps.Reason).To(Equal(factoryv1beta1.ReasonCapabilitiesMissing))
			g.Expect(caps.Message).To(And(ContainSubstring("own runners"), ContainSubstring("PyPI")))
		}).Should(Succeed())
	})

	It("takes a Task to a merged pull request, the agent pushing with an installation token of the App", func() {
		ns := newProjectNamespace()
		githubOrdersAPI(ns, githubProvider(ns, true))
		eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())

		By("minting the agent's credential from the App, with when it runs out")
		var secret corev1.Secret
		Expect(k8sClient.Get(ctx, key(ns, agentGitSecret("orders-api")), &secret)).To(Succeed())
		Expect(string(secret.Data["token"])).NotTo(Equal(githubHostToken), "never the operator's token")
		expires, err := time.Parse(time.RFC3339, string(secret.Data[agentTokenExpires]))
		Expect(err).NotTo(HaveOccurred(), "an installation token runs out, so its Secret says when")
		Expect(expires).To(BeTemporally(">", time.Now().Add(model.TokenRenewBefore)))

		By("opening a pull request for the branch the agent pushed")
		h := githubHostOf(ns)
		repo := h.Repository("orders-api")
		base, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
		Expect(err).NotTo(HaveOccurred())
		agent := ports.Credentials{Username: string(secret.Data["username"]), Token: string(secret.Data["token"])}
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

		By("reviewing once GitHub Actions' check passed, and merging the approved pull request")
		githubHostFake.AddCheckRun(ns, "orders-api", sha, "check", "completed", "success")
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-review-a1") }).Should(Succeed())
		finishSandbox(ns, "add-crop-r1-review-a1", "add-crop",
			&agentrunner.Result{Role: "review", Verdict: "approve", Summary: "Complete."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "add-crop").Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		}).Should(Succeed())
		files, _, err := h.ReadFiles(ctx, repo, ports.DefaultBranch, []string{"crop.py"})
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(HaveKey("crop.py"), "main holds the agent's change, squashed")
	})

	It("scaffolds with a token alone, and starts no Task, saying it needs a GitHub App", func() {
		ns := newProjectNamespace()
		githubOrdersAPI(ns, githubProvider(ns, false))
		eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)

		Eventually(func(g Gomega) {
			cond := gitProviderCondition(g, ns, factoryv1beta1.ConditionGitProviderAgentAccess)
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(githubdeploy.ReasonNeedsGitHubApp))
		}).Should(Succeed())

		mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, "add-crop").Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(githubdeploy.ReasonNeedsGitHubApp))
			g.Expect(cond.Message).To(ContainSubstring("GitProvider github gives agents no credential"))
		}).Should(Succeed())
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "add-crop-r1-implement"), newSandbox()))
		}, 2*time.Second, 200*time.Millisecond).Should(BeTrue(), "no sandbox gets the operator's token")
		Expect(k8sClient.Get(ctx, key(ns, agentGitSecret("orders-api")), &corev1.Secret{})).
			To(Satisfy(apierrors.IsNotFound), "no agent Git Secret is made")
	})

	It("adopts a repository that exists on GitHub, pushing nothing", func() {
		ns := newProjectNamespace()
		provider := githubProvider(ns, true)
		service := factoryv1beta1.UnitTypeService
		unit := newUnit(ns, "orders-api", "webshop-core", service)
		unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "github"}
		unit.Spec.DisplayName = "Orders API"
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		problem := newHandProblem(ns, "webshop-core")
		framework := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.8.0", service)}
		compute := &factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
			Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)}
		deployment := &factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
			Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.14.0", service)}
		standard := newStandard(ns, "python-strict", "python-fastapi")
		h := githubHostOf(ns)
		pushRendered(h, unit, problem, modelfacts.Objects{Project: project,
			GitProviders: []factoryv1beta1.GitProvider{*provider}, Frameworks: []factoryv1beta1.Framework{*framework},
			Standards: []factoryv1beta1.Standard{*standard}, Computes: []factoryv1beta1.Compute{*compute},
			Deployments: []factoryv1beta1.Deployment{*deployment},
			Secrets:     map[string]ports.Credentials{provider.Spec.CredentialsSecretRef.Name: {Username: githubHostLogin, Token: githubHostToken}}})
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
		Consistently(func(g Gomega) {
			history, err := h.History(ctx, repo, 10)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(history).To(HaveLen(1), "nothing pushed")
		}, 3*time.Second, 200*time.Millisecond).Should(Succeed())
	})

	It("takes no url for github.com, and refuses another provider without one", func() {
		ns := newProjectNamespace()
		gh := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "github"),
			Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderGitHub, Owner: "acme",
				CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "github-credentials"}}}
		Expect(k8sClient.Create(ctx, gh)).To(Succeed())
		Expect(model.ProviderURL(string(gh.Spec.Provider), gh.Spec.URL)).To(Equal(model.GitHubWeb))

		for _, kind := range []factoryv1beta1.GitProviderKind{factoryv1beta1.GitProviderGitLab, ""} {
			other := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "other-"+strings.ToLower(string(kind))+"x"),
				Spec: factoryv1beta1.GitProviderSpec{Provider: kind, Owner: "acme",
					CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "git-credentials"}}}
			err := k8sClient.Create(ctx, other)
			Expect(err).To(HaveOccurred(), "provider %q with no url", kind)
			Expect(err.Error()).To(ContainSubstring("url is required"))
		}
		bitbucket := gh.DeepCopy()
		bitbucket.ObjectMeta = objectMeta(ns, "bitbucket")
		bitbucket.Spec.Provider, bitbucket.Spec.URL = "bitbucket", "https://bitbucket.org"
		err := k8sClient.Create(ctx, bitbucket)
		Expect(err).To(HaveOccurred(), "a kind the factory has no adapter for")
		Expect(err.Error()).To(ContainSubstring(`"github"`))
	})
})
