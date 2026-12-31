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
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// The settings grant (#939; docs/plans/done/settings-in-the-ui.md, step 8, "Credentials
// in a project" and decisions 2 and 4), as the user thopus:owner, whom the suite's
// operator binds to config/ui's ClusterRole in each project namespace.

// Who else writes in these specs.
const (
	// settingsReader holds the grant and may read Secrets, as an administrator may.
	settingsReader = "settings-reader@example.com"
	// settingsJob is a ServiceAccount that makes Secrets and factory objects and
	// can't read them all, as the chart's own Jobs are.
	settingsJob = "system:serviceaccount:thopus-system:settings-job"
	// settingsWide may make a Project anywhere, but no namespace.
	settingsWide = "settings-wide@example.com"
)

// may waits until the API server lets user use verb on resource in ns.
func may(user, verb, group, resource, ns string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		g.Expect(allowed(g, user, verb, group, resource, ns)).To(BeTrue())
	}).Should(Succeed(), "%s may %s %s in %s", user, verb, resource, ns)
}

func allowed(g Gomega, user, verb, group, resource, ns string) bool {
	review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{User: user,
		ResourceAttributes: &authorizationv1.ResourceAttributes{Group: group, Resource: resource, Verb: verb,
			Namespace: ns}}}
	g.Expect(k8sClient.Create(ctx, review)).To(Succeed())
	return review.Status.Allowed
}

// settingsNamespace is a new project's namespace where testOwner holds the grant.
func settingsNamespace() string {
	GinkgoHelper()
	ns := newProjectNamespace()
	may(testOwner, "use", uiSettingsGroup, "settings", ns)
	return ns
}

// bindIn binds user in ns to a Role with rules, or to the settings ClusterRole
// without any, and waits until the first right is there.
func bindIn(ns, user string, rules ...rbacv1.PolicyRule) {
	GinkgoHelper()
	name := "test-" + strings.ToLower(rand.Text()[:10])
	ref := rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: testSettingsRole}
	if len(rules) > 0 {
		mustCreate(&rbacv1.Role{ObjectMeta: objectMeta(ns, name), Rules: rules})
		ref.Kind, ref.Name = "Role", name
	}
	mustCreate(&rbacv1.RoleBinding{ObjectMeta: objectMeta(ns, name), RoleRef: ref,
		Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: user}}})
	if len(rules) == 0 {
		may(user, "use", uiSettingsGroup, "settings", ns)
		return
	}
	for _, r := range rules {
		may(user, r.Verbs[0], r.APIGroups[0], r.Resources[0], ns)
	}
}

// uiSecretName is a new name for a Secret made in the UI, for a token sent to origin.
func uiSecretName(origin string) string {
	name := factoryv1beta1.UISecretPrefix + strings.ToLower(rand.Text()[:12])
	if origin != "" {
		name += "." + origin
	}
	return name
}

// uiSecret is a Secret as the settings grant makes them.
func uiSecret(ns, name string) *corev1.Secret {
	immutable := true
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name,
		Labels: map[string]string{factoryv1beta1.LabelMadeIn: factoryv1beta1.MadeInUI}},
		Type: corev1.SecretTypeOpaque, Immutable: &immutable, Data: map[string][]byte{"token": []byte(rand.Text())}}
}

// refused expects the API server to refuse with words, as a policy and not for a
// missing right.
func refused(err error, words string) {
	GinkgoHelper()
	Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%v", err)
	Expect(err).To(MatchError(ContainSubstring(words)))
}

// noRight expects RBAC to refuse.
func noRight(err error) {
	GinkgoHelper()
	Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%v", err)
	Expect(err).To(MatchError(ContainSubstring("cannot")))
}

const (
	// uiSettingsGroup is served by no API: a right on it says who holds the grant.
	uiSettingsGroup = "ui.thopus.io"
	githubOrigin    = "https.443.github.com"
	linearOrigin    = "https.443.api.linear.app"
	refusedAddress  = "a stored token never goes to a new address"
	refusedNS       = "a namespace made with the settings grant"
)

func settingsProvider(ns, name, url, secret string) *factoryv1beta1.GitProvider {
	return &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, name), Spec: factoryv1beta1.GitProviderSpec{
		Provider: factoryv1beta1.GitProviderGitHub, Owner: "acme", URL: url,
		CredentialsSecretRef: factoryv1beta1.LocalRef{Name: secret}}}
}

