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
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authorizationv1 "k8s.io/api/authorization/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// chatUser is thopus-chat's ServiceAccount in config/chat/rbac.yaml.
const chatUser = "system:serviceaccount:thopus-system:thopus-chat"

// uiUser is the UI's ServiceAccount, which writes a person's word on a Task
// only impersonating them (ui/server.mjs, #574).
const uiUser = "system:serviceaccount:thopus-system:thopus-ui"

// The roles a person gets in these specs: editing Chats, so they add
// themselves; writing Tasks, so their word from chat lands; and writing
// Agents, so they register an external one (agent_policy_test.go).
const (
	roleChatPeople = "test-chat-people"
	roleTaskWord   = "test-task-word"
	roleAgentWrite = "test-agent-write"
	// roleProblemWrite may write Problems.
	roleProblemWrite = "test-problem-write"
)

// personRoles is the resource each person role grants its verbs on.
var personRoles = map[string]string{roleChatPeople: "chats", roleTaskWord: "tasks", roleAgentWrite: "agents",
	roleProblemWrite: "problems"}

// personVerbs are the verbs each person role grants.
var personVerbs = []string{"get", "list", "watch", "create", "update", "patch"}

var (
	personRolesOnce sync.Once
	chatCfgOnce     sync.Once
	chatCfg         *rest.Config
)

// asUser is a client of the API server as user and groups, by the admin's
// impersonation: the API server sees that user, and their RBAC decides.
func asUser(user string, groups ...string) client.Client {
	GinkgoHelper()
	c := rest.CopyConfig(cfg)
	c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: groups}
	cl, err := client.New(c, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	return cl
}

// grant binds the person roles named to user, cluster-wide, and returns
// once the API server lets user use them.
func grant(user string, roles ...string) {
	GinkgoHelper()
	personRolesOnce.Do(func() {
		for name, resource := range personRoles {
			mustCreate(&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: name}, Rules: []rbacv1.PolicyRule{{
				APIGroups: []string{factoryv1beta1.GroupVersion.Group}, Resources: []string{resource},
				Verbs: personVerbs}}})
		}
		// Who makes a Chat with a Secret that somebody else stored must be able to
		// read it (config/policy/settings_address_policy.yaml, #939).
		role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: roleChatPeople}}
		Expect(patchAs(k8sClient, role, func() {
			role.Rules = []rbacv1.PolicyRule{
				{APIGroups: []string{factoryv1beta1.GroupVersion.Group}, Resources: []string{"chats"}, Verbs: personVerbs},
				{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
		})).To(Succeed())
	})
	for _, role := range roles {
		name := role + "-" + strings.NewReplacer("@", "-at-", ".", "-").Replace(user)
		binding := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: name},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: user}}}
		Expect(client.IgnoreAlreadyExists(k8sClient.Create(ctx, binding))).To(Succeed())
	}
	// The API server's RBAC authorizer reads ClusterRoles and their bindings
	// from its own cache: a request made the moment the binding is there
	// may be refused. The Chat spec of #251 created its Chat as ada straight
	// after this and got 403 Forbidden on CI, so wait for every verb the
	// roles grant to be allowed.
	Eventually(func(g Gomega) {
		for _, role := range roles {
			for _, verb := range personVerbs {
				review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
					User: user,
					ResourceAttributes: &authorizationv1.ResourceAttributes{
						Group: factoryv1beta1.GroupVersion.Group, Resource: personRoles[role], Verb: verb,
					},
				}}
				g.Expect(k8sClient.Create(ctx, review)).To(Succeed())
				g.Expect(review.Status.Allowed).To(BeTrue(), "%s may %s %s", user, verb, personRoles[role])
			}
		}
	}).Should(Succeed())
}

// revoke takes the person role named from user.
func revoke(user, role string) {
	GinkgoHelper()
	name := role + "-" + strings.NewReplacer("@", "-at-", ".", "-").Replace(user)
	Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name}}))).To(Succeed())
}

// thopusChatConfig is thopus-chat's own rest.Config: a client certificate of
// its ServiceAccount's user, bound to config/chat/rbac.yaml's role, so it
// may impersonate only as that role allows.
func thopusChatConfig() *rest.Config {
	GinkgoHelper()
	chatCfgOnce.Do(func() {
		u, err := testEnv.AddUser(envtest.User{Name: chatUser,
			Groups: []string{"system:serviceaccounts", "system:serviceaccounts:thopus-system"}}, cfg)
		Expect(err).NotTo(HaveOccurred())
		chatCfg = u.Config()
	})
	return chatCfg
}

