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
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8stypes "k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// The starter of a project (#944), as the operator does it under the rights the chart
// gives for it: TestStarterRights in test/chart holds the chart to those here.
const (
	testStarterRole    = "thopus-starter"
	testStarterAccount = "thopus-starter"
)

var testStarter = k8stypes.NamespacedName{Namespace: operatorNamespace, Name: "thopus-starter"}

// starterCron is a CronJob as the chart has it: the project comes to its container by
// the pod's annotations.
func starterCron() *batchv1.CronJob {
	fromAnnotation := func(name string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{
			FieldPath: "metadata.annotations['" + name + "']"}}
	}
	suspend, retries := true, int32(1)
	return &batchv1.CronJob{ObjectMeta: objectMeta(testStarter.Namespace, testStarter.Name),
		Spec: batchv1.CronJobSpec{Suspend: &suspend, Schedule: "0 0 1 1 *", JobTemplate: batchv1.JobTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app.kubernetes.io/name": "starter"}},
			Spec: batchv1.JobSpec{BackoffLimit: &retries, Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{"factory.thopus.io/release-revision": "1"}},
				Spec: corev1.PodSpec{ServiceAccountName: testStarterAccount, RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{{Name: "starter", Image: "thopus/seed:test",
						Command: []string{"/usr/local/bin/starter.sh", "/catalog/objects.yaml"},
						Env: []corev1.EnvVar{
							{Name: "PROJECT", ValueFrom: fromAnnotation(factoryv1beta1.AnnotationStarterProject)},
							{Name: "PROJECT_UID", ValueFrom: fromAnnotation(factoryv1beta1.AnnotationStarterProjectUID)},
						}}}}}}}}}
}

// installStarter makes what the chart renders for the starter: its CronJob, the
// ClusterRole its Job gets in a project, and the operator's rights.
func installStarter() {
	GinkgoHelper()
	ns, account, _ := strings.Cut(strings.TrimPrefix(managerUser, "system:serviceaccount:"), ":")
	operator := []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: ns, Name: account}}
	name := testStarterRole + "-operator"
	for _, obj := range []client.Object{
		starterCron(),
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: testStarterRole}, Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{factoryv1beta1.GroupVersion.Group}, Resources: []string{"projects"}, Verbs: []string{"get"}},
			{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"create"}}}},
		&rbacv1.Role{ObjectMeta: objectMeta(testStarter.Namespace, name), Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{"batch"}, Resources: []string{"cronjobs"}, ResourceNames: []string{testStarter.Name},
				Verbs: []string{"get"}},
			{APIGroups: []string{"batch"}, Resources: []string{"jobs"}, Verbs: []string{"get", "create"}}}},
		&rbacv1.RoleBinding{ObjectMeta: objectMeta(testStarter.Namespace, name), Subjects: operator,
			RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name}},
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: name}, Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"clusterroles"},
				ResourceNames: []string{testStarterRole}, Verbs: []string{"bind"}}}},
		&rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: name}, Subjects: operator,
			RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: name}},
	} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
	}
}

// startedNamespace makes a namespace as the settings grant does, without a Project.
func startedNamespace(name string) string {
	GinkgoHelper()
	if name == "" {
		name = "new-" + strings.ToLower(rand.Text()[:10])
	}
	mustCreate(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{
		factoryv1beta1.LabelMadeIn: factoryv1beta1.MadeInUI, factoryv1beta1.LabelSharedSecrets: "true"}}})
	DeferCleanup(func() { deleteProject(name) })
	return name
}

func newStartedProject(ns string) *factoryv1beta1.Project {
	return &factoryv1beta1.Project{ObjectMeta: objectMeta(ns, ns),
		Spec: factoryv1beta1.ProjectSpec{DisplayName: "Made", Starter: factoryv1beta1.ProjectStarterDefault}}
}

// startedProject is a new project with a starter, by whoever holds the settings grant.
func startedProject() string {
	GinkgoHelper()
	ns := startedNamespace("")
	makeStarted(ns)
	return ns
}

func makeStarted(ns string) {
	GinkgoHelper()
	may(testOwner, "create", factoryv1beta1.GroupVersion.Group, "projects", ns)
	Expect(asUser(testOwner).Create(ctx, newStartedProject(ns))).To(Succeed())
}

func deleteProject(ns string) {
	GinkgoHelper()
	p := &factoryv1beta1.Project{ObjectMeta: objectMeta(ns, ns)}
	Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, p))).To(Succeed())
	Eventually(func() bool {
		return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, ns), &factoryv1beta1.Project{}))
	}).Should(BeTrue())
}

