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

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// ProblemSpec is what a Problem's Units are for. With an idea it is planned:
// an app idea in plain words, the follow-up prompts that steer it, and the
// Agents that plan and build it. Without one it is written by hand, with its
// Units, and has no planner and no repository.
// +kubebuilder:validation:XValidation:rule="has(self.idea) == has(oldSelf.idea)",message="idea is set at creation or never: a Problem is planned or written by hand for good"
// +kubebuilder:validation:XValidation:rule="has(self.idea) || !(has(self.prompts) || has(self.releases) || has(self.requestSources) || has(self.contextChanges) || has(self.templateAnswer))",message="prompts, releases, requestSources, templateAnswer and contextChanges need an idea: a Problem written by hand has no planner"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.prompts) || size(oldSelf.prompts) == 0 || has(self.prompts)",message="prompts are append-only: an earlier prompt can't change or go"
// +kubebuilder:validation:XValidation:rule="(has(self.promptsRetired) ? self.promptsRetired : 0) >= (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)",message="promptsRetired only grows"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.prompts) ? (has(self.promptsRetired) ? self.promptsRetired : 0) <= (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0) : (((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) < 0 || (((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) <= size(oldSelf.prompts) && (has(self.prompts) ? size(self.prompts) : 0) >= size(oldSelf.prompts) - ((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) && oldSelf.prompts.all(i, p, i < ((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) || self.prompts[i - ((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0))] == p)))",message="prompts are append-only: only the oldest can go, each counted in promptsRetired, and an earlier prompt can't change"
// +kubebuilder:validation:XValidation:rule="!has(self.pauseRuns) || !self.pauseRuns || (has(self.paused) && self.paused)",message="pauseRuns needs paused: a Problem pauses its running Tasks only while its work is paused"
// +kubebuilder:validation:XValidation:rule="has(self.adopt) == has(oldSelf.adopt)",message="adopt is set at creation or never"
// +kubebuilder:validation:XValidation:rule="!(has(self.adopt) && has(self.idea))",message="adopt is for a Problem without an idea: a planned Problem's Units are its planner's"
type ProblemSpec struct {
	// idea says in plain words what the app is for and who uses it. With one,
	// a planner plans the Problem's Units in rounds, in the repository
	// problem-<name>; without one the Problem and its Units are written by
	// hand. It can't change; steer with prompts.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=4000
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="idea is immutable; add a prompt"
	// +optional
	Idea string `json:"idea,omitempty"`

	// adopt names a repository you have, for a crew to work on as it is: the
	// operator makes the Unit that adopts it and its Crew, both named after
	// it, once. Nothing touches the repository until its main holds the
	// .thopus.yaml that status.adoption.identity gives, which somebody who
	// may write there commits. It can't change, and not with an idea.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="adopt is immutable; the Unit's checkCommand and checkContexts can change"
	// +optional
	Adopt *ProblemAdopt `json:"adopt,omitempty"`

	// displayName is a human-friendly name, such as "Webshop".
	// +kubebuilder:validation:MaxLength=100
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// description says what the Problem is, for a person reading the list.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// domainRefs name the Domains the Problem is about, such as webshop. Each
	// of its Units is scaffolded with them under docs/agents/domain/.
	// +kubebuilder:validation:MaxItems=5
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=253
	// +listType=set
	// +optional
	DomainRefs []string `json:"domainRefs,omitempty"`

	// layout is how the planner lays the Problem's new Units out in
	// repositories: monorepo, where Units of one stack share a repository,
	// each in a folder named after it, or multirepo, where each has a
	// repository of its own. Unset is the Project's, else monorepo. A plan
	// whose new Units' places break it fails its round; a Unit made before
	// keeps its place.
	// +optional
	Layout Layout `json:"layout,omitempty"`

	// preferences are how the person likes this solution built, in plain
	// sentences, for the planner to follow. Unset are the Project's. The
	// planner may propose more it learned (status.preferenceProposals).
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=300
	// +listType=atomic
	// +optional
	Preferences []string `json:"preferences,omitempty"`

	// prompts are follow-ups in plain words, oldest first. A prompt is only
	// ever appended: an earlier one can't change. At most 50 are listed: the
	// write that appends to a full list retires the oldest planned ones in
	// the same write, dropping them and counting them in promptsRetired. The
	// UI does it for the person; the operator never writes the spec.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=51
	// +kubebuilder:validation:XValidation:rule="size(self) <= 50",message="a Problem lists at most 50 prompts: in the write that appends, drop the oldest prompts rounds have planned (status.promptsPlanned counts them) and raise promptsRetired by as many"
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=2000
	// +optional
	Prompts []string `json:"prompts,omitempty"`

	// promptsRetired is how many of the oldest prompts were taken out of
	// prompts once planned; it only grows. The status counts every prompt
	// ever written, retired ones included, so prompts[i] is prompt number
	// promptsRetired+i+1.
	// +kubebuilder:validation:Minimum=0
	// +optional
	PromptsRetired int32 `json:"promptsRetired,omitempty"`

	// contextChanges are changes a person makes to the open context without a
	// round, oldest first; at most 20 are listed. The operator makes each once,
	// as a commit of its own on the Problem repository's main, and
	// status.contextChanges says what came of it. One waits while a round is
	// being planned. An answered one may be dropped, and another appended; the
	// UI does both in one write.
	// +listType=map
	// +listMapKey=id
	// +kubebuilder:validation:MaxItems=20
	// +optional
	ContextChanges []ProblemContextChange `json:"contextChanges,omitempty"`

	// templateAnswer is a person's answer to the template in status.draft: may
	// it be installed, its agent guides included. Only a person writes it; the
	// admission policy refuses every ServiceAccount. An answer to another
	// digest than status.draft's counts for nothing.
	// +optional
	TemplateAnswer *ProblemTemplateAnswer `json:"templateAnswer,omitempty"`

	// agents names the Agents the Problem works with.
	// +kubebuilder:default={}
	// +optional
	Agents ProblemAgents `json:"agents,omitzero"`

	// gitProviderRef names the GitProvider that hosts the Problem's repository
	// and the repositories of the Units it plans.
	// +kubebuilder:default={name: gitea}
	// +optional
	GitProviderRef LocalRef `json:"gitProviderRef,omitzero"`

	// releases name the Units whose releases the person asks for, and the
	// GitHub repository each one's releases are published to. An entry turns
	// releases on for its Unit and sets the publishReleases of the Crew
	// the Problem made for it; removing it leaves that Crew as it is.
	// +listType=map
	// +listMapKey=unit
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.requests) || !has(a.requests.mode) || a.requests.mode == 'Off' || self.exists_one(b, has(b.requests) && has(b.requests.mode) && b.requests.mode != 'Off' && b.github.repository.lowerAscii() == a.github.repository.lowerAscii()))",message="at most one releases entry per GitHub repository may take requests: an issue is read once"
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.source) || self.all(b, b.unit == a.unit || !has(b.source) || b.github.repository.lowerAscii() != a.github.repository.lowerAscii() || !(a.source.path == '.' || b.source.path == '.' || a.source.path == b.source.path || a.source.path.startsWith(b.source.path + '/') || b.source.path.startsWith(a.source.path + '/'))))",message="two releases entries of one GitHub repository need source folders apart, neither inside the other"
	// +optional
	Releases []ProblemRelease `json:"releases,omitempty"`

	// requestSources are trackers the Problem takes requests from, besides the
	// GitHub issues of a releases repository (docs/plans/done/requests-and-chat.md,
	// decisions 12 to 15): a Linear team or a Jira project, where an open item
	// with the entry's label is a request.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.linear) || self.exists_one(b, has(b.linear) && b.linear.team.lowerAscii() == a.linear.team.lowerAscii()))",message="at most one request source per Linear team: an item is read once"
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.jira) || self.exists_one(b, has(b.jira) && (b.jira.site.lowerAscii() == a.jira.site.lowerAscii() || b.jira.cloudID.lowerAscii() == a.jira.cloudID.lowerAscii()) && b.jira.project.lowerAscii() == a.jira.project.lowerAscii()))",message="at most one request source per Jira site and project: an item is read once"
	// +optional
	RequestSources []ProblemRequestSource `json:"requestSources,omitempty"`

	// autopilot says whether the Problem tends its failed issues by itself, in
	// tending rounds with no new prompt (docs/plans/done/problem-autopilot.md):
	// Off tends nothing; Ask decides them and lists each answer under
	// status.needsYou for a prompt to confirm; On applies them. Unset is the
	// operator's default, Ask.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +optional
	Autopilot string `json:"autopilot,omitempty"`

	// parallel is how many issues each Crew the Problem made works on at once,
	// set on those Crews every reconcile, earlier rounds' included
	// (docs/plans/done/problem-parallel.md). Unset is the operator's default, 3.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	// +optional
	Parallel int32 `json:"parallel,omitempty"`

	// correctionTries is how often the planner may try to correct what the last
	// reading of a round's plan found wrong, the first try among them. More cost
	// more; what it can't correct goes along as a question. A plan in which
	// nothing is wrong takes none. Unset is the operator's default, 2. The
	// planner's maxRounds is the most either way.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	// +optional
	CorrectionTries int32 `json:"correctionTries,omitempty"`

	// paused stops the Problem's work in one step (docs/plans/done/upgrade-in-place.md):
	// while true, the Problem pauses every Crew it made, marking each with
	// factory.thopus.io/paused-by: problem, starts no new round (a new prompt waits)
	// and tends no failed issue; a planner Task already started runs to its
	// end. Set back to false, it unpauses only the Crews it marked, so a Crew
	// paused by hand stays paused. The Paused condition says what still runs.
	// +optional
	Paused bool `json:"paused,omitempty"`

	// pauseRuns, with paused, also pauses running Tasks at their next tool
	// boundary (docs/plans/done/self-hosting.md, step 12): the Problem sets pauseRuns
	// on the Crews it paused, as it does paused, and pauses its planner Task's
	// run. Unset, each paused run resumes where it stopped.
	// +optional
	PauseRuns bool `json:"pauseRuns,omitempty"`

	// releaseCadence is how often the apps' releases go out
	// (docs/plans/done/release-cadence.md): the Problem writes it onto every Crew it
	// made, every reconcile (a Crew it didn't make keeps its own), and under
	// Day or Week its rounds file every issue and taken suggestion of a
	// released app into the release in progress, so a day's work is one
	// release. every: Release keeps a release per round: fixes in the patch
	// release after the release in progress, other work in the next minor.
	// Unset is every: Day at 18:00 UTC.
	// +kubebuilder:default={every: Day}
	// +optional
	ReleaseCadence *ReleaseCadence `json:"releaseCadence,omitempty"`

	// crewDefaults are the approval rules and the task budget of the Crews the
	// Problem made (docs/design.md, "Crew defaults"): each new Crew starts with
	// them, and a change here reaches every Crew that has none of its own. A
	// Crew whose field a person set keeps it; clearing it there gives the Crew
	// these again. Unset, a Crew has the rules and the budget set on it alone.
	// +optional
	CrewDefaults ProblemCrewDefaults `json:"crewDefaults,omitzero"`

	// dailyBudgetUSD is the most the app's agent runs may cost in a UTC day, in
	// US dollars (docs/plans/done/daily-budget.md): the runs of all Tasks of its
	// Units, retries, triage, Benchmarks and Scorers included, and its
	// planner's. Once they cost that much no further run starts, reason
	// OverDailyBudget, until the next day or until this is raised; a run under
	// way goes on to its end. A run whose cost isn't known counts as free.
	// Unset means no daily budget.
	// +kubebuilder:validation:Minimum=1
	// +optional
	DailyBudgetUSD int32 `json:"dailyBudgetUSD,omitempty"`
}