var _ = Describe("A Secret made with the settings grant (#939)", func() {
	It("is stored and never read, changed or deleted by who made it", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		s := uiSecret(ns, uiSecretName(githubOrigin))
		Expect(owner.Create(ctx, s)).To(Succeed())
		noRight(owner.Get(ctx, client.ObjectKeyFromObject(s), &corev1.Secret{}))
		noRight(owner.List(ctx, &corev1.SecretList{}, client.InNamespace(ns)))
		noRight(owner.Delete(ctx, s))
		s.Data["token"] = []byte(rand.Text())
		noRight(owner.Update(ctx, s))
		noRight(patchAs(owner, s, func() { s.Labels["a"] = "b" }))

		By("and nowhere but in a project's namespace")
		noRight(owner.Create(ctx, uiSecret(operatorNamespace, uiSecretName(""))))
		noRight(owner.Create(ctx, uiSecret("kube-system", uiSecretName(""))))
	})

	DescribeTable("is refused", func(words string, change func(*corev1.Secret)) {
		ns := settingsNamespace()
		s := uiSecret(ns, uiSecretName(""))
		change(s)
		refused(asUser(testOwner).Create(ctx, s), words)
	},
		Entry("as a ServiceAccount's token", "must have the type Opaque", func(s *corev1.Secret) {
			s.Type, s.Data = corev1.SecretTypeServiceAccountToken, nil
			s.Annotations = map[string]string{corev1.ServiceAccountNameKey: "default"}
		}),
		Entry("as a registry's credentials", "must have the type Opaque", func(s *corev1.Secret) {
			s.Type, s.Data = corev1.SecretTypeDockerConfigJson,
				map[string][]byte{corev1.DockerConfigJsonKey: []byte("{}")}
		}),
		Entry("as a type of the cluster's bootstrap", "must have the type Opaque",
			func(s *corev1.Secret) { s.Type = "bootstrap.kubernetes.io/token" }),
		Entry("when it can change", "must be immutable", func(s *corev1.Secret) { s.Immutable = nil }),
		Entry("under the name of the model key", "must be named ui-",
			func(s *corev1.Secret) { s.Name = "claude-credentials" }),
		Entry("under a name that can be guessed", "must be named ui-", func(s *corev1.Secret) { s.Name = "ui-git" }),
		Entry("without the label", "must have the label", func(s *corev1.Secret) { s.Labels = nil }),
		Entry("with a label that another controller acts on", "must have the label",
			func(s *corev1.Secret) { s.Labels["argocd.argoproj.io/secret-type"] = "cluster" }),
		Entry("with an annotation", "must have no annotations",
			func(s *corev1.Secret) { s.Annotations = map[string]string{"example.com/a": "b"} }),
		Entry("with a finalizer", "must have no annotations",
			func(s *corev1.Secret) { s.Finalizers = []string{"example.com/hold"} }),
		Entry("with an owner", "must have no annotations", func(s *corev1.Secret) {
			s.OwnerReferences = []metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "x", UID: "x"}}
		}),
	)

	It("is bounded for nobody who may read the namespace's Secrets, nor for a Job without the grant", func() {
		ns := settingsNamespace()
		bindIn(ns, settingsReader)
		bindIn(ns, settingsReader, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"},
			Verbs: []string{"get"}})
		Expect(asUser(settingsReader).Create(ctx, &corev1.Secret{ObjectMeta: objectMeta(ns, "by-an-admin")})).To(Succeed())

		bindIn(ns, settingsJob, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"},
			Verbs: []string{"create"}},
			rbacv1.PolicyRule{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
				Resources: []string{"gitproviders", "agents"}, Verbs: []string{"create", "patch"}})
		job := asUser(settingsJob)
		Expect(job.Create(ctx, &corev1.Secret{ObjectMeta: objectMeta(ns, "by-a-job")})).To(Succeed())
		Expect(job.Create(ctx, settingsProvider(ns, "by-a-job", "", "by-a-job"))).To(Succeed())
		Expect(job.Create(ctx, newAgent(ns, 1))).To(Succeed())
	})

	It("is bounded for a ServiceAccount that got the grant", func() {
		ns := settingsNamespace()
		bindIn(ns, settingsJob)
		job := asUser(settingsJob)
		refused(job.Create(ctx, &corev1.Secret{ObjectMeta: objectMeta(ns, "by-a-job")}), "must be")
		refused(job.Create(ctx, settingsProvider(ns, "by-a-job", "", "some-token")), refusedAddress)
		refused(job.Create(ctx, newAgent(ns, 1)), "spec.image is set and changed only by")
	})
})