// starterJobs are the Jobs made for project ns, in no order.
func starterJobs(g Gomega, ns string) []batchv1.Job {
	var list batchv1.JobList
	g.Expect(k8sClient.List(ctx, &list, client.InNamespace(testStarter.Namespace))).To(Succeed())
	return slices.DeleteFunc(list.Items, func(j batchv1.Job) bool {
		return j.Spec.Template.Annotations[factoryv1beta1.AnnotationStarterProject] != ns
	})
}

// oneStarterJob waits for the project's n-th Job, which the others are over before.
func oneStarterJob(ns string, n int) batchv1.Job {
	GinkgoHelper()
	var open []batchv1.Job
	Eventually(func(g Gomega) {
		all := starterJobs(g, ns)
		g.Expect(all).To(HaveLen(n))
		open = slices.DeleteFunc(all, func(j batchv1.Job) bool { ended, _ := starterEnded(&j); return ended })
		g.Expect(open).To(HaveLen(1))
	}).Should(Succeed())
	return open[0]
}

func startedCondition(g Gomega, ns string) *metav1.Condition {
	var p factoryv1beta1.Project
	g.Expect(k8sClient.Get(ctx, key(ns, ns), &p)).To(Succeed())
	c := condition(p.Status.Conditions, factoryv1beta1.ConditionStarted)
	g.Expect(c).NotTo(BeNil())
	return c
}

func expectStarted(ns string, status metav1.ConditionStatus, reason, words string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		c := startedCondition(g, ns)
		g.Expect(string(c.Status)+" "+c.Reason).To(Equal(string(status)+" "+reason), c.Message)
		g.Expect(c.Message).To(ContainSubstring(words))
	}).Should(Succeed())
}

// starterBound is whether the Job's ServiceAccount may do anything in the project.
func starterBound(g Gomega, ns string) bool {
	return allowed(g, "system:serviceaccount:"+testStarter.Namespace+":"+testStarterAccount, "create", "", "secrets", ns)
}

// endJob ends a Job as the Job controller does. why is its pod's termination message.
func endJob(job batchv1.Job, reason, why string) {
	GinkgoHelper()
	now := metav1.Now()
	orig := job.DeepCopy()
	job.Status.StartTime = &now
	add := func(types ...batchv1.JobConditionType) {
		for _, t := range types {
			job.Status.Conditions = append(job.Status.Conditions, batchv1.JobCondition{Type: t,
				Status: corev1.ConditionTrue, Reason: reason, LastTransitionTime: now, LastProbeTime: now})
		}
	}
	if reason == "" {
		job.Status.CompletionTime, job.Status.Succeeded = &now, 1
		add(batchv1.JobSuccessCriteriaMet, batchv1.JobComplete)
	} else {
		pod := &corev1.Pod{ObjectMeta: objectMeta(job.Namespace, job.Name+"-x"), Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "starter", Image: "x"}}}}
		pod.Labels = map[string]string{batchv1.JobNameLabel: job.Name}
		mustCreate(pod)
		pod.Status = corev1.PodStatus{Phase: corev1.PodFailed, ContainerStatuses: []corev1.ContainerStatus{{
			Name: "starter", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 1, Message: why, FinishedAt: now}}}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		job.Status.Failed = 1
		add(batchv1.JobFailureTarget, batchv1.JobFailed)
	}
	Expect(k8sClient.Status().Patch(ctx, &job, client.MergeFrom(orig))).To(Succeed())
}

func retryProject(ns string) {
	GinkgoHelper()
	var p factoryv1beta1.Project
	Expect(k8sClient.Get(ctx, key(ns, ns), &p)).To(Succeed())
	owner := asUser(testOwner)
	Expect(patchAs(owner, &p, func() {
		p.Annotations = map[string]string{factoryv1beta1.AnnotationRetry: rand.Text()}
	})).To(Succeed())
}

// upgradeStarter changes the CronJob as a release does.
func upgradeStarter() {
	GinkgoHelper()
	var cron batchv1.CronJob
	Expect(k8sClient.Get(ctx, testStarter, &cron)).To(Succeed())
	Expect(patch(&cron, func() {
		cron.Spec.JobTemplate.Spec.Template.Annotations["factory.thopus.io/release-revision"] = rand.Text()
	})).To(Succeed())
}