// chatWord is a merge patch setting one chat annotation and its -by.
func chatWord(task *factoryv1beta1.Task, key, value, by string) func() {
	return func() {
		if task.Annotations == nil {
			task.Annotations = map[string]string{}
		}
		task.Annotations[key], task.Annotations[model.ChatAnnotationBy(key)] = value, by
	}
}

// wordAs writes one chat annotation and its -by on a copy of task, as c's
// user.
func wordAs(c client.Client, task *factoryv1beta1.Task, key, value, by string, opts ...client.PatchOption) error {
	t := task.DeepCopy()
	return patchAs(c, t, chatWord(t, key, value, by), opts...)
}

// patchAs sends obj's change by mutate as a merge patch, as c's user.
func patchAs(c client.Client, obj client.Object, mutate func(), opts ...client.PatchOption) error {
	orig, _ := obj.DeepCopyObject().(client.Object)
	mutate()
	return c.Patch(ctx, obj, client.MergeFrom(orig), opts...)
}

// The admission policies that keep a person's word from chat the person's
// own (config/policy, docs/plans/done/chat-matrix.md).
var _ = Describe("Chat admission policies", func() {
	It("lets each person map only themselves into a Chat's people", func() {
		ns := newProjectNamespace()
		ada, bob := "ada-"+ns+"@example.com", "bob-"+ns+"@example.com"
		grant(ada, roleChatPeople)
		grant(bob, roleChatPeople)
		adaEntry := factoryv1beta1.ChatPerson{MatrixID: "@ada:example.org", User: ada, Groups: []string{"shop"}}

		By("refusing an admin who maps someone else")
		chat := newChat(ns, "chat", "matrix-bot", adaEntry)
		// A dry run, so a refusal that failed stores nothing to clash with
		// the Chat made below (#531); the suite waited for the policy.
		Expect(k8sClient.Create(ctx, chat.DeepCopy(), client.DryRunAll)).To(MatchError(And(
			ContainSubstring("spec.people may name only the writer, admin"),
			ContainSubstring("@ada:example.org as "+ada))))

		By("refusing a group the writer isn't in")
		Expect(asUser(ada).Create(ctx, chat.DeepCopy())).To(MatchError(ContainSubstring(
			"groups the writer is in")))

		By("taking a person who maps themselves, with their groups")
		Expect(asUser(ada, "shop").Create(ctx, chat)).To(Succeed())

		By("taking another person who adds themselves, ada's entry kept as it was")
		bobEntry := factoryv1beta1.ChatPerson{MatrixID: "@bob:example.org", User: bob}
		Expect(patchAs(asUser(bob), chat, func() { chat.Spec.People = append(chat.Spec.People, bobEntry) })).
			To(Succeed())

		By("refusing a person who maps a Matrix account to someone else")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patchAs(asUser(bob), chat, func() {
			chat.Spec.People = append(chat.Spec.People, factoryv1beta1.ChatPerson{MatrixID: "@mallory:example.org", User: ada})
		})).To(MatchError(ContainSubstring("@mallory:example.org as " + ada)))

		By("refusing a person who changes someone else's groups")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patchAs(asUser(bob), chat, func() { chat.Spec.People[0].Groups = []string{"admins"} })).
			To(MatchError(ContainSubstring("@ada:example.org as " + ada)))

		By("taking an admin's change beside the people, who are as they were")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patch(chat, func() { chat.Spec.Space = "The shop" })).To(Succeed())
		Expect(chat.Spec.People).To(Equal([]factoryv1beta1.ChatPerson{adaEntry, bobEntry}))
	})

	It("keeps a Chat's people to the homeserver they were added on", func() {
		ns := newProjectNamespace()
		ada, bob := "ada-"+ns+"@example.com", "bob-"+ns+"@example.com"
		grant(ada, roleChatPeople)
		grant(bob, roleChatPeople)
		adaEntry := factoryv1beta1.ChatPerson{MatrixID: "@ada:example.org", User: ada}
		bobEntry := factoryv1beta1.ChatPerson{MatrixID: "@bob:example.org", User: bob}
		const first, second = "https://first.example.org", "https://second.example.org"
		chat := newChat(ns, "chat", "matrix-bot", adaEntry)
		chat.Spec.Homeserver = first
		Expect(asUser(ada).Create(ctx, chat)).To(Succeed())
		// try sends a change of the Chat as c's user, as a dry run.
		try := func(c client.Client, change func(*factoryv1beta1.Chat)) error {
			GinkgoHelper()
			Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
			tried := chat.DeepCopy()
			return patchAs(c, tried, func() { change(tried) }, client.DryRunAll)
		}
		belongs := MatchError(And(ContainSubstring("spec.people belong to the homeserver they were added on"),
			ContainSubstring("@ada:example.org as "+ada)))

		By("refusing another homeserver, or none, while the people of the first are listed")
		for _, to := range []string{second, ""} {
			Expect(try(k8sClient, func(c *factoryv1beta1.Chat) { c.Spec.Homeserver = to })).To(belongs)
			Expect(try(asUser(bob), func(c *factoryv1beta1.Chat) {
				c.Spec.Homeserver, c.Spec.People = to, append(c.Spec.People, bobEntry)
			})).To(belongs)
		}

		By("refusing it to the person listed too: they add themselves again after")
		Expect(try(asUser(ada), func(c *factoryv1beta1.Chat) { c.Spec.Homeserver = second })).To(belongs)

		By("taking it with everybody off, or with the writer newly added in their place")
		Expect(try(k8sClient, func(c *factoryv1beta1.Chat) { c.Spec.Homeserver, c.Spec.People = second, nil })).
			To(Succeed())
		Expect(try(asUser(bob), func(c *factoryv1beta1.Chat) {
			c.Spec.Homeserver, c.Spec.People = second, []factoryv1beta1.ChatPerson{bobEntry}
		})).To(Succeed())

		By("refusing a homeserver where none was named, and taking the person again on the new one")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patch(chat, func() { chat.Spec.Homeserver, chat.Spec.People = "", nil })).To(Succeed())
		Expect(patchAs(asUser(ada), chat, func() { chat.Spec.People = []factoryv1beta1.ChatPerson{adaEntry} })).
			To(Succeed())
		Expect(try(k8sClient, func(c *factoryv1beta1.Chat) { c.Spec.Homeserver = second })).To(belongs)
	})

	It("lets each person map only themselves into a Slack Chat's people (#158)", func() {
		ns := newProjectNamespace()
		ada, bob := "ada-"+ns+"@example.com", "bob-"+ns+"@example.com"
		grant(ada, roleChatPeople)
		grant(bob, roleChatPeople)
		adaEntry := factoryv1beta1.ChatSlackPerson{SlackID: "U0ADA", User: ada, Groups: []string{"shop"}}
		chat := newSlackChat(ns, "chat")
		chat.Spec.Slack = &factoryv1beta1.ChatSlack{People: []factoryv1beta1.ChatSlackPerson{adaEntry}}

		By("refusing an admin who maps someone else")
		// A dry run, so a refusal that failed stores nothing to clash with
		// the Chat made below (#531); the suite waited for the policy.
		Expect(k8sClient.Create(ctx, chat.DeepCopy(), client.DryRunAll)).To(MatchError(And(
			ContainSubstring("spec.slack.people may name only the writer, admin"),
			ContainSubstring("U0ADA as "+ada))))

		By("refusing a group the writer isn't in")
		Expect(asUser(ada).Create(ctx, chat.DeepCopy())).To(MatchError(ContainSubstring(
			"groups the writer is in")))

		By("taking a person who maps themselves, with their groups")
		Expect(asUser(ada, "shop").Create(ctx, chat)).To(Succeed())

		By("taking another person who adds themselves, ada's entry kept as it was")
		bobEntry := factoryv1beta1.ChatSlackPerson{SlackID: "W0BOB", User: bob}
		Expect(patchAs(asUser(bob), chat, func() { chat.Spec.Slack.People = append(chat.Spec.Slack.People, bobEntry) })).
			To(Succeed())

		By("refusing a person who maps a Slack member to someone else")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patchAs(asUser(bob), chat, func() {
			chat.Spec.Slack.People = append(chat.Spec.Slack.People, factoryv1beta1.ChatSlackPerson{SlackID: "U0MALLORY", User: ada})
		})).To(MatchError(ContainSubstring("U0MALLORY as " + ada)))

		By("refusing a person who changes someone else's groups")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patchAs(asUser(bob), chat, func() { chat.Spec.Slack.People[0].Groups = []string{"admins"} })).
			To(MatchError(ContainSubstring("U0ADA as " + ada)))

		By("taking an admin's change beside the people, who are as they were")
		Expect(k8sClient.Get(ctx, key(ns, "chat"), chat)).To(Succeed())
		Expect(patch(chat, func() { chat.Spec.DigestMinutes = 5 })).To(Succeed())
		Expect(chat.Spec.Slack.People).To(Equal([]factoryv1beta1.ChatSlackPerson{adaEntry, bobEntry}))
	})

	It("lets only a person write a chat annotation, and only in their own name", func() {
		ns := newProjectNamespace()
		ada := "ada-" + ns + "@example.com"
		grant(ada, roleTaskWord)
		task := newSpecTask(ns, "orders-api-4-spec")
		mustCreate(task)
		approve := model.ChatAnnotationApproveSpec

		By("refusing the operator's ServiceAccount")
		operator := asUser(managerUser)
		// Dry runs, so a refusal that failed leaves no word on the Task (#531).
		Expect(wordAs(operator, task, approve, "abc", managerUser, client.DryRunAll)).
			To(MatchError(ContainSubstring(managerUser + " may not write factory.thopus.io/approve-spec")))

		By("refusing thopus-chat's ServiceAccount acting as itself, even were it let write Tasks")
		grant(chatUser, roleTaskWord)
		DeferCleanup(revoke, chatUser, roleTaskWord)
		Expect(wordAs(asUser(chatUser), task, approve, "abc", chatUser, client.DryRunAll)).
			To(MatchError(ContainSubstring(chatUser + " may not write factory.thopus.io/approve-spec")))

		By("refusing the UI's ServiceAccount acting as itself, even were it let write Tasks (#574)")
		grant(uiUser, roleTaskWord)
		DeferCleanup(revoke, uiUser, roleTaskWord)
		for _, word := range []string{approve, model.ChatAnnotationSpecChanges} {
			Expect(wordAs(asUser(uiUser), task, word, "abc", uiUser, client.DryRunAll)).
				To(MatchError(ContainSubstring(uiUser + " may not write " + word)))
		}

		By("taking the UI's write as the person signed in with OIDC, in their own prefixed name (#574)")
		signedIn := "oidc:" + ada
		grant(signedIn, roleTaskWord)
		Expect(wordAs(asUser(signedIn), task, model.ChatAnnotationSpecChanges, "abc name the tokens", signedIn,
			client.DryRunAll)).To(Succeed())

		By("refusing a person who names nobody, or someone else")
		person := asUser(ada)
		bare := task.DeepCopy()
		Expect(patchAs(person, bare, func() { bare.Annotations = map[string]string{approve: "abc"} })).
			To(MatchError(ContainSubstring("needs its -by annotation naming who writes it, " + ada)))
		Expect(k8sClient.Get(ctx, key(ns, task.Name), task)).To(Succeed())
		Expect(patchAs(person, task, chatWord(task, approve, "abc", "bob@example.com"))).
			To(MatchError(ContainSubstring("needs its -by annotation naming who writes it, " + ada)))

		By("taking a person's word in their own name")
		Expect(k8sClient.Get(ctx, key(ns, task.Name), task)).To(Succeed())
		Expect(patchAs(person, task, chatWord(task, approve, "abc", ada))).To(Succeed())
		Expect(task.Annotations).To(HaveKeyWithValue(model.ChatAnnotationBy(approve), ada))

		By("refusing anyone who changes only its -by, or removes it")
		Expect(wordAs(person, task, approve, "abc", "bob@example.com")).
			To(MatchError(ContainSubstring("needs its -by annotation")))
		Expect(patchAs(operator, task.DeepCopy(), func() {})).To(Succeed(), "an empty patch changes nothing")
		Expect(patchAs(operator, task, func() { delete(task.Annotations, approve) })).
			To(MatchError(ContainSubstring("may not write factory.thopus.io/approve-spec")))

		By("taking the operator's writes that leave them as they are")
		Expect(k8sClient.Get(ctx, key(ns, task.Name), task)).To(Succeed())
		Expect(patchAs(operator, task, func() { task.Labels = map[string]string{"factory.thopus.io/x": "y"} })).
			To(Succeed())

		By("refusing a Task made with one")
		made := newSpecTask(ns, "orders-api-5-spec")
		made.Annotations = map[string]string{model.ChatAnnotationAnswer: "x", model.ChatAnnotationBy(model.ChatAnnotationAnswer): "x"}
		err := operator.Create(ctx, made)
		Expect(apierrors.IsForbidden(err) || apierrors.IsInvalid(err)).To(BeTrue(), "%v", err)
		Expect(err).To(MatchError(ContainSubstring("may not write factory.thopus.io/answer")))
	})
})
