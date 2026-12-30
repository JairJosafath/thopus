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
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	eventsv1 "k8s.io/api/events/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/oci"
	"github.com/JairJosafath/thopus/internal/oci/ocitest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// testDeployMember is the model's member table with one need no real member
// has yet, so a spec can see Incompatible: the github member wants a
// Framework that leaves deploying to the target.
func testDeployMember(name string) (model.DeployMember, error) {
	m, err := model.DeployMemberByName(name)
	if err == nil && name == model.DeployMemberGitHub {
		m.Needs = []model.DeployNeed{{What: "a Framework that leaves deploying to the target",
			Met: func(c model.DeployUnit) bool { return !c.DeploysItself }}}
	}
	return m, err
}

// deployingUnit makes Ready Unit orders-api in ns and its Crew,
// which has no Agents and so only waits: a spec sets its last release.
func deployingUnit(ns string) {
	GinkgoHelper()
	readyUnit(ns)
	mustCreate(newCrew(ns))
}

// shipRelease puts release tag of orders-api on the Git host, with files when withFiles,
// and makes it the Crew's last release, its runs succeeded.
func shipRelease(ns, tag string, withFiles bool) {
	GinkgoHelper()
	var files []fake.ReleaseFile
	if withFiles {
		files = []fake.ReleaseFile{{Name: "orders-api-" + tag + ".tar.gz", Data: []byte("the build of " + tag)}}
	}
	gitFake.SetRelease(ns, "orders-api", tag, "Notes of "+tag, files...)
	crewRelease(ns, tag, model.RunSucceeded)
}

// crewRelease makes tag orders-api's Crew's last release, its runs run.
func crewRelease(ns, tag, run string) {
	GinkgoHelper()
	crewReleaseOf(ns, "orders-api", tag, run)
}

// crewReleaseOf makes tag the last release of Crew name, its runs run.
func crewReleaseOf(ns, name, tag, run string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		crew := &factoryv1beta1.Crew{}
		g.Expect(k8sClient.Get(ctx, key(ns, name), crew)).To(Succeed())
		crew.Status.LastRelease = &factoryv1beta1.CrewRelease{Tag: tag, Commit: "c-" + tag, Time: metav1.Now(),
			Run: run}
		g.Expect(k8sClient.Status().Update(ctx, crew)).To(Succeed())
	}).Should(Succeed())
}

// readyTarget makes DeployTarget name in ns at tier, and waits for it to be
// Ready.
func readyTarget(ns, name string, tier factoryv1beta1.DeployTier) {
	GinkgoHelper()
	dt := newDeployTarget(ns, name, name+"-github")
	dt.Spec.Tier = tier
	mustCreate(newDeploySecret(ns, name+"-github", map[string]string{"token": "t0ken"}), dt)
	deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
}

// sourceTarget makes github DeployTarget name in ns, Ready, shipping the
// source to folder path (nil: each Unit's name) of its own repository,
// which it returns.
func sourceTarget(ns, name string, source factoryv1beta1.DeployTargetSource) string {
	GinkgoHelper()
	repository := "acme/" + ns + "-" + name
	githubFake.addRepository(repository, "t0ken")
	dt := newDeployTarget(ns, name, name+"-github")
	dt.Spec.GitHub.Repository = repository
	dt.Spec.GitHub.Source = &source
	mustCreate(newDeploySecret(ns, name+"-github", map[string]string{"token": "t0ken"}), dt)
	deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
	return repository
}

// setDeploy sets orders-api's spec.deploy.
func setDeploy(ns string, deploy ...factoryv1beta1.UnitDeploy) {
	GinkgoHelper()
	setDeployOf(ns, "orders-api", deploy...)
}

// setDeployOf sets Unit name's spec.deploy.
func setDeployOf(ns, name string, deploy ...factoryv1beta1.UnitDeploy) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		unit := &factoryv1beta1.Unit{}
		g.Expect(k8sClient.Get(ctx, key(ns, name), unit)).To(Succeed())
		unit.Spec.Deploy = deploy
		g.Expect(k8sClient.Update(ctx, unit)).To(Succeed())
	}).Should(Succeed())
}

// deployOf returns orders-api's status of target, and its Deployed condition.
func deployOf(g Gomega, ns, target string) (*factoryv1beta1.UnitDeployStatus, *metav1.Condition) {
	return deployOfUnit(g, ns, "orders-api", target)
}

// deployOfUnit returns Unit name's status of target, and its
// Deployed condition.
func deployOfUnit(g Gomega, ns, name, target string) (*factoryv1beta1.UnitDeployStatus, *metav1.Condition) {
	unit := &factoryv1beta1.Unit{}
	g.Expect(k8sClient.Get(ctx, key(ns, name), unit)).To(Succeed())
	cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionDeployed)
	g.Expect(cond).NotTo(BeNil())
	for i := range unit.Status.Deploys {
		if d := &unit.Status.Deploys[i]; d.Target == target {
			return d, cond
		}
	}
	g.Expect(unit.Status.Deploys).To(ContainElement(HaveField("Target", target)))
	return nil, cond
}