// ProblemCrewDefaults is what a Crew the Problem made has where the Crew
// itself says nothing.
type ProblemCrewDefaults struct {
	// approval is the Crews' spec.approval: which changes wait for a person,
	// and which merge on CI alone. Paths start at the repository's root, so
	// where Units share a repository a pattern such as *migrations/* matches
	// the folder in every Unit, and migrations/ in none. For a Crew with no
	// rules under an app that has some, give the Crew the one rule
	// require: Reviewer.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=16
	// +optional
	Approval []ApprovalRule `json:"approval,omitempty"`

	// taskBudgetUSD is the Crews' spec.taskBudgetUSD: the most one Task's
	// agent runs may cost, in US dollars. Unset means no cap.
	// +kubebuilder:validation:Minimum=1
	// +optional
	TaskBudgetUSD int32 `json:"taskBudgetUSD,omitempty"`
}

// ProblemRelease is where a Unit's releases are published: the fields of a
// Crew's publishReleases, for the Crew the Problem made for the Unit.
type ProblemRelease struct {
	// unit names the Unit, a DNS label.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self.matches('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')",message="unit must be a DNS label: lowercase letters, digits and '-'"
	// +required
	Unit string `json:"unit"`

	// The GitHub repository, its token Secret in the Problem's namespace, and
	// the tag prefix, as in a Crew's publishReleases.
	CrewPublishReleases `json:",inline"`

	// requests says whether the Problem takes requests from the repository's
	// GitHub issues, and whose (docs/plans/done/problem-requests.md). Unset takes
	// none.
	// +optional
	Requests *ProblemRequests `json:"requests,omitempty"`
}

// ProblemRequests turns on requests from a releases repository's GitHub issues:
// an open issue whose author is in authors, or a member of one of teams,
// becomes input to a planning round, at once (On) or once a person accepts
// it (Ask). Every other issue is left alone.
// +kubebuilder:validation:XValidation:rule="(has(self.mode) && self.mode == 'Off') || (has(self.authors) && size(self.authors) > 0) || (has(self.teams) && size(self.teams) > 0)",message="requests need authors or teams unless mode is Off"
// +kubebuilder:validation:XValidation:rule="!has(self.accepted) || !has(self.declined) || !self.accepted.exists(n, n in self.declined)",message="an issue number can't be both accepted and declined"
type ProblemRequests struct {
	// mode is Off (the default), which reads no issue; Ask, where a request
	// waits in status.needsYou until its number is in accepted; or On, which
	// lets each request through when first seen.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +kubebuilder:default=Off
	// +optional
	Mode string `json:"mode,omitempty"`

	// authors are the GitHub logins whose issues are requests.
	// +listType=set
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=39
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9](-?[A-Za-z0-9])*$`
	// +optional
	Authors []string `json:"authors,omitempty"`

	// teams are GitHub teams, org/slug, whose members' issues are requests.
	// The token then needs Organization members read.
	// +listType=set
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=140
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9](-?[A-Za-z0-9])*/[A-Za-z0-9][A-Za-z0-9_-]*$`
	// +optional
	Teams []string `json:"teams,omitempty"`

	// accepted are the numbers of the issues a person let through, in Ask.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Accepted []int32 `json:"accepted,omitempty"`

	// declined are the numbers of the issues a person turned down; the Problem
	// says so on each and closes it.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Declined []int32 `json:"declined,omitempty"`
}

// ProblemRequestSource is a tracker a Problem takes requests from: exactly one of
// a Linear team and a Jira project, and a label. An open item of the team or
// project that carries the label is a request: the label is the door, so no
// authors or teams are offered (decision 13). The item becomes input to a
// planning round once a person accepts it (Ask), or at once (On).
// +kubebuilder:validation:XValidation:rule="has(self.linear) != has(self.jira)",message="a request source names exactly one of linear and jira"
// +kubebuilder:validation:XValidation:rule="!has(self.accepted) || !has(self.declined) || !self.accepted.exists(n, n in self.declined)",message="an item number can't be both accepted and declined"
type ProblemRequestSource struct {
	// name names the source, a DNS label. A request from it is named
	// <name>:<key> in status.needsYou and status.roundRequests, such as
	// product:ENG-412.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self.matches('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')",message="name must be a DNS label: lowercase letters, digits and '-'"
	// +required
	Name string `json:"name"`

	// linear is a Linear team and the label that makes its items requests.
	// +optional
	Linear *ProblemLinearSource `json:"linear,omitempty"`

	// jira is a Jira Cloud project and the label that makes its items
	// requests.
	// +optional
	Jira *ProblemJiraSource `json:"jira,omitempty"`

	// credentialsSecretRef names a Secret in the Problem's namespace that only
	// the operator reads: for Linear the key token, an API key; for Jira the
	// keys email and token, an Atlassian account's address and an API token
	// with the scopes read:jira-work, write:jira-work and read:jira-user.
	// +required
	CredentialsSecretRef LocalRef `json:"credentialsSecretRef"`

	// mode is Off, which reads no item; Ask (the default), where a request
	// waits in status.needsYou until its number is in accepted; or On, which
	// lets each request through when first seen, so whoever may label an
	// item puts its text before the planner.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +kubebuilder:default=Ask
	// +optional
	Mode string `json:"mode,omitempty"`

	// accepted are the numbers of the items a person let through, in Ask:
	// 412 for ENG-412.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Accepted []int32 `json:"accepted,omitempty"`

	// declined are the numbers of the items a person turned down; the Problem
	// says so on each and closes it.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Declined []int32 `json:"declined,omitempty"`
}

// ProblemLinearSource is a Linear team and a label.
type ProblemLinearSource struct {
	// team is the team's key, the prefix of its items' keys (ENG in ENG-412).
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_]+$`
	// +required
	Team string `json:"team"`

	// label is the name of the label that makes an item a request.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^\S(.*\S)?$`
	// +required
	Label string `json:"label"`
}

// ProblemJiraSource is a Jira Cloud project and a label. A scoped API token
// calls Atlassian's gateway with the site's cloud ID, never the site itself,
// so the entry names both.
type ProblemJiraSource struct {
	// site is the https address people open, such as
	// https://acme.atlassian.net, with no path; the factory's links point to it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:XValidation:rule="self.matches('^https://[A-Za-z0-9]([-A-Za-z0-9.]*[A-Za-z0-9])?(:[0-9]{1,5})?$')",message="site must be an https address with no path, such as https://acme.atlassian.net"
	// +required
	Site string `json:"site"`

	// cloudID is the site's ID at Atlassian, which a scoped token's address
	// holds: https://api.atlassian.com/ex/jira/<cloudID>.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9-]*$`
	// +required
	CloudID string `json:"cloudID"`

	// project is the project's key, the prefix of its items' keys (SHOP in
	// SHOP-412).
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z][A-Za-z0-9_]*$`
	// +required
	Project string `json:"project"`

	// label is the label that makes an item a request; a Jira label is one
	// word.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^\S+$`
	// +required
	Label string `json:"label"`

	// close says how the Problem closes an item, when the site's workflow or
	// resolutions differ from Jira's defaults.
	// +optional
	Close *ProblemJiraClosing `json:"close,omitempty"`
}

// ProblemJiraClosing is how a Problem closes a Jira item: as completed once its
// work is released, and as not planned once it is declined or skipped.
type ProblemJiraClosing struct {
	// completed is how an item is closed as completed. Unset takes the first
	// transition the item offers into a status of category Done, with the
	// resolution Done where the transition asks for one.
	// +optional
	Completed *ProblemJiraOutcome `json:"completed,omitempty"`

	// notPlanned is how an item is closed as not planned. Unset takes the
	// first transition the item offers into a status of category Done, with
	// the resolution Won't Do where the transition asks for one.
	// +optional
	NotPlanned *ProblemJiraOutcome `json:"notPlanned,omitempty"`
}

// ProblemJiraOutcome names the status a Jira item is moved to and the
// resolution it is given, as the site names them.
type ProblemJiraOutcome struct {
	// status is the name of a status of category Done the item is moved to.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Status string `json:"status,omitempty"`

	// resolution is the name of the resolution sent, where the transition's
	// screen takes one.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Resolution string `json:"resolution,omitempty"`
}

// ProblemAdopt is a repository you have and how it is checked.
type ProblemAdopt struct {
	// repository is the repository's name, without its owner: it is always one
	// of the owner that gitProviderRef's GitProvider names. The Unit and the
	// Crew get this name too, so it is a DNS label.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self.matches('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')",message="repository must be a DNS label, without its owner: lowercase letters, digits and '-'"
	// +kubebuilder:validation:XValidation:rule="!self.startsWith('problem-')",message="repository can't start with problem-: that is where a Problem's planner works"
	// +required
	Repository string `json:"repository"`

	// checkCommand is the Unit's checkCommand: what checks a change in the
	// agent's workspace, run with no shell. Unset, it is make check.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:XValidation:rule="!self.startsWith(' ') && !self.endsWith(' ')",message="checkCommand starts and ends with a word"
	// +optional
	CheckCommand string `json:"checkCommand,omitempty"`

	// checkContexts are the Unit's checkContexts: the status checks main
	// requires, as patterns. Unset, they are the CI system's own, check*;
	// where main reports none of those, status.adoption.checkContexts
	// proposes the ones it does.
	// +listType=set
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=255
	// +optional
	CheckContexts []string `json:"checkContexts,omitempty"`
}

