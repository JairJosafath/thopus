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

package v1beta1

// LocalRef names an object of a known kind in the same namespace.
// There are no references across namespaces: reuse is by copying.
type LocalRef struct {
	// name of the referenced object.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +required
	Name string `json:"name"`
}

// License is the SPDX id of a license the operator holds the text of, the
// set a Project's or a Unit's spec.license may name. The scaffold writes
// that text as the repository's LICENSE (docs/design.md, "Write LICENSE");
// the schema refuses any other id at admission. Adding one is its text under
// internal/scaffold/licenses and an entry here.
// +kubebuilder:validation:Enum=MIT;Apache-2.0;BSD-2-Clause;BSD-3-Clause;ISC;0BSD;MPL-2.0;GPL-2.0-only;GPL-3.0-only;LGPL-3.0-only;AGPL-3.0-only;Unlicense
type License string

// UnitType is the fixed list of application shapes a Unit can take.
// +kubebuilder:validation:Enum=static-site;service;job;worker;mobile-app;cli;extension;operator;function
type UnitType string

// Unit types.
const (
	UnitTypeStaticSite UnitType = "static-site"
	UnitTypeService    UnitType = "service"
	UnitTypeJob        UnitType = "job"
	UnitTypeWorker     UnitType = "worker"
	UnitTypeMobileApp  UnitType = "mobile-app"
	UnitTypeCLI        UnitType = "cli"
	UnitTypeExtension  UnitType = "extension"
	UnitTypeOperator   UnitType = "operator"
	UnitTypeFunction   UnitType = "function"
)

// ReleaseCadence is how often a Crew's releases go out
// (docs/plans/done/release-cadence.md): each once it is done, or at a cut once a
// day or a week, which ships the work merged by then and carries the rest
// into the next release.
// +kubebuilder:validation:XValidation:rule="!has(self.weekday) || self.every == 'Week'",message="weekday needs every: Week"
type ReleaseCadence struct {
	// every is Release, to tag each release as soon as it is done; Day, to
	// cut the release in progress once a day at at; or Week, once a week on
	// weekday at at. A cut ships the work merged so far and moves the rest
	// to the next release. A merged issue labelled release/now cuts its
	// release at once.
	// +kubebuilder:validation:Enum=Release;Day;Week
	// +required
	Every string `json:"every"`

	// at is the time of day of the cut, HH:MM on a 24-hour clock, in
	// timeZone. Unset is 18:00.
	// +kubebuilder:validation:Pattern=`^([01][0-9]|2[0-3]):[0-5][0-9]$`
	// +kubebuilder:default="18:00"
	// +optional
	At string `json:"at,omitempty"`

	// timeZone is the IANA time zone at is in, such as Europe/Amsterdam;
	// daylight saving follows it. Unset is UTC. A name the operator can't
	// load leaves the Crew Ready=False, reason InvalidTimeZone, until it is
	// fixed.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +kubebuilder:default=UTC
	// +optional
	TimeZone string `json:"timeZone,omitempty"`

	// weekday is the day of a weekly cut, only with every: Week. Unset is
	// Friday.
	// +kubebuilder:validation:Enum=Monday;Tuesday;Wednesday;Thursday;Friday;Saturday;Sunday
	// +optional
	Weekday string `json:"weekday,omitempty"`
}

// TemplateSource points to a platform-managed template repository at a pinned ref.
type TemplateSource struct {
	// url of the template's Git repository.
	// +kubebuilder:validation:Pattern=`^https?://`
	// +required
	URL string `json:"url"`

	// ref is a tag or a full commit SHA, never a branch.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	// +required
	Ref string `json:"ref"`

	// path is a directory of the repository that holds the template, relative
	// to its root, such as domains/billing. The operator reads only that
	// subtree, at ref, with paths relative to it; files outside it are not
	// part of the template. Unset is the repository's root (#35).
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	// +kubebuilder:validation:XValidation:rule="!self.startsWith('/')",message="path is relative to the repository's root, not absolute"
	// +kubebuilder:validation:XValidation:rule="!self.endsWith('/') && !self.contains('//')",message="path has no trailing or doubled /"
	// +kubebuilder:validation:XValidation:rule="!self.matches('(^|/)[.][.]?(/|$)')",message="path has no . or .. segments"
	// +optional
	Path string `json:"path,omitempty"`
}

