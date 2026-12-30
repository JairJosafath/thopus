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
	"maps"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// adoptableFiles is the tree an orders-api repository holds when the factory
// scaffolded it for project ns: the webshop is scaffolded in a fresh namespace
// and its .thopus.yaml rewritten to name ns, with nothing scaffolded.
func adoptableFiles(ns string) scaffold.Tree {
	GinkgoHelper()
	return adoptableFilesWith(ns, nil)
}

// adoptableFilesWith is adoptableFiles with the Unit changed by mutate
// before it is created, in the source namespace too.
func adoptableFilesWith(ns string, mutate func(string, *factoryv1beta1.Unit)) scaffold.Tree {
	GinkgoHelper()
	source := newProjectNamespace()
	createAdoptingWebshopWith(source, false, mutate)
	eventuallyOrdersAPI(source, factoryv1beta1.UnitReady)
	files := maps.Clone(gitFake.Repo(source, "orders-api").Files)
	id, err := scaffold.ParseIdentity(files[scaffold.IdentityPath].Data)
	Expect(err).NotTo(HaveOccurred())
	id.Project, id.ScaffoldedFrom = ns, nil
	data, err := id.Marshal()
	Expect(err).NotTo(HaveOccurred())
	files[scaffold.IdentityPath] = scaffold.File{Data: data}
	return files
}

// createAdoptingWebshop creates the webshop with orders-api under the Standard
// python-strict, adopting its repository.
func createAdoptingWebshop(ns string) {
	GinkgoHelper()
	createAdoptingWebshopWith(ns, true, nil)
}

// createAdoptingWebshopWith is createAdoptingWebshop with the Unit
// changed by mutate, given its namespace, before it is created; the Standard
// supports opsFramework too, for a Unit mutate puts there.
func createAdoptingWebshopWith(ns string, adopt bool, mutate func(string, *factoryv1beta1.Unit)) {
	GinkgoHelper()
	mustCreate(newStandard(ns, "python-strict", "python-fastapi", opsFramework))
	createWebshopWith(ns, func(c *factoryv1beta1.Unit) {
		c.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		c.Spec.Adopt = adopt
		if mutate != nil {
			mutate(ns, c)
		}
	})
}

// onOperationsFramework puts the Unit on opsFramework, which reads and
// renders the block, registering the Framework in its namespace, with the
// block ops.
func onOperationsFramework(ops *factoryv1beta1.OperationsSpec) func(string, *factoryv1beta1.Unit) {
	return func(ns string, c *factoryv1beta1.Unit) {
		mustCreate(newOperationsFramework(ns, true))
		c.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: opsFramework}
		c.Spec.Operations = ops
	}
}

// failedAdoption waits for orders-api to fail and returns its Scaffolded condition.
func failedAdoption(ns, reason string) *metav1.Condition {
	GinkgoHelper()
	unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitFailed)
	cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)
	Expect(cond).NotTo(BeNil())
	Expect(cond.Reason).To(Equal(reason))
	Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1), "an adopted repository is never written")
	return cond
}

// bareIdentity is the .thopus.yaml a person commits to a repository of their
// own, so project ns may adopt it as orders-api: the identity, and nothing
// said of a scaffold.
func bareIdentity(ns string) scaffold.File {
	GinkgoHelper()
	data, err := scaffold.Identity{Project: ns, Problem: "webshop-core", Unit: "orders-api",
		Type: string(factoryv1beta1.UnitTypeService)}.Marshal()
	Expect(err).NotTo(HaveOccurred())
	return scaffold.File{Data: data}
}

// createBareAdoption creates webshop-core and orders-api adopting its
// repository, naming nothing from the catalog unless mutate does, in a
// project with the factory's catalog and Git host.
func createBareAdoption(ns string, mutate func(*factoryv1beta1.Unit)) *factoryv1beta1.Unit {
	GinkgoHelper()
	createFactory(ns)
	unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
	unit.Spec.FrameworkRef, unit.Spec.ComputeRef, unit.Spec.DeploymentRef = factoryv1beta1.LocalRef{}, nil, nil
	unit.Spec.Adopt = true
	if mutate != nil {
		mutate(unit)
	}
	return unit
}

