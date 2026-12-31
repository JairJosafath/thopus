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
	"reflect"
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// The policy approval-rules-by-settings on what a change must pass
// (docs/plans/done/checks-are-a-setting.md).
const (
	// rulesSeed is a ServiceAccount with what the chart's catalog, seed and starter
	// have on Standards, and no right to read every Secret.
	rulesSeed = "system:serviceaccount:thopus-system:rules-seed"

	refusedStandard = "it says what a change must pass"
	refusedChecks   = "they say what a change must pass"
	refusedReshape  = "they say which code its agents may change"
	refusedHost     = "it says where the parts to come are checked"
	refusedPlan     = "they say which plan was checked, and for whom"
	refusedTriage   = "its agent sets the labels that a rule may ask for"
)

// jsonFields are the names of the fields of struct t, those of an inlined one among them.
func jsonFields(t reflect.Type) []string {
	var names []string
	for _, f := range reflect.VisibleFields(t) {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" {
			names = append(names, name)
		}
	}
	return names
}

var _ = Describe("What a change must pass, by who may change settings", func() {
	checkedStandard := func(ns string) *factoryv1beta1.Standard {
		s := newStandard(ns, "strict", "python-fastapi")
		s.Annotations = map[string]string{factoryv1beta1.AnnotationSharedTemplate: "strict@v1.0.0",
			factoryv1beta1.AnnotationSharedList:     "https://templates.example/list.yaml",
			factoryv1beta1.AnnotationGuidesAccepted: "the digest", factoryv1beta1.AnnotationDraftedFor: "webshop 1"}
		s.Spec.Template.Path = "strict"
		s.Spec.ProtectedPaths = []string{"Makefile"}
		s.Spec.ChecksBeforeRelease = true
		s.Spec.TestEnvironments = []string{"browser"}
		s.Spec.Schedules = []factoryv1beta1.CrewSchedule{{Name: "deps", Cron: "0 6 * * 1", Goal: "Update."}}
		return s
	}
	// standardChanges changes each field of a Standard's spec but template.ref.
	standardChanges := map[string]func(*factoryv1beta1.Standard){
		"displayName":         func(s *factoryv1beta1.Standard) { s.Spec.DisplayName = "Another" },
		"description":         func(s *factoryv1beta1.Standard) { s.Spec.Description = "Another." },
		"supportedTypes":      func(s *factoryv1beta1.Standard) { s.Spec.SupportedTypes = []factoryv1beta1.UnitType{"cli"} },
		"template.url":        func(s *factoryv1beta1.Standard) { s.Spec.Template.URL = "https://git.example/another" },
		"template.path":       func(s *factoryv1beta1.Standard) { s.Spec.Template.Path = "another" },
		"supportedFrameworks": func(s *factoryv1beta1.Standard) { s.Spec.SupportedFrameworks = []string{"another"} },
		"protectedPaths":      func(s *factoryv1beta1.Standard) { s.Spec.ProtectedPaths = nil },
		"checksBeforeRelease": func(s *factoryv1beta1.Standard) { s.Spec.ChecksBeforeRelease = false },
		"testEnvironments":    func(s *factoryv1beta1.Standard) { s.Spec.TestEnvironments = nil },
		"schedules":           func(s *factoryv1beta1.Standard) { s.Spec.Schedules = nil },
	}

	for field, change := range standardChanges {
		It("a Standard's "+field+" is refused to who only acts", func() {
			ns := settingsNamespace()
			standard := checkedStandard(ns)
			mustCreate(standard)
			refusedBoth(ns, standard, refusedStandard, func(o client.Object) { change(o.(*factoryv1beta1.Standard)) })
		})
	}

	It("every field of a Standard but its template's ref is among them", func() {
		fields := slices.DeleteFunc(jsonFields(reflect.TypeFor[factoryv1beta1.StandardSpec]()),
			func(f string) bool { return f == "template" })
		for _, f := range jsonFields(reflect.TypeFor[factoryv1beta1.TemplateSource]()) {
			if f != "ref" {
				fields = append(fields, "template."+f)
			}
		}
		for _, f := range fields {
			Expect(standardChanges).To(HaveKey(f), "a new field: the policy holds it, and a case here shows it")
		}
	})

	DescribeTable("what a Standard is of and whose are refused to who only acts",
		func(change func(*factoryv1beta1.Standard)) {
			ns := settingsNamespace()
			standard := checkedStandard(ns)
			mustCreate(standard)
			refusedBoth(ns, standard, refusedStandard, func(o client.Object) { change(o.(*factoryv1beta1.Standard)) })
		},
		Entry("the shared template", func(s *factoryv1beta1.Standard) {
			delete(s.Annotations, factoryv1beta1.AnnotationSharedTemplate)
		}),
		Entry("its list", func(s *factoryv1beta1.Standard) { delete(s.Annotations, factoryv1beta1.AnnotationSharedList) }),
		Entry("the agent guides a person said yes to", func(s *factoryv1beta1.Standard) {
			s.Annotations[factoryv1beta1.AnnotationGuidesAccepted] = "another"
		}),
		Entry("the round it was drafted in", func(s *factoryv1beta1.Standard) {
			delete(s.Annotations, factoryv1beta1.AnnotationDraftedFor)
		}),
		Entry("an owner that isn't there, which deletes it", func(s *factoryv1beta1.Standard) {
			s.OwnerReferences = notThere()
		}),
	)

	It("a Standard is written by what installs it, and its version is raised by who acts", func() {
		ns := settingsNamespace()
		standard := checkedStandard(ns)
		mustCreate(standard)
		bindIn(ns, rulesSeed, rbacv1.PolicyRule{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
			Resources: []string{"standards"}, Verbs: []string{"create", "get", "list", "patch"}})
		for field, change := range standardChanges {
			o := standard.DeepCopy()
			Expect(patchAs(asUser(rulesSeed), o, func() { change(o) }, client.DryRunAll)).To(Succeed(), field)
		}
		actIn(ns, rulesActor)
		Expect(patchAs(asUser(rulesActor), standard, func() { standard.Spec.Template.Ref = "v1.1.0" })).To(Succeed())
	})

	checkedUnit := func(ns string) *factoryv1beta1.Unit {
		u := newUnit(ns, "orders-api", "webshop", factoryv1beta1.UnitTypeService)
		u.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "strict"}
		return u
	}
	adoptedUnit := func(ns string) *factoryv1beta1.Unit {
		return &factoryv1beta1.Unit{ObjectMeta: objectMeta(ns, "shop"), Spec: factoryv1beta1.UnitSpec{
			ProblemRef: factoryv1beta1.LocalRef{Name: "webshop"}, Type: factoryv1beta1.UnitTypeService,
			GitProviderRef: factoryv1beta1.LocalRef{Name: "forge"}, Adopt: true,
			CheckCommand: "make test", CheckContexts: []string{"test*", "lint"}}}
	}
	reshape := func(kind string) *factoryv1beta1.UnitReshape {
		return &factoryv1beta1.UnitReshape{Round: 9, Kind: kind,
			From: factoryv1beta1.UnitReshapeSource{Unit: "billing", Repository: "billing"}}
	}

	DescribeTable("a part's are refused to who only acts",
		func(unit func(string) *factoryv1beta1.Unit, words string, change func(*factoryv1beta1.Unit)) {
			ns := settingsNamespace()
			u := unit(ns)
			mustCreate(u)
			refusedBoth(ns, u, words, func(o client.Object) { change(o.(*factoryv1beta1.Unit)) })
		},
		Entry("another Standard", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.StandardRef.Name = "loose"
		}),
		Entry("no Standard", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) { u.Spec.StandardRef = nil }),
		Entry("another Git host", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.GitProviderRef.Name = "another"
		}),
		Entry("another type", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.Type = factoryv1beta1.UnitTypeWorker
		}),
		Entry("another Framework", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.FrameworkRef.Name = "another"
		}),
		Entry("no Compute", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) { u.Spec.ComputeRef = nil }),
		Entry("another Deployment", checkedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.DeploymentRef.Name = "another"
		}),
		Entry("fewer checks of an adopted repository", adoptedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.CheckContexts = u.Spec.CheckContexts[1:]
		}),
		Entry("no checks of an adopted repository", adoptedUnit, refusedChecks, func(u *factoryv1beta1.Unit) {
			u.Spec.CheckContexts = nil
		}),
		Entry("another check command of an adopted repository", adoptedUnit, refusedChecks,
			func(u *factoryv1beta1.Unit) { u.Spec.CheckCommand = "true" }),
		Entry("a reshape", checkedUnit, refusedReshape, func(u *factoryv1beta1.Unit) {
			u.Spec.Reshape = reshape("Merge")
		}),
		Entry("another place", checkedUnit, refusedReshape, func(u *factoryv1beta1.Unit) {
			u.Spec.Reshape, u.Spec.Place = reshape("Move"), &factoryv1beta1.UnitPlace{Repository: "billing", Path: "orders"}
		}),
	)

	It("a new part with a reshape is refused to who only acts", func() {
		ns := settingsNamespace()
		actIn(ns, rulesActor, testOwner)
		u := checkedUnit(ns)
		u.Spec.Reshape = reshape("Split")
		refused(asUser(rulesActor).Create(ctx, u.DeepCopy()), refusedReshape)
		Expect(asUser(testOwner).Create(ctx, u, client.DryRunAll)).To(Succeed())
	})

	It("another Git host for an app's later parts is refused to who only acts", func() {
		ns := settingsNamespace()
		problem := newProblem(ns, "webshop")
		mustCreate(problem)
		refusedBoth(ns, problem, refusedHost, func(o client.Object) {
			o.(*factoryv1beta1.Problem).Spec.GitProviderRef.Name = "another"
		})
	})

	// planRecord is what the operator writes on a Plan Task, by its key.
	planRecord := map[string]func(*factoryv1beta1.Task, string){}
	for _, k := range []string{factoryv1beta1.LabelProblem, factoryv1beta1.LabelProblemRound,
		factoryv1beta1.LabelProblemRoundKind, factoryv1beta1.LabelProblemStep} {
		planRecord[k] = func(t *factoryv1beta1.Task, v string) { t.Labels = map[string]string{k: v} }
	}
	for _, k := range []string{factoryv1beta1.AnnotationPlanChecked, factoryv1beta1.AnnotationPlanRefusals,
		factoryv1beta1.AnnotationPlanTries, factoryv1beta1.AnnotationPlanFrom} {
		planRecord[k] = func(t *factoryv1beta1.Task, v string) { t.Annotations = map[string]string{k: v} }
	}
	planRecord["ownerReferences"] = func(t *factoryv1beta1.Task, _ string) { t.OwnerReferences = notThere() }

	It("the record of a plan is refused to who only acts, on a Task and in a new one", func() {
		ns := settingsNamespace()
		actIn(ns, rulesActor, rulesBot, testOwner)
		task := newTask(ns, "add-health", "Add a health check.")
		mustCreate(task)
		for k, set := range planRecord {
			By(k)
			made := newTask(ns, "made", "Add a health check.")
			set(made, "2")
			for _, user := range []string{rulesActor, rulesBot} {
				o := task.DeepCopy()
				refused(patchAs(asUser(user), o, func() { set(o, "2") }), refusedPlan)
				refused(asUser(user).Create(ctx, made.DeepCopy()), refusedPlan)
			}
			Expect(asUser(testOwner).Create(ctx, made, client.DryRunAll)).To(Succeed())
			o := task.DeepCopy()
			Expect(patchAs(asUser(testOwner), o, func() { set(o, "2") }, client.DryRunAll)).To(Succeed())
		}
	})

	It("a triage is refused to who only acts", func() {
		ns := settingsNamespace()
		actIn(ns, rulesActor, testOwner)
		task := newTask(ns, "triage", "")
		task.Spec.Kind, task.Spec.Issue = factoryv1beta1.TaskTriage, 1
		refused(asUser(rulesActor).Create(ctx, task.DeepCopy()), refusedTriage)
		Expect(asUser(testOwner).Create(ctx, task, client.DryRunAll)).To(Succeed())
	})

	It("leave who acts what the UI writes on a part, an app and a task", func() {
		ns := settingsNamespace()
		unit, problem := checkedUnit(ns), newProblem(ns, "webshop")
		task := newTask(ns, "add-health", "Add a health check.")
		mustCreate(unit, problem, task)
		actIn(ns, rulesActor)
		actor := asUser(rulesActor)
		Expect(patchAs(actor, unit, func() {
			unit.Spec.Checks = factoryv1beta1.ChecksBeforeRelease
			unit.Spec.Deploy = []factoryv1beta1.UnitDeploy{{Target: "production", Approved: "v1.0.0"}}
			unit.Annotations = map[string]string{factoryv1beta1.AnnotationRetry: "1",
				factoryv1beta1.AnnotationStandardTake: "v1.0.0"}
		})).To(Succeed())
		Expect(patchAs(actor, problem, func() {
			problem.Spec.Prompts, problem.Spec.Parallel = []string{"Add search."}, 2
			problem.Spec.Paused, problem.Spec.DailyBudgetUSD = true, 9
		})).To(Succeed())
		Expect(patchAs(actor, task, func() {
			task.Annotations = map[string]string{model.ChatAnnotationApproveSpec: "1",
				model.ChatAnnotationApproveSpec + model.ChatAnnotationBySuffix: rulesActor}
		})).To(Succeed())
	})
})