// CatalogEntrySpec is shared by the four catalog kinds: Framework, Compute,
// Deployment and Connector. Each is one side of a Unit.
type CatalogEntrySpec struct {
	// displayName is a human-friendly name.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// description says what this entry adds to a Unit.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// supportedTypes lists the Unit types this entry can scaffold.
	// +kubebuilder:validation:MinItems=1
	// +listType=set
	// +required
	SupportedTypes []UnitType `json:"supportedTypes"`

	// template is the repository and pinned ref to scaffold from.
	// +required
	Template TemplateSource `json:"template"`
}

// Condition types used across the story kinds.
const (
	// ConditionReferencesResolved is True when every object named in spec exists.
	ConditionReferencesResolved = "ReferencesResolved"
	// ConditionChoicesValid is True when every catalog entry supports the Unit type.
	ConditionChoicesValid = "ChoicesValid"
	// ConditionRepositoryCreated is True when the Unit's repository exists.
	ConditionRepositoryCreated = "RepositoryCreated"
	// ConditionScaffolded is True when the initial commit is pushed.
	ConditionScaffolded = "Scaffolded"
	// ConditionApplied is True when every Connector a Unit names was part of its scaffold.
	ConditionApplied = "Applied"
	// ConditionStandardUpdated is True when a Unit's Standard files are at
	// its Standard's ref; False with reason FilesBehind while some an update
	// left out wait on a person.
	ConditionStandardUpdated = "StandardUpdated"
	// ConditionBundleCurrent is True when a Ready Unit's Bundle still
	// names the entries it scaffolded from; False with reason BundleChanged
	// listing the sides that differ, or saying the Bundle is gone. A changed
	// Bundle is reported, never applied. Absent on a Unit naming its sides.
	ConditionBundleCurrent = "BundleCurrent"
	// ConditionProtected, on a Unit that adopts its repository with no
	// Standard, is True when the default branch requires the Unit's
	// check contexts, and False, reason NoMatchingCheck, while its head
	// reports no check for one of them: no agent works on the repository
	// until it does (docs/design.md, "Adopting a repository").
	ConditionProtected = "Protected"

	// ConditionChecksApplied is True when a Unit's Standard runs its CI's
	// full check when the Unit's spec.checks asks, and its repository's CI
	// already does; False with the update in flight or its stop while not.
	ConditionChecksApplied = "ChecksApplied"
	// ConditionDomainsApplied is True when a Ready Unit's system names the
	// Domains the Unit was scaffolded with; False with reason
	// AddedAfterScaffold listing the names added and removed since (a Domain is
	// written once, at the scaffold). Absent when the system names none and
	// none was scaffolded.
	ConditionDomainsApplied = "DomainsApplied"
	// ConditionOperationsApplied is True when a scaffolded Unit's
	// spec.operations is the block its repository's infra/operations.ts was
	// last rendered with; False with reason Updating while the pull request
	// that renders a changed block waits for CI, or with why it stopped.
	ConditionOperationsApplied = "OperationsApplied"
	// ConditionAWSFunctionsConnected is True when a Ready Unit in a cluster has,
	// at each argoCD target it ships to, the address and the role of every
	// function on AWS it uses; False with why it can't call one yet, or at all
	// (the reasons are internal/model's AWSFunctionsCondition). Absent when it
	// uses none.
	ConditionAWSFunctionsConnected = "AWSFunctionsConnected"
	// ConditionDeployed is True when each entry of a Ready Unit's
	// spec.deploy runs its wanted version; False with the first reason that
	// holds, in the order of internal/model's DeployedCondition.
	ConditionDeployed = "Deployed"
	// ConditionImagePublished is True on a Unit whose Deployment builds an
	// image when its newest release's image is pushed to the owner's
	// registry; False with status.image's state as the reason.
	ConditionImagePublished = "ImagePublished"
	// ConditionTestEnvironments is True when the project has every
	// TestEnvironment a Unit's Standard and Framework ask for; False
	// with reason NotInProject naming the ones it lacks, whose runs go on
	// without them. Absent when neither asks for one.
	ConditionTestEnvironments = "TestEnvironments"
	// ConditionImageRunner is, on a Unit whose release builds a container
	// image on the project's own CI runners, True when one registered to the
	// GitProvider's owner takes the label image; False with reason
	// NoImageRunner while none does, so the release would wait. Absent for
	// any other Unit.
	ConditionImageRunner = "ImageRunner"
	// ConditionImageBuildable is, on a Unit whose Deployment is
	// k8s-manifests, True once main has the Dockerfile its release builds the
	// image from; False with reason NoDockerfile while it has none, as when
	// the template knows no Dockerfile for the Framework and the Framework
	// brought none. Absent for any other Unit.
	ConditionImageBuildable = "ImageBuildable"
)