var _ = Describe("A project's starter (#944)", func() {
	It("is one Job from the CronJob, with the project in two annotations of its pod alone", func() {
		ns := startedProject()
		job := oneStarterJob(ns, 1)
		expectStarted(ns, metav1.ConditionFalse, reasonStarting, "is setting the project up")

		var cron batchv1.CronJob
		var project factoryv1beta1.Project
		Expect(k8sClient.Get(ctx, testStarter, &cron)).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		Expect(job.Spec.Template.Spec).To(Equal(cron.Spec.JobTemplate.Spec.Template.Spec))
		Expect(job.Spec.BackoffLimit).To(Equal(cron.Spec.JobTemplate.Spec.BackoffLimit))
		Expect(job.Spec.Template.Annotations).To(Equal(map[string]string{
			"factory.thopus.io/release-revision":       cron.Spec.JobTemplate.Spec.Template.Annotations["factory.thopus.io/release-revision"],
			factoryv1beta1.AnnotationStarterProject:    ns,
			factoryv1beta1.AnnotationStarterProjectUID: string(project.UID),
		}))
		Expect(project.Status.Starter.Job).To(Equal(job.Name))

		By("which may write in the project while it runs, and in no other")
		other := newProjectNamespace()
		Eventually(func(g Gomega) { g.Expect(starterBound(g, ns)).To(BeTrue()) }).Should(Succeed())
		Eventually(func(g Gomega) { g.Expect(starterBound(g, other)).To(BeFalse()) }).Should(Succeed())

		By("ending, without a Git host and then with one")
		endJob(job, "", "")
		expectStarted(ns, metav1.ConditionTrue, reasonStarterNeedsGitHost, "It still needs a Git host")
		mustCreate(settingsProvider(ns, "github", "", "by-hand"))
		expectStarted(ns, metav1.ConditionTrue, reasonStarted, "is set up")
		Eventually(func(g Gomega) { g.Expect(starterBound(g, ns)).To(BeFalse()) }).Should(Succeed())
		Consistently(func(g Gomega) { g.Expect(starterJobs(g, ns)).To(HaveLen(1)) }, "3s").Should(Succeed())
	})

	It("is nothing for a Project without one", func() {
		ns := startedNamespace("")
		p := newStartedProject(ns)
		p.Spec.Starter = ""
		mustCreate(p)
		Consistently(func(g Gomega) {
			g.Expect(starterJobs(g, ns)).To(BeEmpty())
			g.Expect(k8sClient.Get(ctx, key(ns, ns), p)).To(Succeed())
			g.Expect(condition(p.Status.Conditions, factoryv1beta1.ConditionStarted)).To(BeNil())
		}, "2s").Should(Succeed())
	})

	It("is refused, in words, in a namespace that was not made for a project", func() {
		ns := newProjectNamespace()
		var p factoryv1beta1.Project
		Expect(k8sClient.Get(ctx, key(ns, ns), &p)).To(Succeed())
		Expect(patch(&p, func() { p.Spec.Starter = factoryv1beta1.ProjectStarterDefault })).To(Succeed())
		expectStarted(ns, metav1.ConditionFalse, reasonStarterNotMadeForIt, "made-in=ui")
		Consistently(func(g Gomega) {
			g.Expect(starterJobs(g, ns)).To(BeEmpty())
			g.Expect(starterBound(g, ns)).To(BeFalse())
		}, "2s").Should(Succeed())
	})

	DescribeTable("says why it failed and what to do", func(reason, why, words string) {
		ns := startedProject()
		job := oneStarterJob(ns, 1)
		endJob(job, reason, why)
		expectStarted(ns, metav1.ConditionFalse, reasonStartFailed, words)
		Expect(startedCondition(Default, ns).Message).NotTo(ContainSubstring("kubectl"))
		Eventually(func(g Gomega) { g.Expect(starterBound(g, ns)).To(BeFalse()) }).Should(Succeed())
		By("also once the Job is gone, and it runs no second one by itself")
		Expect(k8sClient.Delete(ctx, &job, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(starterJobs(g, ns)).To(BeEmpty())
			g.Expect(startedCondition(g, ns).Message).To(ContainSubstring(words))
		}, "3s").Should(Succeed())
	},
		Entry("a name that is taken", "BackoffLimitExceeded", model.StarterNameTaken, "Make a new project with another name"),
		Entry("a Git host that is down", "BackoffLimitExceeded", model.StarterGitHostDown, "Wait until it runs, then choose Try again"),
		Entry("its time", batchv1.JobReasonDeadlineExceeded, "", "it took too long. Choose Try again"),
		Entry("something else, whose words stay in the log", "BackoffLimitExceeded", "secret words of a tool",
			"something went wrong. Choose Try again"),
	)

	It("runs once more for each Try again, with the settings grant alone", func() {
		ns := startedProject()
		endJob(oneStarterJob(ns, 1), "BackoffLimitExceeded", model.StarterGitHostDown)
		expectStarted(ns, metav1.ConditionFalse, reasonStartFailed, "")
		retryProject(ns)
		second := oneStarterJob(ns, 2)
		expectStarted(ns, metav1.ConditionFalse, reasonStarting, "")
		By("one asked for while it runs waits for its end")
		retryProject(ns)
		Consistently(func(g Gomega) { g.Expect(starterJobs(g, ns)).To(HaveLen(2)) }, "2s").Should(Succeed())
		endJob(second, "", "")
		endJob(oneStarterJob(ns, 3), "", "")
		expectStarted(ns, metav1.ConditionTrue, reasonStarterNeedsGitHost, "")
	})

	It("is one Job each for two projects made at once, and one with two operators at work", func() {
		names := []string{startedNamespace(""), startedNamespace("")}
		for _, ns := range names {
			may(testOwner, "create", factoryv1beta1.GroupVersion.Group, "projects", ns)
		}
		// Of the same install, so it names the same owner: told of nobody, it takes
		// the grant back, now and then before the owner made the project (#992).
		settings, err := SettingsSubjects([]string{testOwner}, nil)
		Expect(err).NotTo(HaveOccurred())
		second := &ProjectReconciler{Client: managerClient, Scheme: managerClient.Scheme(), APIReader: managerAPIReader,
			SettingsSubjects: settings, SettingsRole: testSettingsRole,
			Starter: testStarter, StarterRole: testStarterRole, StarterRecheck: time.Second, Now: taskNow}
		var wg sync.WaitGroup
		for _, ns := range names {
			wg.Go(func() {
				defer GinkgoRecover()
				Expect(asUser(testOwner).Create(ctx, newStartedProject(ns))).To(Succeed())
			})
			for range 3 {
				wg.Go(func() {
					for range 20 {
						// It loses some of its writes to the other, as an operator does at a handover.
						_, _ = second.Reconcile(ctx, ctrl.Request{NamespacedName: key(ns, ns)})
					}
				})
			}
		}
		wg.Wait()
		for _, ns := range names {
			oneStarterJob(ns, 1)
			Consistently(func(g Gomega) { g.Expect(starterJobs(g, ns)).To(HaveLen(1)) }, "1s").Should(Succeed())
		}
	})

	It("goes on where an operator stopped halfway, with the same Job", func() {
		ns := startedProject()
		job := oneStarterJob(ns, 1)
		By("the Job on record and not there, as before it was made")
		Expect(k8sClient.Delete(ctx, &job, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		again := job.UID
		Eventually(func(g Gomega) {
			jobs := starterJobs(g, ns)
			g.Expect(jobs).To(HaveLen(1))
			g.Expect(jobs[0].Name).To(Equal(job.Name))
			g.Expect(jobs[0].UID).NotTo(Equal(again))
		}).Should(Succeed())
		By("the Job there and its right not")
		var binding rbacv1.RoleBinding
		Eventually(func() error { return k8sClient.Get(ctx, key(ns, testStarterRole), &binding) }).Should(Succeed())
		Expect(k8sClient.Delete(ctx, &binding)).To(Succeed())
		Eventually(func() error { return k8sClient.Get(ctx, key(ns, testStarterRole), &binding) }).
			WithTimeout(15 * time.Second).Should(Succeed())
		endJob(oneStarterJob(ns, 1), "", "")
		expectStarted(ns, metav1.ConditionTrue, reasonStarterNeedsGitHost, "")
	})

	It("is a new Job for a project of a name that was deleted", func() {
		ns := startedProject()
		first := oneStarterJob(ns, 1)
		deleteProject(ns)
		Expect(asUser(testOwner).Create(ctx, newStartedProject(ns))).To(Succeed())
		Eventually(func(g Gomega) {
			jobs := starterJobs(g, ns)
			g.Expect(jobs).To(HaveLen(2))
			g.Expect(jobs[0].Name).NotTo(Equal(jobs[1].Name))
			var p factoryv1beta1.Project
			g.Expect(k8sClient.Get(ctx, key(ns, ns), &p)).To(Succeed())
			g.Expect(p.Status.Starter.Job).NotTo(Equal(first.Name))
		}).Should(Succeed())
		By("and the old one's end is not the new project's")
		endJob(first, "", "")
		Consistently(func(g Gomega) {
			g.Expect(startedCondition(g, ns).Reason).To(Equal(reasonStarting))
		}, "2s").Should(Succeed())
	})

	It("doesn't run twice when it is taken away and set again", func() {
		ns := startedProject()
		oneStarterJob(ns, 1)
		set := func(to factoryv1beta1.ProjectStarter) {
			var p factoryv1beta1.Project
			Expect(k8sClient.Get(ctx, key(ns, ns), &p)).To(Succeed())
			Expect(patchAs(asUser(testOwner), &p, func() { p.Spec.Starter = to })).To(Succeed())
		}
		set("")
		Eventually(func(g Gomega) { g.Expect(starterBound(g, ns)).To(BeFalse()) }).Should(Succeed())
		set(factoryv1beta1.ProjectStarterDefault)
		expectStarted(ns, metav1.ConditionFalse, reasonStarting, "")
		Consistently(func(g Gomega) { g.Expect(starterJobs(g, ns)).To(HaveLen(1)) }, "2s").Should(Succeed())
	})

	DescribeTable("gets no name that is an option, a path or two words", func(name string) {
		p := newStartedProject(name)
		p.Namespace = operatorNamespace
		Expect(k8sClient.Create(ctx, p)).NotTo(Succeed())
		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}})).NotTo(Succeed())
	},
		Entry(nil, "-x"), Entry(nil, "--as=system:admin"), Entry(nil, "a b"), Entry(nil, "a\nb"), Entry(nil, "../a"),
		Entry(nil, "a/b"), Entry(nil, "a.b"), Entry(nil, "$(id)"), Entry(nil, "a;b"), Entry(nil, "A"), Entry(nil, "a-"),
		Entry(nil, "*"), Entry(nil, `a"b`), Entry(nil, strings.Repeat("a", 64)),
	)

	DescribeTable("carries the worst names that are let through as one value, and in nothing else", func(name string) {
		startedNamespace(name)
		makeStarted(name)
		job := oneStarterJob(name, 1)
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, testStarter, &cron)).To(Succeed())
		Expect(job.Spec.Template.Spec).To(Equal(cron.Spec.JobTemplate.Spec.Template.Spec))
		Expect(job.Spec.Template.Annotations[factoryv1beta1.AnnotationStarterProject]).To(Equal(name))
		Expect(len(job.Name)).To(BeNumerically("<=", 63))
	},
		Entry(nil, strings.Repeat("a", 63)), Entry(nil, strings.Repeat("a", 39)+"-"+strings.Repeat("-", 20)+"b"),
		Entry(nil, "0"), Entry(nil, "1e3"), Entry(nil, "null"), Entry(nil, "true"), Entry(nil, "a--as"), Entry(nil, "templates"),
	)
})

