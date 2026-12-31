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
	"os"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/contextcli"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// laptop is the machine of a person whose AI plans: the code behind thopus
// connect and thopus mcp, on the suite's Git host. git is played: a clone is the
// branch's files in a folder, and a push what plan/ holds there.
type laptop struct {
	dir   string
	store outside.Store
	env   outside.Env
}

// laptopHosts are the Git host as each credential sees it.
type laptopHosts struct{}

func (laptopHosts) GitHost(cfg ports.Config) (ports.GitHost, error)    { return gitFake.For(cfg), nil }
func (laptopHosts) Account(cfg ports.Config) (ports.OwnAccount, error) { return gitFake.For(cfg), nil }
func (laptopHosts) CodeExchange(cfg ports.Config) (ports.CodeExchange, error) {
	return gitFake.For(cfg), nil
}

func newLaptop() *laptop {
	l := &laptop{dir: GinkgoT().TempDir(), store: outside.Store{Dir: filepath.Join(GinkgoT().TempDir(), "thopus")}}
	l.env = outside.Env{Hosts: laptopHosts{}, Now: time.Now, Clone: l.clone}
	return l
}

func (l *laptop) clone(ctx context.Context, w outside.Work) error {
	host := gitFake.For(ports.Config{Owner: w.Repo.Owner, Credentials: ports.Credentials{Token: w.Connection.Token}})
	files, _, err := host.ReadFiles(ctx, w.Repo, w.Branch, []string{"/"})
	if err != nil {
		return err
	}
	files[".git/HEAD"] = scaffold.File{Data: []byte("ref: refs/heads/" + w.Branch + "\n")}
	return l.write(w.Dir, files)
}