// ProblemAdoption is what the operator says of the repository spec.adopt names.
type ProblemAdoption struct {
	// repositoryURL is the repository's page on its Git host, by its name
	// alone: it says nothing of whether the repository is there.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	RepositoryURL string `json:"repositoryURL,omitempty"`

	// identity is the text of the .thopus.yaml to commit to the repository's
	// main: how its people say that this project may work there.
	// +kubebuilder:validation:MaxLength=1024
	// +optional
	Identity string `json:"identity,omitempty"`

	// checkContexts are the checks the operator proposes for the Unit's
	// spec.checkContexts, while main reports none for one it names now: the
	// checks its workflows run on a pull request that main's head reports. A
	// person takes them by writing them there.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MaxLength=255
	// +optional
	CheckContexts []string `json:"checkContexts,omitempty"`
}

// ProblemAgents names the Agent for each role: the planner turns the Problem into
// the model, and each new Unit's Crew gets the implementer and the reviewer.
type ProblemAgents struct {
	// planner names the Agent that plans each round.
	// +kubebuilder:default={name: planner}
	// +optional
	Planner LocalRef `json:"planner,omitzero"`

	// implementer names the Agent that implements the Crews' issues.
	// +kubebuilder:default={name: implementer}
	// +optional
	Implementer LocalRef `json:"implementer,omitzero"`

	// reviewer names the Agent that reviews the Crews' work.
	// +kubebuilder:default={name: reviewer}
	// +optional
	Reviewer LocalRef `json:"reviewer,omitzero"`

	// designer is unused: nothing reads it, and no Agent of its name needs to
	// exist. It stays, default and all, since v1beta1 loses no field (#737). To
	// have a design written first, give a Crew a specWriter.
	// +kubebuilder:default={name: designer}
	// +optional
	Designer LocalRef `json:"designer,omitzero"`
}

// ProblemPhase says what a Problem is doing.
// +kubebuilder:validation:Enum=Pending;Planning;Applying;Planned;NeedsInput;Failed;HandWritten
type ProblemPhase string

// Problem phases.
const (
	// ProblemHandWritten means the Problem has no idea: it and its Units are
	// written by hand, and no planner runs.
	ProblemHandWritten ProblemPhase = "HandWritten"
	// ProblemPending means no round has started yet.
	ProblemPending ProblemPhase = "Pending"
	// ProblemPlanning means the planner works on a round.
	ProblemPlanning ProblemPhase = "Planning"
	// ProblemApplying means the operator applies a round's plan.
	ProblemApplying ProblemPhase = "Applying"
	// ProblemPlanned means the last round is applied and no prompt waits.
	ProblemPlanned ProblemPhase = "Planned"
	// ProblemNeedsInput means the Problem waits for the person; the NeedsInput
	// condition says what and why.
	ProblemNeedsInput ProblemPhase = "NeedsInput"
	// ProblemFailed means a round failed; the Planned condition says why.
	ProblemFailed ProblemPhase = "Failed"
)

// Problem condition types.
const (
	// ConditionPlanned is True when the last round's plan is applied.
	ConditionPlanned = "Planned"
	// ConditionNeedsInput is True while the Problem waits for the person.
	ConditionNeedsInput = "NeedsInput"
	// ConditionIssuesFailed is True while issues of the Problem's Units are
	// handed back to the person, waiting for a prompt to say whether to try
	// them again.
	ConditionIssuesFailed = "IssuesFailed"
	// ConditionNeedsYou is True while status.needsYou lists something only
	// the person can decide; it says the first and how many more.
	ConditionNeedsYou = "NeedsYou"
	// ConditionPaused is True while spec.paused is; it names the Tasks still
	// running in the Problem's Crews and its planner Task.
	ConditionPaused = "Paused"
	// ConditionWithinDailyBudget is False while today's agent runs cost
	// spec.dailyBudgetUSD, so none starts until the next UTC day or a higher
	// budget, and True below it; a Problem without a budget has none.
	ConditionWithinDailyBudget = "WithinDailyBudget"
	// ConditionRequests is True while the Problem reads the issues of each
	// spec.releases repository that takes requests, and False, with the
	// reason, while one of them can't be read or answered.
	ConditionRequests = "Requests"
	// ConditionAdopted is True once the repository spec.adopt names is
	// adopted. False says why not: WaitingForFile while its main has no
	// .thopus.yaml naming this project and the Unit, or the Unit's own reason.
	ConditionAdopted = "Adopted"
	// ConditionChecksProposed is True while status.adoption.checkContexts
	// proposes the checks of an adopted repository for a person to take.
	ConditionChecksProposed = "ChecksProposed"
)

// Reasons of the Adopted and ChecksProposed conditions; Adopted has the
// Unit's own too.
const (
	// ReasonAdopted: the repository is adopted.
	ReasonAdopted = "Adopted"
	// ReasonAdopting: the Unit has said nothing yet.
	ReasonAdopting = "Adopting"
	// ReasonNameTaken: another Unit has the repository's name.
	ReasonNameTaken = "NameTaken"
	// ReasonUnitDeleted: the Unit the operator made was deleted; it makes no
	// second one.
	ReasonUnitDeleted = "UnitDeleted"
	// ReasonChecksProposed: status.adoption.checkContexts has a proposal.
	ReasonChecksProposed = "ChecksProposed"
	// ReasonChecksFound: main reports the checks the Unit names, and requires
	// them.
	ReasonChecksFound = "ChecksFound"
	// ReasonNoChecksToPropose: main reports no check the operator could
	// propose.
	ReasonNoChecksToPropose = "NoChecksToPropose"
)

// ProblemObject names an object a Problem created.
type ProblemObject struct {
	// kind of the object, such as Unit or Crew.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Kind string `json:"kind"`

	// name of the object.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Name string `json:"name"`
}

// ProblemIssue is an issue a Problem filed.
type ProblemIssue struct {
	// repository is the Unit's repository, owner/name.
	// +kubebuilder:validation:MaxLength=140
	// +required
	Repository string `json:"repository"`

	// number of the issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// url is the issue's address.
	// +optional
	URL string `json:"url,omitempty"`

	// title of the issue.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Title string `json:"title,omitempty"`

	// round is the Problem round that filed the issue.
	// +optional
	Round int32 `json:"round,omitempty"`

	// n is the issue's number in its round's plan, as in its marker.
	// +optional
	N int32 `json:"n,omitempty"`

	// cut says what of the context the issue was cut from, when the plan said
	// what it is about.
	// +optional
	Cut *ProblemIssueCut `json:"cut,omitempty"`
}

// ProblemIssueCut is what an issue was cut from (docs/design.md, "Small tasks").
type ProblemIssueCut struct {
	// unit is the Unit the issue is for.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// about lists the context files, links and Units the issue is about, by
	// the names they have now.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	About []string `json:"about,omitempty"`

	// context is the commit of the Problem repository's main it was cut from.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Context string `json:"context,omitempty"`

	// compared is the last commit of main the issue was held against, to see
	// whether what it rests on changed.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Compared string `json:"compared,omitempty"`

	// changed lists the first changes since to what it rests on, open or
	// done; the issue itself has them all.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=3
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Changed []string `json:"changed,omitempty"`
}