// Condition reasons.
const (
	ReasonResolved             = "Resolved"
	ReasonNotFound             = "NotFound"
	ReasonValid                = "Valid"
	ReasonUnsupportedType      = "UnsupportedType"
	ReasonUnsupportedFramework = "UnsupportedFramework"
	ReasonUnsupportedCI        = "UnsupportedCI"
	ReasonDeploysItself        = "DeploysItself"
	ReasonNotWired             = "NotWired"
	ReasonCreated              = "Created"
	ReasonScaffolding          = "Scaffolding"
	// ReasonSettling: a new Unit waits out the scaffold's settle window,
	// so what is applied with it is there when it scaffolds (#43).
	ReasonSettling       = "Settling"
	ReasonScaffolded     = "Scaffolded"
	ReasonFailed         = "Failed"
	ReasonGitError       = "GitError"
	ReasonForeignCommits = "ForeignCommits"
	// ReasonNothingToAdopt: the Unit has spec.adopt set but its
	// repository has no commits; there is nothing to take over.
	ReasonNothingToAdopt = "NothingToAdopt"
	// ReasonNoDefaultBranch: an adopted repository has commits but no main
	// branch to read the identity and the Standard's files from; rename its
	// default branch to main before adopting it.
	ReasonNoDefaultBranch = "NoDefaultBranch"
	// ReasonIdentityMismatch: an adopted repository's main has no
	// .thopus.yaml, or one naming another project or Unit.
	ReasonIdentityMismatch = "IdentityMismatch"
	// ReasonWaitingForFile: the Unit its Problem's spec.adopt asked for waits
	// for the .thopus.yaml that says this project may work in the repository.
	// Nothing touches the repository meanwhile.
	ReasonWaitingForFile = "WaitingForFile"
	// ReasonStandardFilesDiffer: the pull request that brought a Standard's
	// files into an adopted repository merged, and main still holds a file
	// the Standard protects with other content than the Standard renders for
	// this Unit at its ref (StandardUpdated; #97).
	ReasonStandardFilesDiffer = "StandardFilesDiffer"
	// ReasonPullRequestOpen: the pull request that brings a Standard's files
	// into an adopted repository is open, and waits for a person to merge or
	// close it (StandardUpdated; #97).
	ReasonPullRequestOpen = "PullRequestOpen"
	ReasonLayerConflict   = "LayerConflict"
	// ReasonPlaceOverlaps: the Unit's folder is, holds or is inside the
	// folder of a Unit that took its repository first (#270).
	ReasonPlaceOverlaps = "PlaceOverlaps"
	// ReasonStackDiffers: the Unit shares a repository with a Unit that
	// took it first, and names another Problem, GitProvider, Standard or
	// Deployment (#270).
	ReasonStackDiffers = "StackDiffers"
	// ReasonNotShared: a Unit in a folder names a repository that holds no
	// shared repository's .thopus.yaml of its Problem, such as a Unit's own
	// repository (#270).
	ReasonNotShared = "NotShared"
	// ReasonSharedRepository: the Unit shares its repository, whose
	// Standard files at the root another Unit's Standard updates keep
	// (StandardUpdated; #270).
	ReasonSharedRepository = "SharedRepository"
	// ReasonWaitingForRepository: the Unit's scaffold waits for a Unit that
	// took their shared repository first and is not scaffolded yet (#270).
	ReasonWaitingForRepository = "WaitingForRepository"
	// ReasonMoving: a move a Problem's round asked for changed the Unit's
	// place, and the operator scaffolds the new place (docs/plans/done/reshape.md).
	ReasonMoving = "Moving"
	// ReasonBundleChanged: the Bundle a Ready Unit scaffolded from now
	// names other entries, or is gone; the Unit keeps what it has.
	ReasonBundleChanged = "BundleChanged"
	// ReasonDomainNotMarkdown: a Domain's template renders a file that is not
	// Markdown; a Domain holds only *.md files. The message names the file.
	ReasonDomainNotMarkdown = "DomainNotMarkdown"
	// ReasonDomainNoReadme: a Domain's template renders no README.md, the
	// index the Standards' guides point at.
	ReasonDomainNoReadme = "DomainNoReadme"
	ReasonUnpinnedRef    = "UnpinnedRef"
	// ReasonGuidesNotAccepted: a shared template's agent guides are not the
	// ones a person said yes to; the message names the entry (#816).
	ReasonGuidesNotAccepted = "GuidesNotAccepted"
	// ReasonTemplatePathNotFound: a catalog entry's template.path is no
	// directory of its repository at the pinned ref; the message names the
	// path and the ref (#35).
	ReasonTemplatePathNotFound = "TemplatePathNotFound"
	ReasonWaiting              = "WaitingForScaffold"
	ReasonAppliedAtScaffold    = "AppliedAtScaffold"
	ReasonAddedAfterScaffold   = "AddedAfterScaffold"
	ReasonUpToDate             = "UpToDate"
	ReasonUpdating             = "Updating"
	ReasonChecksFailed         = "ChecksFailed"
	ReasonUpdateClosed         = "UpdateClosed"
	ReasonUpdateRefused        = "UpdateRefused"
	ReasonFilesBehind          = "FilesBehind"
	// ReasonChecksLeftOut: an update that changes the Unit's checks would
	// leave out a file the change of checks writes, changed in the repository
	// since, so it isn't opened and the checks stay as they are.
	ReasonChecksLeftOut = "ChecksLeftOut"
	// ReasonNoLightCheck: an update that changes the Unit's checks to
	// BeforeRelease waits, unopened, because the repository's Makefile has no
	// check-light target for each change's light check to run; it is planned
	// again every pass, so adding the target lets it through.
	ReasonNoLightCheck = "NoLightCheck"
	// ReasonStandardRunsFullChecks: the Unit asks for checks BeforeRelease
	// and its Standard can't, so CI runs the full check on every change.
	ReasonStandardRunsFullChecks = "StandardRunsFullChecks"
	// ReasonEveryChange and ReasonBeforeRelease: ChecksApplied is True, and CI
	// runs the full check on every change, or only before a release.
	ReasonEveryChange   = "EveryChange"
	ReasonBeforeRelease = "BeforeRelease"
	// ReasonPending: ChecksApplied is False while the Standard update that brings
	// the Unit's checks to its repository hasn't merged yet.
	ReasonPending = "Pending"
	// ReasonChangedAfterScaffold: OperationsApplied is False because the
	// Unit's spec.operations changed after its scaffold and the operator
	// can't carry the change to its repository: its Framework says it reads
	// the block but renders no infra/operations.ts. A Task changes the file.
	ReasonChangedAfterScaffold = "ChangedAfterScaffold"
	// ReasonAdoptedRepository: OperationsApplied is False because the
	// Unit's spec.operations changed after it adopted its repository
	// (spec.adopt). The factory never scaffolded that repository, so it can't
	// know whether its infra/operations.ts is one it can render again; a Task
	// changes the file (#1909).
	ReasonAdoptedRepository = "AdoptedRepository"
	// ReasonNotReadByFramework: OperationsApplied is False because
	// spec.operations is set on a Unit whose Framework doesn't read the
	// block (readsOperations is not set), so its repository has none of it;
	// a Task changes the repository. A Unit scaffolded before the
	// factory kept the block counts as not read. Without a block, such a
	// Unit has no OperationsApplied condition.
	ReasonNotReadByFramework = "NotReadByFramework"
	// ReasonUpdateMerged: OperationsApplied is True because the operations
	// update that renders spec.operations into infra/operations.ts merged; the
	// message names the commit.
	ReasonUpdateMerged = "UpdateMerged"
)

