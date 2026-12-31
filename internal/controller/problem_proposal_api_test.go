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
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// The form of a plan that waits for a person (#962,
// docs/plans/done/plan-with-your-own-ai.md, step 1).
var _ = Describe("A Problem's proposal", func() {
	// report writes the proposal and an account to a Problem written by hand, which
	// no reconciler plans, as the operator.
	report := func(name string, mutate func(*factoryv1beta1.ProblemProposal)) error {
		GinkgoHelper()
		ns := newProjectNamespace()
		problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta(ns, name)}
		mustCreate(problem)
		at := metav1.NewTime(time.Now().Truncate(time.Second))
		proposal := &factoryv1beta1.ProblemProposal{
			Round: 2, Task: name + "-plan-2", Commit: strings.Repeat("a", 40), Agent: "your-ai", Account: "ada-ai",
			Since: &at, Summary: "Merges the cart into the shop.",
			Removes: []factoryv1beta1.ProblemProposalRemoval{{Unit: "cart", Into: "shop", Why: "One screen."}},
			Parts: []factoryv1beta1.ProblemProposalPart{{Name: "shop", Change: factoryv1beta1.ProposalPartChanged,
				Type: "static-site", BuiltOn: "hello-html", Differs: []string{"takes over cart"}}},
			Issues: []factoryv1beta1.ProblemProposalIssue{{N: 1, Unit: "shop", Title: "Show the cart",
				Criteria: []string{"The cart is on the page."}}},
			Effects: []string{"Closes cart#3."}, Choices: []string{"No accounts."},
			Questions: []factoryv1beta1.ProblemNeedsYou{{Kind: "Question", Name: "pays", Question: "Who pays?",
				Recommend: "Nobody pays yet."}},
			Context: []factoryv1beta1.ProblemContextItem{{Kind: "Thing", Name: "cart", Core: "thing"}},
			Waits:   "Building waits: no reviewer has a model.",
			LeftOut: &factoryv1beta1.ProblemProposalLeftOut{Issues: 12},
		}
		mutate(proposal)
		want := proposal.DeepCopy()
		accounts := []factoryv1beta1.UnitOutsideAccount{{Agent: "your-ai", Account: "ada-ai",
			State: factoryv1beta1.OutsideAccessRefused, Reason: model.ReasonAccountInUse}}
		Expect(k8sClient.Get(ctx, key(ns, name), problem)).To(Succeed())
		orig := problem.DeepCopy()
		problem.Status.Proposal, problem.Status.OutsideAccounts = proposal, accounts
		if err := asUser(managerUser).Status().Patch(ctx, problem, client.MergeFrom(orig)); err != nil {
			return err
		}
		Expect(k8sClient.Get(ctx, key(ns, name), problem)).To(Succeed())
		Expect(problem.Status.Proposal).To(Equal(want))
		Expect(problem.Status.OutsideAccounts).To(Equal(accounts))
		return nil
	}

	It("keeps all the operator writes of it", func() {
		Expect(report("shop", func(*factoryv1beta1.ProblemProposal) {})).To(Succeed())
	})

	DescribeTable("refuses one that a person couldn't answer for",
		func(mutate func(*factoryv1beta1.ProblemProposal), message string) {
			Expect(report("shop", mutate)).To(MatchError(ContainSubstring(message)))
		},
		Entry("no commit", func(p *factoryv1beta1.ProblemProposal) { p.Commit = "" }, "status.proposal.commit"),
		Entry("no Task that takes the word", func(p *factoryv1beta1.ProblemProposal) { p.Task = "" }, "status.proposal.task"),
		Entry("a part that is neither new nor changed", func(p *factoryv1beta1.ProblemProposal) {
			p.Parts[0].Change = "Same"
		}, `Unsupported value: "Same"`),
	)
})