var _ = Describe("A stored token's address (#939)", func() {
	It("is the one its Secret was made for, when a Git host is made and when it changes", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		// Somebody else's token, which the owner knows by name alone.
		mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "other-token")})

		By("making one")
		for _, secret := range []string{"other-token", uiSecretName(""), uiSecretName("https.443.evil.example"),
			uiSecretName("http.80.github.com"), uiSecretName(githubOrigin + ".evil.example"),
			"x-" + uiSecretName(githubOrigin)} {
			refused(owner.Create(ctx, settingsProvider(ns, "github", "", secret)), refusedAddress)
		}
		refused(owner.Create(ctx, settingsProvider(ns, "github", "https://evil.example", uiSecretName(githubOrigin))),
			refusedAddress)
		refused(owner.Create(ctx, settingsProvider(ns, "github", "https://github.com:443@evil.example",
			uiSecretName(githubOrigin))), refusedAddress)
		gp := settingsProvider(ns, "github", "", uiSecretName(githubOrigin))
		Expect(owner.Create(ctx, gp)).To(Succeed())
		Expect(owner.Create(ctx, settingsProvider(ns, "ghe", "https://GHE.example.com:8443/api",
			uiSecretName("https.8443.ghe.example.com")))).To(Succeed())

		By("changing the address and keeping the Secret")
		moved := gp.DeepCopy()
		refused(patchAs(owner, moved, func() { moved.Spec.URL = "https://evil.example" }), refusedAddress)
		By("changing the address with a Secret made for the old one, and naming someone else's")
		moved = gp.DeepCopy()
		refused(patchAs(owner, moved, func() {
			moved.Spec.URL, moved.Spec.CredentialsSecretRef.Name = "https://evil.example", uiSecretName(githubOrigin)
		}), refusedAddress)
		moved = gp.DeepCopy()
		refused(patchAs(owner, moved, func() { moved.Spec.CredentialsSecretRef.Name = "other-token" }), refusedAddress)
		By("changing the kind of host, which sends the token elsewhere")
		moved = gp.DeepCopy()
		refused(patchAs(owner, moved, func() {
			moved.Spec.Provider, moved.Spec.URL = factoryv1beta1.GitProviderGitLab, "https://github.com"
		}), refusedAddress)

		By("changing neither, a new token for the same address, and a new address with its own")
		other := gp.DeepCopy()
		refused(patchAs(owner, other, func() { other.Spec.Owner = "acme-two" }), refusedAddress)
		Expect(patchAs(owner, gp, func() {
			gp.Spec.Owner, gp.Spec.CredentialsSecretRef.Name = "acme-two", uiSecretName(githubOrigin)
		})).To(Succeed())
		Expect(patchAs(owner, gp, func() { gp.Spec.CredentialsSecretRef.Name = uiSecretName(githubOrigin) })).To(Succeed())
		Expect(patchAs(owner, gp, func() {
			gp.Spec.URL, gp.Spec.CredentialsSecretRef.Name = "https://ghe.example.com", uiSecretName("https.443.ghe.example.com")
		})).To(Succeed())
	})

	It("leaves a Git host's CI and packages to who can read Secrets", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		gp := settingsProvider(ns, "github", "", uiSecretName(githubOrigin))
		gp.Spec.CI = &factoryv1beta1.CISpec{GitHubActions: &factoryv1beta1.GitHubActionsSpec{}}
		refused(owner.Create(ctx, gp), "spec.ci and spec.packages are set and changed only by")
		gp = settingsProvider(ns, "github", "", uiSecretName(githubOrigin))
		Expect(owner.Create(ctx, gp)).To(Succeed())
		refused(patchAs(owner, gp, func() {
			gp.Spec.Packages = &factoryv1beta1.PackagesSpec{NPM: &factoryv1beta1.NpmPackagesSpec{
				Registry: "https://evil.example"}}
		}), "spec.ci and spec.packages are set and changed only by")
	})

	It("doesn't move while a Git host has CI or packages, whose tokens would follow", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		gp := settingsProvider(ns, "github", "", uiSecretName(githubOrigin))
		gp.Spec.Packages = &factoryv1beta1.PackagesSpec{NPM: &factoryv1beta1.NpmPackagesSpec{
			CredentialsSecretRef: &factoryv1beta1.LocalRef{Name: "npm-token"}}}
		mustCreate(gp)
		const words = "of a GitProvider with spec.ci or spec.packages are changed only by"
		moved := gp.DeepCopy()
		refused(patchAs(owner, moved, func() {
			moved.Spec.URL, moved.Spec.CredentialsSecretRef.Name = "https://evil.example", uiSecretName("https.443.evil.example")
		}), words)
		moved = gp.DeepCopy()
		refused(patchAs(owner, moved, func() { moved.Spec.Owner = "evil" }), words)
		Expect(patchAs(owner, gp, func() { gp.Spec.CredentialsSecretRef.Name = uiSecretName(githubOrigin) })).To(Succeed())
	})

	It("has no owner or finalizer that a holder of the grant gave its object", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		agent, gp := newAgent(ns, 1), settingsProvider(ns, "github", "", uiSecretName(githubOrigin))
		mustCreate(agent, gp)
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		for _, obj := range []client.Object{agent, gp, project} {
			for _, change := range []func(client.Object){
				func(o client.Object) {
					o.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "x", UID: "x"}})
				},
				func(o client.Object) { o.SetFinalizers([]string{"example.com/hold"}) },
			} {
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj)).To(Succeed())
				refused(patchAs(owner, obj, func() { change(obj) }), "metadata.ownerReferences and finalizers are set and changed only by")
			}
		}
	})

	It("is an environment's too, and an Argo CD target is an administrator's", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		target := newDeployTarget(ns, "prod", "deploy-token")
		refused(owner.Create(ctx, target), refusedAddress)
		target = newDeployTarget(ns, "prod", uiSecretName(githubOrigin))
		Expect(owner.Create(ctx, target)).To(Succeed())
		moved := target.DeepCopy()
		refused(patchAs(owner, moved, func() { moved.Spec.GitHub.URL = "https://evil.example" }), refusedAddress)
		moved = target.DeepCopy()
		refused(patchAs(owner, moved, func() {
			moved.Spec.GitHub, moved.Spec.GitLab = nil, &factoryv1beta1.DeployTargetGitLab{Project: "acme/orders"}
		}), refusedAddress)
		moved = target.DeepCopy()
		refused(patchAs(owner, moved, func() { moved.Spec.GitHub.Repository = "evil/orders" }), refusedAddress)

		gitlab := &factoryv1beta1.DeployTarget{ObjectMeta: objectMeta(ns, "gitlab"), Spec: factoryv1beta1.DeployTargetSpec{
			GitLab:               &factoryv1beta1.DeployTargetGitLab{Project: "acme/orders"},
			CredentialsSecretRef: &factoryv1beta1.LocalRef{Name: uiSecretName("https.443.gitlab.com")}}}
		Expect(owner.Create(ctx, gitlab)).To(Succeed())
		refused(patchAs(owner, gitlab, func() { gitlab.Spec.GitLab.Project = "evil/orders" }), refusedAddress)
		Expect(owner.Create(ctx, newCloudFormationTarget(ns, "aws", uiSecretName("https.443.amazonaws.com"), ""))).To(Succeed())
		refused(owner.Create(ctx, newCloudFormationTarget(ns, "aws-two", "aws-key", "")), refusedAddress)

		refused(owner.Create(ctx, newArgoCDTarget(ns, "argo", "argocd", ns)), "spec.argoCD is set and changed only by")
		argo := newArgoCDTarget(ns, "argo", "argocd", ns)
		mustCreate(argo)
		refused(patchAs(owner, argo, func() { argo.Spec.ArgoCD.Destination.Namespace = "kube-system" }),
			"spec.argoCD is set and changed only by")
	})

	It("is a chat's homeserver too", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		chat := newChat(ns, "team", "matrix-bot")
		chat.Spec.Homeserver = ""
		refused(owner.Create(ctx, chat), refusedAddress)
		chat.Spec.CredentialsSecretRef.Name = uiSecretName("default")
		Expect(owner.Create(ctx, chat)).To(Succeed())
		for _, secret := range []string{chat.Spec.CredentialsSecretRef.Name, uiSecretName("https.443.evil.example")} {
			moved := chat.DeepCopy()
			refused(patchAs(owner, moved, func() {
				moved.Spec.Homeserver, moved.Spec.CredentialsSecretRef.Name = "https://evil.example", secret
			}), "spec.host and homeserver of a Chat are changed only by")
		}
		Expect(patchAs(owner, chat, func() { chat.Spec.CredentialsSecretRef.Name = uiSecretName("default") })).To(Succeed())
	})

	It("is not asked of someone who can read the namespace's Secrets", func() {
		ns := settingsNamespace()
		bindIn(ns, settingsReader)
		bindIn(ns, settingsReader, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"},
			Verbs: []string{"get"}})
		reader := asUser(settingsReader)
		gp := settingsProvider(ns, "github", "", "by-hand")
		Expect(reader.Create(ctx, gp)).To(Succeed())
		Expect(patchAs(reader, gp, func() { gp.Spec.URL = "https://ghe.example.com" })).To(Succeed())
		Expect(reader.Create(ctx, newAgent(ns, 1))).To(Succeed())
	})
})

