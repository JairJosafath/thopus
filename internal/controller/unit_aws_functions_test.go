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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/argocd"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// clusterIssuer issues the ServiceAccount tokens of the cluster web runs in.
const clusterIssuer = "https://oidc.example.com/id/dev"

// callersTemplate renders infra/operations.ts with the callers let in, one a
// line.
const callersTemplate = "{{ range .Operations.Callers.List }}{{ .ID }} {{ .Tier }} {{ .Issuer }} " +
	"{{ .Namespace }}/{{ .ServiceAccount }}\n{{ end }}// callers\n"

// functionUnit makes orders-api in ns, a function on AWS whose stack makes
// a role for each caller, its Crew, and waits until it is scaffolded.
func functionUnit(ns string) {
	GinkgoHelper()
	framework := newOperationsFramework(ns, true)
	tree := maps.Clone(gitFake.Template(framework.Spec.Template.URL, framework.Spec.Template.Ref))
	tree[model.OperationsFile+".tmpl"] = scaffold.File{Data: []byte(callersTemplate)}
	gitFake.AddTemplate(framework.Spec.Template.URL, framework.Spec.Template.Ref, tree)
	framework.Spec.SignedCalls, framework.Spec.DeploysItself = true, true
	unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
	unit.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: opsFramework}
	unit.Spec.ComputeRef, unit.Spec.DeploymentRef = nil, &factoryv1beta1.LocalRef{Name: model.DeploymentHostRelease}
	mustCreate(framework, &factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, model.DeploymentHostRelease),
		Spec: newCatalogSpec(templatesURL+model.DeploymentHostRelease, "v1.19.0", factoryv1beta1.UnitTypeService)},
		newHandProblem(ns, "webshop-core"), unit, newCrew(ns))
	eventuallyOperationsApplied(ns, metav1.ConditionTrue, factoryv1beta1.ReasonAppliedAtScaffold)
}

// callsAre waits for web's AWSFunctionsConnected to have reason, and returns
// web.
func callsAre(ns, reason string) *factoryv1beta1.Unit {
	GinkgoHelper()
	unit := &factoryv1beta1.Unit{}
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, "web"), unit)).To(Succeed())
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionAWSFunctionsConnected)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Reason).To(Equal(reason), cond.Message)
		want := metav1.ConditionFalse
		if reason == model.AWSFunctionsConnected {
			want = metav1.ConditionTrue
		}
		g.Expect(cond.Status).To(Equal(want))
	}).Should(Succeed())
	return unit
}

// webConfig is the data the Application of web in argoNS patches into its
// ConfigMap of functions, and the hash its pods carry.
func webConfig(g Gomega, ns, argoNS string) (data map[string]string, hash string) {
	name, err := model.ArgoCDApplicationName(ns + "/web")
	g.Expect(err).NotTo(HaveOccurred())
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(argocd.ApplicationGVK)
	g.Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: argoNS, Name: name}, app)).To(Succeed())
	patches, _, err := unstructured.NestedSlice(app.Object, "spec", "source", "kustomize", "patches")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(patches).NotTo(BeEmpty())
	text, _, _ := unstructured.NestedString(patches[0].(map[string]any), "patch")
	object := &unstructured.Unstructured{}
	g.Expect(object.UnmarshalJSON([]byte(text))).To(Succeed())
	g.Expect(object.GetName()).To(Equal("web-aws-functions"))
	data, _, err = unstructured.NestedStringMap(object.Object, "data")
	g.Expect(err).NotTo(HaveOccurred())
	return data, app.GetAnnotations()[argocd.AnnotationConfig]
}

