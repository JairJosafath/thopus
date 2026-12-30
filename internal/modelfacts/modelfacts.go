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

// Package modelfacts turns a project's API objects into the plain values the
// business rules take: what a Unit's scaffold resolves to, its layers,
// what its templates render with, and the rule its main is protected by. The
// Unit reconciler calls them on the objects it read; the thopus binary, an
// outside agent's client, finds a Unit's GitProvider and its address with
// them.
// It reads nothing itself, and imports no controller-runtime, no client-go
// and no adapter.
package modelfacts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// TemplateFetcher reads a template at a pinned ref; a non-empty dir reads
// only that directory of the repository (template.path, #35). The
// controller's GitClient is one.
type TemplateFetcher interface {
	FetchTemplate(ctx context.Context, url, ref, dir string, creds *ports.Credentials) (scaffold.Tree, error)
}

// Objects are one project's objects a Unit's scaffold reads, as the
// caller read them: each kind as a List gives it, or as the model files
// hold it. The operator's lists share the cache's objects (#314), so
// nothing in this package writes to them, nor to what Resolved points at.
type Objects struct {
	// Project is the project's Project, nil when it has none.
	Project      *factoryv1beta1.Project
	GitProviders []factoryv1beta1.GitProvider
	Bundles      []factoryv1beta1.Bundle
	Frameworks   []factoryv1beta1.Framework
	Standards    []factoryv1beta1.Standard
	Computes     []factoryv1beta1.Compute
	Deployments  []factoryv1beta1.Deployment
	Connectors   []factoryv1beta1.Connector
	Domains      []factoryv1beta1.Domain
	// Secrets are the credentials in each Secret the caller read, by the
	// Secret's name. A GitProvider whose Secret is not here waits for it.
	Secrets map[string]ports.Credentials
}

// Resolved is everything a Unit's scaffold depends on, as the plain
// values the business rules take.
type Resolved struct {
	Provider *factoryv1beta1.GitProvider
	// Credentials come from the GitProvider's credentials Secret.
	Credentials ports.Credentials
	// Entries are the catalog entries in layer order: Framework, Standard,
	// Compute, Deployment, each Connector, then each Domain.
	Entries []model.CatalogEntry
	// Domains are the names of the Problem's Domains, sorted and unique: the
	// Domain layers at the end of Entries.
	Domains []string
	// Standard is the Standard's entry, or nil when the Unit picks none.
	Standard *model.CatalogEntry
	// Connectors are the Connectors the Unit names in spec.connectorRefs,
	// sorted and unique: the Connector layers of Entries.
	Connectors []string
	// Choices are the entries the Unit picked, by name: its spec's refs,
	// or its Bundle's.
	Choices factoryv1beta1.UnitChoices
	// Bundle is what the Unit's Bundle expanded to, or nil when it names
	// none or the Bundle is missing.
	Bundle *factoryv1beta1.UnitBundleStatus
}

// Find is the item of items called name, or nil.
func Find[T any, PT interface {
	*T
	GetName() string
}](items []T, name string) PT {
	for i := range items {
		if p := PT(&items[i]); p.GetName() == name {
			return p
		}
	}
	return nil
}

