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
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// opsFramework is a Framework that renders infra/operations.ts from the block,
// as an AWS Framework does: python-fastapi's template with the file added.
const opsFramework = "python-ops"

// operationsTemplate renders infra/operations.ts from the block.
const operationsTemplate = "export const operations = {\n" +
	"  retentionDays: {{ .Operations.Backups.RetentionDays }},\n" +
	"  rpo: '{{ .Operations.Recovery.RPO }}',\n" +
	"  email: '{{ .Operations.Alerts.Email }}',\n" +
	"};\n"

// operationsFile is infra/operations.ts as operationsTemplate renders it, with
// the default retention.
func operationsFile(rpo, email string) string {
	return "export const operations = {\n  retentionDays: 35,\n  rpo: '" + rpo +
		"',\n  email: '" + email + "',\n};\n"
}

// newOperationsFramework registers opsFramework's template for ns, with
// infra/operations.ts.tmpl when renders, and returns the Framework, which
// says it reads the block either way.
func newOperationsFramework(ns string, renders bool) *factoryv1beta1.Framework {
	GinkgoHelper()
	url := templatesURL + ns + "/" + opsFramework
	tree := maps.Clone(gitFake.Template(templatesURL+"python-fastapi", "v1.7.0"))
	Expect(tree).NotTo(BeEmpty())
	if renders {
		tree[model.OperationsFile+".tmpl"] = scaffold.File{Data: []byte(operationsTemplate)}
	}
	gitFake.AddTemplate(url, "v1.3.0", tree)
	spec := newFrameworkSpec(url, "v1.3.0", factoryv1beta1.UnitTypeService)
	spec.ReadsOperations = true
	return &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, opsFramework), Spec: spec}
}

// createOperationsUnit creates orders-api, with the block ops, on the
// Framework opsFramework, in a namespace with a factory, and waits until it is
// scaffolded with OperationsApplied True.
func createOperationsUnit(ns string, ops *factoryv1beta1.OperationsSpec) {
	GinkgoHelper()
	createFactory(ns)
	unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
	unit.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: opsFramework}
	unit.Spec.Operations = ops
	mustCreate(newOperationsFramework(ns, true), newHandProblem(ns, "webshop-core"), unit)
	eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold)
}

// changeOperations changes orders-api's spec.operations with mutate.
func changeOperations(ns string, mutate func(*factoryv1beta1.OperationsSpec)) {
	GinkgoHelper()
	unit := getUnit(Default, ns)
	Expect(patch(unit, func() {
		if unit.Spec.Operations == nil {
			unit.Spec.Operations = &factoryv1beta1.OperationsSpec{}
		}
		mutate(unit.Spec.Operations)
	})).To(Succeed())
}

// openedOperations waits for an operations update to rpo in flight, and
// returns it.
func openedOperations(ns, rpo string) factoryv1beta1.OperationsUpdateStatus {
	GinkgoHelper()
	var update factoryv1beta1.OperationsUpdateStatus
	Eventually(func(g Gomega) {
		unit := getUnit(g, ns)
		g.Expect(unit.Status.OperationsUpdate).NotTo(BeNil())
		update = *unit.Status.OperationsUpdate
		g.Expect(update.Operations.Recovery.RPO).To(Equal(rpo))
		g.Expect(update.Stopped).To(BeEmpty())
		g.Expect(update.MergeCommit).To(BeEmpty())
		g.Expect(update.PullRequest).NotTo(BeZero())
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
		g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUpdating))
		g.Expect(cond.Message).To(Equal("Pull request " + update.PullRequestURL +
			" renders infra/operations.ts from spec.operations; it merges once CI passes"))
	}).Should(Succeed())
	return update
}