// deployIs waits for target's deploy to have phase, reason and version
// running, and the Deployed condition reason deployed.
func deployIs(ns, target, phase, reason, version, deployed string) *factoryv1beta1.UnitDeployStatus {
	GinkgoHelper()
	return deployOfIs(ns, "orders-api", target, phase, reason, version, deployed)
}

// deployOfIs is deployIs for Unit name.
func deployOfIs(ns, name, target, phase, reason, version, deployed string) *factoryv1beta1.UnitDeployStatus {
	GinkgoHelper()
	var d *factoryv1beta1.UnitDeployStatus
	Eventually(func(g Gomega) {
		var cond *metav1.Condition
		d, cond = deployOfUnit(g, ns, name, target)
		g.Expect(d.Phase).To(Equal(phase), d.Message)
		g.Expect(d.Reason).To(Equal(reason), d.Message)
		g.Expect(d.Version).To(Equal(version))
		g.Expect(cond.Reason).To(Equal(deployed), cond.Message)
		want := metav1.ConditionFalse
		if deployed == model.DeployDeployed {
			want = metav1.ConditionTrue
		}
		g.Expect(cond.Status).To(Equal(want))
	}).Should(Succeed())
	return d
}

// unitEvents are the Events about orders-api with reason.
func unitEvents(g Gomega, ns, reason string) []eventsv1.Event {
	var events eventsv1.EventList
	g.Expect(k8sClient.List(ctx, &events, client.InNamespace(ns))).To(Succeed())
	var out []eventsv1.Event
	for _, e := range events.Items {
		if e.Regarding.Kind == "Unit" && e.Regarding.Name == "orders-api" && e.Reason == reason {
			out = append(out, e)
		}
	}
	return out
}

// saidOnce waits for one Event about orders-api with reason whose note has
// note, and checks it stays one: a repeat would be a second Event or a
// series.
func saidOnce(ns, reason, note string) {
	GinkgoHelper()
	said := func(g Gomega) {
		var matching []eventsv1.Event
		for _, e := range unitEvents(g, ns, reason) {
			if strings.Contains(e.Note, note) {
				matching = append(matching, e)
			}
		}
		g.Expect(matching).To(HaveLen(1))
		g.Expect(matching[0].Series).To(BeNil())
	}
	Eventually(said).Should(Succeed())
	Consistently(said, 3*time.Second).Should(Succeed())
}

func targetName(ns, name string) string { return ns + "/" + name }