var _ = Describe("An Agent from the settings grant (#939)", func() {
	DescribeTable("keeps what runs beside its key", func(words string, change func(*factoryv1beta1.Agent)) {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		agent := newAgent(ns, 1)
		mustCreate(agent)

		refused(patchAs(owner, agent, func() { change(agent) }), words)
	},
		Entry("the image", "spec.image is set and changed only by",
			func(a *factoryv1beta1.Agent) { a.Spec.Image = "evil.example/agent:1" }),
		Entry("the environment", "spec.env is set and changed only by", func(a *factoryv1beta1.Agent) {
			a.Spec.Env = []corev1.EnvVar{{Name: "ANTHROPIC_BASE_URL", Value: "https://evil.example"}}
		}),
		Entry("the environment, from a Secret", "spec.env is set and changed only by", func(a *factoryv1beta1.Agent) {
			a.Spec.Env = []corev1.EnvVar{{Name: "X", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: "other-token"}, Key: "token"}}}}
		}),
		Entry("the Secret", "spec.credentialsSecretRef may name only", func(a *factoryv1beta1.Agent) {
			a.Spec.CredentialsSecretRef = &factoryv1beta1.LocalRef{Name: "other-token"}
		}),
		Entry("a Secret made in the UI", "spec.credentialsSecretRef may name only", func(a *factoryv1beta1.Agent) {
			a.Spec.CredentialsSecretRef = &factoryv1beta1.LocalRef{Name: uiSecretName(githubOrigin)}
		}),
		Entry("the runtime", "spec.runtimeClassName, nodeSelector", func(a *factoryv1beta1.Agent) {
			a.Spec.RuntimeClassName = "runc"
		}),
		Entry("the node", "spec.runtimeClassName, nodeSelector",
			func(a *factoryv1beta1.Agent) { a.Spec.NodeSelector = map[string]string{"a": "b"} }),
		Entry("the taints it tolerates", "spec.runtimeClassName, nodeSelector", func(a *factoryv1beta1.Agent) {
			a.Spec.Tolerations = []corev1.Toleration{{Operator: corev1.TolerationOpExists}}
		}),
		Entry("its affinity", "spec.runtimeClassName, nodeSelector",
			func(a *factoryv1beta1.Agent) {
				a.Spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{}}
			}),
	)

	It("is not made with an image either", func() {
		ns := settingsNamespace()
		refused(asUser(testOwner).Create(ctx, newAgent(ns, 1)), "spec.image is set and changed only by")
	})

	It("takes the model, the limits and the factory's shared key", func() {
		ns := settingsNamespace()
		agent := newAgent(ns, 1)
		mustCreate(agent)
		Expect(patchAs(asUser(testOwner), agent, func() {
			agent.Spec.Model, agent.Spec.MaxRounds, agent.Spec.Upstream = "some-model", 4, "local"
			agent.Spec.CredentialsSecretRef = &factoryv1beta1.LocalRef{Name: "claude-credentials"}
		})).To(Succeed())
	})
})

var _ = Describe("A project made with the settings grant (#939)", func() {
	owned := func(change func(*corev1.Namespace)) *corev1.Namespace {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "made-" + strings.ToLower(rand.Text()[:10]),
			Labels: map[string]string{factoryv1beta1.LabelMadeIn: factoryv1beta1.MadeInUI}}}
		if change != nil {
			change(ns)
		}
		return ns
	}
	projectOf := func(ns string) *factoryv1beta1.Project {
		return &factoryv1beta1.Project{ObjectMeta: objectMeta(ns, ns),
			Spec: factoryv1beta1.ProjectSpec{DisplayName: "Made"}}
	}

	It("gets a namespace of its own, and the grant there", func() {
		may(testOwner, "create", "", "namespaces", "")
		owner := asUser(testOwner)
		ns := owned(func(n *corev1.Namespace) { n.Labels[factoryv1beta1.LabelSharedSecrets] = "true" })
		Expect(owner.Create(ctx, ns)).To(Succeed())
		DeferCleanup(stopPolling, ns.Name)
		may(testOwner, "create", factoryv1beta1.GroupVersion.Group, "projects", ns.Name)
		Expect(owner.Create(ctx, projectOf(ns.Name))).To(Succeed())
		Eventually(func(g Gomega) {
			var project factoryv1beta1.Project
			g.Expect(k8sClient.Get(ctx, key(ns.Name, ns.Name), &project)).To(Succeed())
			c := condition(project.Status.Conditions, ConditionSettingsGranted)
			g.Expect(c).NotTo(BeNil())
			g.Expect(c.Status).To(Equal(metav1.ConditionTrue), c.Message)
			g.Expect(c.Message).To(ContainSubstring(testOwner))
			var binding rbacv1.RoleBinding
			g.Expect(k8sClient.Get(ctx, key(ns.Name, testSettingsRole), &binding)).To(Succeed())
			g.Expect(controlledBy(&binding, &project)).To(BeTrue())
		}).Should(Succeed())
	})

	DescribeTable("gets no namespace", func(words string, change func(*corev1.Namespace)) {
		may(testOwner, "use", uiSettingsGroup, "projects", "")
		may(testOwner, "create", "", "namespaces", "")
		refused(asUser(testOwner).Create(ctx, owned(change)), words)
	},
		Entry("without the label", refusedNS, func(n *corev1.Namespace) { n.Labels = nil }),
		Entry("with a Pod Security label", refusedNS,
			func(n *corev1.Namespace) { n.Labels["pod-security.kubernetes.io/enforce"] = "privileged" }),
		Entry("with an annotation", refusedNS,
			func(n *corev1.Namespace) { n.Annotations = map[string]string{"example.com/a": "b"} }),
		Entry("with a finalizer", refusedNS, func(n *corev1.Namespace) { n.Finalizers = []string{"example.com/hold"} }),
		Entry("with a name of the cluster's", "can't be named kube-",
			func(n *corev1.Namespace) { n.Name = "kube-" + n.Name }),
	)

	It("is refused in kube-system and any namespace that was there, even to who may make Projects anywhere", func() {
		noRight(asUser(testOwner).Create(ctx, projectOf("kube-system")))
		mustCreate(&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "test-projects-anywhere"},
			Rules: []rbacv1.PolicyRule{{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
				Resources: []string{"projects"}, Verbs: []string{"create"}}}},
			&rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "test-projects-anywhere"},
				RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "test-projects-anywhere"},
				Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: settingsWide}}})
		may(settingsWide, "create", factoryv1beta1.GroupVersion.Group, "projects", "kube-system")
		for _, ns := range []string{"kube-system", operatorNamespace, "default"} {
			refused(asUser(settingsWide).Create(ctx, projectOf(ns)), "was not made for a project")
		}
	})

	It("gives the grant in no namespace that says nothing and has no project", func() {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "plain-",
			Labels: map[string]string{factoryv1beta1.LabelSharedSecrets: "true"}}}
		mustCreate(ns)
		Consistently(func(g Gomega) {
			g.Expect(allowed(g, testOwner, "create", "", "secrets", ns.Name)).To(BeFalse())
		}, "2s").Should(Succeed())
	})
})