// #60 (docs/plans/done/adopt-existing.md, step 1): a repository the factory never
// scaffolded has no Framework to name, and needs none to be adopted.
var _ = Describe("Unit adoption without the catalog", func() {
	// A Rust service: the catalog has no Framework for it.
	rustService := func(ns string) scaffold.Tree {
		return scaffold.Tree{
			scaffold.IdentityPath: bareIdentity(ns),
			"Cargo.toml":          {Data: []byte("[package]\nname = \"orders-api\"\n")},
			"src/main.rs":         {Data: []byte("fn main() {}\n")},
			"Makefile":            {Data: []byte("check:\n\tcargo test\n")},
		}
	}

	It("adopts a repository on its identity alone, naming no Framework, Standard, Compute or Deployment", func() {
		ns := newProjectNamespace()
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", rustService(ns))
		mustCreate(newHandProblem(ns, "webshop-core"), createBareAdoption(ns, nil))

		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).To(
			HaveField("Status", metav1.ConditionTrue))
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)).To(And(
			HaveField("Status", metav1.ConditionTrue), HaveField("Message", ContainSubstring("Adopted repository"))))
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1), "an adopted repository is never written")
		Expect(unit.Status.ScaffoldedFrom).To(BeEmpty(), "nothing was scaffolded")
		Expect(unit.Status.Standard).To(BeNil())
		Expect(unit.Status.Operations).To(BeNil())
		Expect(unit.Status.RepositoryURL).NotTo(BeEmpty())
	})

	It("adopts naming a Connector, of which it wires nothing", func() {
		ns := newProjectNamespace()
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", rustService(ns))
		mustCreate(newHandProblem(ns, "webshop-core"),
			createBareAdoption(ns, func(c *factoryv1beta1.Unit) { c.Spec.ConnectorRefs = []string{"postgres"} }))

		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(unit.Status.AppliedConnectors).To(BeEmpty(), "the factory rendered no Connector into it")
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1))
	})

	// The order docs/guides/adopt.md gives (#99): the model first, which has the
	// operator make the repository in the project's organization; then the
	// history; then a retry.
	It("fails NothingToAdopt while the repository is empty, and adopts it once its history is pushed", func() {
		ns := newProjectNamespace()
		mustCreate(newHandProblem(ns, "webshop-core"), createBareAdoption(ns, nil))

		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitFailed)
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)).To(And(
			HaveField("Reason", factoryv1beta1.ReasonNothingToAdopt),
			HaveField("Message", ContainSubstring("has no commits to adopt"))))
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionRepositoryCreated).Message).To(
			ContainSubstring("/"+ns+"/orders-api"), "the operator made the repository to push to, and says where")
		Expect(unit.Status.RepositoryURL).To(BeEmpty(), "it is the Unit's once adopted")
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(BeEmpty())

		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", rustService(ns))
		Expect(patch(unit, func() {
			unit.Annotations = map[string]string{factoryv1beta1.AnnotationRetry: "after-push"}
		})).To(Succeed())
		unit = eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1), "the pushed history, and nothing of the factory's")
	})

	// docs/design.md has said so since #1888; no spec held it.
	It("adopts with a Framework and no Standard on the identity alone", func() {
		ns := newProjectNamespace()
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", scaffold.Tree{
			scaffold.IdentityPath: bareIdentity(ns), "app.py": {Data: []byte("print('orders')\n")}})
		mustCreate(newHandProblem(ns, "webshop-core"), createBareAdoption(ns, func(c *factoryv1beta1.Unit) {
			c.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: "python-fastapi"}
		}))

		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(unit.Status.Standard).To(BeNil())
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1))
	})

	It("still fails IdentityMismatch for a repository that doesn't name the Unit", func() {
		ns := newProjectNamespace()
		files := rustService(ns)
		delete(files, scaffold.IdentityPath)
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", files)
		mustCreate(newHandProblem(ns, "webshop-core"), createBareAdoption(ns, nil))
		Expect(failedAdoption(ns, factoryv1beta1.ReasonIdentityMismatch).Message).To(ContainSubstring(scaffold.IdentityPath))
	})

	It("keeps a Unit that doesn't adopt to a bundleRef or a frameworkRef", func() {
		ns := newProjectNamespace()
		scaffolded := createBareAdoption(ns, func(c *factoryv1beta1.Unit) { c.Spec.Adopt = false })
		Expect(k8sClient.Create(ctx, scaffolded)).To(MatchError(ContainSubstring(
			"name a bundleRef or a frameworkRef; only a Unit that adopts its repository needs neither")))
	})

	It("says the Unit names no Framework when its spec.operations has nothing to read it", func() {
		ns := newProjectNamespace()
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", rustService(ns))
		days := int32(7)
		mustCreate(newHandProblem(ns, "webshop-core"), createBareAdoption(ns, func(c *factoryv1beta1.Unit) {
			c.Spec.Operations = &factoryv1beta1.OperationsSpec{Backups: &factoryv1beta1.OperationsBackups{RetentionDays: &days}}
		}))
		unit := eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonNotReadByFramework)
		Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).To(HavePrefix(
			"The Unit names no Framework to read spec.operations"))
	})
})