// Labels the operator sets so a resource can be found by its ancestors.
const (
	LabelProject = "factory.thopus.io/project"
	LabelUnit    = "factory.thopus.io/unit"
	// LabelProblem names the Problem an object belongs to or came from.
	LabelProblem = "factory.thopus.io/problem"
	// LabelProblemRound is the Problem round an object came from, or a Plan Task plans.
	LabelProblemRound = "factory.thopus.io/problem-round"
	// LabelProblemRoundKind on a Plan Task is "tend" when its round is a tending
	// round: no new prompt, it decides the Problem's failed issues.
	LabelProblemRoundKind = "factory.thopus.io/problem-round-kind"
	// LabelProblemStep on a Plan Task is the step of its round's passes it does
	// (ProblemPassStep's step); the Task that makes the round's plan has none.
	LabelProblemStep = "factory.thopus.io/problem-step"
)

// ProblemRoundKindTend is LabelProblemRoundKind's value on a tending round's Plan Task.
const ProblemRoundKindTend = "tend"

// Shared credentials: the operator copies Secrets from its own namespace into
// the project namespaces that opt in.
const (
	// LabelSharedSecrets on a Namespace, "true", opts it in. Only an admin or
	// the chart can label a Namespace, so a Project alone receives nothing.
	LabelSharedSecrets = "factory.thopus.io/shared-secrets" //nolint:gosec // a label's name, not a credential
	// LabelSharedFrom marks a Secret the operator copied, naming its source.
	// A Secret without it is the project's own, which the operator never touches.
	LabelSharedFrom = "factory.thopus.io/shared-from"
)

