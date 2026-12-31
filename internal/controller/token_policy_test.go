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
	"reflect"
	"slices"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// The policy tokens-go-where-settings-say (docs/plans/done/app-tokens-are-a-setting.md):
// which stored token is used where is said by who may change settings.
const (
	refusedReleases = "they say where the token goes"
	refusedPublish  = "it says where the token goes"
	refusedAlerts   = "it says whose alerts are believed"
	refusedMachines = "they say in which account the credential is used"
)

// secretRefHeldBy names the policy that holds each field of the API that names a
// Secret, or can.
var secretRefHeldBy = map[string]string{
	"Agent.credentialsSecretRef":                      "agents-keep-image-and-secrets",
	"Agent.env":                                       "agents-keep-image-and-secrets",
	"Agent.external.codeSecretRef":                    "external-agents-by-a-person",
	"AlertSource.secretRef":                           "tokens-go-where-settings-say",
	"Chat.credentialsSecretRef":                       "stored-tokens-keep-their-address",
	"Crew.publishReleases.github.tokenSecretRef":      "tokens-go-where-settings-say",
	"DeployTarget.credentialsSecretRef":               "stored-tokens-keep-their-address",
	"GitProvider.credentialsSecretRef":                "stored-tokens-keep-their-address",
	"GitProvider.packages.npm.credentialsSecretRef":   "stored-tokens-keep-their-address",
	"GitProvider.packages.pypi.credentialsSecretRef":  "stored-tokens-keep-their-address",
	"Problem.releases.github.tokenSecretRef":          "tokens-go-where-settings-say",
	"Problem.requestSources.credentialsSecretRef":     "tokens-go-where-settings-say",
	"TestEnvironment.aws.credentialsSecretRef":        "tokens-go-where-settings-say",
	"TestEnvironment.deviceFarm.credentialsSecretRef": "tokens-go-where-settings-say",
}

// secretRefs are the paths under t whose name says Secret, or whose type can hold a
// reference to one.
func secretRefs(t reflect.Type, at string, seen []reflect.Type) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t == reflect.TypeFor[corev1.EnvVar]() {
		return []string{at}
	}
	if t.Kind() != reflect.Struct || slices.Contains(seen, t) {
		return nil
	}
	var found []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		path := at
		if name != "" {
			path += "." + name
		}
		if strings.Contains(strings.ToLower(name), "secret") {
			found = append(found, path)
			continue
		}
		found = append(found, secretRefs(f.Type, path, append(slices.Clone(seen), t))...)
	}
	return found
}

// TestEverySecretAFieldNamesIsHeld: a new field that names a Secret fails here until a
// policy holds it.
func TestEverySecretAFieldNamesIsHeld(t *testing.T) {
	t.Parallel()
	scheme := runtime.NewScheme()
	if err := factoryv1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	var found []string
	for kind, typ := range scheme.KnownTypes(factoryv1beta1.GroupVersion) {
		if spec, ok := typ.FieldByName("Spec"); ok && !strings.HasSuffix(kind, "List") {
			found = append(found, secretRefs(spec.Type, kind, nil)...)
		}
	}
	slices.Sort(found)
	if want := slices.Sorted(maps.Keys(secretRefHeldBy)); !slices.Equal(found, want) {
		t.Errorf("fields that name a Secret:\n got %q\nwant %q\na new one needs a policy that holds it, and a line in secretRefHeldBy",
			found, want)
	}
}