// Resolve works out what the Unit's scaffold needs from objs. missing
// names the objects that don't exist yet, such as "Framework python-fastapi",
// in the order the scaffold reads them.
func Resolve(unit *factoryv1beta1.Unit, problem *factoryv1beta1.Problem, objs Objects) (Resolved, []string) {
	var res Resolved
	var missing []string
	spec := unit.Spec

	if provider := Find(objs.GitProviders, spec.GitProviderRef.Name); provider != nil {
		res.Provider = provider
		if creds, ok := objs.Secrets[provider.Spec.CredentialsSecretRef.Name]; ok {
			res.Credentials = creds
		} else {
			missing = append(missing, "Secret "+provider.Spec.CredentialsSecretRef.Name)
		}
	} else {
		missing = append(missing, "GitProvider "+spec.GitProviderRef.Name)
	}

	// A Bundle is expanded afresh at each resolve, as if the Unit had
	// named its entries; only a Unit not yet scaffolded resolves.
	res.Choices = unit.Choices()
	if spec.BundleRef != nil {
		res.Choices = factoryv1beta1.UnitChoices{Bundle: spec.BundleRef.Name}
		if bundle := Find(objs.Bundles, spec.BundleRef.Name); bundle != nil {
			b := bundle.Spec
			res.Bundle = &factoryv1beta1.UnitBundleStatus{Name: bundle.Name, Framework: b.FrameworkRef.Name,
				Standard: refName(b.StandardRef), Compute: refName(b.ComputeRef), Deployment: refName(b.DeploymentRef)}
			res.Choices = factoryv1beta1.UnitChoices{Bundle: bundle.Name, Framework: res.Bundle.Framework,
				Standard: res.Bundle.Standard, Compute: res.Bundle.Compute, Deployment: res.Bundle.Deployment}
		} else {
			missing = append(missing, "Bundle "+spec.BundleRef.Name)
		}
	}

	for _, c := range model.BundleChoices(model.Bundle{Framework: res.Choices.Framework,
		Standard: res.Choices.Standard, Compute: res.Choices.Compute, Deployment: res.Choices.Deployment}) {
		obj := sideObject(objs, c.Side, c.Name)
		if obj == nil {
			missing = append(missing, c.Side+" "+c.Name)
			continue
		}
		entry := CatalogEntry(c.Side, obj)
		res.Entries = append(res.Entries, entry)
		if c.Side == model.SideStandard {
			res.Standard = &entry
		}
	}

	// Connectors are the ones the Unit names.
	res.Connectors = ConnectorNames(unit)
	for _, name := range res.Connectors {
		connector := Find(objs.Connectors, name)
		if connector == nil {
			missing = append(missing, "Connector "+name)
			continue
		}
		res.Entries = append(res.Entries, CatalogEntry(model.SideConnector, connector))
	}
	// The Problem's Domains render last, sorted by name (docs/plans/done/domains.md).
	for _, name := range DomainNames(problem) {
		domain := Find(objs.Domains, name)
		if domain == nil {
			missing = append(missing, "Domain "+name)
			continue
		}
		res.Entries = append(res.Entries, CatalogEntry(model.SideDomain, domain))
		res.Domains = append(res.Domains, name)
	}
	return res, missing
}

// sideObject is the catalog entry of side called name, or nil.
func sideObject(objs Objects, side, name string) metav1.Object {
	var obj metav1.Object
	switch side {
	case model.SideFramework:
		if p := Find(objs.Frameworks, name); p != nil {
			obj = p
		}
	case model.SideStandard:
		if p := Find(objs.Standards, name); p != nil {
			obj = p
		}
	case model.SideCompute:
		if p := Find(objs.Computes, name); p != nil {
			obj = p
		}
	case model.SideDeployment:
		if p := Find(objs.Deployments, name); p != nil {
			obj = p
		}
	}
	return obj
}

// Check is the first of the business rules the Unit's resolved choices
// break, in the order the reconciler reports them, or nil.
func Check(unit *factoryv1beta1.Unit, res Resolved) error {
	choices := res.Choices
	err := model.CheckChoices(string(unit.Spec.Type), res.Entries)
	if err == nil {
		err = model.CheckStandard(choices.Framework, res.Standard)
	}
	if err == nil {
		err = model.CheckWiring(choices.Framework, res.Entries)
	}
	if err == nil {
		err = model.CheckDeploysItself(FrameworkEntry(res.Entries), string(unit.Spec.Type), choices.Compute,
			choices.Deployment)
	}
	return model.InBundle(choices.Bundle, err)
}

// Checks is when CI runs the full check in the Unit's repository
// (model.EffectiveChecks).
func (r Resolved) Checks(unit *factoryv1beta1.Unit) string {
	return model.EffectiveChecks(string(unit.Spec.Checks), r.Standard != nil && r.Standard.ChecksBeforeRelease)
}