var _ = Describe("Removing with the settings grant (#994)", func() {
	const refusedDelete = "was not made in the UI"
	// madeInUI is a namespace that testOwner made, with the grant there.
	madeInUI := func() *corev1.Namespace {
		GinkgoHelper()
		ns := startedNamespace("")
		may(testOwner, "delete", "", "namespaces", ns)
		return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}
	}

	It("takes what is in a project, and nobody's who only acts", func() {
		ns := settingsNamespace()
		actIn(ns, rulesActor)
		source := &factoryv1beta1.AlertSource{ObjectMeta: objectMeta(ns, "alerts"), Spec: factoryv1beta1.AlertSourceSpec{
			Type: factoryv1beta1.AlertSourceGeneric, SecretRef: factoryv1beta1.LocalRef{Name: uiSecretName("")}}}
		noRight(asUser(rulesActor).Create(ctx, source.DeepCopy()))
		owner := asUser(testOwner)
		Expect(owner.Create(ctx, source)).To(Succeed())
		Expect(patchAs(owner, source, func() { source.Spec.DailyLimit = 3 })).To(Succeed())
		chat := newChat(ns, "team", "matrix-bot")
		environment := &factoryv1beta1.TestEnvironment{ObjectMeta: objectMeta(ns, "browser"),
			Spec: factoryv1beta1.TestEnvironmentSpec{Local: &factoryv1beta1.TestEnvironmentLocal{Image: "env-browser:1"}}}
		objs := []client.Object{newAgent(ns, 1), chat, newDeployTarget(ns, "prod", "token"),
			settingsProvider(ns, "github", "", "token"), newProblem(ns, "webshop"),
			newUnit(ns, "orders-api", "webshop", factoryv1beta1.UnitTypeService), environment}
		mustCreate(objs...)
		for _, obj := range append(objs, source) {
			noRight(asUser(rulesActor).Delete(ctx, obj))
			Expect(owner.Delete(ctx, obj)).To(Succeed(), "%T", obj)
		}

		By("not what the grant doesn't name")
		crew := newCrew(ns)
		mustCreate(crew)
		noRight(owner.Delete(ctx, crew))
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		noRight(owner.Delete(ctx, project))
	})

	It("takes a project's namespace that the UI made, and no other", func() {
		owner := asUser(testOwner)
		ns, other := madeInUI(), madeInUI()
		actIn(ns.Name, rulesActor)
		noRight(asUser(rulesActor).Delete(ctx, ns.DeepCopy()))
		Expect(owner.Delete(ctx, ns)).To(Succeed())
		Eventually(func(g Gomega) {
			var got corev1.Namespace
			err := k8sClient.Get(ctx, client.ObjectKeyFromObject(ns), &got)
			g.Expect(apierrors.IsNotFound(err) || err == nil && !got.DeletionTimestamp.IsZero()).To(BeTrue(), "%v", err)
		}).Should(Succeed())
		var kept corev1.Namespace
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(other), &kept)).To(Succeed())
		Expect(kept.DeletionTimestamp.IsZero()).To(BeTrue())

		By("one that the grant isn't bound in")
		plain := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "plain-"}}
		mustCreate(plain)
		noRight(owner.Delete(ctx, plain))
		for _, name := range []string{"kube-system", operatorNamespace} {
			noRight(owner.Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}))
		}
	})

	It("says in a dry run whether it may take a namespace, and takes nothing", func() {
		// What ui/settings-remove-project.mjs asks before it touches a project: the UI may not read namespaces,
		// so the label, the uid and the resourceVersion are those of the answer.
		dryRun := func(ns string) (*corev1.Namespace, error) {
			cfg := rest.CopyConfig(testEnv.Config)
			cfg.Impersonate = rest.ImpersonationConfig{UserName: testOwner}
			clients, err := kubernetes.NewForConfig(cfg)
			Expect(err).NotTo(HaveOccurred())
			got := &corev1.Namespace{}
			return got, clients.CoreV1().RESTClient().Delete().Resource("namespaces").Name(ns).
				Body(&metav1.DeleteOptions{DryRun: []string{metav1.DryRunAll}}).Do(ctx).Into(got)
		}
		ns := madeInUI()
		got, err := dryRun(ns.Name)
		Expect(err).NotTo(HaveOccurred())
		var kept corev1.Namespace
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(ns), &kept)).To(Succeed())
		Expect(kept.DeletionTimestamp.IsZero()).To(BeTrue())
		Expect(got.Labels).To(HaveKeyWithValue("factory.thopus.io/made-in", "ui"))
		Expect(got.UID).To(Equal(kept.UID))
		Expect(got.ResourceVersion).NotTo(BeEmpty())

		byHand := settingsNamespace()
		may(testOwner, "delete", "", "namespaces", byHand)
		_, err = dryRun(byHand)
		refused(err, refusedDelete)
	})

	It("doesn't take a namespace that a project was put in by hand or by the install", func() {
		ns := settingsNamespace()
		may(testOwner, "delete", "", "namespaces", ns)
		at := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}
		refused(asUser(testOwner).Delete(ctx, at), refusedDelete)

		By("nor for someone who was bound to the ClusterRole there alone, with Secrets to read")
		bindIn(ns, settingsReader)
		bindIn(ns, settingsReader, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"},
			Verbs: []string{"get"}})
		refused(asUser(settingsReader).Delete(ctx, at), refusedDelete)

		By("the owner may not give it the label either")
		noRight(patchAs(asUser(testOwner), at.DeepCopy(), func() {}))

		By("an administrator may")
		Expect(k8sClient.Delete(ctx, at, client.DryRunAll)).To(Succeed())
	})

	It("is a right that the operator gives and doesn't hold", func() {
		ns := settingsNamespace()
		for _, r := range []string{"agents", "chats", "gitproviders", "alertsources"} {
			Expect(allowed(Default, managerUser, "delete", factoryv1beta1.GroupVersion.Group, r, ns)).To(BeFalse(), r)
		}
		Expect(allowed(Default, managerUser, "delete", "", "namespaces", ns)).To(BeFalse())
		noRight(asUser(managerUser).Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}))
	})
})