// #1888: a Unit with spec.adopt takes over a repository that already has
// commits, writing nothing.
var _ = Describe("Unit adoption", func() {
	It("adopts a repository carrying its identity and its Standard's files, and protects main", func() {
		ns := newProjectNamespace()
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", adoptableFiles(ns))
		createAdoptingWebshop(ns)

		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		Expect(cond.Message).To(ContainSubstring("Adopted repository"))
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1), "nothing pushed")
		Expect(gitFake.ProtectedBranches(ns, "orders-api")).To(Equal([]string{"main"}))
		Expect(unit.Status.ScaffoldedFrom).To(BeEmpty(), "nothing was scaffolded")
		Expect(unit.Status.Standard).To(Equal(&factoryv1beta1.UnitStandardStatus{
			Name: "python-strict", Ref: "v1.0.0", Checks: factoryv1beta1.ChecksEveryChange, CIImages: releaseCIImages()}))
		Expect(unit.Status.RepositoryURL).NotTo(BeEmpty())
	})

	// #1909: the factory never scaffolded an adopted repository, so it can't
	// know whether the operations file there is one it can render again.
	It("refuses a change to spec.operations after the adoption, AdoptedRepository, until it is undone", func() {
		ns := newProjectNamespace()
		ops := &factoryv1beta1.OperationsSpec{Alerts: &factoryv1beta1.OperationsAlerts{Email: "ops@example.com"}}
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", adoptableFilesWith(ns, onOperationsFramework(ops)))
		createAdoptingWebshopWith(ns, true, onOperationsFramework(ops))

		unit := eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold)
		Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		Expect(unit.Status.ScaffoldedFrom).To(BeEmpty(), "nothing was scaffolded")
		Expect(unit.Status.Operations.Alerts.Email).To(Equal("ops@example.com"),
			"the block named at adoption is recorded as the one the repository holds")
		Expect(unit.Status.Operations.Recovery.RPO).To(Equal("1h"))

		By("changing the block after the adoption")
		pushes := gitFake.PushCount()
		Expect(patch(unit, func() {
			unit.Spec.Operations.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
		})).To(Succeed())
		unit = eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonAdoptedRepository)
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).
			To(ContainSubstring("the factory never scaffolded, so it can't know whether the Framework " + opsFramework))
		Expect(unit.Status.Operations.Recovery.RPO).To(Equal("1h"), "status keeps the block recorded at adoption")
		Expect(unit.Status.OperationsUpdate).To(PointTo(HaveField("Stopped", factoryv1beta1.ReasonAdoptedRepository)))
		Consistently(gitFake.PushCount).WithTimeout(time.Second).Should(Equal(pushes), "nothing reaches the repository")
		Expect(gitFake.PullRequests(ns, "orders-api")).To(BeEmpty())
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1), "an adopted repository is never written")

		By("writing the recorded block back")
		Expect(patch(unit, func() {
			unit.Spec.Operations.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "1h"}
		})).To(Succeed())
		unit = eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold)
		Expect(unit.Status.OperationsUpdate).To(BeNil())
	})

	It("fails IdentityMismatch when main has no .thopus.yaml", func() {
		ns := newProjectNamespace()
		files := adoptableFiles(ns)
		delete(files, scaffold.IdentityPath)
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", files)
		createAdoptingWebshop(ns)

		cond := failedAdoption(ns, factoryv1beta1.ReasonIdentityMismatch)
		Expect(cond.Message).To(ContainSubstring("has no .thopus.yaml on main"))
		Expect(gitFake.ProtectedBranches(ns, "orders-api")).NotTo(ContainElement("main"))
	})

	It("fails IdentityMismatch when .thopus.yaml names another project, saying what it holds", func() {
		ns := newProjectNamespace()
		files := adoptableFiles(ns)
		id, err := scaffold.ParseIdentity(files[scaffold.IdentityPath].Data)
		Expect(err).NotTo(HaveOccurred())
		id.Project, id.Unit = "other-shop", "billing-api"
		data, err := id.Marshal()
		Expect(err).NotTo(HaveOccurred())
		files[scaffold.IdentityPath] = scaffold.File{Data: data}
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", files)
		createAdoptingWebshop(ns)

		cond := failedAdoption(ns, factoryv1beta1.ReasonIdentityMismatch)
		Expect(cond.Message).To(ContainSubstring(`names project "other-shop" and unit "billing-api", not ` +
			ns + "/orders-api"))
	})

	It("is Ready, with a pull request for the one Standard file that is changed, where it failed "+
		"StandardFilesDiffer (#97)", func() {
		ns := newProjectNamespace()
		files := adoptableFiles(ns)
		Expect(files).To(HaveKey("AGENTS.md"), "the Standard's file")
		files["AGENTS.md"] = scaffold.File{Data: []byte("edited by hand\n")}
		gitFake.SeedRepoFiles(ns, "orders-api", "Import orders-api\n", files)
		createAdoptingWebshop(ns)

		adoption := openedAdoption(ns)
		Expect(adoption.Paths).To(Equal([]string{"AGENTS.md"}), "only the file that differs")
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1), "an adopted repository's main is never written")
		Expect(gitFake.ProtectedBranches(ns, "orders-api")).NotTo(ContainElement("main"))
	})

	It("fails NoDefaultBranch when the repository's only branch is not main (#1908)", func() {
		ns := newProjectNamespace()
		gitFake.SeedRepoBranch(ns, "orders-api", "master", "Import orders-api\n", adoptableFiles(ns))
		createAdoptingWebshop(ns)

		cond := failedAdoption(ns, factoryv1beta1.ReasonNoDefaultBranch)
		Expect(cond.Message).To(ContainSubstring("has commits but no main branch"))
		Expect(cond.Message).To(ContainSubstring("rename its default branch to main"))
		Expect(gitFake.ProtectedBranches(ns, "orders-api")).NotTo(ContainElement("main"))
	})

	It("fails NothingToAdopt on an empty repository", func() {
		ns := newProjectNamespace()
		createAdoptingWebshop(ns)

		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitFailed)
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonNothingToAdopt))
		Expect(cond.Message).To(ContainSubstring("has no commits to adopt"))
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(BeEmpty(), "never scaffolded")
	})

	It("refuses a change of spec.adopt either way", func() {
		ns := newProjectNamespace()
		plain := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		adopted := newUnit(ns, "billing-api", "webshop-core", factoryv1beta1.UnitTypeService)
		adopted.Spec.Adopt = true
		mustCreate(plain, adopted)

		Expect(patch(plain, func() { plain.Spec.Adopt = true })).
			To(MatchError(ContainSubstring("adopt is immutable")))
		Expect(patch(adopted, func() { adopted.Spec.Adopt = false })).
			To(MatchError(ContainSubstring("adopt is immutable")))
	})
})