// mergedOperations waits for orders-api's operations update to have merged
// update's pull request.
func mergedOperations(ns string, update factoryv1beta1.OperationsUpdateStatus) {
	GinkgoHelper()
	unit := eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonUpdateMerged)
	head := gitFake.MainHead(ns, "orders-api")
	Expect(unit.Status.OperationsUpdate).To(PointTo(MatchFields(IgnoreExtras, Fields{
		"PullRequest": Equal(update.PullRequest), "MergeCommit": Equal(head.Hash), "Stopped": BeEmpty()})))
	Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).To(Equal(
		"Pull request " + update.PullRequestURL + " merged spec.operations into infra/operations.ts as " + head.Hash))
	Expect(unit.Status.Operations).To(Equal(update.Operations), "status records the block the merge rendered")
}

// eventuallyOperationsApplied waits for orders-api's OperationsApplied and
// returns the Unit.
func eventuallyOperationsApplied(ns string, status metav1.ConditionStatus, reason string) *factoryv1beta1.Unit {
	GinkgoHelper()
	var unit factoryv1beta1.Unit
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &unit)).To(Succeed())
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Status).To(Equal(status))
		g.Expect(cond.Reason).To(Equal(reason))
		g.Expect(cond.ObservedGeneration).To(Equal(unit.Generation))
	}).Should(Succeed())
	return &unit
}