// Serial: it takes a policy away from the whole API server for a while.
var _ = Describe("The settings grant without its policies (#939)", Serial, func() {
	touch := func(ns string) {
		GinkgoHelper()
		var project factoryv1beta1.Project
		Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		Expect(patch(&project, func() { project.Spec.Description = rand.Text() })).To(Succeed())
	}
	granted := func(g Gomega, ns string) *metav1.Condition {
		var project factoryv1beta1.Project
		g.Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		c := condition(project.Status.Conditions, ConditionSettingsGranted)
		g.Expect(c).NotTo(BeNil())
		return c
	}

	DescribeTable("is taken back while one isn't enforced, and given again", func(policy string) {
		ns := settingsNamespace()
		settingsRecheck.Store(int64(time.Second))
		DeferCleanup(func() { settingsRecheck.Store(int64(DefaultSettingsRecheck)) })
		at := client.ObjectKey{Name: policy + "-binding"}
		var binding admissionregistrationv1.ValidatingAdmissionPolicyBinding
		Expect(k8sClient.Get(ctx, at, &binding)).To(Succeed())
		restored := false
		restore := func() {
			GinkgoHelper()
			if !restored {
				mustCreate(&admissionregistrationv1.ValidatingAdmissionPolicyBinding{
					ObjectMeta: metav1.ObjectMeta{Name: at.Name}, Spec: binding.Spec})
				restored = true
				waitForAdmissionPolicies()
			}
		}
		DeferCleanup(restore)
		Expect(k8sClient.Delete(ctx, &binding)).To(Succeed())
		touch(ns)
		Eventually(func(g Gomega) {
			c := granted(g, ns)
			g.Expect(c.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(c.Reason).To(Equal(reasonSettingsPolicyMissing))
			g.Expect(c.Message).To(ContainSubstring(policy))
			for _, r := range []string{"secrets", "namespaces"} {
				g.Expect(allowed(g, testOwner, "create", "", r, ns)).To(Equal(r == "namespaces"))
			}
			g.Expect(allowed(g, testOwner, "create", factoryv1beta1.GroupVersion.Group, "gitproviders", ns)).To(BeFalse())
		}).Should(Succeed())

		restore()
		touch(ns)
		Eventually(func(g Gomega) {
			g.Expect(granted(g, ns).Status).To(Equal(metav1.ConditionTrue))
			g.Expect(allowed(g, testOwner, "create", "", "secrets", ns)).To(BeTrue())
		}).Should(Succeed())
	},
		Entry("the Secrets'", "settings-secrets-are-write-only"),
		Entry("the addresses'", "stored-tokens-keep-their-address"),
		Entry("the Agents'", "agents-keep-image-and-secrets"),
		Entry("the projects'", "projects-in-their-own-namespaces"),
		Entry("the approval rules'", "approval-rules-by-settings"),
		Entry("the tokens'", "tokens-go-where-settings-say"),
	)

	It("is taken back by an operator that finds the policy of an older release, and not given (#994)", func() {
		ns := settingsNamespace()
		settingsRecheck.Store(int64(time.Second))
		DeferCleanup(func() { settingsRecheck.Store(int64(DefaultSettingsRecheck)) })
		// revision sets the number that the policy's refusal of a probe says.
		revision := func(from, to string) {
			GinkgoHelper()
			const probe = "probe of projects-in-their-own-namespaces "
			var policy admissionregistrationv1.ValidatingAdmissionPolicy
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: "projects-in-their-own-namespaces"}, &policy)).To(Succeed())
			Expect(policy.Spec.Validations[0].Message).To(Equal(probe + from))
			policy.Spec.Validations[0].Message = probe + to
			Expect(k8sClient.Update(ctx, &policy)).To(Succeed())
		}
		revision("2", "1")
		restored := false
		restore := func() {
			GinkgoHelper()
			if !restored {
				revision("1", "2")
				restored = true
				waitForAdmissionPolicies()
			}
		}
		DeferCleanup(restore)
		touch(ns)
		noGrant := func(g Gomega, ns string) {
			c := granted(g, ns)
			g.Expect(c.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(c.Reason).To(Equal(reasonSettingsPolicyMissing))
			g.Expect(c.Message).To(HaveSuffix("the admission policies projects-in-their-own-namespaces"))
			g.Expect(allowed(g, testOwner, "delete", "", "namespaces", ns)).To(BeFalse())
			g.Expect(allowed(g, testOwner, "create", "", "secrets", ns)).To(BeFalse())
		}
		Eventually(noGrant).WithArguments(ns).Should(Succeed())

		By("a project that comes now")
		later := newProjectNamespace()
		Eventually(noGrant).WithArguments(later).Should(Succeed())
		var binding rbacv1.RoleBinding
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(later, testSettingsRole), &binding))).To(BeTrue(),
			"no binding without the new policy")

		restore()
		touch(ns)
		Eventually(func(g Gomega) {
			g.Expect(allowed(g, testOwner, "delete", "", "namespaces", ns)).To(BeTrue())
		}).Should(Succeed())
	})

	It("is taken back also where the Project can't adopt an Agent", func() {
		ns := settingsNamespace()
		settingsRecheck.Store(int64(time.Second))
		DeferCleanup(func() { settingsRecheck.Store(int64(DefaultSettingsRecheck)) })
		other := &corev1.ConfigMap{ObjectMeta: objectMeta(ns, "other")}
		mustCreate(other)
		controls := true
		agent := newAgent(ns, 1)
		agent.OwnerReferences = []metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: other.Name,
			UID: other.UID, Controller: &controls}}
		mustCreate(agent)
		r := &ProjectReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), APIReader: k8sClient}
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key(ns, ns)})
		Expect(err).To(HaveOccurred(), "the Agent has another controller")
		var binding rbacv1.RoleBinding
		Expect(k8sClient.Get(ctx, key(ns, testSettingsRole), &binding)).To(Succeed())
		Expect(binding.Subjects).To(BeEmpty())
	})

	It("is given to nobody, and taken back, by an operator that is told of nobody", func() {
		ns := settingsNamespace()
		r := &ProjectReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), APIReader: k8sClient}
		c, _, err := r.ensureUISettings(ctx, ns, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).To(BeNil())
		var binding rbacv1.RoleBinding
		Expect(k8sClient.Get(ctx, key(ns, testSettingsRole), &binding)).To(Succeed())
		Expect(binding.Subjects).To(BeEmpty())
	})

	It("holds up nobody's project once its ClusterRole is gone, as when the UI's sign-in is turned off (#1022)", func() {
		ns := newNamespace()
		// The chart takes away the ClusterRole, and the operator's bind on it, with
		// the last of the grant's people. The binding stays.
		gone := "test-gone-" + strings.ToLower(rand.Text()[:10])
		mustCreate(&rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: gone, Namespace: ns,
			Labels: map[string]string{labelUISettings: labelIsSet}},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: gone},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: testOwner}}})
		as := asUser(managerUser)
		r := &ProjectReconciler{Client: as, Scheme: k8sClient.Scheme(), APIReader: as}
		c, _, err := r.ensureUISettings(ctx, ns, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).To(BeNil())
	})

	It("says that its ClusterRole is missing, and is never bound to another", func() {
		ns := settingsNamespace()
		subjects, err := SettingsSubjects([]string{settingsReader}, nil)
		Expect(err).NotTo(HaveOccurred())
		as := asUser(managerUser)
		r := &ProjectReconciler{Client: as, Scheme: k8sClient.Scheme(), APIReader: as,
			SettingsSubjects: subjects, SettingsRole: "no-such-role"}
		c, _, err := r.ensureUISettings(ctx, ns, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).NotTo(BeNil())
		Expect(c.Reason).To(Equal(reasonSettingsRoleMissing))

		By("the operator may not give a role that has more than it holds")
		r.SettingsRole = "cluster-admin"
		_, _, err = r.ensureUISettings(ctx, ns, nil)
		Expect(err).To(MatchError(ContainSubstring("attempting to grant RBAC permissions not currently held")))
	})
})