func (l *laptop) write(dir string, files scaffold.Tree) error {
	for name, f := range files {
		at := filepath.Join(l.dir, dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(at, f.Data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// connected are the connections the machine keeps, read from its file.
func (l *laptop) connected() outside.Connections {
	GinkgoHelper()
	all, err := l.store.Load()
	Expect(err).NotTo(HaveOccurred())
	return outside.Connections(all)
}

// The whole loop of docs/plans/done/plan-with-your-own-ai.md (#962): no model, no
// cluster and no Sandbox. The specs of its pieces have what goes wrong on the way
// (agent_connect_test.go, problem_outside_test.go, problem_proposal_test.go).
var _ = Describe("An app planned by a person's own AI, from the connection to its context (#962)", func() {
	It("goes from a fresh install without a model key to the parts, the first issue and the context", func() {
		// thopus:owner is the account a fresh install signs its person in to.
		ns, me := settingsNamespace(), asUser(testOwner)
		actIn(ns, testOwner)
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "model-key")}) // as the install leaves it: without a key
		for _, name := range []string{"planner", "implementer", "reviewer"} {
			agent := &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, name)}
			Expect(patch(agent, func() {
				agent.Spec.CredentialsSecretRef = &factoryv1beta1.LocalRef{Name: "model-key"}
			})).To(Succeed())
		}

		By("the person connecting their AI on the page, and with thopus connect on their machine")
		secret, code := newConnectCode(me, ns)
		ai := externalAgentNamed(ns, ns+"-my-ai-"+strings.ToLower(rand.Text()[:5]), factoryv1beta1.ExternalPlanner)
		ai.Spec.External.Account, ai.Spec.External.DelegateOf = ai.Name, testOwner
		ai.Spec.External.CodeSecretRef = &factoryv1beta1.LocalRef{Name: secret}
		Expect(me.Create(ctx, ai)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, ai))).To(Succeed()) })
		expectConnection(ai, factoryv1beta1.ReasonWaitingForCode)
		var host factoryv1beta1.GitProvider
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "forge"), &host)).To(Succeed())
			g.Expect(host.Status.OperatorLogin).NotTo(BeEmpty(), "the page's line names the operator's login")
		}).Should(Succeed())
		machine := newLaptop()
		connection, err := outside.NewConnection("http://localhost:3000", ai.Name, host.Status.OperatorLogin, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(outside.Connect(ctx, machine.env.Hosts, machine.store, connection, code, connection.HasCodes())).To(Succeed())
		expectConnection(ai, factoryv1beta1.ReasonAgentConnected)

		By("the person entering an idea that it plans")
		idea := newProblem(ns, "cel-lens")
		idea.Spec.Agents.Planner.Name = ai.Name
		Expect(me.Create(ctx, idea)).To(Succeed())

		By("their AI taking the plan, as thopus_next and thopus_claim do")
		var offer outside.Offer
		Eventually(func(g Gomega) {
			found, err := outside.Next(ctx, machine.env, machine.connected(), 0)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(found.Offers).To(HaveLen(1))
			offer = found.Offers[0]
		}, orderWait).Should(Succeed())
		Expect(offer).To(And(HaveField("Role", model.RolePlanner), HaveField("Repository", ns+"/"+problemRepo),
			HaveField("WorkOrder", ContainSubstring("PLANNER.md"))))
		const session = "laptop-1"
		claim, err := outside.Claim(ctx, machine.env, machine.connected(), offer.Task, session)
		Expect(err).NotTo(HaveOccurred())
		Expect(claim).To(And(HaveField("Held", true), HaveField("Branch", "plan/1"), HaveField("Clone", "work/"+offer.Task)), claim.Says)

		By("their AI reading the idea, writing a plan in the clone, and asking and checking it there")
		clone, err := outside.OpenWork(machine.dir, offer.Task)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(clone.Close)
		Expect(clone.ReadFile(model.ProblemFile)).To(ContainSubstring(idea.Spec.Idea))
		Expect(clone.ReadFile("PLANNER.md")).NotTo(BeEmpty())
		plan := typedPlan()
		Expect(machine.write(claim.Clone, plan)).To(Succeed())
		checked, err := outside.CheckPlan(clone)
		Expect(err).NotTo(HaveOccurred())
		Expect(checked.Wrong).To(BeEmpty())
		var said strings.Builder
		Expect(contextcli.CLI{Program: "thopus", Root: clone}.Main([]string{"tasks"}, &said, &said)).To(BeZero(), said.String())

		By("their AI pushing it, and handing it in as thopus_done does")
		sha := gitFake.PushPlan(ns, problemRepo, 1, plan)
		done, err := outside.Done(ctx, machine.env, machine.connected(), offer.Task, session, sha, "A linter, in one part.")
		Expect(err).NotTo(HaveOccurred())
		Expect(done.Step).To(Equal("Done"), done.Says)

		By("the page showing all it would make, and nothing made yet")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, offer.Task).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			g.Expect(getProblem(g, ns).Status.Proposal).To(HaveValue(And(HaveField("Commit", sha), HaveField("Agent", ai.Name),
				HaveField("Parts", ConsistOf(HaveField("Name", "linter"))), HaveField("Issues", HaveLen(1)),
				HaveField("Context", ContainElement(HaveField("Name", "rule-file"))),
				HaveField("Waits", ContainSubstring("model-key")))))
		}, orderWait).Should(Succeed())
		var units factoryv1beta1.UnitList
		Expect(k8sClient.List(ctx, &units, client.InNamespace(ns))).To(Succeed())
		Expect(units.Items).To(BeEmpty())
		Expect(getProblem(Default, ns).Status.Context).To(BeEmpty())

		By("the person approving that commit")
		Eventually(func() error {
			return wordAs(me, getTask(Default, ns, offer.Task), model.ChatAnnotationApproveSpec, sha, testOwner)
		}).Should(Succeed())

		By("the part, its first issue and the context being there, which the explorer draws")
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.History).To(ContainElement(HaveField("Outcome", model.ReasonApplied)))
			g.Expect(status.Parts).To(ContainElement(HaveField("Name", "linter")))
			g.Expect(status.Context).To(ContainElements(And(HaveField("Name", "rule-file"), HaveField("Core", "thing")),
				And(HaveField("Name", "lint"), HaveField("Core", "action")), HaveField("Name", "clean-rules")))
			g.Expect(status.Proposal).To(BeNil())
		}, orderWait).Should(Succeed())
		Expect(getTask(Default, ns, offer.Task).Status.Approval).To(HaveValue(And(HaveField("Commit", sha),
			HaveField("ApprovedBy", testOwner))))
		Expect(gitFake.OpenIssues(ns, "linter")).To(HaveLen(1))
		Expect(gitFake.MainFiles(ns, problemRepo)).To(HaveKeyWithValue("context/rule-file.md", plan["plan/context/rule-file.md"]))

		By("the AI having nothing left to do or to write to, and no agent having run inside")
		Eventually(func(g Gomega) {
			found, err := outside.Next(ctx, machine.env, machine.connected(), 0)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(found.Offers).To(BeEmpty())
			g.Expect(gitFake.Granted(ns, problemRepo, ai.Name)).To(BeFalse())
		}, orderWait).Should(Succeed())
		sandboxes := &unstructured.UnstructuredList{}
		sandboxes.SetGroupVersionKind(SandboxGVK.GroupVersion().WithKind("SandboxList"))
		Expect(k8sClient.List(ctx, sandboxes, client.InNamespace(ns))).To(Succeed())
		Expect(sandboxes.Items).To(BeEmpty())
	})
})