var _ = Describe("Unit operations", func() {
	It("scaffolds without the block on the defaults, and leaves spec as it was written", func() {
		ns := newProjectNamespace()
		createOperationsUnit(ns, nil)

		unit := getUnit(Default, ns)
		Expect(unit.Spec.Operations).To(BeNil(), "the defaults are the factory's, never written into spec")
		Expect(unit.Status.Operations).To(Equal(&factoryv1beta1.OperationsSpec{
			Backups:  &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(35))},
			Recovery: &factoryv1beta1.OperationsRecovery{RPO: "1h", RTO: "4h"},
			Alerts:   &factoryv1beta1.OperationsAlerts{},
		}))
	})

	// #1209: a Framework that doesn't read the block, as the go-cli sample's,
	// reports nothing until the block is set, and then that its repository
	// holds none of it.
	It("reports no OperationsApplied on a Framework that doesn't read the block, and NotReadByFramework once it is set",
		func() {
			ns := newProjectNamespace()
			createWebshop(ns)
			unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
			Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied)).To(BeNil())
			Expect(unit.Status.Operations).To(BeNil(), "nothing was rendered, so nothing is recorded")

			By("setting the block")
			pushes := gitFake.PushCount()
			Expect(patch(unit, func() {
				unit.Spec.Operations = &factoryv1beta1.OperationsSpec{
					Recovery: &factoryv1beta1.OperationsRecovery{RPO: "5m"}}
			})).To(Succeed())
			unit = eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonNotReadByFramework)
			Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).To(Equal(
				"Framework python-fastapi doesn't read spec.operations (readsOperations is not set), " +
					"so its repository has none of it; change the repository by a Task"))
			Expect(unit.Status.Operations).To(BeNil())
			Expect(unit.Status.OperationsUpdate).To(BeNil(), "no update acts")
			Consistently(gitFake.PushCount).WithTimeout(time.Second).Should(Equal(pushes),
				"nothing reaches the repository")
			Expect(gitFake.PullRequests(ns, "orders-api")).To(BeEmpty())

			By("leaving the block out again")
			Expect(patch(unit, func() { unit.Spec.Operations = nil })).To(Succeed())
			Eventually(func(g Gomega) {
				g.Expect(condition(getUnit(g, ns).Status.Conditions, factoryv1beta1.ConditionOperationsApplied)).
					To(BeNil())
			}).Should(Succeed())
		})

	// #1209: the go-cli sample's Unit, with the block set from the start.
	It("scaffolds a go-cli Unit with the block, and says from the start that go-cli doesn't read it", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeCLI)
		unit.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: "go-cli"}
		unit.Spec.ComputeRef, unit.Spec.DeploymentRef = nil, nil
		unit.Spec.Operations = &factoryv1beta1.OperationsSpec{Alerts: &factoryv1beta1.OperationsAlerts{Email: "ops@example.com"}}
		mustCreate(
			&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "go-cli"),
				Spec: newFrameworkSpec(templatesURL+"go-cli", "v1.2.0", factoryv1beta1.UnitTypeCLI)},
			newHandProblem(ns, "webshop-core"), unit)

		unit = eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonNotReadByFramework)
		Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).
			To(HavePrefix("Framework go-cli doesn't read spec.operations"))
		Expect(unit.Status.Operations).To(BeNil())
		Expect(gitFake.Repo(ns, "orders-api").Files).NotTo(HaveKey(model.OperationsFile))
	})

	It("scaffolds with the block, then reports a change its Framework says it reads but can't render, until it is undone",
		func() {
			ns := newProjectNamespace()
			createFactory(ns)
			unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
			unit.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: opsFramework}
			unit.Spec.Operations = &factoryv1beta1.OperationsSpec{
				Backups: &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(0))},
				Alerts:  &factoryv1beta1.OperationsAlerts{Email: "ops@example.com"},
			}
			mustCreate(newOperationsFramework(ns, false), newHandProblem(ns, "webshop-core"), unit)

			unit = eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold)
			Expect(unit.Spec.Operations).To(Equal(&factoryv1beta1.OperationsSpec{
				Backups: &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(0))},
				Alerts:  &factoryv1beta1.OperationsAlerts{Email: "ops@example.com"},
			}), "a client reads back only the fields it set")
			Expect(unit.Status.Operations.Backups.RetentionDays).To(HaveValue(BeZero()))
			Expect(unit.Status.Operations.Recovery.RPO).To(Equal("1h"))
			Expect(unit.Status.Operations.Alerts.Email).To(Equal("ops@example.com"))

			By("changing the block after the scaffold, on a Framework that says it reads it but renders no infra/operations.ts")
			pushes := gitFake.PushCount()
			Expect(patch(unit, func() {
				unit.Spec.Operations.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
			})).To(Succeed())
			unit = eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonChangedAfterScaffold)
			Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).
				To(ContainSubstring("the Framework " + opsFramework + " at v1.3.0 renders no infra/operations.ts"))
			Expect(unit.Status.Operations.Recovery.RPO).To(Equal("1h"), "status keeps what the scaffold rendered")
			Expect(unit.Status.OperationsUpdate).To(PointTo(HaveField("Stopped",
				factoryv1beta1.ReasonChangedAfterScaffold)))
			Consistently(gitFake.PushCount).WithTimeout(time.Second).Should(Equal(pushes),
				"nothing reaches the repository")
			Expect(gitFake.PullRequests(ns, "orders-api")).To(BeEmpty())

			By("writing the default out, which is the block the scaffold rendered")
			Expect(patch(unit, func() {
				unit.Spec.Operations.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "1h"}
			})).To(Succeed())
			unit = eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold)
			Expect(unit.Status.OperationsUpdate).To(BeNil())
		})

	// #1119: a change to the block reaches the repository the way a Standard bump does.
	It("renders infra/operations.ts again from a changed block, and merges it once CI passes", func() {
		ns := newProjectNamespace()
		createOperationsUnit(ns, &factoryv1beta1.OperationsSpec{
			Alerts: &factoryv1beta1.OperationsAlerts{Email: "ops@example.com"}})
		Expect(mainFile(ns, model.OperationsFile)).To(Equal(operationsFile("1h", "ops@example.com")))

		changeOperations(ns, func(o *factoryv1beta1.OperationsSpec) {
			o.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
		})
		update := openedOperations(ns, "5m")
		Expect(update.Branch).To(HavePrefix("operations-update/"))
		Expect(update.Operations).To(Equal(&factoryv1beta1.OperationsSpec{
			Backups:  &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(35))},
			Recovery: &factoryv1beta1.OperationsRecovery{RPO: "5m", RTO: "4h"},
			Alerts:   &factoryv1beta1.OperationsAlerts{Email: "ops@example.com"},
		}), "the update records the block it renders, every field set")
		Expect(gitFake.PullRequests(ns, "orders-api")).To(ConsistOf(MatchFields(IgnoreExtras, Fields{
			"Number": BeEquivalentTo(update.PullRequest), "Head": Equal(update.Branch),
			"HeadSHA": Equal(update.Commit), "State": Equal("open")})))
		Expect(gitFake.BranchEdits(ns, "orders-api", update.Branch)).To(MatchAllKeys(Keys{
			model.OperationsFile: PointTo(HaveField("Data",
				BeEquivalentTo(operationsFile("5m", "ops@example.com"))))}),
			"the pull request writes infra/operations.ts and nothing else")
		title, body := gitFake.PullText(ns, "orders-api", int(update.PullRequest))
		Expect(title).To(Equal("Render infra/operations.ts from spec.operations"))
		Expect(body).To(ContainSubstring("recovery.rpo 1h"))
		Expect(body).To(ContainSubstring("recovery.rpo 5m"))
		Expect(getUnit(Default, ns).Status.Operations.Recovery.RPO).To(Equal("1h"),
			"status keeps the block main renders until the update merges")

		By("waiting while CI runs")
		Consistently(func(g Gomega) {
			g.Expect(gitFake.ForcedMerges(ns, "orders-api")).To(BeEmpty())
			cond := condition(getUnit(g, ns).Status.Conditions, factoryv1beta1.ConditionOperationsApplied)
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUpdating))
		}).WithTimeout(2 * time.Second).Should(Succeed())

		By("merging it as admin once CI passes on its commit")
		gitFake.SetChecks(ns, "orders-api", update.Commit, "success")
		mergedOperations(ns, update)
		Expect(gitFake.ForcedMerges(ns, "orders-api")).To(Equal([]int{int(update.PullRequest)}))
		Expect(mainFile(ns, model.OperationsFile)).To(Equal(operationsFile("5m", "ops@example.com")))
		Expect(gitFake.MainHead(ns, "orders-api").Message).
			To(HavePrefix("Render infra/operations.ts from spec.operations\n\n"))
		Expect(gitFake.BranchExists(ns, "orders-api", update.Branch)).To(BeFalse())

		By("staying merged on the next passes")
		Consistently(func(g Gomega) {
			g.Expect(gitFake.PullRequests(ns, "orders-api")).To(HaveLen(1))
			cond := condition(getUnit(g, ns).Status.Conditions, factoryv1beta1.ConditionOperationsApplied)
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUpdateMerged))
		}).WithTimeout(2 * time.Second).Should(Succeed())
	})

	It("says CI failed on an operations update, with its pull request, and merges once a re-run passes", func() {
		ns := newProjectNamespace()
		createOperationsUnit(ns, nil)

		changeOperations(ns, func(o *factoryv1beta1.OperationsSpec) {
			o.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
		})
		update := openedOperations(ns, "5m")
		gitFake.SetChecks(ns, "orders-api", update.Commit, "failure")
		unit := eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonChecksFailed)
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionOperationsApplied).Message).To(Equal(
			"CI is failure on http://forge/" + ns + "/orders-api/actions/runs/1; the update merges once a re-run " +
				"passes, or close " + update.PullRequestURL + " to drop it"))
		Expect(unit.Status.Operations.Recovery.RPO).To(Equal("1h"))
		Expect(gitFake.ForcedMerges(ns, "orders-api")).To(BeEmpty())

		gitFake.SetChecks(ns, "orders-api", update.Commit, "success")
		mergedOperations(ns, update)
		Expect(mainFile(ns, model.OperationsFile)).To(Equal(operationsFile("5m", "")))
	})

	It("closes an operations update the block moved past and opens one for the new block", func() {
		ns := newProjectNamespace()
		createOperationsUnit(ns, nil)

		changeOperations(ns, func(o *factoryv1beta1.OperationsSpec) {
			o.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
		})
		first := openedOperations(ns, "5m")

		changeOperations(ns, func(o *factoryv1beta1.OperationsSpec) {
			o.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "15m"}
		})
		second := openedOperations(ns, "15m")
		Expect(second.Branch).NotTo(Equal(first.Branch))
		Expect(gitFake.PullRequests(ns, "orders-api")).To(ConsistOf(
			MatchFields(IgnoreExtras, Fields{"Number": BeEquivalentTo(first.PullRequest), "State": Equal("closed"),
				"Merged": BeFalse()}),
			MatchFields(IgnoreExtras, Fields{"Number": BeEquivalentTo(second.PullRequest), "State": Equal("open")})))
		Expect(gitFake.BranchExists(ns, "orders-api", first.Branch)).To(BeFalse())

		gitFake.SetChecks(ns, "orders-api", second.Commit, "success")
		mergedOperations(ns, second)
		Expect(mainFile(ns, model.OperationsFile)).To(Equal(operationsFile("15m", "")))
	})

	// #1119: a Unit without a Standard has no checks recheck of its own.
	It("retries a Git error before the pull request opens, on a Unit without a Standard", func() {
		ns := newProjectNamespace()
		createOperationsUnit(ns, nil)
		Expect(getUnit(Default, ns).Spec.StandardRef).To(BeNil())
		url := templatesURL + ns + "/" + opsFramework
		tree := gitFake.Template(url, "v1.3.0")
		gitFake.DropTemplate(url, "v1.3.0")

		changeOperations(ns, func(o *factoryv1beta1.OperationsSpec) {
			o.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
		})
		eventuallyOperationsApplied(ns, metav1.ConditionFalse, factoryv1beta1.ReasonGitError)
		Expect(gitFake.PullRequests(ns, "orders-api")).To(BeEmpty())

		By("opening it at a recheck once the host answers, with no change to the Unit")
		gitFake.AddTemplate(url, "v1.3.0", tree)
		openedOperations(ns, "5m")
	})

	// #1119: the merge is recorded when the operator makes it, and a host that
	// names no merge commit leaves main's head, not the branch's pre-squash commit.
	It("records its own merge at main's head when the host names no merge commit", func() {
		ns := newProjectNamespace()
		createOperationsUnit(ns, nil)
		gitFake.LeaveMergeCommitsUnnamed(ns, "orders-api")

		changeOperations(ns, func(o *factoryv1beta1.OperationsSpec) {
			o.Recovery = &factoryv1beta1.OperationsRecovery{RPO: "5m"}
		})
		update := openedOperations(ns, "5m")
		gitFake.SetChecks(ns, "orders-api", update.Commit, "success")
		mergedOperations(ns, update)
		Expect(gitFake.ForcedMerges(ns, "orders-api")).To(Equal([]int{int(update.PullRequest)}))
	})

	DescribeTable("refuses a value outside the block's patterns and ranges",
		func(ops factoryv1beta1.OperationsSpec, field string) {
			ns := newProjectNamespace()
			unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
			unit.Spec.Operations = &ops
			Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("spec.operations." + field)))
		},
		Entry("a negative retention", factoryv1beta1.OperationsSpec{
			Backups: &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(-1))}}, "backups.retentionDays"),
		Entry("a retention over ten years", factoryv1beta1.OperationsSpec{
			Backups: &factoryv1beta1.OperationsBackups{RetentionDays: new(int32(3651))}}, "backups.retentionDays"),
		Entry("a region that isn't one", factoryv1beta1.OperationsSpec{
			Backups: &factoryv1beta1.OperationsBackups{CopyToRegion: "Europe"}}, "backups.copyToRegion"),
		Entry("an objective in words", factoryv1beta1.OperationsSpec{
			Recovery: &factoryv1beta1.OperationsRecovery{RPO: "1 hour"}}, "recovery.rpo"),
		Entry("an objective in weeks", factoryv1beta1.OperationsSpec{
			Recovery: &factoryv1beta1.OperationsRecovery{RTO: "1w"}}, "recovery.rto"),
		Entry("an email that isn't one", factoryv1beta1.OperationsSpec{
			Alerts: &factoryv1beta1.OperationsAlerts{Email: "the ops team"}}, "alerts.email"),
	)
})