// What the settings grant makes (docs/plans/done/settings-in-the-ui.md, step 8).
const (
	// LabelMadeIn, "ui", is on each Secret and Namespace that a person makes with
	// the settings grant: the admission policies of config/policy hold them to it.
	LabelMadeIn = "factory.thopus.io/made-in"
	// MadeInUI is LabelMadeIn's one value.
	MadeInUI = "ui"
	// LabelPolicyProbe is on no object: each policy that bounds the settings
	// grant refuses an object that has it, in words the operator knows.
	LabelPolicyProbe = "factory.thopus.io/policy-probe"
	// AnnotationUISecretPrefix starts the annotations of a Project that list the
	// Secrets made with the settings grant, one each: the key ends in the
	// Secret's name up to its first dot, and the value is the whole name and,
	// once nothing names it, a space and since when.
	AnnotationUISecretPrefix = "ui-secrets.factory.thopus.io/" //nolint:gosec // an annotation's prefix, not a credential
	// UISecretPrefix starts the name of every Secret made with the grant.
	UISecretPrefix = "ui-"
)

// The Problem's verdict on a Plan Task's plan, written by the Problem on the Task.
const (
	// AnnotationPlanChecked is the commit of the plan the Problem checked.
	AnnotationPlanChecked = "factory.thopus.io/plan-checked"
	// AnnotationPlanRefusals are the Problem's reasons for refusing the checked
	// plan; absent when it accepted it.
	AnnotationPlanRefusals = "factory.thopus.io/plan-refusals"
	// AnnotationPlanAsks is the commit of an accepted plan that builds nothing and
	// only asks the person something. One an outside agent wrote then ends its
	// Task without a person's approval (#962). It frees no other plan: applying
	// demands the approval whatever stands here.
	AnnotationPlanAsks = "factory.thopus.io/plan-asks"
	// AnnotationPlanTries is how many tries a pass's Plan Task has, when that is
	// fewer than its Agent's maxRounds.
	AnnotationPlanTries = "factory.thopus.io/plan-tries"

	// AnnotationPlanFrom is the branch that holds the plan a pass's Plan Task
	// starts from.
	AnnotationPlanFrom = "factory.thopus.io/plan-from"
)