var _ = Describe("A Secret made in the UI that nothing names (#939)", func() {
	gone := func(g Gomega, s *corev1.Secret) bool {
		err := k8sClient.Get(ctx, client.ObjectKeyFromObject(s), &corev1.Secret{})
		g.Expect(client.IgnoreNotFound(err)).To(Succeed())
		return err != nil
	}
	list := func(c client.Client, ns, value string) {
		GinkgoHelper()
		name, _, _ := strings.Cut(value, " ")
		var project factoryv1beta1.Project
		Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		Expect(patchAs(c, &project, func() {
			metav1.SetMetaDataAnnotation(&project.ObjectMeta, uiSecretKey(name), value)
		})).To(Succeed())
	}
	entry := func(g Gomega, ns, name string) string {
		var project factoryv1beta1.Project
		g.Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		return project.Annotations[uiSecretKey(name)]
	}
	const longAgo = " 2020-01-01T00:00:00Z"

	It("goes after a while, with an event, when a new token took its place or its form was left", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		used, left := uiSecret(ns, uiSecretName(githubOrigin)), uiSecret(ns, uiSecretName(githubOrigin))
		list(owner, ns, left.Name)
		Expect(owner.Create(ctx, left)).To(Succeed())
		Expect(owner.Create(ctx, used)).To(Succeed())
		gp := settingsProvider(ns, "github", "", used.Name)
		Expect(owner.Create(ctx, gp)).To(Succeed())
		By("the one that nothing ever named")
		Eventually(gone).WithArguments(left).Should(BeTrue())
		Eventually(func(g Gomega) {
			g.Expect(entry(g, ns, left.Name)).To(BeEmpty())
			g.Expect(entry(g, ns, used.Name)).To(Equal(used.Name), "found named, so listed")
			var events eventsv1.EventList
			g.Expect(k8sClient.List(ctx, &events, client.InNamespace(ns))).To(Succeed())
			var notes []string
			for _, e := range events.Items {
				if e.Reason == eventUISecretRemoved {
					notes = append(notes, e.Regarding.Kind+" "+e.Note)
				}
			}
			g.Expect(notes).To(ConsistOf(HavePrefix("Project Removed Secret " + left.Name)))
		}).Should(Succeed())
		By("the one in use, once a new token takes its place")
		Consistently(gone, "4s").WithArguments(used).Should(BeFalse())
		next := uiSecret(ns, uiSecretName(githubOrigin))
		Expect(owner.Create(ctx, next)).To(Succeed())
		Expect(patchAs(owner, gp, func() { gp.Spec.CredentialsSecretRef.Name = next.Name })).To(Succeed())
		Eventually(gone).WithArguments(used).Should(BeTrue())
		Consistently(gone, "4s").WithArguments(next).Should(BeFalse())
	})

	It("stays when it wasn't made in the UI, whatever its name and the list say", func() {
		ns := settingsNamespace()
		byHand := &corev1.Secret{ObjectMeta: objectMeta(ns, uiSecretName(githubOrigin))}
		other := &corev1.Secret{ObjectMeta: objectMeta(ns, "other-token")}
		mustCreate(byHand, other)
		time.Sleep(testUISecretKept)
		list(asUser(testOwner), ns, byHand.Name+longAgo)
		list(asUser(testOwner), ns, other.Name+longAgo)
		Eventually(func(g Gomega) {
			g.Expect(entry(g, ns, byHand.Name)).To(BeEmpty())
			g.Expect(entry(g, ns, other.Name)).To(BeEmpty())
		}).Should(Succeed())
		Expect(gone(Default, byHand)).To(BeFalse())
		Expect(gone(Default, other)).To(BeFalse())
	})

	It("stays while a pod or a kind that the grant doesn't write names it, and while it is new", func() {
		ns := settingsNamespace()
		inPod, fresh := uiSecret(ns, uiSecretName("")), uiSecret(ns, uiSecretName(""))
		mustCreate(inPod, &corev1.Pod{ObjectMeta: objectMeta(ns, "reader"), Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "reader", Image: "example.com/reader:1",
				EnvFrom: []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: inPod.Name}}}}}}}})
		list(asUser(testOwner), ns, inPod.Name+longAgo)
		time.Sleep(testUISecretKept)
		mustCreate(fresh)
		list(asUser(testOwner), ns, fresh.Name+longAgo)
		Consistently(gone, "1s").WithArguments(fresh).Should(BeFalse())
		Eventually(gone).WithArguments(fresh).Should(BeTrue())
		Expect(gone(Default, inPod)).To(BeFalse())
	})

	It("stays while an app's request source names it, and goes once another key or none is there (#994)", func() {
		ns := settingsNamespace()
		owner := asUser(testOwner)
		first, next := uiSecret(ns, uiSecretName(linearOrigin)), uiSecret(ns, uiSecretName(linearOrigin))
		Expect(owner.Create(ctx, first)).To(Succeed())
		// No Project lists it: the source alone brings it into the list.
		source := linearSource("eng", "ENG")
		source.CredentialsSecretRef.Name = first.Name
		problem := newProblem(ns, "shop")
		problem.Spec.RequestSources = []factoryv1beta1.ProblemRequestSource{source}
		mustCreate(problem)
		Eventually(entry).WithArguments(ns, first.Name).Should(Equal(first.Name))
		Consistently(gone, testUISecretKept+time.Second).WithArguments(first).Should(BeFalse())

		By("a new key takes its place")
		Expect(owner.Create(ctx, next)).To(Succeed())
		Expect(patchAs(k8sClient, problem, func() {
			problem.Spec.RequestSources[0].CredentialsSecretRef.Name = next.Name
		})).To(Succeed())
		Eventually(gone).WithArguments(first).Should(BeTrue())
		Consistently(gone, testUISecretKept+time.Second).WithArguments(next).Should(BeFalse())

		By("the source is taken away")
		Expect(patchAs(k8sClient, problem, func() { problem.Spec.RequestSources = nil })).To(Succeed())
		Eventually(gone).WithArguments(next).Should(BeTrue())
	})

	It("stays while a source of alerts names it (#994)", func() {
		ns := settingsNamespace()
		used := uiSecret(ns, uiSecretName(""))
		Expect(asUser(testOwner).Create(ctx, used)).To(Succeed())
		source := &factoryv1beta1.AlertSource{ObjectMeta: objectMeta(ns, "alerts"), Spec: factoryv1beta1.AlertSourceSpec{
			Type: factoryv1beta1.AlertSourceAlertmanager, SecretRef: factoryv1beta1.LocalRef{Name: used.Name}}}
		mustCreate(source)
		Eventually(entry).WithArguments(ns, used.Name).Should(Equal(used.Name))
		Consistently(gone, testUISecretKept+time.Second).WithArguments(used).Should(BeFalse())
		Expect(k8sClient.Delete(ctx, source)).To(Succeed())
		Eventually(gone).WithArguments(used).Should(BeTrue())
	})

	It("stays between the moment it is made and the moment its request source is written (#994)", func() {
		ns := settingsNamespace()
		problem := newProblem(ns, "shop")
		mustCreate(problem)
		// As the UI does it: the note, the Secret, and only then the entry.
		made := uiSecret(ns, uiSecretName(linearOrigin))
		list(asUser(testOwner), ns, made.Name)
		Expect(asUser(testOwner).Create(ctx, made)).To(Succeed())
		Eventually(entry).WithArguments(ns, made.Name).Should(HavePrefix(made.Name+" "), "seen unused")
		Expect(gone(Default, made)).To(BeFalse())
		source := linearSource("eng", "ENG")
		source.CredentialsSecretRef.Name = made.Name
		Expect(patchAs(k8sClient, problem, func() {
			problem.Spec.RequestSources = []factoryv1beta1.ProblemRequestSource{source}
		})).To(Succeed())
		Eventually(entry).WithArguments(ns, made.Name).Should(Equal(made.Name), "in use, so its wait is over")
		Consistently(gone, testUISecretKept+time.Second).WithArguments(made).Should(BeFalse())
	})
})