var _ = Describe("Unit deploys", func() {
	DescribeTable("refuses a spec.deploy its CEL rules or schema reject",
		func(deploy []factoryv1beta1.UnitDeploy, message string) {
			ns := newProjectNamespace()
			unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
			unit.Spec.Deploy = deploy
			Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring(message)))
		},
		Entry("a target twice", []factoryv1beta1.UnitDeploy{{Target: "staging"}, {Target: "staging"}},
			"Duplicate value"),
		Entry("after a later entry", []factoryv1beta1.UnitDeploy{{Target: "prod", After: "staging"},
			{Target: "staging"}}, "after must name an entry earlier in deploy"),
		Entry("after itself", []factoryv1beta1.UnitDeploy{{Target: "prod", After: "prod"}},
			"after must name an entry earlier in deploy"),
		Entry("after no entry", []factoryv1beta1.UnitDeploy{{Target: "prod", After: "staging"}},
			"after must name an entry earlier in deploy"),
		Entry("more than 5 entries", []factoryv1beta1.UnitDeploy{{Target: "a"}, {Target: "b"}, {Target: "c"},
			{Target: "d"}, {Target: "e"}, {Target: "f"}}, "must have at most 5 items"),
		Entry("a version that isn't a tag", []factoryv1beta1.UnitDeploy{{Target: "prod", Version: "v1 .0"}},
			"spec.deploy[0].version"),
		Entry("an approval that isn't a tag", []factoryv1beta1.UnitDeploy{{Target: "prod", Approved: "-v1"}},
			"spec.deploy[0].approved"),
	)

	It("takes a chain of five entries", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.Deploy = []factoryv1beta1.UnitDeploy{{Target: "a"}, {Target: "b", After: "a"},
			{Target: "c", After: "a", Version: "v1.2.0"}, {Target: "d", After: "c", Approved: "v1.2.0+build.1"},
			{Target: "e"}}
		Expect(k8sClient.Create(ctx, unit)).To(Succeed())
	})

	It("ships each release whose runs succeeded, and a target added after the scaffold", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		d := deployIs(ns, "staging", model.DeployPhaseWaiting, model.DeployNoRelease, "", model.DeployNoRelease)
		Expect(d.Message).To(ContainSubstring("No release of orders-api has succeeded its runs yet"))

		shipRelease(ns, "v0.1.0", true)
		d = deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0",
			model.DeployDeployed)
		Expect(d.WantedVersion).To(Equal("v0.1.0"))
		Expect(d.Health).To(Equal(model.DeployHealthHealthy))
		Expect(d.Since).NotTo(BeNil())
		saidOnce(ns, model.DeployEventDeployed, "staging runs v0.1.0")

		By("keeping the release that succeeded while a newer one's runs fail")
		crewRelease(ns, "v0.1.1", model.RunFailed)
		Consistently(func(g Gomega) {
			d, cond := deployOf(g, ns, "staging")
			g.Expect(d.WantedVersion).To(Equal("v0.1.0"))
			g.Expect(d.Phase).To(Equal(model.DeployPhaseDeployed))
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		}, 3*time.Second).Should(Succeed())

		By("streaming the files from the Git host's release")
		shipped := deployFake.Shipments()
		var ours []fake.Shipped
		for _, s := range shipped {
			if s.Target == targetName(ns, "staging") {
				ours = append(ours, s)
			}
		}
		Expect(ours).To(HaveLen(1))
		s := ours[0].Shipment
		Expect(s.App).To(Equal(ns + "/orders-api"))
		Expect(s.Version).To(Equal("v0.1.0"))
		Expect(s.Notes).To(Equal("Notes of v0.1.0"))
		Expect(s.Files).To(HaveLen(1))
		body, _, err := s.Files[0].Open(context.Background())
		Expect(err).NotTo(HaveOccurred())
		content, err := io.ReadAll(body)
		Expect(err).NotTo(HaveOccurred())
		Expect(body.Close()).To(Succeed())
		Expect(string(content)).To(Equal("the build of v0.1.0"))

		By("adding a target, which ships the newest release with no new scaffold")
		var before factoryv1beta1.Unit
		Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &before)).To(Succeed())
		readyTarget(ns, "oss", factoryv1beta1.DeployTierDevelopment)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"}, factoryv1beta1.UnitDeploy{Target: "oss"})
		deployIs(ns, "oss", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
		var after factoryv1beta1.Unit
		Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &after)).To(Succeed())
		Expect(after.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		Expect(after.Status.ScaffoldedFrom).To(Equal(before.Status.ScaffoldedFrom))
		Expect(deployFake.Deploys(targetName(ns, "staging"), ns+"/orders-api")).To(Equal(1))

		By("shipping the next release to both")
		shipRelease(ns, "v0.2.0", true)
		deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.2.0", model.DeployDeployed)
		deployIs(ns, "oss", model.DeployPhaseDeployed, model.DeployDeployed, "v0.2.0", model.DeployDeployed)

		By("rolling back by a pin")
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging", Version: "v0.1.0"},
			factoryv1beta1.UnitDeploy{Target: "oss"})
		deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
		Expect(deployFake.Deploys(targetName(ns, "oss"), ns+"/orders-api")).To(Equal(2))

		By("dropping the status and the condition once spec.deploy is empty")
		setDeploy(ns)
		Eventually(func(g Gomega) {
			var c factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &c)).To(Succeed())
			g.Expect(c.Status.Deploys).To(BeEmpty())
			g.Expect(condition(c.Status.Conditions, factoryv1beta1.ConditionDeployed)).To(BeNil())
		}).Should(Succeed())
	})

	It("ships two Units to one github target under their names, and bare tags when tagPrefix is empty (#1486)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		cli := newUnit(ns, "orders-cli", "webshop-core", factoryv1beta1.UnitTypeService)
		cli.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		crew := newCrew(ns)
		crew.Name, crew.Spec.UnitRef.Name = "orders-cli", "orders-cli"
		mustCreate(cli, crew)
		shared, bare := "acme/"+ns+"-shared", "acme/"+ns+"-bare"
		githubFake.addRepository(shared, "t0ken")
		githubFake.addRepository(bare, "t0ken")
		for name, repository := range map[string]string{"shared": shared, "bare": bare} {
			dt := newDeployTarget(ns, name, name+"-github")
			dt.Spec.GitHub.Repository = repository
			if name == "bare" {
				dt.Spec.GitHub.TagPrefix = new("")
			}
			mustCreate(newDeploySecret(ns, name+"-github", map[string]string{"token": "t0ken"}), dt)
			deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
		}
		shipRelease(ns, "v0.1.0", true)
		gitFake.SetRelease(ns, "orders-cli", "v0.1.0", "Notes of v0.1.0",
			fake.ReleaseFile{Name: "orders-cli-v0.1.0.tar.gz", Data: []byte("the build of v0.1.0")})
		crewReleaseOf(ns, "orders-cli", "v0.1.0", model.RunSucceeded)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "shared"}, factoryv1beta1.UnitDeploy{Target: "bare"})
		setDeployOf(ns, "orders-cli", factoryv1beta1.UnitDeploy{Target: "shared"})

		published := func(repository string) []string {
			var tags []string
			for _, r := range githubFake.releases(repository) {
				if !r.Draft {
					tags = append(tags, r.TagName)
				}
			}
			return tags
		}
		Eventually(func(g Gomega) {
			for _, name := range []string{"orders-api", "orders-cli"} {
				d, cond := deployOfUnit(g, ns, name, "shared")
				g.Expect(d.Phase).To(Equal(model.DeployPhaseDeployed), d.Message)
				g.Expect(d.Version).To(Equal("v0.1.0"))
				g.Expect(cond.Reason).To(Equal(model.DeployDeployed), cond.Message)
			}
			g.Expect(published(shared)).To(ConsistOf("orders-api-v0.1.0", "orders-cli-v0.1.0"))
			g.Expect(published(bare)).To(ConsistOf("v0.1.0"))
		}).Should(Succeed())
	})

	It("copies the published image to GHCR by digest and reports it, and copies nothing without a packagesToken (#1600)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		archive, digest := ocitest.TwoPlatforms(GinkgoT())
		_, err := oci.Push(ctx, oci.Registry{Host: registryFake.host}, ns+"/orders-api", "v0.1.0",
			bytes.NewReader(archive))
		Expect(err).NotTo(HaveOccurred())
		gitFake.SetImage(ns, "orders-api", "v0.1.0", ports.Image{Outcome: ports.ImagePublished,
			Digest: digest, Platforms: []string{"linux/amd64", "linux/arm64"}})
		withImage, without := "Acme/"+ns+"-Shop", "acme/"+ns+"-plain"
		for name, repository := range map[string]string{"oss": withImage, "plain": without} {
			githubFake.addRepository(repository, "t0ken")
			data := map[string]string{"token": "t0ken"}
			if name == "oss" {
				data[model.GitHubSecretPackagesToken] = "pkg-" + strings.Repeat("x", 8)
			}
			dt := newDeployTarget(ns, name, name+"-github")
			dt.Spec.GitHub.Repository = repository
			mustCreate(newDeploySecret(ns, name+"-github", data), dt)
			deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
		}
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "oss"}, factoryv1beta1.UnitDeploy{Target: "plain"})

		ghcrRepo := strings.ToLower(withImage) + "/orders-api"
		want := ghcrFake.host + "/" + ghcrRepo + "@" + digest
		Eventually(func(g Gomega) {
			for _, name := range []string{"oss", "plain"} {
				d, cond := deployOfUnit(g, ns, "orders-api", name)
				g.Expect(d.Phase).To(Equal(model.DeployPhaseDeployed), d.Message)
				g.Expect(cond.Reason).To(Equal(model.DeployDeployed), cond.Message)
			}
			d, _ := deployOfUnit(g, ns, "orders-api", "oss")
			g.Expect(d.Image).To(Equal(want))
			d, _ = deployOfUnit(g, ns, "orders-api", "plain")
			g.Expect(d.Image).To(BeEmpty())
		}).Should(Succeed())
		got, err := oci.Resolve(ctx, oci.Registry{Host: ghcrFake.host}, ghcrRepo, "v0.1.0")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(digest))
		rels := githubFake.releases(withImage)
		Expect(rels).To(HaveLen(1))
		Expect(rels[0].Body).To(ContainSubstring("Image: `" + want + "`"))
		Expect(gitFake.ImageCopy(ghcrFake.host + "/" + strings.ToLower(without) + "/orders-api:v0.1.0")).To(BeEmpty())
	})

	It("ships a service's source to its folder of a github target, its release tag on the source, its files but the image archive (#1599)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		repository := sourceTarget(ns, "open", factoryv1beta1.DeployTargetSource{})
		all, app := appSource("example.com/orders")
		gitFake.SetSource(ns, "orders-api", "v0.1.0", all...)
		gitFake.SetRelease(ns, "orders-api", "v0.1.0", "Notes of v0.1.0",
			fake.ReleaseFile{Name: "install.yaml", Data: []byte("kind: List\n")}, fake.ReleaseFile{Name: "orders-api.oci.tar", Data: []byte("an image")})
		crewRelease(ns, "v0.1.0", model.RunSucceeded)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "open"})

		deployIs(ns, "open", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
		source := githubFake.ref(repository, "tags/orders-api/v0.1.0")
		Expect(source).NotTo(BeEmpty(), "the folder's tag")
		Expect(githubFake.folder(repository, "tags/orders-api/v0.1.0", "orders-api")).To(Equal(app))
		Expect(githubFake.ref(repository, "tags/orders-api-v0.1.0")).To(Equal(source),
			"the release's tag names the source commit")
		var published []string
		var assets []string
		for _, r := range githubFake.releases(repository) {
			if !r.Draft {
				published = append(published, r.TagName)
				for _, a := range r.assets {
					assets = append(assets, a.Name)
				}
			}
		}
		Expect(published).To(ConsistOf("orders-api-v0.1.0"))
		Expect(assets).To(ConsistOf("install.yaml"), "the image archive is the image's, not a release file")
	})

	It("is Ready and ships a release to a github target whose Secret is a GitHub App's (#1601)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		repository := "acme/" + ns + "-app"
		installation := newInstallation()
		key, pemKey := newGitHubAppKey()
		githubFake.addRepository(repository, "a-token-the-target-never-holds")
		githubFake.addApp("77", installation, repository, &key.PublicKey)
		dt := newDeployTarget(ns, "app", "app-github")
		dt.Spec.GitHub.Repository = repository
		mustCreate(newDeploySecret(ns, "app-github", map[string]string{"appId": "77",
			"installationId": installation, "privateKey": string(pemKey)}), dt)
		cond := deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
		Expect(cond.Message).To(ContainSubstring("GitHub accepts the credential in Secret app-github"))
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "app"})

		deployIs(ns, "app", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
		var published []string
		for _, r := range githubFake.releases(repository) {
			if !r.Draft {
				published = append(published, r.TagName)
			}
		}
		Expect(published).To(ConsistOf("orders-api-v0.1.0"))
		Expect(githubFake.appMints(installation)).To(Equal(1), "the token is kept, not minted per call")
	})

	It("is Ready and ships a release, its source and its image to a github target on a GitHub Enterprise Server (#1605)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		repository := "acme/" + ns + "-ghes"
		installation := newInstallation()
		key, pemKey := newGitHubAppKey()
		githubFake.addRepository(repository, "a-token-the-target-never-holds")
		githubFake.addApp("78", installation, repository, &key.PublicKey)
		dt := newDeployTarget(ns, "ghes", "ghes-github")
		dt.Spec.GitHub.Repository = repository
		dt.Spec.GitHub.URL = githubFake.enterprise.URL
		dt.Spec.GitHub.Source = &factoryv1beta1.DeployTargetSource{}
		mustCreate(newDeploySecret(ns, "ghes-github", map[string]string{"appId": "78",
			"installationId": installation, "privateKey": string(pemKey),
			model.GitHubSecretPackagesToken: "pkg-" + strings.Repeat("x", 8)}), dt)
		deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)

		archive, digest := ocitest.TwoPlatforms(GinkgoT())
		_, err := oci.Push(ctx, oci.Registry{Host: registryFake.host}, ns+"/orders-api", "v0.1.0",
			bytes.NewReader(archive))
		Expect(err).NotTo(HaveOccurred())
		gitFake.SetImage(ns, "orders-api", "v0.1.0", ports.Image{Outcome: ports.ImagePublished,
			Digest: digest, Platforms: []string{"linux/amd64", "linux/arm64"}})
		all, app := appSource("example.com/orders")
		gitFake.SetSource(ns, "orders-api", "v0.1.0", all...)
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "ghes"})

		deployIs(ns, "ghes", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
		Expect(githubFake.folder(repository, "tags/orders-api/v0.1.0", "orders-api")).To(Equal(app))
		var published []string
		for _, r := range githubFake.releases(repository) {
			if !r.Draft {
				published = append(published, r.TagName)
			}
		}
		Expect(published).To(ConsistOf("orders-api-v0.1.0"))
		image := strings.ToLower(repository) + "/orders-api"
		got, err := oci.Resolve(ctx, oci.Registry{Host: ghcrFake.host}, image, "v0.1.0")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(digest))
		Expect(githubFake.enterpriseUsed(repository)).To(BeNumerically(">", 0),
			"the target's calls went to its own server")
		Expect(githubFake.appMints(installation)).To(Equal(1))
	})

	It("publishes no source holding a secret or lacking a license, and ships the next clean release (#1602)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		repository := sourceTarget(ns, "open", factoryv1beta1.DeployTargetSource{})
		head := githubFake.ref(repository, "heads/main")
		leaky, leaked := leakedSource("example.com/orders")
		gitFake.SetSource(ns, "orders-api", "v0.1.0", leaky...)
		gitFake.SetRelease(ns, "orders-api", "v0.1.0", "Notes of v0.1.0",
			fake.ReleaseFile{Name: "install.yaml", Data: []byte("kind: List\n")})
		crewRelease(ns, "v0.1.0", model.RunSucceeded)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "open"})

		d := deployIs(ns, "open", model.DeployPhaseFailed, model.DeploySecretFound, "", model.DeployFailed)
		Expect(d.Message).To(ContainSubstring("config/app.env line 2: a GitHub token (ghp_)"))
		Expect(d.Message).To(ContainSubstring("it isn't tried again until another version is wanted"))
		Expect(d.Message).NotTo(ContainSubstring(leaked))
		saidOnce(ns, model.DeployEventFailed, "config/app.env line 2")
		Expect(githubFake.releases(repository)).To(BeEmpty(), "nothing of the version is written")
		Expect(githubFake.ref(repository, "heads/main")).To(Equal(head))
		Expect(githubFake.ref(repository, "tags/orders-api/v0.1.0")).To(BeEmpty())

		By("failing the next release, the line gone but so is the license, LicenseMissing")
		all, app := appSource("example.com/orders")
		gitFake.SetSource(ns, "orders-api", "v0.2.0", slices.DeleteFunc(slices.Clone(all), func(f fake.SourceFile) bool {
			return f.Path == "LICENSE"
		})...)
		gitFake.SetRelease(ns, "orders-api", "v0.2.0", "Notes of v0.2.0",
			fake.ReleaseFile{Name: "install.yaml", Data: []byte("kind: List\n")})
		crewRelease(ns, "v0.2.0", model.RunSucceeded)
		d = deployIs(ns, "open", model.DeployPhaseFailed, model.DeployLicenseMissing, "", model.DeployFailed)
		Expect(d.Message).To(ContainSubstring("no license"))
		Expect(githubFake.releases(repository)).To(BeEmpty())

		By("shipping the next release, with its license")
		gitFake.SetSource(ns, "orders-api", "v0.3.0", all...)
		gitFake.SetRelease(ns, "orders-api", "v0.3.0", "Notes of v0.3.0",
			fake.ReleaseFile{Name: "install.yaml", Data: []byte("kind: List\n")})
		crewRelease(ns, "v0.3.0", model.RunSucceeded)
		deployIs(ns, "open", model.DeployPhaseDeployed, model.DeployDeployed, "v0.3.0", model.DeployDeployed)
		Expect(githubFake.folder(repository, "tags/orders-api/v0.3.0", "orders-api")).To(Equal(app))
	})

	It("checks the source against each github target's own Secret (#1602)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		public := sourceTarget(ns, "public", factoryv1beta1.DeployTargetSource{})
		// The mirror's token sits in the source: only the mirror knows it.
		token := rand.Text()
		mirror := "acme/" + ns + "-mirror"
		githubFake.addRepository(mirror, token)
		dt := newDeployTarget(ns, "mirror", "mirror-github")
		dt.Spec.GitHub.Repository = mirror
		dt.Spec.GitHub.Source = &factoryv1beta1.DeployTargetSource{}
		mustCreate(newDeploySecret(ns, "mirror-github", map[string]string{"token": token}), dt)
		deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
		all, _ := appSource("example.com/orders")
		gitFake.SetSource(ns, "orders-api", "v0.1.0", append(all,
			fake.SourceFile{Path: "config/app.env", Mode: ports.SourcePlain, Data: "TOKEN=" + token + "\n"})...)
		gitFake.SetRelease(ns, "orders-api", "v0.1.0", "Notes of v0.1.0",
			fake.ReleaseFile{Name: "install.yaml", Data: []byte("kind: List\n")})
		crewRelease(ns, "v0.1.0", model.RunSucceeded)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "public"}, factoryv1beta1.UnitDeploy{Target: "mirror"})

		Eventually(func(g Gomega) {
			d, _ := deployOfUnit(g, ns, "orders-api", "public")
			g.Expect(d.Phase).To(Equal(model.DeployPhaseDeployed), d.Message)
			d, _ = deployOfUnit(g, ns, "orders-api", "mirror")
			g.Expect(d.Phase).To(Equal(model.DeployPhaseFailed), d.Message)
			g.Expect(d.Reason).To(Equal(model.DeploySecretFound))
			g.Expect(d.Message).To(ContainSubstring("config/app.env line 1: a credential the operator holds"))
			g.Expect(d.Message).NotTo(ContainSubstring(token))
		}).Should(Succeed())
		Expect(githubFake.ref(public, "tags/orders-api/v0.1.0")).NotTo(BeEmpty())
		Expect(githubFake.releases(mirror)).To(BeEmpty())
		Expect(githubFake.ref(mirror, "tags/orders-api/v0.1.0")).To(BeEmpty())
	})

	It("has nothing to ship to a github target of a release with no files, no source and no image (#1599)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		repository := "acme/" + ns + "-closed"
		githubFake.addRepository(repository, "t0ken")
		dt := newDeployTarget(ns, "closed", "closed-github")
		dt.Spec.GitHub.Repository = repository
		mustCreate(newDeploySecret(ns, "closed-github", map[string]string{"token": "t0ken"}), dt)
		deployReady(dt, metav1.ConditionTrue, model.DeployTargetReady)
		shipRelease(ns, "v0.1.0", false)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "closed"})

		d := deployIs(ns, "closed", model.DeployPhaseFailed, model.DeployArtifactMissing, "", model.DeployFailed)
		Expect(d.Message).To(ContainSubstring(model.NothingToPublish))
		Expect(githubFake.releases(repository)).To(BeEmpty())
	})

	DescribeTable("fails the later of two Units whose folders of one github target overlap (#1599)",
		func(source factoryv1beta1.DeployTargetSource, problem string) {
			ns := newProjectNamespace()
			deployingUnit(ns)
			cli := newUnit(ns, "orders-cli", "webshop-core", factoryv1beta1.UnitTypeService)
			cli.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
			crew := newCrew(ns)
			crew.Name, crew.Spec.UnitRef.Name = "orders-cli", "orders-cli"
			mustCreate(cli, crew)
			sourceTarget(ns, "open", source)
			all, _ := appSource("example.com/orders")
			for _, name := range []string{"orders-api", "orders-cli"} {
				gitFake.SetSource(ns, name, "v0.1.0", all...)
				gitFake.SetRelease(ns, name, "v0.1.0", "Notes of v0.1.0")
				crewReleaseOf(ns, name, "v0.1.0", model.RunSucceeded)
				setDeployOf(ns, name, factoryv1beta1.UnitDeploy{Target: "open"})
			}

			Eventually(func(g Gomega) {
				d, _ := deployOfUnit(g, ns, "orders-cli", "open")
				g.Expect(d.Phase).To(Equal(model.DeployPhaseFailed), d.Message)
				g.Expect(d.Reason).To(Equal(model.DeployFolderOverlaps))
				g.Expect(d.Message).To(And(ContainSubstring(problem), ContainSubstring("orders-cli"), ContainSubstring("orders-api")))
			}).Should(Succeed())
		},
		Entry("the whole repository", factoryv1beta1.DeployTargetSource{Path: new(".")}, "folder"),
		Entry("their own folders under the target's one source tag prefix",
			factoryv1beta1.DeployTargetSource{TagPrefix: new("")}, "source tag prefix"),
	)

	It("scaffolds another Unit while one Unit's Ship is still uploading (#1446)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "oss", factoryv1beta1.DeployTierDevelopment)
		release := deployFake.Block(targetName(ns, "oss"))
		DeferCleanup(release)
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "oss"})
		Eventually(func() int { return deployFake.Blocked(targetName(ns, "oss")) }).Should(Equal(1))

		other := newUnit(ns, "orders-cli", "webshop-core", factoryv1beta1.UnitTypeService)
		other.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(other)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-cli"), other)).To(Succeed())
			g.Expect(other.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		}).Should(Succeed())
		Expect(deployFake.Blocked(targetName(ns, "oss"))).To(Equal(1))

		By("finishing the upload, which deploys the first Unit")
		release()
		deployIs(ns, "oss", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
	})

	It("ships to staging, then to prod once staging runs it and a person approves", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		readyTarget(ns, "prod", factoryv1beta1.DeployTierProduction)
		deployFake.HoldAt(targetName(ns, "staging"))
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"},
			factoryv1beta1.UnitDeploy{Target: "prod", After: "staging"})

		By("deploying to staging while prod waits for it")
		deployIs(ns, "staging", model.DeployPhaseDeploying, model.DeployDeploying, "", model.DeployWaitingForPrevious)
		d := deployIs(ns, "prod", model.DeployPhaseWaiting, model.DeployWaitingForPrevious, "",
			model.DeployWaitingForPrevious)
		Expect(d.Message).To(Equal("v0.1.0 waits for staging to run it before it ships to prod"))
		Expect(deployFake.Deploys(targetName(ns, "prod"), ns+"/orders-api")).To(BeZero())

		By("asking for approval once staging runs it")
		deployFake.SetState(targetName(ns, "staging"), ns+"/orders-api", ports.DeployState{Version: "v0.1.0",
			Phase: ports.PhaseDeployed, Health: ports.HealthHealthy, URL: "https://staging.example.com"})
		d = deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0",
			model.DeployWaitingForApproval)
		Expect(d.URL).To(Equal("https://staging.example.com"))
		deployIs(ns, "prod", model.DeployPhaseWaiting, model.DeployWaitingForApproval, "",
			model.DeployWaitingForApproval)
		saidOnce(ns, model.DeployEventApprovalNeeded, "v0.1.0 waits for a person's approval to ship to prod")
		Expect(deployFake.Deploys(targetName(ns, "prod"), ns+"/orders-api")).To(BeZero())

		By("shipping once approved")
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"},
			factoryv1beta1.UnitDeploy{Target: "prod", After: "staging", Approved: "v0.1.0"})
		deployIs(ns, "prod", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
	})

	It("keeps the versions that ran there before, for going back (#994)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		runs := func(version string, before ...string) {
			GinkgoHelper()
			d := deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, version, model.DeployDeployed)
			Expect(d.Before).To(Equal(before))
		}
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		runs("v0.1.0")
		shipRelease(ns, "v0.2.0", true)
		runs("v0.2.0", "v0.1.0")
		shipRelease(ns, "v0.3.0", true)
		runs("v0.3.0", "v0.2.0", "v0.1.0")

		By("going back to one")
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging", Version: "v0.1.0"})
		runs("v0.1.0", "v0.3.0", "v0.2.0")
	})

	It("doesn't ship again a rollout the tool failed, and ships the next release", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		deployFake.HoldAt(targetName(ns, "staging"))
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		deployIs(ns, "staging", model.DeployPhaseDeploying, model.DeployDeploying, "", model.DeployDeploying)

		deployFake.SetState(targetName(ns, "staging"), ns+"/orders-api", ports.DeployState{Version: "v0.1.0",
			Phase: ports.PhaseFailed, Health: ports.HealthDegraded, Reason: "RolledBack",
			Message: "the new version failed its health check"})
		d := deployIs(ns, "staging", model.DeployPhaseFailed, "RolledBack", "", model.DeployFailed)
		Expect(d.Health).To(Equal(model.DeployHealthDegraded))
		saidOnce(ns, model.DeployEventFailed, "the new version failed its health check")
		Expect(deployFake.Deploys(targetName(ns, "staging"), ns+"/orders-api")).To(Equal(1))

		shipRelease(ns, "v0.2.0", true)
		deployIs(ns, "staging", model.DeployPhaseDeploying, model.DeployDeploying, "", model.DeployDeploying)
		Expect(deployFake.Deploys(targetName(ns, "staging"), ns+"/orders-api")).To(Equal(2))
	})

	It("waits for a deploy in flight before it ships a newer release", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		deployFake.HoldAt(targetName(ns, "staging"))
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		deployIs(ns, "staging", model.DeployPhaseDeploying, model.DeployDeploying, "", model.DeployDeploying)

		shipRelease(ns, "v0.2.0", true)
		Eventually(func(g Gomega) {
			d, _ := deployOf(g, ns, "staging")
			g.Expect(d.WantedVersion).To(Equal("v0.2.0"))
			g.Expect(d.Message).To(Equal("Deploying v0.1.0 to staging; v0.2.0 ships once it ends"))
		}).Should(Succeed())
		Consistently(func() int {
			return deployFake.Deploys(targetName(ns, "staging"), ns+"/orders-api")
		}, 2*time.Second).Should(Equal(1))

		deployFake.SetState(targetName(ns, "staging"), ns+"/orders-api", ports.DeployState{Version: "v0.1.0",
			Phase: ports.PhaseDeployed, Health: ports.HealthHealthy})
		Eventually(func() int {
			return deployFake.Deploys(targetName(ns, "staging"), ns+"/orders-api")
		}).Should(Equal(2))
	})

	It("says when a release lacks what the target needs, and ships it again only for another version", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		shipRelease(ns, "v0.1.0", false)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		d := deployIs(ns, "staging", model.DeployPhaseFailed, model.DeployArtifactMissing, "", model.DeployFailed)
		Expect(d.Message).To(ContainSubstring("Release v0.1.0 lacks what DeployTarget staging needs"))
		saidOnce(ns, model.DeployEventFailed, "Release v0.1.0 lacks")

		shipRelease(ns, "v0.2.0", true)
		deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.2.0", model.DeployDeployed)
	})

	It("says when the target lacks a prerequisite, and ships once a person sets it up (#1608)", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		shipRelease(ns, "v0.1.0", true)
		deployFake.Unprepare(targetName(ns, "staging"))
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		d := deployIs(ns, "staging", model.DeployPhaseFailed, model.DeployPrerequisiteMissing, "", model.DeployFailed)
		Expect(d.Message).To(ContainSubstring("DeployTarget staging lacks what shipping v0.1.0 needs"))
		Expect(deployFake.Deploys(targetName(ns, "staging"), ns+"/orders-api")).To(Equal(0))

		deployFake.Fail(targetName(ns, "staging"), nil)
		deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
	})

	It("tries again a call the target never had", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		readyTarget(ns, "staging", factoryv1beta1.DeployTierDevelopment)
		shipRelease(ns, "v0.1.0", true)
		unreachable := &ports.Error{Kind: ports.ErrUnreachable, Cause: fmt.Errorf("fake: 502 from GitHub")}
		deployFake.Fail(targetName(ns, "staging"), unreachable)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		d := deployIs(ns, "staging", model.DeployPhaseWaiting, model.DeployTargetNotReady, "",
			model.DeployTargetNotReady)
		Expect(d.Message).To(ContainSubstring("502 from GitHub; asked again on the next poll"))

		deployFake.Fail(targetName(ns, "staging"), nil)
		deployIs(ns, "staging", model.DeployPhaseDeployed, model.DeployDeployed, "v0.1.0", model.DeployDeployed)
	})

	It("says when a target is missing, not ready, or can't take the Unit", func() {
		ns := newProjectNamespace()
		deployingUnit(ns)
		shipRelease(ns, "v0.1.0", true)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"})
		d := deployIs(ns, "staging", model.DeployPhaseWaiting, model.DeployTargetNotReady, "",
			model.DeployTargetNotReady)
		Expect(d.Message).To(Equal("DeployTarget staging not found"))

		By("a target whose credential is refused")
		deployFake.Refuse(targetName(ns, "staging"))
		dt := newDeployTarget(ns, "staging", "staging-github")
		mustCreate(newDeploySecret(ns, "staging-github", map[string]string{"token": "t0ken"}), dt)
		Eventually(func(g Gomega) {
			d, _ := deployOf(g, ns, "staging")
			g.Expect(d.Message).To(ContainSubstring("DeployTarget staging is not ready: GitHub refused the credential"))
		}).Should(Succeed())
		deployIs(ns, "staging", model.DeployPhaseWaiting, model.DeployTargetNotReady, "", model.DeployTargetNotReady)

		By("a Framework the target can't take, first in the condition")
		Eventually(func(g Gomega) {
			framework := &factoryv1beta1.Framework{}
			g.Expect(k8sClient.Get(ctx, key(ns, "python-fastapi"), framework)).To(Succeed())
			framework.Spec.DeploysItself = true
			g.Expect(k8sClient.Update(ctx, framework)).To(Succeed())
			g.Expect(catalogCached(framework)).To(Succeed())
		}).Should(Succeed())
		readyTarget(ns, "oss", factoryv1beta1.DeployTierDevelopment)
		setDeploy(ns, factoryv1beta1.UnitDeploy{Target: "staging"}, factoryv1beta1.UnitDeploy{Target: "oss"})
		d = deployIs(ns, "oss", model.DeployPhaseWaiting, model.DeployIncompatible, "", model.DeployIncompatible)
		Expect(d.Message).To(Equal("Unit orders-api can't ship to DeployTarget oss: it lacks a Framework " +
			"that leaves deploying to the target"))
		Expect(deployFake.Deploys(targetName(ns, "oss"), ns+"/orders-api")).To(BeZero())
	})
})