// AnnotationPausedBy on a Crew says who paused it: PausedByProblem when its
// Problem did, which then unpauses it on resume. A Crew without it was paused
// by hand and stays paused.
const AnnotationPausedBy = "factory.thopus.io/paused-by"

// PausedByProblem is AnnotationPausedBy's value on a Crew its Problem paused.
const PausedByProblem = "problem"

// AnnotationPause on the pod template of a running Task's Sandbox asks the
// run to pause at its next tool boundary; its value is the reason. It is the
// one thing the operator changes under a running agent: thopus-agent reads it
// through the downward API (agentrunner.PodInfoDir) and saves a clean
// checkpoint (docs/plans/done/self-hosting.md, step 12).
const AnnotationPause = "factory.thopus.io/pause"

// AnnotationProblemPublishReleases on a Crew a Problem made holds the JSON of the
// spec.publishReleases its Problem last wrote from a spec.releases entry
// (docs/plans/done/problem-release-target.md). A Crew whose spec.publishReleases
// differs from it was changed under the Problem and publishes nothing until the
// two agree. A Crew without it publishes where its own spec says.
const AnnotationProblemPublishReleases = "factory.thopus.io/problem-publish-releases"

// AnnotationProblemCrewDefaults on a Crew a Problem made records, as JSON, what
// its Problem last wrote there from spec.crewDefaults: a key of the approval
// rules, and the task budget. A field that still is what it records follows
// the Problem; one that a person set is no longer recorded, and is the Crew's
// own (docs/plans/done/crew-defaults.md).
const AnnotationProblemCrewDefaults = "factory.thopus.io/problem-crew-defaults"

// ConditionReleaseTarget on a Crew with AnnotationProblemPublishReleases says
// that its Problem sets where it publishes: True, reason
// ReasonReleaseTargetSetByProblem, while the two agree; False, reason
// ReasonReleaseTargetDiffers, while the Crew was changed under the Problem.
const ConditionReleaseTarget = "ReleaseTarget"

// Reasons of ConditionReleaseTarget, and of the Published condition of a
// held Crew.
const (
	ReasonReleaseTargetSetByProblem = "SetByProblem"
	ReasonReleaseTargetDiffers      = "DiffersFromProblem"
	ReasonTargetDiffersFromProblem  = "TargetDiffersFromProblem"
)

// The annotations of a catalog entry that came from a list of shared
// templates, as thopus templates add writes them (#816).
const (
	// AnnotationSharedTemplate is the template and version it is of, as
	// name@ref.
	AnnotationSharedTemplate = "factory.thopus.io/shared-template"
	// AnnotationSharedList is the list it was installed from.
	AnnotationSharedList = "factory.thopus.io/shared-list"
	// AnnotationGuidesAccepted is the digest of the agent guides a person said
	// yes to. The operator copies nothing of an entry that has it, or
	// AnnotationSharedTemplate, once its template's guides are others.
	AnnotationGuidesAccepted = "factory.thopus.io/guides-accepted"
	// AnnotationDraftedFor is the Problem, as its name and round, that a template
	// agents drafted was accepted in (#814).
	AnnotationDraftedFor = "factory.thopus.io/drafted-for"
)

