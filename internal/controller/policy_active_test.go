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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// policyProbeNamespace holds the objects waitForAdmissionPolicies sends,
// none of which is ever stored.
const policyProbeNamespace = "policy-probe"

// policyProbe is an object one admission policy of config/policy refuses
// when an admin creates it, and the words of that refusal. A policy that takes
// an admin's is probed as another writer, by.
type policyProbe struct {
	policy  string
	obj     client.Object
	refusal string
	by      client.Client
}

// policyProbes is one probe per policy the suite installs.
func policyProbes() []policyProbe {
	GinkgoHelper()
	ns := policyProbeNamespace
	task := newSpecTask(ns, "probe")
	task.Annotations = map[string]string{model.ChatAnnotationAnswer: "x",
		model.ChatAnnotationBy(model.ChatAnnotationAnswer): "x"}
	answered := newProblem(ns, "probe")
	answered.Spec.TemplateAnswer = templateYes("sha256:" + strings.Repeat("0", 64))
	bounds := settingsProbes(ns)
	probes := make([]policyProbe, 0, 5+len(bounds))
	probes = append(probes, []policyProbe{
		{"project-name-equals-namespace",
			&factoryv1beta1.Project{ObjectMeta: objectMeta(ns, "not-the-namespace")},
			"a Project must be named after its namespace", nil},
		{"task-chat-annotations", task, "factory.thopus.io/answer needs its -by annotation naming who writes it", nil},
		{"chat-people-are-themselves",
			newChat(ns, "probe", "matrix-bot", factoryv1beta1.ChatPerson{MatrixID: "@probe:example.org", User: "probe@example.com"}),
			"spec.people may name only the writer", nil},
		{"external-agents-by-a-person",
			externalAgentBy(ns, "probe", "probe@example.com"), refusedDelegate, nil},
		{"template-answers-by-a-person", answered, refusedAnswer, problemWriter(agentGitOps)},
	}...)
	// The operator's own probes of the policies that bound the settings grant.
	for _, p := range bounds {
		probes = append(probes, policyProbe{p.policy, p.object, p.refusal, nil})
	}
	return probes
}

// waitForAdmissionPolicies returns once every policy of config/policy
// refuses its probe. A ValidatingAdmissionPolicy takes a moment to become
// active after it is created, and a spec that waited by creating left what
// slipped through behind: the Chat spec of #531 then made its Chat again
// and got AlreadyExists. Each probe here is a server-side dry run, which
// runs admission but stores nothing, so the wait creates nothing.
func waitForAdmissionPolicies() {
	GinkgoHelper()
	Expect(client.IgnoreAlreadyExists(k8sClient.Create(ctx,
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: policyProbeNamespace}}))).To(Succeed())
	for _, probe := range policyProbes() {
		if probe.by == nil {
			probe.by = k8sClient
		}
		Eventually(func() error {
			return probe.by.Create(ctx, probe.obj.DeepCopyObject().(client.Object), client.DryRunAll)
		}).Should(MatchError(ContainSubstring(probe.refusal)), "policy %s never became active", probe.policy)
	}
}

var _ = Describe("Waiting for the admission policies", func() {
	It("creates nothing, so a spec may make the probed names after (#531)", func() {
		waitForAdmissionPolicies()
		for _, list := range []client.ObjectList{&factoryv1beta1.ProjectList{}, &factoryv1beta1.TaskList{},
			&factoryv1beta1.ChatList{}, &factoryv1beta1.AgentList{}, &factoryv1beta1.ProblemList{}} {
			Expect(k8sClient.List(ctx, list, client.InNamespace(policyProbeNamespace))).To(Succeed())
			items, err := meta.ExtractList(list)
			Expect(err).NotTo(HaveOccurred())
			Expect(items).To(BeEmpty(), "%T", list)
		}
	})
})