// ProblemReshape is a split, merge or move a round proposed (docs/design.md,
// "Reshaping a Problem").
type ProblemReshape struct {
	// kind is Split, Merge or Move.
	// +kubebuilder:validation:Enum=Split;Merge;Move
	// +required
	Kind string `json:"kind"`

	// unit is the Unit split, merged away or moved.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// into is a split's new Unit, or the Unit a merge keeps.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	Into string `json:"into,omitempty"`

	// to is a move's new place.
	// +optional
	To *UnitPlace `json:"to,omitempty"`

	// why the planner proposed it.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// round is the round that proposed it, or that carries it out.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// phase is Waiting (for the person's yes, under Needs you), Carrying
	// (its Units are changed and its issues filed) or Done (its issues are
	// closed, and a merge's Unit is deleted).
	// +kubebuilder:validation:Enum=Waiting;Carrying;Done
	// +required
	Phase string `json:"phase"`

	// issues are the round's issues that carry it out, by their number in
	// the plan (n); filed, they are in status.issues.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=10
	// +optional
	Issues []int32 `json:"issues,omitempty"`

	// since is when it entered its phase.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}

// ProblemSuggestion is a reviewer's suggestion waiting in the repository of a
// Unit the Problem made, for the person to answer in a prompt.
type ProblemSuggestion struct {
	// unit is the Unit whose repository has the suggestion.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// number of the suggestion's issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// title of the suggestion.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Title string `json:"title,omitempty"`

	// url is the suggestion's address.
	// +optional
	URL string `json:"url,omitempty"`

	// criteria says the suggestion has acceptance criteria, so a prompt can
	// take it as it stands.
	// +optional
	Criteria bool `json:"criteria,omitempty"`
}

// ProblemFailedIssue is an issue handed back to a person (status/needs-human) in
// the repository of a Unit the Problem made, and why.
type ProblemFailedIssue struct {
	// unit is the Unit whose repository has the issue.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// number of the issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// title of the issue.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Title string `json:"title,omitempty"`

	// url is the issue's address.
	// +optional
	URL string `json:"url,omitempty"`

	// kind says why it was handed back: unclear (no acceptance criteria),
	// merged (a Task merged it already), exhausted (agents tried it as often
	// as a Crew does), failed (its last Task failed), blocked (its last
	// Task's agent said it can't start the issue yet, and why), person (a
	// person handed it back) or byHand (a kind/by-hand issue: criteria only a
	// person can do, which a plan may close but never retry).
	// +kubebuilder:validation:Enum=unclear;merged;exhausted;failed;blocked;person;byHand
	// +required
	Kind string `json:"kind"`

	// reason says why in a sentence, such as the failed Task's message.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Reason string `json:"reason,omitempty"`

	// tries is how many Tasks the issue has had.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Tries int32 `json:"tries,omitempty"`
}

// ProblemHealing is an item the Problem watches and leaves alone for now, as it
// may heal by itself, and when the Problem acts if it hasn't.
type ProblemHealing struct {
	// kind of the item: Issue, Task, Crew, Unit, Request, Preference, Reshape or
	// Problem, the Problem itself once its daily budget is spent
	// (spec.dailyBudgetUSD), which only the spec raises. A
	// Request is answered in spec.releases[].requests or
	// spec.requestSources, and a Unit whose Standard files an update left
	// out on the Unit, not by a prompt. A Preference is a preference the
	// planner learned, answered yes or no in a prompt.
	// +kubebuilder:validation:Enum=Issue;Task;Crew;Unit;Request;Preference
	// +required
	Kind string `json:"kind"`

	// name of the item; unit#number for an issue, owner/name#number for
	// a request, or source:key for a request source's item.
	// +kubebuilder:validation:MaxLength=320
	// +required
	Name string `json:"name"`

	// reason says why it is left alone, in a sentence.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Reason string `json:"reason,omitempty"`

	// actsAt is when the Problem acts if it hasn't healed; unset when it acts
	// only once the item changes.
	// +optional
	ActsAt *metav1.Time `json:"actsAt,omitempty"`
}

// ProblemPreference is a preference the planner inferred from what the
// person accepted, rejected and re-prompted.
type ProblemPreference struct {
	// name of the preference, as the planner named it.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Name string `json:"name"`

	// sentence says the preference in plain words.
	// +kubebuilder:validation:MaxLength=300
	// +required
	Sentence string `json:"sentence"`

	// evidence is what the planner inferred it from.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Evidence string `json:"evidence,omitempty"`

	// round is the round that proposed it.
	// +optional
	Round int32 `json:"round,omitempty"`

	// proposedAt is when the round that proposed it was applied.
	// +optional
	ProposedAt *metav1.Time `json:"proposedAt,omitempty"`
}

// ProblemContextItem is one file of a Problem's open context as the UI
// draws it: its kind, name, links and the Units it names, never its text
// (docs/plans/done/ontology.md, "The UI").
type ProblemContextItem struct {
	// kind is the file's kind, any one word; Unreadable for a file whose form
	// is wrong.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +required
	Kind string `json:"kind"`

	// name is the file's name, context/<name>.md.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +required
	Name string `json:"name"`

	// links name other context files or Units of the Problem; the first 20.
	// +kubebuilder:validation:MaxItems=20
	// +listType=atomic
	// +optional
	Links []ProblemContextLink `json:"links,omitempty"`

	// units are the Units of the Problem it names; the first 20.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=63
	// +listType=atomic
	// +optional
	Units []string `json:"units,omitempty"`

	// core is what a typed file is, such as goal, actor, action, thing, rule,
	// fact, question or example; empty for a free note. A later release may
	// know more.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Core string `json:"core,omitempty"`

	// scope is the part of the Problem a typed file is at home in, one word.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Scope string `json:"scope,omitempty"`

	// standing says how sure a typed file is: stated by the person, assumed
	// or checked.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Standing string `json:"standing,omitempty"`

	// origin says where a typed thing or actor comes from: made, computed, world,
	// given or outside; empty when the file doesn't say.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Origin string `json:"origin,omitempty"`

	// because are the facts a rule rests on; the first 20.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=63
	// +listType=atomic
	// +optional
	Because []string `json:"because,omitempty"`

	// about are the files and links a rule, fact, question or example is on;
	// the first 20. A link is named as from/word/to.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=200
	// +listType=atomic
	// +optional
	About []string `json:"about,omitempty"`

	// gaps are what nobody has said yet about it or a link it starts; the
	// first 20. A gap stops nothing.
	// +kubebuilder:validation:MaxItems=20
	// +listType=atomic
	// +optional
	Gaps []ProblemContextGap `json:"gaps,omitempty"`

	// wrong says what is wrong in the file. What is wrong isn't used, and
	// stops nothing else.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Wrong string `json:"wrong,omitempty"`
}

// ProblemContextGap is one thing a Problem's context doesn't say yet.
type ProblemContextGap struct {
	// key is the word that closes it in a question's closes.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=200
	// +required
	Key string `json:"key"`

	// text says it in a sentence.
	// +kubebuilder:validation:MaxLength=200
	// +required
	Text string `json:"text"`
}

// ProblemContextLink is one link of a context file.
type ProblemContextLink struct {
	// to is the context file or Unit it links to.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +required
	To string `json:"to"`

	// as says how, in a word or a few; empty when the file says nothing.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	As string `json:"as,omitempty"`

	// when is the condition under which a typed file's link holds.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	When string `json:"when,omitempty"`

	// effect is what a typed file's link changes, such as "free > reserved".
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Effect string `json:"effect,omitempty"`

	// verb is the file's own word for a link that relates two things.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Verb string `json:"verb,omitempty"`

	// affects is the end, from or to, that a change of the other touches; only on
	// a link that relates two things.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Affects string `json:"affects,omitempty"`

	// sign says whether a link to a goal helps or hurts it; empty when the file
	// doesn't say.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Sign string `json:"sign,omitempty"`

	// standing is the link's own, when it says another than its file.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Standing string `json:"standing,omitempty"`
}

// ProblemContextSighting is one thing seen of a Problem's context.
type ProblemContextSighting struct {
	// about is the link it was seen of, by id; none for something nobody
	// planned.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	About string `json:"about,omitempty"`

	// seen is confirmed for a link that worked, missing for one that fails
	// now, and unplanned for something in no plan.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Seen string `json:"seen"`

	// where is the place it was seen in, such as ci/ and the Unit.
	// +kubebuilder:validation:MaxLength=300
	// +required
	Where string `json:"where"`

	// at is when, as a date and time.
	// +kubebuilder:validation:MaxLength=63
	// +required
	At string `json:"at"`

	// commit is the commit of the Unit's main it was seen on.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Commit string `json:"commit,omitempty"`

	// run is the address of the CI run that saw it.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Run string `json:"run,omitempty"`

	// id names something unplanned, for a rule or question to close.
	// +kubebuilder:validation:MaxLength=320
	// +optional
	ID string `json:"id,omitempty"`

	// say is what was seen, for something unplanned.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Say string `json:"say,omitempty"`

	// near lists the files, links and Units something unplanned is about.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=500
	// +listType=atomic
	// +optional
	Near []string `json:"near,omitempty"`
}

// ProblemContextCheck is how a Unit's main was last found.
type ProblemContextCheck struct {
	// unit is the Unit's name.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// commit is the newest commit with a result; none before the first one.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Commit string `json:"commit,omitempty"`

	// state is Passing, Failing, or Rerunning while a check that failed once
	// runs again.
	// +kubebuilder:validation:Enum=Passing;Failing;Rerunning
	// +optional
	State string `json:"state,omitempty"`

	// passed is the newest commit that passed.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Passed string `json:"passed,omitempty"`

	// head is the main it was read at when nothing there failed or still ran:
	// until main moves, or another issue shows as merged, there is nothing more
	// to read.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Head string `json:"head,omitempty"`

	// run is the address of the CI run that says it.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Run string `json:"run,omitempty"`

	// since is when it got this state.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`

	// issue is the issue a Crew filed to fix it, when it did.
	// +optional
	Issue int32 `json:"issue,omitempty"`

	// counted are the Unit's merged issues that the looks counted, of the 100
	// newest: one whose merge shows later than its check is looked at again.
	// +kubebuilder:validation:MaxItems=100
	// +listType=atomic
	// +optional
	Counted []int32 `json:"counted,omitempty"`
}

// ProblemNeedsYou is an item only the person can decide: the question, what the
// Problem would do and why. A prompt answers it.
type ProblemNeedsYou struct {
	// kind of the item: Issue, Task, Crew, Unit, Request, Preference, Reshape,
	// Problem, Question or Template. A Question is one the plan went ahead on an assumption
	// for; a prompt answers it, and nothing waits for it. A
	// Request is answered in spec.releases[].requests or
	// spec.requestSources, and a Unit whose Standard files an update left
	// out on the Unit, not by a prompt. A Preference is a preference the
	// planner learned, answered yes or no in a prompt. A Template is one an
	// agent drafted, or a shared one, answered in spec.templateAnswer.
	// +kubebuilder:validation:Enum=Issue;Task;Crew;Unit;Request;Preference;Reshape;Problem;Question;Template
	// +required
	Kind string `json:"kind"`

	// name of the item; unit#number for an issue, owner/name#number for
	// a request, or source:key for a request source's item.
	// +kubebuilder:validation:MaxLength=320
	// +required
	Name string `json:"name"`

	// question says in one sentence what needs the person.
	// +kubebuilder:validation:MaxLength=1000
	// +required
	Question string `json:"question"`

	// recommend is what the Problem would do.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Recommend string `json:"recommend,omitempty"`

	// why the Problem would do it.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// since when the item needs the person.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}

// ProblemRequest is a GitHub issue of a releases repository, or an item of a
// spec.requestSources entry, taken as a request: its text as it was when let
// through, and how far it got. A GitHub issue names its repository; an item
// names its source and its key, and no repository.
// +kubebuilder:validation:XValidation:rule="has(self.repository) != has(self.source) && has(self.source) == has(self.key)",message="a request names either its repository, or its source and key"
type ProblemRequest struct {
	// repository is owner/name on github.com, for a GitHub issue.
	// +kubebuilder:validation:MaxLength=140
	// +optional
	Repository string `json:"repository,omitempty"`

	// source is the name of the spec.requestSources entry the item is from.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Source string `json:"source,omitempty"`

	// key is the item's key on its tracker, such as ENG-412.
	// +kubebuilder:validation:MaxLength=120
	// +optional
	Key string `json:"key,omitempty"`

	// number is the issue's number, or the digits of the item's key.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// author is the issue's author's GitHub login, or the display name of
	// whoever made the item, on one line; unset when the tracker names nobody.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Author string `json:"author,omitempty"`

	// title is the issue's title.
	// +kubebuilder:validation:MaxLength=256
	// +required
	Title string `json:"title"`

	// body is the issue's body when it was let through, cut at 4000
	// characters on a whole sentence; empty while it waits in Ask.
	// +kubebuilder:validation:MaxLength=4000
	// +optional
	Body string `json:"body,omitempty"`

	// url is the issue's page.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	URL string `json:"url,omitempty"`

	// stage is Waiting (for a person, in Ask), Accepted (for a round),
	// Planning, Planned, Skipped, Declined or Released.
	// +kubebuilder:validation:Enum=Waiting;Accepted;Planning;Planned;Skipped;Declined;Released
	// +required
	Stage string `json:"stage"`

	// round is the round that took it; 0 before one did.
	// +optional
	Round int32 `json:"round,omitempty"`

	// issues are the issues it became, unit#number.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=320
	// +optional
	Issues []string `json:"issues,omitempty"`

	// release is the release its issues are filed in, such as v0.3.0.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Release string `json:"release,omitempty"`

	// why is the round's reason for skipping it.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Why string `json:"why,omitempty"`

	// shipped is where it went out, once Released: the published releases
	// that hold its issues, and the pages of those done in a Unit that
	// publishes nowhere.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +optional
	Shipped []ProblemRequestShipped `json:"shipped,omitempty"`

	// since is when the Problem first saw it.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}

// ProblemRecommendation is what a round would do with a failed issue it asks
// the person about.
type ProblemRecommendation struct {
	// answer is retry, close or wait.
	// +kubebuilder:validation:Enum=retry;close;wait
	// +required
	Answer string `json:"answer"`

	// why the round would do it.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// clarify is the clarification a retry would append to the issue's body.
	// +kubebuilder:validation:MaxLength=4000
	// +optional
	Clarify string `json:"clarify,omitempty"`
}

// ProblemTendedIssue is a failed issue a round answered, as the Problem remembers
// it: it is not raised again until its tries grow or a wait lapses.
type ProblemTendedIssue struct {
	// unit is the Unit whose repository has the issue.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// number of the issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// answer is retry, close, wait or ask.
	// +kubebuilder:validation:Enum=retry;close;wait;ask
	// +required
	Answer string `json:"answer"`

	// why the round answered so.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// recommend is what an ask recommends.
	// +optional
	Recommend *ProblemRecommendation `json:"recommend,omitempty"`

	// tries is how many Tasks the issue had when it was answered.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Tries int32 `json:"tries,omitempty"`

	// at is when it was answered.
	// +required
	At metav1.Time `json:"at"`

	// round is the round that answered it.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`
}

// ProblemRequestsSettled are the answered numbers of one repository that do
// nothing more.
type ProblemRequestsSettled struct {
	// repository is the GitHub repository, owner/name, as spec.releases
	// names it.
	// +kubebuilder:validation:MaxLength=140
	// +required
	Repository string `json:"repository"`

	// numbers are the issue numbers in its entry's accepted or declined whose
	// issues are closed, as the last read of the repository saw them.
	// +listType=set
	// +kubebuilder:validation:MaxItems=400
	// +optional
	Numbers []int32 `json:"numbers,omitempty"`
}

// ProblemRequestSourceSettled are the answered numbers of one request source
// that do nothing more.
type ProblemRequestSourceSettled struct {
	// source is the name of the spec.requestSources entry.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Source string `json:"source"`

	// numbers are the item numbers in its entry's accepted or declined whose
	// items are closed, as the last read of the source saw them.
	// +listType=set
	// +kubebuilder:validation:MaxItems=400
	// +optional
	Numbers []int32 `json:"numbers,omitempty"`
}

// ProblemRequestShipped is where a request's issues went out.
type ProblemRequestShipped struct {
	// tag is the published release's version; empty for an issue done in a
	// Unit that publishes nowhere.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Tag string `json:"tag,omitempty"`

	// url is the published release's page, or the issue's.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	URL string `json:"url,omitempty"`
}

// ProblemApp is a Unit the Problem made, or one spec.releases names, and how
// its releases go: copied from the Crew, which holds every fact.
type ProblemApp struct {
	// unit names the Unit.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// crew names the Unit's Crew; empty while it has none.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	Crew string `json:"crew,omitempty"`

	// releases is On when the Crew tags releases, else Off.
	// +kubebuilder:validation:Enum=On;Off
	// +required
	Releases string `json:"releases"`

	// parallel is how many issues the Crew works on at once; 0 while it has
	// no Crew.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=5
	// +optional
	Parallel int32 `json:"parallel,omitempty"`

	// publishTo is the GitHub repository, owner/name, the Crew publishes its
	// releases to; empty when it publishes none.
	// +kubebuilder:validation:MaxLength=140
	// +optional
	PublishTo string `json:"publishTo,omitempty"`

	// lastRelease is the Crew's latest release.
	// +optional
	LastRelease *ProblemAppRelease `json:"lastRelease,omitempty"`

	// nextRelease is the release the Crew's next cut ships, under a cadence
	// of Day or Week, from its status.nextCut; unset while no release holds
	// work, or with every: Release.
	// +optional
	NextRelease *ProblemAppNextRelease `json:"nextRelease,omitempty"`

	// message says in one plain sentence how the app's releases go.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Message string `json:"message,omitempty"`
}

// ProblemAppNextRelease is an app's next release under its Crew's cadence.
type ProblemAppNextRelease struct {
	// tag is the release the cut ships.
	// +required
	Tag string `json:"tag"`

	// time is when the cut is.
	// +required
	Time metav1.Time `json:"time"`

	// timeZone is the cadence's time zone, to say the time as the person set
	// it.
	// +optional
	TimeZone string `json:"timeZone,omitempty"`

	// merged is how many of its issues a Task merged so far.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Merged int32 `json:"merged,omitempty"`
}

// ProblemAppRelease is an app's latest release, from its Crew's status.lastRelease.
type ProblemAppRelease struct {
	// tag is the release's version.
	// +required
	Tag string `json:"tag"`

	// url is the release's page on the Git host.
	// +optional
	URL string `json:"url,omitempty"`

	// time is when the Crew tagged the release.
	// +optional
	Time *metav1.Time `json:"time,omitempty"`

	// run is how the tag's CI runs went: Waiting, Running, Succeeded or Failed.
	// +optional
	Run string `json:"run,omitempty"`

	// publishState is how publishing the release went: Pending, Publishing,
	// Published or Failed; empty when the Crew publishes none.
	// +optional
	PublishState string `json:"publishState,omitempty"`

	// publishedURL is the published release.
	// +optional
	PublishedURL string `json:"publishedURL,omitempty"`

	// moduleState is how publishing the release's Go module went, the Crew's
	// status.lastRelease.goModule.state; empty when the Crew reports none.
	// +kubebuilder:validation:Enum=Published;NotGo;Invalid;Failed;Waiting;NotFetchable
	// +optional
	ModuleState string `json:"moduleState,omitempty"`

	// modulePath is the module path go.mod declares.
	// +optional
	ModulePath string `json:"modulePath,omitempty"`

	// moduleMessage says why the module isn't published, from the Crew.
	// +optional
	ModuleMessage string `json:"moduleMessage,omitempty"`
}

// ProblemRound is one round of planning: the idea, or a batch of new prompts.
type ProblemRound struct {
	// round is the round's number, from 1.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// summary says in a few words what the round did.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Summary string `json:"summary,omitempty"`

	// choices are what the planner chose, in plain words.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Choices []string `json:"choices,omitempty"`

	// unanswered are the reviewers' suggestions a prompt named that the round
	// couldn't answer, as the plan said (answer missing), in the operator's
	// words with what it found.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Unanswered []string `json:"unanswered,omitempty"`

	// costMilliUSD is what the round's planning cost, in thousandths of a
	// US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts the round's planner runs whose agent didn't report
	// what they cost; costMilliUSD leaves them out.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// tokens is what the round's planner runs used, and how large the largest
	// session got.
	// +optional
	Tokens *TokenUsage `json:"tokens,omitempty"`

	// passes is how many passes over the plan's typed files the round took, at
	// most three; their cost is in costMilliUSD.
	// +kubebuilder:validation:Maximum=3
	// +optional
	Passes int32 `json:"passes,omitempty"`

	// outcome is how the round ended: Applied, PlannerNeedsInput or
	// RoundFailed; Tended for a tending round that applied.
	// +kubebuilder:validation:Enum=Applied;PlannerNeedsInput;RoundFailed;Tended
	// +optional
	Outcome string `json:"outcome,omitempty"`

	// needsInput is the planner's question, when the round asked for input.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	NeedsInput string `json:"needsInput,omitempty"`
}

// ProblemPasses are the passes that make a round's typed files better before its
// plan is applied (docs/design.md, "At most three passes"). The operator
// counts them. A round whose plan writes no typed file has none.
type ProblemPasses struct {
	// round is the round they are of.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// running is the step running now.
	// +kubebuilder:validation:Enum=close;look-up;read;ask;read-again;correct
	// +optional
	Running string `json:"running,omitempty"`

	// steps are the steps that are over, in order.
	// +kubebuilder:validation:MaxItems=6
	// +listType=atomic
	// +optional
	Steps []ProblemPassStep `json:"steps,omitempty"`

	// branch and commit are the plan the round goes on with: the last one the
	// operator accepted.
	// +kubebuilder:validation:MaxLength=100
	// +required
	Branch string `json:"branch"`

	// commit is the head of branch.
	// +kubebuilder:validation:MaxLength=64
	// +required
	Commit string `json:"commit"`

	// over says why the passes stopped, once they did.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	Over string `json:"over,omitempty"`
}

// ProblemPassStep is one step of a round's passes.
type ProblemPassStep struct {
	// step is what was done: close what is missing, look-up what a source can
	// answer, read all of it afresh, ask the person, read-again what that changed,
	// or correct the sentences that reading found wrong.
	// +kubebuilder:validation:Enum=close;look-up;read;ask;read-again;correct
	// +required
	Step string `json:"step"`

	// pass is the pass the step is of.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=3
	// +required
	Pass int32 `json:"pass"`

	// closed is how many gaps it closed.
	// +optional
	Closed int32 `json:"closed,omitempty"`

	// found is how many things the reader found or wasn't told.
	// +optional
	Found int32 `json:"found,omitempty"`

	// changed says it changed a typed file.
	// +optional
	Changed bool `json:"changed,omitempty"`

	// failed says it ran out of tries, and the plan before it stays.
	// +optional
	Failed bool `json:"failed,omitempty"`

	// costMilliUSD is what its runs cost, in thousandths of a US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts its runs whose agent didn't report what they cost.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// tokens is what its runs used.
	// +optional
	Tokens *TokenUsage `json:"tokens,omitempty"`
}

// ProblemPart is a part of a plan, and what it needs.
type ProblemPart struct {
	// name of the part, the Unit's.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Name string `json:"name"`

	// type of the Unit.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Type string `json:"type"`

	// needs are what it takes to build it.
	// +kubebuilder:validation:MaxItems=20
	// +listType=atomic
	// +optional
	Needs []ProblemPartNeed `json:"needs,omitempty"`
}

// ProblemPartNeed is one thing a part needs.
type ProblemPartNeed struct {
	// for is what the part needs it for, such as first code.
	// +kubebuilder:validation:MaxLength=100
	// +required
	For string `json:"for"`

	// status is exists, missing, to choose, unknown or not needed.
	// +kubebuilder:validation:Enum=exists;missing;to choose;unknown;not needed
	// +required
	Status string `json:"status"`

	// what is what exists, or what is wrong.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	What string `json:"what,omitempty"`

	// make is what would have to be made, when it is missing.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	Make string `json:"make,omitempty"`
}

// ProblemProposal is a checked plan that waits for a person's approval, as the
// person reads it before they give it. It holds at most 64 KiB; leftOut counts
// what that left out, and url has the whole text.
type ProblemProposal struct {
	// round is the round the plan is of.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// task names the Plan Task that waits, which takes the person's word: the
	// annotation factory.thopus.io/approve-spec or spec-changes.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +required
	Task string `json:"task"`

	// commit is the one the operator checked and all of this is of. An approval
	// counts for it alone.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +required
	Commit string `json:"commit"`

	// url is the plan's whole text on the Git host, at commit.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	URL string `json:"url,omitempty"`

	// agent names the external Agent that planned it, and account the login it
	// pushed it as.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Agent string `json:"agent"`

	// +kubebuilder:validation:MaxLength=40
	// +optional
	Account string `json:"account,omitempty"`

	// since is when it began to wait.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`

	// summary is the planner's own, in a sentence or two.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Summary string `json:"summary,omitempty"`

	// removes are the parts it takes away, each merged into another. All of them
	// are here: none is ever left out.
	// +kubebuilder:validation:MaxItems=40
	// +listType=atomic
	// +optional
	Removes []ProblemProposalRemoval `json:"removes,omitempty"`

	// parts are the parts it makes or changes.
	// +kubebuilder:validation:MaxItems=40
	// +listType=atomic
	// +optional
	Parts []ProblemProposalPart `json:"parts,omitempty"`

	// issues are the issues it files, in the plan's order.
	// +kubebuilder:validation:MaxItems=100
	// +listType=atomic
	// +optional
	Issues []ProblemProposalIssue `json:"issues,omitempty"`

	// effects are what else applying it does, in plain words, such as an issue
	// it closes or a request it turns down.
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=500
	// +listType=atomic
	// +optional
	Effects []string `json:"effects,omitempty"`

	// choices are what the planner chose, in plain words. Nobody checked them.
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=500
	// +listType=atomic
	// +optional
	Choices []string `json:"choices,omitempty"`

	// questions are its open questions, each with what is built meanwhile, as
	// status.questions has them.
	// +kubebuilder:validation:MaxItems=50
	// +listType=atomic
	// +optional
	Questions []ProblemNeedsYou `json:"questions,omitempty"`

	// context is the open context as the plan would leave it, in the form of
	// status.context.
	// +kubebuilder:validation:MaxItems=300
	// +listType=atomic
	// +optional
	Context []ProblemContextItem `json:"context,omitempty"`

	// waits says what won't start after the approval, and why, such as
	// building while no reviewer has a model; empty when all of it starts.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Waits string `json:"waits,omitempty"`

	// leftOut counts the entries that didn't fit; unset when all did.
	// +optional
	LeftOut *ProblemProposalLeftOut `json:"leftOut,omitempty"`

	// mergedAs is the commit of the repository's main that holds the approved
	// plan, while the round is being applied: the operator goes on from there,
	// whatever the plan's branch holds by then. Unset while the plan waits.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	MergedAs string `json:"mergedAs,omitempty"`
}

// ProblemProposalRemoval is a part a proposal takes away.
type ProblemProposalRemoval struct {
	// unit is the part that goes.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// into is the part it is merged into.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Into string `json:"into"`

	// why, in the planner's words.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`
}

// ProblemProposalPart is a part a proposal makes or changes.
type ProblemProposalPart struct {
	// name of the part, the Unit's.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Name string `json:"name"`

	// change is New or Changed.
	// +kubebuilder:validation:Enum=New;Changed
	// +required
	Change string `json:"change"`

	// type of the Unit.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Type string `json:"type"`

	// builtOn names the Bundle or the Framework it is scaffolded from.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	BuiltOn string `json:"builtOn,omitempty"`

	// description says what the part does.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// differs says, for a Changed one, what the plan changes, in plain words.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=300
	// +listType=atomic
	// +optional
	Differs []string `json:"differs,omitempty"`
}

// The changes of a proposal's part.
const (
	ProposalPartNew     = "New"
	ProposalPartChanged = "Changed"
)

// ProblemProposalIssue is an issue a proposal files.
type ProblemProposalIssue struct {
	// n is its number in the plan.
	// +kubebuilder:validation:Minimum=1
	// +required
	N int32 `json:"n"`

	// unit is the part it is for.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Unit string `json:"unit"`

	// title of the issue.
	// +kubebuilder:validation:MaxLength=255
	// +required
	Title string `json:"title"`

	// criteria are its acceptance criteria.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=512
	// +listType=atomic
	// +optional
	Criteria []string `json:"criteria,omitempty"`
}

// ProblemProposalLeftOut counts what a proposal has and doesn't list, per list.
// Removals and effects have no count: a proposal lists all of them.
type ProblemProposalLeftOut struct {
	// +kubebuilder:validation:Minimum=0
	// +optional
	Parts int32 `json:"parts,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	Issues int32 `json:"issues,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	Choices int32 `json:"choices,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	Questions int32 `json:"questions,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	Context int32 `json:"context,omitempty"`
}

// ProblemDraftState is how far a drafted template is.
// +kubebuilder:validation:Enum=Drafting;Waiting;Accepted;Declined;Unproven
type ProblemDraftState string

const (
	// DraftDrafting: an agent drafts it, or a sandbox proves it.
	DraftDrafting ProblemDraftState = "Drafting"
	// DraftWaiting: it is proven, and waits for a person's yes.
	DraftWaiting ProblemDraftState = "Waiting"
	// DraftAccepted: a person said yes, and the operator installed it.
	DraftAccepted ProblemDraftState = "Accepted"
	// DraftDeclined: a person said no.
	DraftDeclined ProblemDraftState = "Declined"
	// DraftUnproven: no try was proven.
	DraftUnproven ProblemDraftState = "Unproven"
)

// ProblemDraftListed is an entry of the project's list of shared templates that
// fits what a round lacks (docs/design.md, "Shared templates").
type ProblemDraftListed struct {
	// template is its name and version on the list, such as browser-game@v1.2.0.
	// +kubebuilder:validation:MaxLength=320
	// +required
	Template string `json:"template"`

	// list is the address of the list.
	// +kubebuilder:validation:MaxLength=1000
	// +required
	List string `json:"list"`

	// repository is where its files are from.
	// +kubebuilder:validation:MaxLength=1000
	// +required
	Repository string `json:"repository"`

	// path is its folder there, empty for the root.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Path string `json:"path,omitempty"`

	// commit is the one the list proved.
	// +kubebuilder:validation:MaxLength=64
	// +required
	Commit string `json:"commit"`

	// wanted is the Framework the plan asked for, which this one stands in for.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Wanted string `json:"wanted"`

	// refused is why it wasn't taken, and one is drafted instead; empty while it is.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Refused string `json:"refused,omitempty"`
}

// ProblemDraft is a template agents drafted for a part no installed Framework fits
// (docs/design.md, "A template that agents drafted").
type ProblemDraft struct {
	// round is the round that lacked it.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// framework is the name of the Framework it brings.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Framework string `json:"framework"`

	// part is the part of the plan that needs it.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Part string `json:"part"`

	// type is the part's.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Type string `json:"type"`

	// state is how far it is.
	// +required
	State ProblemDraftState `json:"state"`

	// listed is the shared template it is, or that was looked at first (#816).
	// +optional
	Listed *ProblemDraftListed `json:"listed,omitempty"`

	// running is the step running now: draft-N writes try N, and prove-N proves it.
	// +kubebuilder:validation:Pattern=`^(draft|prove)-[1-3]$`
	// +optional
	Running string `json:"running,omitempty"`

	// steps are the steps that are over, in order.
	// +kubebuilder:validation:MaxItems=6
	// +listType=atomic
	// +optional
	Steps []ProblemDraftStep `json:"steps,omitempty"`

	// branch of the Problem's repository the next step starts from, and once it is
	// proven the one that has it for a person to read.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Branch string `json:"branch,omitempty"`

	// commit is the head of branch once it is proven.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Commit string `json:"commit,omitempty"`

	// digest names the files the operator accepted from the last draft step. An
	// answer is to this.
	// +kubebuilder:validation:MaxLength=80
	// +optional
	Digest string `json:"digest,omitempty"`

	// entries are the catalog entries it brings, such as Framework shell-cli.
	// +kubebuilder:validation:MaxItems=2
	// +listType=atomic
	// +optional
	Entries []string `json:"entries,omitempty"`

	// guides are its files that agents follow, by where they land in a
	// repository; the first 20.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=255
	// +listType=atomic
	// +optional
	Guides []string `json:"guides,omitempty"`

	// forAPerson is what no proof can show; the first 20.
	// +kubebuilder:validation:MaxItems=20
	// +listType=atomic
	// +optional
	ForAPerson []ProblemDraftCheck `json:"forAPerson,omitempty"`

	// why it isn't further: why no try was proven, or an accepted one isn't
	// installed yet.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// repository is where the operator keeps an accepted one, and ref the tag it gave it.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Repository string `json:"repository,omitempty"`

	// ref is the tag of the accepted version.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Ref string `json:"ref,omitempty"`

	// acceptedRound is the last round when it was installed, which the next
	// one goes on from.
	// +optional
	AcceptedRound int32 `json:"acceptedRound,omitempty"`

	// since is when it got into its state.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}

// ProblemDraftStep is a step of a drafting that is over.
type ProblemDraftStep struct {
	// step is draft-N or prove-N.
	// +kubebuilder:validation:Pattern=`^(draft|prove)-[1-3]$`
	// +required
	Step string `json:"step"`

	// failed says the operator refused it, or it couldn't run.
	// +optional
	Failed bool `json:"failed,omitempty"`

	// why it failed, which the next try is told.
	// +kubebuilder:validation:MaxLength=2000
	// +optional
	Why string `json:"why,omitempty"`

	// costMilliUSD is what its runs cost, in thousandths of a US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts its runs whose agent didn't report what they cost.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// tokens is what its runs used.
	// +optional
	Tokens *TokenUsage `json:"tokens,omitempty"`
}

// ProblemDraftCheck is something only a person can check of a drafted template.
type ProblemDraftCheck struct {
	// needs is cluster, account, device or person.
	// +kubebuilder:validation:MaxLength=20
	// +required
	Needs string `json:"needs"`

	// what to check.
	// +kubebuilder:validation:MaxLength=300
	// +required
	What string `json:"what"`
}

// ProblemTemplateAnswer is a person's answer to a drafted template.
type ProblemTemplateAnswer struct {
	// digest is status.draft.digest: the files the answer is to.
	// +kubebuilder:validation:Pattern=`^sha256:[0-9a-f]{64}$`
	// +required
	Digest string `json:"digest"`

	// answer is Yes to install it, or No.
	// +kubebuilder:validation:Enum=Yes;No
	// +required
	Answer string `json:"answer"`
}

// The answers to a drafted template.
const (
	TemplateYes = "Yes"
	TemplateNo  = "No"
)

// ProblemDailySpend is what the agent runs of a Problem's app, or of all apps
// of a Project, cost in one UTC day. It holds each Task's part, so a deleted Task's stays counted.
type ProblemDailySpend struct {
	// day is the UTC day, YYYY-MM-DD, that a run counts in when it ends in it.
	// +kubebuilder:validation:MaxLength=10
	// +required
	Day string `json:"day"`

	// resetsAt is when the next day starts, and what waits goes on.
	// +required
	ResetsAt metav1.Time `json:"resetsAt"`

	// costMilliUSD is what the day's runs cost, in thousandths of a US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts the day's runs whose cost isn't known;
	// costMilliUSD leaves them out.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// waitingTasks is how many Tasks wait for the next day or a higher budget.
	// +optional
	WaitingTasks int32 `json:"waitingTasks,omitempty"`

	// tasks are the Tasks whose runs count in the day, by UID, the
	// costliest 500.
	// +listType=map
	// +listMapKey=uid
	// +kubebuilder:validation:MaxItems=500
	// +optional
	Tasks []ProblemTaskSpend `json:"tasks,omitempty"`

	// deletedCostMilliUSD is the part of costMilliUSD of Tasks deleted since.
	// +optional
	DeletedCostMilliUSD int64 `json:"deletedCostMilliUSD,omitempty"`

	// deletedRunsWithoutCost is the part of runsWithoutCost of Tasks deleted
	// since.
	// +optional
	DeletedRunsWithoutCost int32 `json:"deletedRunsWithoutCost,omitempty"`
}

// ProblemTaskSpend is one Task's part of a ProblemDailySpend.
type ProblemTaskSpend struct {
	// uid is the Task's metadata.uid: a Task made again is another one.
	// +kubebuilder:validation:MaxLength=64
	// +required
	UID string `json:"uid"`

	// costMilliUSD is what its runs cost that day.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts its runs of that day whose cost isn't known.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`
}

// ProblemContextChange is a change a person makes to the open context.
// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="a context change can't change: send another one with an id of its own"
type ProblemContextChange struct {
	// id tells the change from the others the Problem ever had; the one who
	// sends it picks it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	ID string `json:"id"`

	// read is the commit of main the person saw the context at, in full, such
	// as status.contextCommit. When a file the change touches has changed
	// since, the change is refused with the difference.
	// +kubebuilder:validation:MaxLength=64
	// +kubebuilder:validation:Pattern=`^([0-9a-f]{40}|[0-9a-f]{64})$`
	Read string `json:"read"`

	// text is what changes, as plan/changes.yaml says it: a YAML list of
	// set, link, unlink, remove and rename, each with its why.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=4096
	Text string `json:"text"`

	// by is who sent it, as the client says. The history shows it; nothing is
	// decided on it.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	By string `json:"by,omitempty"`
}

// ContextChangeState is what came of a context change.
// +kubebuilder:validation:Enum=Applied;Refused
type ContextChangeState string

// The states of a context change. One with neither waits.
const (
	ContextChangeApplied ContextChangeState = "Applied"
	ContextChangeRefused ContextChangeState = "Refused"
)

// ProblemContextChangeStatus is the answer to a context change.
type ProblemContextChangeStatus struct {
	// id is the change's id in spec.contextChanges.
	// +kubebuilder:validation:MaxLength=63
	ID string `json:"id"`

	// state is Applied, or Refused and nothing of it was made.
	State ContextChangeState `json:"state"`

	// message says what an applied change did, or why one was refused.
	// +kubebuilder:validation:MaxLength=4096
	// +optional
	Message string `json:"message,omitempty"`

	// commit is the commit on main that made it.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Commit string `json:"commit,omitempty"`

	// time is when it was answered.
	Time metav1.Time `json:"time"`
}

// ProblemPlanIssue is the issue a round's plan is offered on (#962).
type ProblemPlanIssue struct {
	// round is the round the issue is for.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// number is the issue's number in the Problem's repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// url is the issue's web address.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	URL string `json:"url,omitempty"`
}

// ProblemPlanChanges is what a person asked to change of a plan whose planner
// was replaced since.
type ProblemPlanChanges struct {
	// round is the round the plan was of.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// feedback is the request, as the planner reads it.
	// +kubebuilder:validation:MaxLength=65536
	// +required
	Feedback string `json:"feedback"`
}

// ProblemStatus is what the Problem planned and made so far.
type ProblemStatus struct {
	// phase is Pending, Planning, Applying, Planned, NeedsInput or Failed, or
	// HandWritten for a Problem without an idea.
	// +optional
	Phase ProblemPhase `json:"phase,omitempty"`

	// domains are the installed Domains a round picked for the Problem
	// while spec.domainRefs named none (plan/domains.yaml, #1760). They are
	// picked once; spec.domainRefs, when set, wins over them.
	// +listType=set
	// +optional
	Domains []string `json:"domains,omitempty"`

	// autopilot is the mode the Problem runs in, set every reconcile:
	// spec.autopilot, or the operator's default, Ask, when that is unset.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +optional
	Autopilot string `json:"autopilot,omitempty"`

	// round is the number of the round running now or last run; 0 before the
	// first.
	// +optional
	Round int32 `json:"round,omitempty"`

	// roundPrompts is how many of spec.prompts the running or last round took.
	// +optional
	RoundPrompts int32 `json:"roundPrompts,omitempty"`

	// passes are those of the last round that had any.
	// +optional
	Passes *ProblemPasses `json:"passes,omitempty"`

	// parts are the parts of the last plan that says any, each with what is
	// installed for it, what is missing and what would have to be made.
	// +kubebuilder:validation:MaxItems=40
	// +listType=atomic
	// +optional
	Parts []ProblemPart `json:"parts,omitempty"`

	// proposal is what the plan that waits for a person would do, while a round
	// planned outside the cluster waits (docs/plans/plan-with-your-own-ai.md).
	// The operator works it out from the plan it checked, never from what the
	// planner says of it, and takes it away when the plan is applied, replaced or
	// dropped.
	// +optional
	Proposal *ProblemProposal `json:"proposal,omitempty"`

	// outsideAccounts are the Git accounts of the external Agents that plan the
	// Problem, each with the write access the operator gave it on the Problem's
	// repository, waits for, or refused, as a Unit's are. An account is listed
	// before its access is given and dropped after it is taken away. It has the
	// access while a round is planned outside, and not between rounds.
	// +listType=map
	// +listMapKey=agent
	// +kubebuilder:validation:MaxItems=16
	// +optional
	OutsideAccounts []UnitOutsideAccount `json:"outsideAccounts,omitempty"`

	// planIssue is the issue in the Problem's repository on which the round's
	// plan is offered to an agent outside the cluster, while it is open. It is
	// recorded before the round's Task names it, and dropped once it is closed.
	// +optional
	PlanIssue *ProblemPlanIssue `json:"planIssue,omitempty"`

	// planChanges are the changes a person asked of a round's plan before its
	// planner was replaced: the other planner starts with them.
	// +optional
	PlanChanges *ProblemPlanChanges `json:"planChanges,omitempty"`

	// draft is the last template a round had drafted because nothing
	// installed fit.
	// +optional
	Draft *ProblemDraft `json:"draft,omitempty"`

	// questions are the open questions for the person the context holds, each
	// with what is built meanwhile: the first seven. needsYou lists them too, and
	// nothing waits for an answer.
	// +kubebuilder:validation:MaxItems=7
	// +listType=atomic
	// +optional
	Questions []ProblemNeedsYou `json:"questions,omitempty"`

	// roundRequests are the requests the running or last round took, by
	// owner/name#number, or source:key for a request source's item, as
	// roundPrompts counts its prompts.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=200
	// +optional
	RoundRequests []string `json:"roundRequests,omitempty"`

	// promptsPlanned is how many of spec.prompts the last applied round took;
	// the prompts after them wait for the next round.
	// +optional
	PromptsPlanned int32 `json:"promptsPlanned,omitempty"`

	// parallel is how many issues each Crew the Problem made works on at once,
	// as a prompt asked: the planner relays it in plan/parallel.yaml and the
	// round that applies it records it here. spec.parallel wins over it
	// (docs/plans/done/problem-parallel.md).
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	// +optional
	Parallel int32 `json:"parallel,omitempty"`

	// parallelRound is the round whose prompt gave parallel.
	// +optional
	ParallelRound int32 `json:"parallelRound,omitempty"`

	// choices are what the planner chose in the last round, in plain words.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Choices []string `json:"choices,omitempty"`

	// created lists the objects the Problem made, over all rounds.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=500
	// +optional
	Created []ProblemObject `json:"created,omitempty"`

	// adoption is what a person needs to finish the adoption spec.adopt asks
	// for: the file to commit, and the checks to choose.
	// +optional
	Adoption *ProblemAdoption `json:"adoption,omitempty"`

	// issues lists the issues the Problem filed, over all rounds.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=500
	// +optional
	Issues []ProblemIssue `json:"issues,omitempty"`

	// reshapes are the splits, merges and moves rounds proposed, waiting
	// for the person or being carried out, and the last ones done; at most 20.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +optional
	Reshapes []ProblemReshape `json:"reshapes,omitempty"`

	// suggestions are the reviewers' suggestions waiting in the repositories
	// of the Units the Problem made, oldest first; at most 50. A prompt
	// answers them: the operator takes the ones it says to take, ready for
	// the Crew, and closes the ones it says to skip.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Suggestions []ProblemSuggestion `json:"suggestions,omitempty"`

	// suggestionsWaiting is how many reviewers' suggestions wait for an
	// answer, those past the 50 listed too.
	// +optional
	SuggestionsWaiting int32 `json:"suggestionsWaiting,omitempty"`

	// failed are the issues handed back to a person in the repositories of
	// the Units the Problem made, by Unit and number; at most 50. A
	// prompt says whether to try them again.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Failed []ProblemFailedIssue `json:"failed,omitempty"`

	// failedWaiting is how many failed issues wait for an answer, those past
	// the 50 listed too.
	// +optional
	FailedWaiting int32 `json:"failedWaiting,omitempty"`

	// attention lists what the Problem made that it leaves alone for now, as
	// it may heal by itself, and when it acts if it hasn't; at most 100.
	// Empty while autopilot is Off.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=100
	// +optional
	Attention []ProblemHealing `json:"attention,omitempty"`

	// needsYou lists what only the person can decide, oldest first, each
	// with what the Problem would do; at most 50. A prompt answers it. Empty
	// while autopilot is Off.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	NeedsYou []ProblemNeedsYou `json:"needsYou,omitempty"`

	// needsYouWaiting is how many items need the person, those past the 50
	// listed too.
	// +optional
	NeedsYouWaiting int32 `json:"needsYouWaiting,omitempty"`

	// learnedPreferences are the preferences the planner proposed and the
	// person said yes to in a prompt, oldest first. The planner follows them
	// beside spec.preferences; the person may copy one into the spec to make
	// it their own.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	LearnedPreferences []ProblemPreference `json:"learnedPreferences,omitempty"`

	// preferenceProposals are the preferences the planner proposed that wait
	// for the person's yes or no, whatever the autopilot; each is listed under
	// needsYou.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=10
	// +optional
	PreferenceProposals []ProblemPreference `json:"preferenceProposals,omitempty"`

	// refusedPreferences are the proposals the person said no to, newest
	// last; the newest 50 are kept. The planner doesn't propose one again on
	// the same evidence.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	RefusedPreferences []ProblemPreference `json:"refusedPreferences,omitempty"`

	// context is the open context on the Problem repository's main as the
	// last round found or left it: each file's kind, name, links and Units,
	// what a typed file says it is, and what is missing or wrong; by name, the
	// first 300, and fewer when they hold more than 256 KiB. The UI draws it
	// as a graph; agents read the files themselves.
	// +kubebuilder:validation:MaxItems=300
	// +listType=atomic
	// +optional
	Context []ProblemContextItem `json:"context,omitempty"`

	// contextFiles is how many files the context holds, those not listed too.
	// +optional
	ContextFiles int32 `json:"contextFiles,omitempty"`

	// contextCommit is the commit of main that context was read at, for a
	// change to name as read.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	ContextCommit string `json:"contextCommit,omitempty"`

	// contextChanges are the answers to spec.contextChanges, oldest first:
	// one for each the spec still lists and the newest of those it dropped,
	// at most 40.
	// +listType=map
	// +listMapKey=id
	// +kubebuilder:validation:MaxItems=40
	// +optional
	ContextChanges []ProblemContextChangeStatus `json:"contextChanges,omitempty"`

	// contextGaps is how many things the context doesn't say yet, those about
	// a Unit too. gaps.md in the Problem's repository lists them. It is no
	// score: nothing waits for it.
	// +optional
	ContextGaps int32 `json:"contextGaps,omitempty"`

	// contextSeen is what the checks on the Units' main saw of the context
	// (seen/ in the Problem's repository): links that fail now and worked
	// before, each with when it worked, then what was built and nobody
	// planned, then links seen working; at most 300. The operator writes it
	// from the Git host's CI runs, never from what an agent says.
	// +kubebuilder:validation:MaxItems=300
	// +listType=atomic
	// +optional
	ContextSeen []ProblemContextSighting `json:"contextSeen,omitempty"`

	// contextSeenTotal is how many there are, those not listed too.
	// +optional
	ContextSeenTotal int32 `json:"contextSeenTotal,omitempty"`

	// contextChecks is how each Unit's main was last found, for contextSeen;
	// only with a context that says what the Units do.
	// +kubebuilder:validation:MaxItems=200
	// +listType=map
	// +listMapKey=unit
	// +optional
	ContextChecks []ProblemContextCheck `json:"contextChecks,omitempty"`

	// requests are the GitHub issues of spec.releases repositories and the
	// items of spec.requestSources taken as requests and still open, oldest
	// first; at most 50. A request leaves the list once it is closed on its
	// tracker.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Requests []ProblemRequest `json:"requests,omitempty"`

	// requestsWaiting is how many requests are open, those past the 50
	// listed too.
	// +optional
	RequestsWaiting int32 `json:"requestsWaiting,omitempty"`

	// requestsSettled are, per repository that takes requests, the numbers
	// in its entry's accepted and declined whose issues are closed on GitHub
	// and no request has: they do nothing more, and may be dropped from the
	// spec, which keeps the lists under their cap. The UI drops them when it
	// answers a request.
	// +listType=map
	// +listMapKey=repository
	// +kubebuilder:validation:MaxItems=10
	// +optional
	RequestsSettled []ProblemRequestsSettled `json:"requestsSettled,omitempty"`

	// requestSourcesSettled are, per spec.requestSources entry, the numbers in
	// its accepted and declined whose items are closed and no request has, as
	// requestsSettled are for a releases repository.
	// +listType=map
	// +listMapKey=source
	// +kubebuilder:validation:MaxItems=10
	// +optional
	RequestSourcesSettled []ProblemRequestSourceSettled `json:"requestSourcesSettled,omitempty"`

	// tended are the failed issues rounds answered and the Problem remembers,
	// so it raises one again only when its tries grow or a wait lapses; at
	// most 50.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Tended []ProblemTendedIssue `json:"tended,omitempty"`

	// tendRound is the last tending round: a round with no new prompt that
	// decides the failed issues.
	// +optional
	TendRound int32 `json:"tendRound,omitempty"`

	// lastTendTime is when the last tending round started.
	// +optional
	LastTendTime *metav1.Time `json:"lastTendTime,omitempty"`

	// apps has a line per Unit the Problem made, then one per spec.releases
	// entry naming no Unit it made: whether its releases are on, where
	// they are published, the latest one, and a sentence on how they go.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=100
	// +optional
	Apps []ProblemApp `json:"apps,omitempty"`

	// history has an entry per round, oldest first; the newest 20 are kept.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +optional
	History []ProblemRound `json:"history,omitempty"`

	// repositoryURL is the Problem's own repository, where every round's plan
	// is kept.
	// +optional
	RepositoryURL string `json:"repositoryURL,omitempty"`

	// costMilliUSD is what the Problem's planning cost over all rounds, in
	// thousandths of a US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts the planner runs, over all rounds, whose agent
	// didn't report what they cost; costMilliUSD leaves them out.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// tokens is what the planner runs used over all rounds, and how large the
	// largest session got.
	// +optional
	Tokens *TokenUsage `json:"tokens,omitempty"`

	// dailySpend is what the app's agent runs cost today, while
	// spec.dailyBudgetUSD is set.
	// +optional
	DailySpend *ProblemDailySpend `json:"dailySpend,omitempty"`

	// observedGeneration is the spec generation the status reflects.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// conditions: Planned says whether the last round's plan is applied, and
	// why not. NeedsInput, while True, says in one sentence what the Problem
	// waits for from the person. NeedsYou, while True, says the first of
	// needsYou and how many more. Requests says whether the issues of the
	// repositories that take requests can be read. WithinDailyBudget says
	// whether today's agent runs may still start, while spec.dailyBudgetUSD
	// is set.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories=thopus
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Display Name",type=string,JSONPath=".spec.displayName"
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=".status.phase"
// +kubebuilder:printcolumn:name="Round",type=integer,JSONPath=".status.round"
// +kubebuilder:printcolumn:name="Suggestions",type=integer,JSONPath=".status.suggestionsWaiting"
// +kubebuilder:printcolumn:name="Failed",type=integer,JSONPath=".status.failedWaiting"
// +kubebuilder:printcolumn:name="Needs you",type=integer,JSONPath=".status.needsYouWaiting"
// +kubebuilder:printcolumn:name="Releases",type=string,JSONPath=".status.apps[*].lastRelease.tag"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"
// A write that raises spec.promptsRetired may retire only prompts a round
// has planned: a prompt no round took would be lost (#859). The rule reads
// the stored status, so it holds on updates only; status writes leave the
// spec as it was and pass.
// +kubebuilder:validation:XValidation:rule="(has(self.spec.promptsRetired) ? self.spec.promptsRetired : 0) <= (has(oldSelf.spec.promptsRetired) ? oldSelf.spec.promptsRetired : 0) || (has(self.spec.promptsRetired) ? self.spec.promptsRetired : 0) <= (has(self.status) && has(self.status.promptsPlanned) ? self.status.promptsPlanned : 0)",message="promptsRetired can't pass status.promptsPlanned: retire only prompts a round has planned"

// Problem is what a set of Units is for. Written with an idea in plain words
// and its follow-up prompts, a planner Agent turns each round (the idea, then
// each batch of new prompts) into Units, a Crew per new Unit and the first
// issues, and says in plain words what it chose. Written without one, it is
// the hand-written home of hand-written Units. It owns its Units: deleting
// it deletes them, and keeps their repositories and its own.
type Problem struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec holds the idea, the prompts and the Agents
	// +required
	Spec ProblemSpec `json:"spec"`

	// status defines the observed state of Problem
	// +optional
	Status ProblemStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ProblemList contains a list of Problem
type ProblemList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Problem `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Problem{}, &ProblemList{})
		return nil
	})
}