var _ = Describe("A Unit in a cluster that uses a function on AWS (#817)", func() {
	It("is let in by a role of its own and gets the address as configuration, and no key when AWS can't trust its cluster",
		func() {
			ns := newProjectNamespace()
			createFactory(ns)
			functionUnit(ns)
			web := newUnit(ns, "web", "webshop-core", factoryv1beta1.UnitTypeService)
			web.Spec.Uses = []factoryv1beta1.UnitUse{{Unit: "orders-api"}}
			mustCreate(web, newCrewOf(ns, "web"))

			By("scaffolding the login into its repository, and saying it runs in no cluster yet")
			unit := callsAre(ns, model.AWSFunctionsNoClusterTarget)
			Expect(unit.Status.AWSFunctions).To(Equal([]string{"orders-api"}))
			files := gitFake.MainFiles(ns, "web")
			Expect(files).To(HaveKey(model.AWSFunctionsFile))
			Expect(string(files[model.AWSFunctionsFile].Data)).To(ContainSubstring(`AWS_FUNCTION_ORDERS_API_URL: ""`))

			By("shipping it to a cluster whose tokens AWS can't check: no address, no caller, and a condition that says so")
			gitFake.SetImage(ns, "web", "v0.1.0", ports.Image{Outcome: ports.ImagePublished,
				Digest: testDigest, Platforms: []string{"linux/amd64"}})
			gitFake.SetRelease(ns, "web", "v0.1.0", "Notes")
			crewReleaseOf(ns, "web", "v0.1.0", model.RunSucceeded)
			argoNS := readyArgoTarget(ns)
			setDeployOf(ns, "web", factoryv1beta1.UnitDeploy{Target: "dev"})
			unit = callsAre(ns, model.AWSFunctionsTokenIssuerMissing)
			Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionAWSFunctionsConnected).Message).
				To(And(ContainSubstring("DeployTarget dev"), ContainSubstring("No key is used instead")))
			empty := map[string]string{"AWS_FUNCTION_ORDERS_API_URL": "", "AWS_FUNCTION_ORDERS_API_ROLE_ARN": "",
				"AWS_FUNCTION_ORDERS_API_REGION": ""}
			var first string
			Eventually(func(g Gomega) {
				var data map[string]string
				data, first = webConfig(g, ns, argoNS)
				g.Expect(data).To(Equal(empty))
				g.Expect(first).NotTo(BeEmpty())
			}).Should(Succeed())
			Consistently(func(g Gomega) {
				g.Expect(gitFake.PullRequests(ns, "orders-api")).To(BeEmpty())
			}).WithTimeout(time.Second).Should(Succeed())

			By("naming the cluster's token issuer: the function's repository lets web in, by a pull request")
			dt := &factoryv1beta1.DeployTarget{}
			Expect(k8sClient.Get(ctx, key(ns, "dev"), dt)).To(Succeed())
			Expect(patch(dt, func() { dt.Spec.ArgoCD.TokenIssuer = clusterIssuer })).To(Succeed())
			callsAre(ns, model.AWSFunctionsNotDeployed)
			caller := model.Caller{Unit: "web", Tier: string(dt.Spec.Tier), Issuer: clusterIssuer, Namespace: "apps",
				ServiceAccount: "web"}
			update := openedOperations(ns, "1h")
			Expect(update.Callers).To(HaveLen(1))
			Expect(update.Callers[0].ID).To(Equal(caller.ID()))
			gitFake.SetChecks(ns, "orders-api", update.Commit, "success")
			mergedOperations(ns, update)
			Expect(mainFile(ns, model.OperationsFile)).To(Equal(caller.ID() + " " + caller.Tier + " " + clusterIssuer +
				" apps/web\n// callers\n"))
			Expect(getUnit(Default, ns).Status.Callers).To(Equal(update.Callers))

			By("running a release of the function that doesn't let web in yet")
			readyCloudFormationTarget(ns, "aws")
			shipRelease(ns, "v0.1.0", true)
			setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "aws"})
			deployIs(ns, "aws", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
			callsAre(ns, model.AWSFunctionsWaiting)

			By("running one that does: web is shipped again with the address, the role and the region")
			const url, role = "https://a1b2c3.execute-api.eu-west-1.amazonaws.com", "arn:aws:iam::000000000000:role/web"
			deployFake.SetState(targetName(ns, "aws"), ns+"/orders-api", ports.DeployState{Version: "v0.1.0",
				Phase: ports.PhaseDeployed, Health: ports.HealthHealthy, URL: url,
				CallerRoles: model.NewCallerRoles(map[string]string{caller.ID(): role})})
			callsAre(ns, model.AWSFunctionsConnected)
			Eventually(func(g Gomega) {
				data, hash := webConfig(g, ns, argoNS)
				g.Expect(data).To(Equal(map[string]string{"AWS_FUNCTION_ORDERS_API_URL": url,
					"AWS_FUNCTION_ORDERS_API_ROLE_ARN": role, "AWS_FUNCTION_ORDERS_API_REGION": "eu-west-1"}))
				g.Expect(hash).NotTo(Equal(first), "the pods are replaced, so they read it")
			}).Should(Succeed())
			function, _ := deployOf(Default, ns, "aws")
			Expect(function.CallerRoles).To(Equal([]factoryv1beta1.UnitCallerRole{{ID: caller.ID(), RoleARN: role}}))

			By("using it no longer: the function's repository takes the role away")
			Expect(k8sClient.Get(ctx, key(ns, "web"), web)).To(Succeed())
			Expect(patch(web, func() { web.Spec.Uses = nil })).To(Succeed())
			Eventually(func(g Gomega) {
				u := getUnit(g, ns).Status.OperationsUpdate
				g.Expect(u).NotTo(BeNil())
				g.Expect(u.Callers).To(BeEmpty())
				g.Expect(u.PullRequest).NotTo(Equal(update.PullRequest))
			}).Should(Succeed())
		})
})