// Serial: they change the install's one CronJob.
var _ = Describe("A project's starter and the install (#944)", Serial, func() {
	It("runs again after an upgrade, and the project stays started", func() {
		ns := startedProject()
		first := oneStarterJob(ns, 1)
		upgradeStarter()
		By("not while the first Job runs")
		Consistently(func(g Gomega) { g.Expect(starterJobs(g, ns)).To(HaveLen(1)) }, "2s").Should(Succeed())
		endJob(first, "", "")
		update := oneStarterJob(ns, 2)
		expectStarted(ns, metav1.ConditionTrue, reasonStarted, "are being updated")
		endJob(update, "BackoffLimitExceeded", model.StarterTemplatesMissing)
		expectStarted(ns, metav1.ConditionTrue, reasonStarterUpdateFailed, "the project works, but")
		upgradeStarter()
		endJob(oneStarterJob(ns, 3), "", "")
		expectStarted(ns, metav1.ConditionTrue, reasonStarterNeedsGitHost, "")
	})

	It("says so when the install has none", func() {
		old := startedProject()
		endJob(oneStarterJob(old, 1), "", "")
		expectStarted(old, metav1.ConditionTrue, reasonStarterNeedsGitHost, "")
		Expect(k8sClient.Delete(ctx, starterCron())).To(Succeed())
		restored := false
		restore := func() {
			if !restored {
				mustCreate(starterCron())
				restored = true
			}
		}
		DeferCleanup(restore)
		expectStarted(old, metav1.ConditionTrue, reasonStarterNoUpdates, "no longer updates")
		ns := startedProject()
		expectStarted(ns, metav1.ConditionFalse, reasonStarterNotAvailable, "whoever runs it adds the project")
		Expect(starterJobs(Default, ns)).To(BeEmpty())
		By("and starts what waits once it has one")
		restore()
		oneStarterJob(ns, 1)
	})
})
