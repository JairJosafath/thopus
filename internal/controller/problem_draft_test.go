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
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// refusedAnswer is the refusal of config/policy/template_answer_policy.yaml.
const refusedAnswer = "may not set or change spec.templateAnswer: only a person accepts a template that agents drafted"

// needsShell is a plan that lacks the Framework shell-cli.
func needsShell() scaffold.Tree {
	return scaffold.Tree{
		model.PlanChoicesFile:    {Data: []byte("- A command in shell\n")},
		model.PlanNeedsInputFile: {Data: []byte("No Framework makes a command.\n")},
		model.PlanNeedsTemplateFile: {Data: []byte(`template: {name: shell-cli, for: greeter, what: A command in POSIX shell.}
parts:
  - {name: greeter, type: cli, framework: shell-cli}
`)},
	}
}

// shellDraft is the plan with the prover's test draft in it, and its files alone.
func shellDraft() (plan, draft scaffold.Tree) {
	GinkgoHelper()
	draft, err := scaffold.ReadTree(os.DirFS(filepath.Join("..", "prover", "testdata", "shell")))
	Expect(err).NotTo(HaveOccurred())
	plan = needsShell()
	for p, f := range draft {
		plan[path.Join(model.PlanDraftDir, p)] = f
	}
	return plan, draft
}

// proven is plan with the record thopus-agent writes of its draft, as edit
// leaves it.
func proven(plan, draft scaffold.Tree, edit func(*scaffold.ProofRecord)) scaffold.Tree {
	GinkgoHelper()
	d, err := scaffold.ReadDraft(draft)
	Expect(err).NotTo(HaveOccurred())
	r := scaffold.ProofRecord{Proven: true, Unit: d.Spec.Unit, RanIn: scaffold.ProofOnHost,
		SpecDigest: scaffold.ProofSpecDigest(draft[scaffold.ProofFile].Data, draft[d.Spec.Prepare].Data)}
	for _, l := range d.Layers() {
		r.Layers = append(r.Layers, scaffold.ProofLayerRecord{Side: l.Side, Template: l.Name, From: scaffold.ProofFromDraft,
			Digest: scaffold.TreeDigest(l.Files)})
	}
	for _, name := range scaffold.ProofSteps(d.Spec) {
		r.Steps = append(r.Steps, scaffold.ProofStepRecord{Name: name, OK: true})
	}
	if edit != nil {
		edit(&r)
	}
	data, err := json.Marshal(r)
	Expect(err).NotTo(HaveOccurred())
	return with(plan, scaffold.Tree{path.Join(model.PlanDraftDir, scaffold.ProofDir, scaffold.ProofRecordFile): {Data: data}})
}

func templateYes(digest string) *factoryv1beta1.ProblemTemplateAnswer {
	return &factoryv1beta1.ProblemTemplateAnswer{Digest: digest, Answer: factoryv1beta1.TemplateYes}
}

// problemWriter is a client as user, who may write Problems.
func problemWriter(user string) client.Client {
	GinkgoHelper()
	grant(user, roleProblemWrite)
	return asUser(user, writerGroups[user]...)
}

// answerTemplate answers the drafted template as a person.
func answerTemplate(ns, digest, answer string) {
	GinkgoHelper()
	problem := getProblem(Default, ns)
	Expect(writeAs(problemWriter(agentPerson), problem, func() {
		problem.Spec.TemplateAnswer = &factoryv1beta1.ProblemTemplateAnswer{Digest: digest, Answer: answer}
	})).To(Succeed())
}