// DomainNames are a Problem's Domains, sorted and unique: its
// spec.domainRefs, else the ones a round picked; none for a nil Problem.
func DomainNames(problem *factoryv1beta1.Problem) []string {
	if problem == nil {
		return nil
	}
	names := slices.Clone(problem.Spec.DomainRefs)
	if len(names) == 0 {
		names = slices.Clone(problem.Status.Domains)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// ConnectorNames are the Connectors a Unit names, sorted and unique.
func ConnectorNames(unit *factoryv1beta1.Unit) []string {
	names := slices.Clone(unit.Spec.ConnectorRefs)
	slices.Sort(names)
	return slices.Compact(names)
}

// CatalogEntry converts any of the six catalog kinds into a model.CatalogEntry.
func CatalogEntry(side string, obj metav1.Object) model.CatalogEntry {
	var spec factoryv1beta1.CatalogEntrySpec
	var frameworks, wiredBy []string
	var checksBeforeRelease, deploysItself, readsOperations, signedCalls, releasesFiles bool
	switch o := obj.(type) {
	case *factoryv1beta1.Framework:
		spec = o.Spec.CatalogEntrySpec
		deploysItself = o.Spec.DeploysItself
		readsOperations = o.Spec.ReadsOperations
		signedCalls = o.Spec.SignedCalls
		releasesFiles = o.Spec.ReleasesFiles
	case *factoryv1beta1.Standard:
		spec = o.Spec.CatalogEntrySpec
		frameworks = o.Spec.SupportedFrameworks
		checksBeforeRelease = o.Spec.ChecksBeforeRelease
	case *factoryv1beta1.Compute:
		spec = o.Spec
	case *factoryv1beta1.Deployment:
		spec = o.Spec
	case *factoryv1beta1.Connector:
		spec = o.Spec.CatalogEntrySpec
		wiredBy = o.Spec.WiredBy
	case *factoryv1beta1.Domain:
		// No supportedTypes: what a system is about doesn't depend on a
		// Unit's type.
		spec = factoryv1beta1.CatalogEntrySpec{DisplayName: o.Spec.DisplayName, Description: o.Spec.Description,
			Template: o.Spec.Template}
	}
	supported := make([]string, 0, len(spec.SupportedTypes))
	for _, t := range spec.SupportedTypes {
		supported = append(supported, string(t))
	}
	return model.CatalogEntry{
		Side:                side,
		Name:                obj.GetName(),
		Description:         spec.Description,
		SupportedTypes:      supported,
		TemplateURL:         spec.Template.URL,
		TemplateRef:         spec.Template.Ref,
		TemplatePath:        spec.Template.Path,
		SupportedFrameworks: frameworks,
		WiredBy:             wiredBy,
		ChecksBeforeRelease: checksBeforeRelease,
		DeploysItself:       deploysItself,
		ReadsOperations:     readsOperations,
		Shared:              obj.GetAnnotations()[factoryv1beta1.AnnotationSharedTemplate] != "",
		GuidesAccepted:      obj.GetAnnotations()[factoryv1beta1.AnnotationGuidesAccepted],
		SignedCalls:         signedCalls,
		ReleasesFiles:       releasesFiles,
	}
}

// ErrGuidesNotAccepted is a shared template whose agent guides are not the
// ones a person said yes to (#816).
var ErrGuidesNotAccepted = errors.New("its agent guides are not the ones a person accepted")

// CheckGuides refuses the files of a shared template at its entry's ref when
// a person hasn't said yes to the agent guides among them: the ref was moved
// by hand, or the yes was never given. An entry that isn't from a list is its
// author's own word, and passes.
func CheckGuides(entry model.CatalogEntry, files scaffold.Tree) error {
	if !entry.Shared && entry.GuidesAccepted == "" {
		return nil
	}
	digest := scaffold.GuidesDigest(scaffold.Layer{Side: entry.Side, Name: entry.Name, Files: files})
	if digest == entry.GuidesAccepted {
		return nil
	}
	return fmt.Errorf("%w at %s: read them and accept them with thopus templates add", ErrGuidesNotAccepted,
		entry.TemplateRef)
}

// FrameworkEntry is the Framework's entry among a Unit's resolved
// entries, which start with it. A Unit that adopts its repository may
// name no Framework (#60): its entries then start with another side, or are
// none, and the entry is the zero one, a Framework that deploys nothing
// itself and reads no operations.
func FrameworkEntry(entries []model.CatalogEntry) model.CatalogEntry {
	if len(entries) == 0 || entries[0].Side != model.SideFramework {
		return model.CatalogEntry{}
	}
	return entries[0]
}

// FetchLayers fetches every resolved entry's template at its pinned ref, in
// layer order. The GitProvider's credentials are used for templates on the
// same host. A shared template's whose agent guides nobody accepted fails
// (CheckGuides).
func FetchLayers(ctx context.Context, fetcher TemplateFetcher, res Resolved) ([]scaffold.Layer, error) {
	layers := make([]scaffold.Layer, 0, len(res.Entries))
	for _, entry := range res.Entries {
		var creds *ports.Credentials
		if ports.SameHost(URL(res.Provider), entry.TemplateURL) {
			creds = &res.Credentials
		}
		files, err := fetcher.FetchTemplate(ctx, entry.TemplateURL, entry.TemplateRef, entry.TemplatePath, creds)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", entry.Side, entry.Name, err)
		}
		if err := CheckGuides(entry, files); err != nil {
			return nil, fmt.Errorf("%s %s: %w", entry.Side, entry.Name, err)
		}
		layers = append(layers, scaffold.Layer{Side: entry.Side, Name: entry.Name, Ref: entry.TemplateRef, Files: files})
	}
	return layers, nil
}

// Render is a Unit's first commit: what its templates render with, what
// they render, and the commit's message.
type Render struct {
	Input   scaffold.Input
	Result  scaffold.Result
	Message string
}

// Settings are what an operator renders every scaffold with: its flags.
type Settings struct {
	// CIImages are the toolchain images a GitHub check falls back to (#284).
	CIImages model.CIImages
	// Options are the parts of a scaffold the operator owns.
	Options scaffold.Options
}

// Build renders the Unit's first commit from its layers: unit is
// the Unit as the scaffold reads its choices (its status.bundle the
// resolved one), ci its repository's CI system, repo its repository, whose
// npm scope its npm package is named under and whose Go module prefix its
// module path is below (ports.Repository), and license the license it
// carries (License).
func Build(unit *factoryv1beta1.Unit, res Resolved, layers []scaffold.Layer, ci model.CI, repo ports.Repository,
	license scaffold.License, settings Settings) (Render, error) {
	in := ScaffoldInput(unit, ci, res.Connectors, res.Domains, res.Checks(unit),
		settings.CIImages.OrDefault(), Operations(unit), repo, license)
	result, err := scaffold.Build(in, layers, settings.Options)
	if err != nil {
		return Render{}, err
	}
	return Render{Input: in, Result: result,
		Message: scaffold.CommitMessage(in, result.ScaffoldedFrom, res.Connectors)}, nil
}

// BuildInFolder renders the first commit of a shared repository whose first
// Unit is unit, with root, or, without, what a later Unit's pull request
// brings into it (scaffold.BuildInFolder). units are the repository's Units,
// unit among them. The message is the commit's, or the pull request's.
func BuildInFolder(unit *factoryv1beta1.Unit, res Resolved, layers []scaffold.Layer, ci model.CI,
	repo ports.Repository, license scaffold.License, settings Settings, units []scaffold.RepositoryUnit,
	root bool) (Render, error) {
	in := ScaffoldInput(unit, ci, res.Connectors, res.Domains, res.Checks(unit),
		settings.CIImages.OrDefault(), Operations(unit), repo, license)
	result, err := scaffold.BuildInFolder(in, layers, settings.Options, units, root)
	if err != nil {
		return Render{}, err
	}
	return Render{Input: in, Result: result,
		Message: scaffold.CommitMessage(in, result.ScaffoldedFrom, res.Connectors)}, nil
}

// ScaffoldInput is what every template of the Unit renders with. ci is
// the CI system its repository runs, connectors are the unique Connector
// names, sorted, checks is when CI runs the full check
// (model.EffectiveChecks), ops its operations block, the defaults filled in,
// and repo the Unit's repository: its NpmScope is the scope the npm
// package is named under (empty means ports.DefaultNpmScope), and its
// GoPrivate where the Go module path is (model.GoModulePath).
// license is the license the repository carries (License); a caller
// that only writes a message passes none. images are the toolchain images a
// GitHub check falls back to (#284): the operator's for what a scaffold, an
// adoption or an update brings, the recorded ones for what the repository's
// files are at.
func ScaffoldInput(unit *factoryv1beta1.Unit, ci model.CI, connectors, domains []string,
	checks string, images model.CIImages, ops model.Operations, repo ports.Repository, license scaffold.License) scaffold.Input {
	npmScope := repo.NpmScope
	if npmScope == "" {
		npmScope = ports.DefaultNpmScope
	}
	name := repo.Name
	if name == "" {
		name = unit.Name
	}
	if p := unit.Path(); p != "" {
		// Go finds a module in a folder of its repository at that path.
		name += "/" + p
	}
	choices := unit.Choices()
	return scaffold.Input{
		CI:          ci,
		Project:     unit.Namespace,
		Problem:     unit.Spec.ProblemRef.Name,
		Path:        unit.Path(),
		Unit:        unit.Name,
		DisplayName: unit.Spec.DisplayName,
		Description: unit.Spec.Description,
		Type:        string(unit.Spec.Type),
		Framework:   choices.Framework,
		Standard:    choices.Standard,
		Compute:     choices.Compute,
		Deployment:  choices.Deployment,
		Bundle:      choices.Bundle,
		Connectors:  connectors,
		Domains:     domains,
		// Recorded with the scaffold, so a later update renders the same.
		AWSFunctions: unit.Status.AWSFunctions,
		Checks:       checks,
		Operations:   ops,
		NpmScope:     npmScope,
		GoModule:     model.GoModulePath(repo.GoPrivate, unit.Namespace, unit.Name, name),
		License:      license,
		CIImages:     images,
	}
}

// License is the license the Unit's repository carries: its own
// spec.license, else its Project's (#1788). With no Project only the
// Unit's counts, with the namespace, the Project's name, as the holder.
func License(unit *factoryv1beta1.Unit, project *factoryv1beta1.Project, now time.Time) scaffold.License {
	var spec factoryv1beta1.ProjectSpec
	if project != nil {
		spec = project.Spec
	}
	return scaffold.ResolveLicense(string(unit.Spec.License), string(spec.License), spec.DisplayName,
		unit.Namespace, now)
}

// OperationsChoices is spec.operations as model reads it; nil leaves every
// field out.
func OperationsChoices(spec *factoryv1beta1.OperationsSpec) model.OperationsChoices {
	var c model.OperationsChoices
	if spec == nil {
		return c
	}
	if b := spec.Backups; b != nil {
		c.RetentionDays, c.CopyToRegion = b.RetentionDays, b.CopyToRegion
	}
	if r := spec.Recovery; r != nil {
		c.RPO, c.RTO = r.RPO, r.RTO
	}
	if a := spec.Alerts; a != nil {
		c.Email = a.Email
	}
	return c
}

// Operations is the Unit's operations block, the defaults filled in.
func Operations(unit *factoryv1beta1.Unit) model.Operations {
	return model.ResolveOperations(OperationsChoices(unit.Spec.Operations))
}

// CI is the CI system of a GitProvider's Git host: the host's own, since no
// GitProvider names another yet.
func CI(gp *factoryv1beta1.GitProvider) (model.CI, error) {
	ci, err := model.HostCI(string(gp.Spec.Provider))
	if err != nil {
		return model.CI{}, fmt.Errorf("GitProvider %s: %w", gp.Name, err)
	}
	return ci, nil
}

// Packages is a GitProvider's spec.packages as the Provider's settings:
// the registries it names, with "" for each it leaves to the host's own.
// The tokens are not here.
func Packages(gp *factoryv1beta1.GitProvider) ports.Packages {
	var p ports.Packages
	if gp.Spec.Packages == nil {
		return p
	}
	if npm := gp.Spec.Packages.NPM; npm != nil {
		p.NpmScope, p.NpmRegistry = npm.Scope, npm.Registry
	}
	if pypi := gp.Spec.Packages.PyPI; pypi != nil {
		p.PyPIIndex, p.PyPIUpload = pypi.Index, pypi.Upload
	}
	return p
}

// URL is the GitProvider's address, its default filled in: github.com for
// a github provider that names none (#81).
func URL(gp *factoryv1beta1.GitProvider) string {
	return model.ProviderURL(string(gp.Spec.Provider), gp.Spec.URL)
}

// Config is how to reach the GitProvider's host with creds.
func Config(gp *factoryv1beta1.GitProvider, creds ports.Credentials) ports.Config {
	return ports.Config{
		Kind:        string(gp.Spec.Provider),
		URL:         URL(gp),
		Owner:       gp.Spec.Owner,
		Credentials: creds,
		Packages:    Packages(gp),
	}
}

// RepoDescription is the description a Unit's repository is made with.
func RepoDescription(unit *factoryv1beta1.Unit) string {
	if unit.Spec.Description != "" {
		return unit.Spec.Description
	}
	if unit.Spec.DisplayName != "" {
		return unit.Spec.DisplayName
	}
	return fmt.Sprintf("The %s %s of %s", unit.Name, unit.Spec.Type, unit.Spec.ProblemRef.Name)
}

// Rule is the rule a Unit's main is protected with: ci's check contexts
// and the paths no agent may change, the platform's for ci and
// standardPaths, its Standard's (model.AgentProtectedPaths). It is the one
// place the rule is built: the operator's protectRepository and
// protectAdopted put what it returns.
func Rule(ci model.CI, standardPaths []string) ports.BranchRule {
	return ports.BranchRule{StatusContexts: ci.CheckContexts,
		ProtectedPaths: model.AgentProtectedPaths(ci, standardPaths)}
}

// SharedIdentityPaths are the .thopus.yaml files of the Units of units that
// share unit's repository, each in its folder: the operator's files that
// the repository's one branch rule keeps from agents beside the root's
// (#270). A Unit at its repository's root has none.
func SharedIdentityPaths(unit *factoryv1beta1.Unit, units []factoryv1beta1.Unit) []string {
	if unit.Path() == "" {
		return nil
	}
	var out []string
	for i := range units {
		if u := &units[i]; u.Repository() == unit.Repository() && u.Path() != "" {
			out = append(out, scaffold.UnitIdentityPath(u.Path()))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// SharedStandardPaths are the paths a Standard protects, standardPaths, in
// the folders of the Units of units that share unit's repository: each of
// them has the Standard's files its tools read there (model.StandardAtRoot,
// #659), and its agents' guides, protected whatever the Standard names
// (model.FolderProtectedPaths, #660). A Unit at its repository's root, or
// with no Standard, has none.
func SharedStandardPaths(unit *factoryv1beta1.Unit, units []factoryv1beta1.Unit, ci model.CI,
	standardPaths []string) []string {
	if unit.Path() == "" || unit.Choices().Standard == "" {
		return nil
	}
	var out []string
	for i := range units {
		u := &units[i]
		if u.Repository() != unit.Repository() || u.Path() == "" {
			continue
		}
		for _, p := range model.FolderProtectedPaths() {
			out = append(out, u.Path()+"/"+p)
		}
		for _, p := range standardPaths {
			if !model.StandardAtRoot(ci, p) {
				out = append(out, u.Path()+"/"+p)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func refName(ref *factoryv1beta1.LocalRef) string {
	if ref == nil {
		return ""
	}
	return ref.Name
}