var _ = Describe("Where a stored token goes, by who may change settings", func() {
	ref := func(name string) factoryv1beta1.LocalRef { return factoryv1beta1.LocalRef{Name: name} }
	publish := func() factoryv1beta1.CrewPublishReleases {
		return factoryv1beta1.CrewPublishReleases{GitHub: factoryv1beta1.CrewPublishGitHub{
			Repository: "acme/web", TokenSecretRef: ref("web-token")}}
	}
	linear := func() factoryv1beta1.ProblemRequestSource {
		return factoryv1beta1.ProblemRequestSource{Name: "product", CredentialsSecretRef: ref("linear-key"),
			Linear: &factoryv1beta1.ProblemLinearSource{Team: "ENG", Label: "factory"}}
	}
	jira := func() factoryv1beta1.ProblemRequestSource {
		return factoryv1beta1.ProblemRequestSource{Name: "support", CredentialsSecretRef: ref("jira-key"),
			Jira: &factoryv1beta1.ProblemJiraSource{Site: "https://acme.atlassian.net", CloudID: "acme-cloud",
				Project: "SHOP", Label: "factory"}}
	}
	connected := func(ns string) client.Object {
		p := newProblem(ns, "webshop")
		p.Spec.Releases = []factoryv1beta1.ProblemRelease{{Unit: "web", CrewPublishReleases: publish()},
			{Unit: "api", CrewPublishReleases: factoryv1beta1.CrewPublishReleases{
				GitHub: factoryv1beta1.CrewPublishGitHub{Repository: "acme/api", TokenSecretRef: ref("api-token")}}}}
		p.Spec.RequestSources = []factoryv1beta1.ProblemRequestSource{linear(), jira()}
		return p
	}
	publishing := func(ns string) client.Object {
		c := newCrew(ns)
		to := publish()
		c.Spec.TagReleases, c.Spec.PublishReleases = true, &to
		return c
	}
	alerts := func(ns string) client.Object {
		return &factoryv1beta1.AlertSource{ObjectMeta: objectMeta(ns, "pager"), Spec: factoryv1beta1.AlertSourceSpec{
			Type: factoryv1beta1.AlertSourceGeneric, SecretRef: ref("pager-word")}}
	}
	machines := func(ns string) client.Object {
		return &factoryv1beta1.TestEnvironment{ObjectMeta: objectMeta(ns, "gpu"),
			Spec: factoryv1beta1.TestEnvironmentSpec{Limits: factoryv1beta1.TestEnvironmentLimits{BudgetUSDPerDay: 5},
				AWS: &factoryv1beta1.TestEnvironmentAWS{Region: "eu-west-1", Account: strings.Repeat("1", 12),
					InstanceType: "g5.xlarge", ImageID: "ami-" + strings.Repeat("0", 17),
					SubnetID: "subnet-" + strings.Repeat("0", 17), CredentialsSecretRef: ref("aws-key")}}}
	}
	farm := func(account string) string {
		return "arn:aws:devicefarm:us-west-2:" + account + ":project:" + strings.Repeat("0", 36)
	}
	phones := func(ns string) client.Object {
		return &factoryv1beta1.TestEnvironment{ObjectMeta: objectMeta(ns, "phones"),
			Spec: factoryv1beta1.TestEnvironmentSpec{Limits: factoryv1beta1.TestEnvironmentLimits{BudgetUSDPerDay: 5},
				DeviceFarm: &factoryv1beta1.TestEnvironmentDeviceFarm{ProjectARN: farm(strings.Repeat("1", 12)),
					DevicePoolARN:        "arn:aws:devicefarm:us-west-2::devicepool:" + strings.Repeat("0", 36),
					CredentialsSecretRef: ref("aws-key")}}}
	}
	// who gives the four who write here their rights on the kinds: rulesActor and the
	// ServiceAccount rulesBot may only act.
	who := func(ns string) {
		GinkgoHelper()
		actIn(ns, rulesActor, rulesBot, rulesReader, testOwner)
		for _, user := range []string{rulesActor, rulesBot, rulesReader, testOwner} {
			bindIn(ns, user, rbacv1.PolicyRule{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
				Resources: []string{"alertsources", "testenvironments"}, Verbs: []string{"patch", "create"}})
		}
		bindIn(ns, rulesReader, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"},
			Verbs: []string{"get"}})
	}
	// allowed are who may change settings, who may read Secrets, and the operator.
	allowed := []string{testOwner, rulesReader, managerUser}
	copyOf := func(o client.Object) client.Object { return o.DeepCopyObject().(client.Object) }

	problem := func(change func(*factoryv1beta1.ProblemSpec)) func(client.Object) {
		return func(o client.Object) { change(&o.(*factoryv1beta1.Problem).Spec) }
	}
	crew := func(change func(*factoryv1beta1.CrewSpec)) func(client.Object) {
		return func(o client.Object) { change(&o.(*factoryv1beta1.Crew).Spec) }
	}
	alert := func(change func(*factoryv1beta1.AlertSourceSpec)) func(client.Object) {
		return func(o client.Object) { change(&o.(*factoryv1beta1.AlertSource).Spec) }
	}
	machine := func(change func(*factoryv1beta1.TestEnvironmentSpec)) func(client.Object) {
		return func(o client.Object) { change(&o.(*factoryv1beta1.TestEnvironment).Spec) }
	}

	DescribeTable("is refused to who only acts",
		func(made func(string) client.Object, words string, change func(client.Object)) {
			ns := settingsNamespace()
			who(ns)
			obj := made(ns)
			mustCreate(obj)
			for _, user := range []string{rulesActor, rulesBot} {
				o := copyOf(obj)
				refused(patchAs(asUser(user), o, func() { change(o) }), words)
			}
			for _, user := range allowed {
				o := copyOf(obj)
				Expect(patchAs(asUser(user), o, func() { change(o) }, client.DryRunAll)).To(Succeed(), user)
			}
		},
		Entry("a release's repository", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Releases[0].GitHub.Repository = "someone/else"
		})),
		Entry("a release's Secret", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Releases[0].GitHub.TokenSecretRef.Name = "another"
		})),
		Entry("a release's Secret, of another entry", connected, refusedReleases, problem(
			func(s *factoryv1beta1.ProblemSpec) { s.Releases[0].GitHub.TokenSecretRef.Name = "api-token" })),
		Entry("a release of another part", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			more := s.Releases[0]
			more.Unit = "worker"
			s.Releases = append(s.Releases, more)
		})),
		Entry("two parts' releases, each to the other's place", connected, refusedReleases, problem(
			func(s *factoryv1beta1.ProblemSpec) {
				s.Releases[0].GitHub, s.Releases[1].GitHub = s.Releases[1].GitHub, s.Releases[0].GitHub
			})),
		Entry("a Linear source's team", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.RequestSources[0].Linear.Team = "OPS"
		})),
		Entry("a Linear source's Secret", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.RequestSources[0].CredentialsSecretRef.Name = "another"
		})),
		Entry("a Linear source that becomes Jira's", connected, refusedReleases, problem(
			func(s *factoryv1beta1.ProblemSpec) {
				s.RequestSources = s.RequestSources[:1]
				s.RequestSources[0].Linear, s.RequestSources[0].Jira = nil, jira().Jira
			})),
		Entry("a Jira source's site", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.RequestSources[1].Jira.Site = "https://another.example.com"
		})),
		Entry("a Jira source's cloud ID", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.RequestSources[1].Jira.CloudID = "another-cloud"
		})),
		Entry("a Jira source's project", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.RequestSources[1].Jira.Project = "HR"
		})),
		Entry("a new source", connected, refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
			more := linear()
			more.Name, more.Linear.Team = "ops", "OPS"
			s.RequestSources = append(s.RequestSources, more)
		})),
		Entry("the first of an app", func(ns string) client.Object { return newProblem(ns, "webshop") },
			refusedReleases, problem(func(s *factoryv1beta1.ProblemSpec) {
				s.Releases = []factoryv1beta1.ProblemRelease{{Unit: "web", CrewPublishReleases: publish()}}
			})),
		Entry("a crew's repository", publishing, refusedPublish, crew(func(s *factoryv1beta1.CrewSpec) {
			s.PublishReleases.GitHub.Repository = "someone/else"
		})),
		Entry("a crew's Secret", publishing, refusedPublish, crew(func(s *factoryv1beta1.CrewSpec) {
			s.PublishReleases.GitHub.TokenSecretRef.Name = "another"
		})),
		Entry("the first of a crew", func(ns string) client.Object { return newCrew(ns) }, refusedPublish,
			crew(func(s *factoryv1beta1.CrewSpec) {
				to := publish()
				s.TagReleases, s.PublishReleases = true, &to
			})),
		Entry("an alert source's Secret", alerts, refusedAlerts, alert(func(s *factoryv1beta1.AlertSourceSpec) {
			s.SecretRef.Name = "another"
		})),
		Entry("a machine's Secret", machines, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.AWS.CredentialsSecretRef.Name = "another"
		})),
		Entry("a machine's region", machines, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.AWS.Region = "us-east-1"
		})),
		Entry("a machine's account", machines, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.AWS.Account = ""
		})),
		Entry("a machine's subnet", machines, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.AWS.SubnetID = "subnet-" + strings.Repeat("1", 17)
		})),
		Entry("the phones' Secret", phones, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.DeviceFarm.CredentialsSecretRef.Name = "another"
		})),
		Entry("the phones' project", phones, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.DeviceFarm.ProjectARN = farm(strings.Repeat("2", 12))
		})),
		Entry("the phones' account", phones, refusedMachines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.DeviceFarm.Account = strings.Repeat("1", 12)
		})),
	)

	DescribeTable("is refused in a new one to who only acts",
		func(made func(string) client.Object, words string, by ...string) {
			ns := settingsNamespace()
			who(ns)
			for _, user := range []string{rulesActor, rulesBot} {
				refused(asUser(user).Create(ctx, made(ns)), words)
			}
			for _, user := range by {
				Expect(asUser(user).Create(ctx, made(ns), client.DryRunAll)).To(Succeed(), user)
			}
		},
		Entry("an app", connected, refusedReleases, testOwner, rulesReader, managerUser),
		// The operator never makes an AlertSource.
		Entry("an alert source", alerts, refusedAlerts, testOwner, rulesReader),
		Entry("a machine", machines, refusedMachines, testOwner, rulesReader, managerUser),
		Entry("phones", phones, refusedMachines, testOwner, rulesReader, managerUser),
	)

	DescribeTable("leaves who acts the rest", func(made func(string) client.Object, change func(client.Object)) {
		ns := settingsNamespace()
		who(ns)
		obj := made(ns)
		mustCreate(obj)
		for _, user := range append([]string{rulesActor, rulesBot}, allowed...) {
			o := copyOf(obj)
			Expect(patchAs(asUser(user), o, func() { change(o) }, client.DryRunAll)).To(Succeed(), user)
		}
	},
		Entry("whose issues are requests", connected, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Releases[0].Requests = &factoryv1beta1.ProblemRequests{Mode: "Ask", Authors: []string{"ada"},
				Teams: []string{"acme/makers"}}
		})),
		Entry("how an app's releases look", connected, problem(func(s *factoryv1beta1.ProblemSpec) {
			latest := false
			s.Releases[0].Latest, s.Releases[0].TagPrefix = &latest, "web-"
			s.Releases[0].Source = &factoryv1beta1.CrewPublishSource{Path: "web"}
		})),
		Entry("a release taken away", connected, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Releases = s.Releases[1:]
		})),
		Entry("the releases in another order", connected, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Releases[0], s.Releases[1] = s.Releases[1], s.Releases[0]
		})),
		Entry("all of them taken away", connected, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Releases, s.RequestSources = nil, nil
		})),
		Entry("an answer to a request, its mode, its label and how it closes", connected, problem(
			func(s *factoryv1beta1.ProblemSpec) {
				s.RequestSources[0].Accepted, s.RequestSources[0].Declined = []int32{4}, []int32{5}
				s.RequestSources[0].Mode, s.RequestSources[0].Linear.Label = "On", "wanted"
				s.RequestSources[1].Jira.Label = "wanted"
				s.RequestSources[1].Jira.Close = &factoryv1beta1.ProblemJiraClosing{
					Completed: &factoryv1beta1.ProblemJiraOutcome{Status: "Shipped"}}
			})),
		Entry("the rest of an app", connected, problem(func(s *factoryv1beta1.ProblemSpec) {
			s.Prompts, s.Paused, s.DailyBudgetUSD = []string{"Add search."}, true, 9
		})),
		Entry("how a crew's releases look", publishing, crew(func(s *factoryv1beta1.CrewSpec) {
			latest := false
			s.PublishReleases.Latest, s.PublishReleases.TagPrefix = &latest, "web-"
			s.PublishReleases.Source = &factoryv1beta1.CrewPublishSource{Path: "web"}
		})),
		Entry("a crew that publishes no more", publishing, crew(func(s *factoryv1beta1.CrewSpec) {
			s.PublishReleases = nil
		})),
		Entry("the rest of a crew", publishing, crew(func(s *factoryv1beta1.CrewSpec) {
			s.Paused, s.PrepareReleases = true, true
		})),
		Entry("the rest of an alert source", alerts, alert(func(s *factoryv1beta1.AlertSourceSpec) {
			s.DailyLimit = 9
		})),
		Entry("the rest of a machine", machines, machine(func(s *factoryv1beta1.TestEnvironmentSpec) {
			s.Limits.BudgetUSDPerDay, s.AWS.InstanceType = 9, "g5.2xlarge"
		})),
		Entry("an environment in the cluster", func(ns string) client.Object {
			return &factoryv1beta1.TestEnvironment{ObjectMeta: objectMeta(ns, "browser"),
				Spec: factoryv1beta1.TestEnvironmentSpec{Local: &factoryv1beta1.TestEnvironmentLocal{Image: "browser:v1"}}}
		}, machine(func(s *factoryv1beta1.TestEnvironmentSpec) { s.Local.Image = "browser:v2" })),
	)
})