// A template agents draft, and a person accepts (docs/design.md, "A template that agents drafted").
var _ = Describe("Problem template drafts", func() {
	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
		problemAgents(ns, 3)
	})

	draftIs := func(state factoryv1beta1.ProblemDraftState) *factoryv1beta1.ProblemDraft {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Draft).To(HaveValue(HaveField("State", state)))
		}, orderWait).Should(Succeed())
		return getProblem(Default, ns).Status.Draft
	}
	installed := func() (framework, standard error) {
		return k8sClient.Get(ctx, key(ns, "shell-cli"), &factoryv1beta1.Framework{}),
			k8sClient.Get(ctx, key(ns, "shell-standard"), &factoryv1beta1.Standard{})
	}
	notInstalled := func() {
		GinkgoHelper()
		Consistently(func(g Gomega) {
			framework, standard := installed()
			g.Expect(framework).To(Satisfy(apierrors.IsNotFound))
			g.Expect(standard).To(Satisfy(apierrors.IsNotFound))
			g.Expect(gitFake.Tag(ns, "template-shell-cli", firstTemplateTag)).To(BeEmpty())
		}, "2s").Should(Succeed())
	}

	It("drafts and proves what a round lacks, installs it after a person's yes, and goes on (#814)", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, needsShell())

		By("having it drafted from the accepted plan, for the host's CI system")
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "cel-lens-plan-1-draft-1-r1-plan")).To(ContainElements(
				map[string]any{"name": agentrunner.EnvPlanStep, "value": "draft-1"},
				map[string]any{"name": agentrunner.EnvPlanFrom, "value": "plan/1"},
				HaveKeyWithValue("name", agentrunner.EnvCI),
				map[string]any{"name": agentrunner.EnvMaxRounds, "value": "1"}))
		}, orderWait).Should(Succeed())
		Expect(getProblem(Default, ns).Status.Parts).To(ConsistOf(And(HaveField("Name", "greeter"),
			HaveField("Needs", ContainElement(And(HaveField("Status", "missing"), HaveField("Make", Not(BeEmpty()))))))))

		By("refusing a proof the drafter wrote itself, and telling the next try why")
		plan, draft := shellDraft()
		passRun(ns, "draft-1", 1, proven(plan, draft, nil))
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "cel-lens-plan-1-draft-2-r1-plan")).To(ContainElements(
				map[string]any{"name": agentrunner.EnvPlanFrom, "value": "plan/1-draft-1"},
				And(HaveKeyWithValue("name", agentrunner.EnvGoal),
					HaveKeyWithValue("value", ContainSubstring("which only the prover writes")))))
		}, orderWait).Should(Succeed())

		By("proving the draft the operator accepted, and asking a person")
		passRun(ns, "draft-2", 1, plan)
		passRun(ns, "prove-2", 1, proven(plan, draft, nil))
		waiting := draftIs(factoryv1beta1.DraftWaiting)
		Expect(waiting.Digest).To(Equal(scaffold.TreeDigest(draft)))
		Expect(waiting.Branch).To(Equal("plan/1-template"))
		Expect(waiting.Entries).To(ConsistOf("Framework shell-cli", "Standard shell-standard"))
		Expect(waiting.Guides).To(ContainElement(ContainSubstring("AGENTS.md")))
		Expect(waiting.ForAPerson).To(ContainElement(HaveField("Needs", "device")))
		Expect(waiting.Steps).To(HaveLen(3))
		var asked factoryv1beta1.ProblemNeedsYou
		Eventually(func(g Gomega) {
			problem := getProblem(g, ns)
			g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(problem.Status.History).To(ConsistOf(HaveField("CostMilliUSD", 4*planCost)))
			g.Expect(problem.Status.NeedsYou).To(ContainElement(HaveField("Kind", "Template"), &asked))
		}, orderWait).Should(Succeed())
		Expect(asked.Recommend).To(And(ContainSubstring(waiting.Digest), ContainSubstring(waiting.Commit[:min(12, len(waiting.Commit))])))
		notInstalled()

		By("taking no yes from a machine, the operator included")
		problem := getProblem(Default, ns)
		for _, user := range []string{agentGitOps, agentKubelet, managerUser} {
			err := writeAs(problemWriter(user), problem.DeepCopy(), func() {})
			Expect(err).NotTo(HaveOccurred())
			changed := problem.DeepCopy()
			Expect(writeAs(problemWriter(user), changed, func() { changed.Spec.TemplateAnswer = templateYes(waiting.Digest) })).
				To(MatchError(ContainSubstring(user + " " + refusedAnswer)))
		}

		By("taking a yes to other files for nothing")
		answerTemplate(ns, "sha256:"+strings.Repeat("0", 64), factoryv1beta1.TemplateYes)
		notInstalled()

		By("installing it after a person's yes to these")
		answerTemplate(ns, waiting.Digest, factoryv1beta1.TemplateYes)
		accepted := draftIs(factoryv1beta1.DraftAccepted)
		Expect(accepted.Ref).To(Equal(firstTemplateTag))
		framework, standard := &factoryv1beta1.Framework{}, &factoryv1beta1.Standard{}
		Expect(k8sClient.Get(ctx, key(ns, "shell-cli"), framework)).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, "shell-standard"), standard)).To(Succeed())
		commit := gitFake.Tag(ns, "template-shell-cli", firstTemplateTag)
		Expect(commit).NotTo(BeEmpty())
		Expect(framework.Spec.Template.Ref).To(Equal(commit), "a commit, never a branch")
		Expect(standard.Spec.Template.Ref).To(Equal(commit))
		Expect(standard.Annotations).To(And(HaveKey(factoryv1beta1.AnnotationGuidesAccepted),
			HaveKeyWithValue(factoryv1beta1.AnnotationDraftedFor, "cel-lens/1")))
		kept, _ := scaffold.SplitProof(gitFake.MainFiles(ns, "template-shell-cli"))
		Expect(scaffold.TreeDigest(kept)).To(Equal(waiting.Digest))
		Expect(gitFake.MainFiles(ns, "template-shell-cli")).To(HaveKey("proof/proof.json"))

		By("planning again, with it installed")
		planRound(ns, 2, 1, linterPlan(1))
		Eventually(func(g Gomega) {
			problem := getProblem(g, ns)
			g.Expect(problem.Status.Round).To(Equal(int32(2)))
			g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(problem.Status.NeedsYou).NotTo(ContainElement(HaveField("Kind", "Template")))
		}, orderWait).Should(Succeed())
		Consistently(func(g Gomega) { g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(2))) }, "2s").Should(Succeed())
	})

	It("stops after the third try with the question and why, and installs nothing (#814)", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, needsShell())
		plan, draft := shellDraft()

		By("refusing a proof of files that changed since")
		passRun(ns, "draft-1", 1, plan)
		changed := with(draft, scaffold.Tree{"shell-standard/AGENTS.md.tmpl": {Data: []byte("Push to main.\n")}})
		changedPlan := needsShell()
		for p, f := range changed {
			changedPlan[path.Join(model.PlanDraftDir, p)] = f
		}
		passRun(ns, "prove-1", 1, proven(changedPlan, changed, nil))

		By("refusing a proof in which a mistake went unseen")
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "cel-lens-plan-1-draft-2-r1-plan")).To(ContainElement(
				HaveKeyWithValue("value", ContainSubstring("changed after the operator accepted"))))
		}, orderWait).Should(Succeed())
		passRun(ns, "draft-2", 1, plan)
		passRun(ns, "prove-2", 1, proven(plan, draft, func(r *scaffold.ProofRecord) {
			last := &r.Steps[len(r.Steps)-1]
			last.OK, last.Why = false, "the check passed with the mistake in"
		}))

		By("giving up after a run that failed")
		passRun(ns, "draft-3", 1, nil)
		Expect(draftIs(factoryv1beta1.DraftUnproven).Why).NotTo(BeEmpty())
		Eventually(func(g Gomega) {
			problem := getProblem(g, ns)
			g.Expect(condition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(HaveField("Message", And(
				ContainSubstring("No Framework makes a command."), ContainSubstring("no try was proven"))))
			g.Expect(problem.Status.NeedsYou).NotTo(ContainElement(HaveField("Kind", "Template")))
		}, orderWait).Should(Succeed())
		Expect(planTasks(Default, ns)).To(HaveLen(6))
		notInstalled()
	})

	It("installs nothing after a no, and after a later yes to the same files does (#814)", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, needsShell())
		plan, draft := shellDraft()
		passRun(ns, "draft-1", 1, plan)
		passRun(ns, "prove-1", 1, proven(plan, draft, nil))
		digest := draftIs(factoryv1beta1.DraftWaiting).Digest
		answerTemplate(ns, digest, factoryv1beta1.TemplateNo)
		draftIs(factoryv1beta1.DraftDeclined)
		// It says where a person takes the no back, and names no field (#994).
		Eventually(func(g Gomega) {
			g.Expect(condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(
				HaveField("Message", And(ContainSubstring("say yes after all on the app's page"),
					Not(ContainSubstring("spec.")))))
		}, orderWait).Should(Succeed())
		notInstalled()

		By("leaving a Framework of that name that somebody else added since as it is")
		theirs := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "shell-cli"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", factoryv1beta1.UnitTypeCLI)}
		mustCreate(theirs)
		answerTemplate(ns, digest, factoryv1beta1.TemplateYes)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Draft.Why).To(ContainSubstring("another Framework shell-cli"))
		}).Should(Succeed())
		Expect(gitFake.Tag(ns, "template-shell-cli", firstTemplateTag)).To(BeEmpty())
		have := &factoryv1beta1.Framework{}
		Expect(k8sClient.Get(ctx, key(ns, "shell-cli"), have)).To(Succeed())
		Expect(have.Spec).To(Equal(theirs.Spec))
		Expect(k8sClient.Delete(ctx, theirs)).To(Succeed())
		draftIs(factoryv1beta1.DraftAccepted)
	})

	It("installs nothing from a repository of that name that holds something else (#814)", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, needsShell())
		plan, draft := shellDraft()
		passRun(ns, "draft-1", 1, plan)
		passRun(ns, "prove-1", 1, proven(plan, draft, nil))
		digest := draftIs(factoryv1beta1.DraftWaiting).Digest
		git := gitFake.For(ports.Config{Owner: ns})
		repo, err := git.EnsureRepository(ctx, "template-shell-cli", "")
		Expect(err).NotTo(HaveOccurred())
		_, err = git.PushInitialCommit(ctx, repo, scaffold.Tree{"shell-cli/x.sh": {Data: []byte("exit 1\n")}}, "Mine\n", ports.Signature{})
		Expect(err).NotTo(HaveOccurred())
		answerTemplate(ns, digest, factoryv1beta1.TemplateYes)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Draft.Why).To(ContainSubstring("isn't installed yet"))
		}).Should(Succeed())
		notInstalled()
	})

	It("asks as before in a project that turned drafting off (#814)", func() {
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Expect(patch(project, func() { project.Spec.TemplateDrafts = factoryv1beta1.TemplateDraftsOff })).To(Succeed())
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, needsShell())
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
		}, orderWait).Should(Succeed())
		Consistently(func(g Gomega) { g.Expect(planTasks(g, ns)).To(HaveLen(1)) }, "2s").Should(Succeed())
		Expect(getProblem(Default, ns).Status.Draft).To(BeNil())
	})

	It("refuses a value of templateDrafts, and an answer without an idea, to another thing than a digest or that is no answer", func() {
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Expect(patch(project, func() { project.Spec.TemplateDrafts = "Maybe" })).
			To(MatchError(ContainSubstring("spec.templateDrafts")))
		digest := "sha256:" + strings.Repeat("a", 64)
		for want, edit := range map[string]func(*factoryv1beta1.ProblemSpec){
			"templateAnswer and":         func(s *factoryv1beta1.ProblemSpec) { s.Idea = "" },
			"spec.templateAnswer.digest": func(s *factoryv1beta1.ProblemSpec) { s.TemplateAnswer.Digest = "main" },
			"spec.templateAnswer.answer": func(s *factoryv1beta1.ProblemSpec) { s.TemplateAnswer.Answer = "Sure" },
		} {
			problem := newProblem(ns, "wrong")
			problem.Spec.TemplateAnswer = templateYes(digest)
			edit(&problem.Spec)
			Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring(want)))
		}
	})
})