// AnnotationTemplateList on a Project is the list of shared templates it
// reads: an https address or a file, or "none". Unset is the public one. The
// operator reads it before a round has a template drafted, unless it is a file.
const AnnotationTemplateList = "factory.thopus.io/template-list"

// AnnotationRetry, set or changed on a Failed Unit, makes the operator try
// to scaffold it again: after emptying its repository, for example. On a Project
// with a starter (condition Started) it runs that again, once per value, after the
// run under way.
const AnnotationRetry = "factory.thopus.io/retry"

// The operator puts these two on the pod of a starter's Job (spec.starter): the
// Project it is for. The install's CronJob hands them to its container as
// environment variables.
const (
	AnnotationStarterProject    = "factory.thopus.io/starter-project"
	AnnotationStarterProjectUID = "factory.thopus.io/starter-project-uid"
)

// AnnotationStandardTake and AnnotationStandardKeep, set on a Unit to the
// Standard ref its files are at, settle the files its Standard updates left
// out (status.standard.behind): take the Standard's version, or keep the
// repository's. An answer for another ref is ignored.
const (
	AnnotationStandardTake = "factory.thopus.io/standard-take"
	AnnotationStandardKeep = "factory.thopus.io/standard-keep"
)

// AnnotationRerunRelease, set or changed on a Crew whose last release's run
// Failed, makes the operator re-run that release's failed workflow runs, once
// per value; on a Crew whose next release its failed full check holds, it
// re-runs that check's failed runs first (#2028).
const AnnotationRerunRelease = "factory.thopus.io/rerun-release"

// AnnotationRunSchedule, set on a Crew to the name of one of its schedules,
// has that schedule file its issue now instead of at its next time (#72).
// The operator removes it once the issue is filed. While an issue of the
// schedule is still open, or the Crew is paused, the run waits and the
// annotation stays: the Crew's Scheduled condition says why.
const AnnotationRunSchedule = "factory.thopus.io/run-schedule"

// AnnotationAcceptRepository, set on a Crew to the GitHub id of its publish
// target, accepts that repository in place of the one the Crew published to
// before (status.publishTarget), which was deleted or renamed and a new one
// took its name. The operator records the id and removes the annotation.
const AnnotationAcceptRepository = "factory.thopus.io/accept-repository"

// CheckStatus is the combined state of the CI checks on one commit.
type CheckStatus struct {
	// commit is the SHA the checks ran on.
	// +optional
	Commit string `json:"commit,omitempty"`

	// state is pending, success, failure or error; empty until a check reports.
	// +optional
	State string `json:"state,omitempty"`

	// url links to the check run.
	// +optional
	URL string `json:"url,omitempty"`
}

// TokenUsage is what agent sessions used, in tokens, as the agents reported it.
type TokenUsage struct {
	// input are the prompt tokens that were neither read from nor written to
	// the cache.
	// +optional
	Input int64 `json:"input,omitempty"`

	// output are the tokens the agents wrote.
	// +optional
	Output int64 `json:"output,omitempty"`

	// cacheRead are the prompt tokens read from the cache.
	// +optional
	CacheRead int64 `json:"cacheRead,omitempty"`

	// cacheWrite are the prompt tokens written to the cache.
	// +optional
	CacheWrite int64 `json:"cacheWrite,omitempty"`

	// largestSession is how large the largest agent session got: the prompt
	// of its biggest turn, in tokens.
	// +optional
	LargestSession int64 `json:"largestSession,omitempty"`

	// runsWithout counts the agent runs whose agent didn't report their
	// tokens; the other fields leave them out.
	// +optional
	RunsWithout int32 `json:"runsWithout,omitempty"`

	// sessionHandoffs counts the agent sessions that handed their work to a
	// fresh session.
	// +optional
	SessionHandoffs int32 `json:"sessionHandoffs,omitempty"`
}
