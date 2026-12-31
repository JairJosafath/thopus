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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// AgentSpec is who does a Task's work, and the image it runs in, or, for an
// external Agent, the Git host account it works as.
// +kubebuilder:validation:XValidation:rule="has(self.external) == (has(self.harness) && self.harness == 'external')",message="set external exactly when harness is external"
// +kubebuilder:validation:XValidation:rule="!has(self.harness) || self.harness != 'external' || (!has(self.image) && !has(self.model) && !has(self.credentialsSecretRef) && !has(self.env) && (!has(self.resources) || (!has(self.resources.limits) && !has(self.resources.requests) && !has(self.resources.claims))))",message="an external Agent has no image, model, credentialsSecretRef, resources or env: the factory runs nothing for it"
// +kubebuilder:validation:XValidation:rule="!has(self.harness) || self.harness != 'external' || (!has(self.nodeSelector) && !has(self.tolerations) && !has(self.affinity) && !has(self.runtimeClassName))",message="an external Agent has no nodeSelector, tolerations, affinity or runtimeClassName: the factory runs no sandbox for it"
// +kubebuilder:validation:XValidation:rule="!has(self.upstream) || !has(self.harness) || (self.harness != 'stand-in' && self.harness != 'external')",message="upstream names the model proxy's upstream a harness calls; the stand-in and an external Agent call none"
// +kubebuilder:validation:XValidation:rule="(has(self.harness) && self.harness == 'external') == (has(oldSelf.harness) && oldSelf.harness == 'external')",message="harness can't change to or from external; create a new Agent"
// +kubebuilder:validation:XValidation:rule="!has(self.approach) || self.approach == 'default' || !has(self.harness) || self.harness == 'claude-code' || self.harness == 'stand-in'",message="approach lean is for harness claude-code or stand-in: codex, opencode and gemini-cli keep their default, and an external Agent takes no approach"
// +kubebuilder:validation:XValidation:rule="!has(self.harness) || self.harness != 'opencode' || (has(self.model) && size(self.model) > 0)",message="harness opencode needs a model: OpenCode has no default of its own"
type AgentSpec struct {
	// displayName is a human-friendly name.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// description says what this Agent is good at.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// image runs thopus-agent, the agent CLI and the toolchain of the Units it
	// works on. Leave it out for the image of the operator's release (its
	// --agent-image), which an upgrade then changes with it; status.image says
	// which one that is. An external Agent has none.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	// +optional
	Image string `json:"image,omitempty"`

	// harness is the agent program thopus-agent runs: claude-code (Claude Code, headless),
	// codex (OpenAI's Codex CLI, headless), opencode (OpenCode 2, headless; it needs a model),
	// gemini-cli (Google's Gemini CLI, headless) or stand-in (a scripted change, review and plan from the
	// catalog, for tests and demos). external is an agent the factory does not run, which works as
	// its own account on the Git host (docs/plans/done/external-agents.md); spec.external
	// says which. It can't change to or from external.
	// +kubebuilder:validation:Enum=claude-code;stand-in;codex;opencode;gemini-cli;external
	// +kubebuilder:default=claude-code
	// +optional
	Harness AgentHarness `json:"harness,omitempty"`

	// approach is how the harness is run for its role: default (what the
	// harness does on its own: every tool, and every setting source and MCP
	// server it finds) or lean (each role offered only the tools it needs,
	// the triager reading alone and the roles that give a verdict writing no
	// file, no web tools, and only the repository's project settings, with no
	// MCP server). lean is for claude-code and stand-in
	// (docs/plans/done/harness-choice.md, decisions 1 to 4).
	// +kubebuilder:validation:Enum=default;lean
	// +kubebuilder:default=default
	// +optional
	Approach AgentApproach `json:"approach,omitempty"`

	// model is the model the harness uses, such as claude-sonnet-5-5; empty means
	// the harness's default. Pick it for the role: a strong model reviews. opencode has no
	// default, and on a Secret of the Agent's own its model is provider/model, such as
	// anthropic/claude-sonnet-5-5.
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]*$`
	// +optional
	Model string `json:"model,omitempty"`

	// upstream names the model proxy's upstream the harness calls when the
	// Agent is on the factory's shared key: one of the chart's
	// agents.modelProxy.upstreams, such as local for a model served in the
	// cluster. Empty is the harness's own: Anthropic's for claude-code, openai
	// for codex and opencode, gemini for gemini-cli. The operator doesn't know the proxy's upstreams; a name the
	// proxy lacks fails the run with the proxy's 404. An Agent on a Secret of
	// its own calls its vendor directly, and upstream does nothing for it.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`
	// +optional
	Upstream string `json:"upstream,omitempty"`

	// credentialsSecretRef names the Secret with the agent's model credentials, such
	// as CLAUDE_CODE_OAUTH_TOKEN. Every key becomes an environment variable.
	// +optional
	CredentialsSecretRef *LocalRef `json:"credentialsSecretRef,omitempty"`

	// maxRounds is how many implement rounds a Task gets before it fails.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +kubebuilder:default=3
	// +optional
	MaxRounds int32 `json:"maxRounds,omitempty"`

	// sessionTokenLimit is how large, in tokens, one agent session may grow:
	// past it, the session writes where it stands and hands off to a fresh one,
	// at most three times per agent call. Pick it for the model and the role.
	// +kubebuilder:validation:Minimum=20000
	// +kubebuilder:validation:Maximum=1000000
	// +kubebuilder:default=130000
	// +optional
	SessionTokenLimit int32 `json:"sessionTokenLimit,omitempty"`

	// timeoutMinutes bounds one sandbox run.
	// +kubebuilder:validation:Minimum=5
	// +kubebuilder:validation:Maximum=240
	// +kubebuilder:default=45
	// +optional
	TimeoutMinutes int32 `json:"timeoutMinutes,omitempty"`

	// resources for the sandbox's container.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// nodeSelector puts the Agent's sandboxes on nodes with these labels, such
	// as a node pool of its own. It replaces the install's (the operator's
	// --sandbox-placement) when set (#123).
	// +kubebuilder:validation:MaxProperties=16
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// tolerations let the Agent's sandboxes run on tainted nodes, such as spot
	// nodes or a pool kept for agents. They replace the install's when set.
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	// +optional
	Tolerations []corev1.Toleration `json:"tolerations,omitempty"`

	// affinity is the sandbox pod's affinity, such as keeping it off the nodes
	// the Git host runs on. It replaces the install's when set.
	// +optional
	Affinity *corev1.Affinity `json:"affinity,omitempty"`

	// runtimeClassName is the RuntimeClass the Agent's sandboxes run under,
	// such as a sandboxed runtime like gVisor or Kata; unset, the install's,
	// and without one the cluster's default.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	RuntimeClassName string `json:"runtimeClassName,omitempty"`

	// env adds plain settings to the sandbox, such as THOPUS_AGENT_FAKE=1 for the stand-in agent.
	// +listType=map
	// +listMapKey=name
	// +optional
	Env []corev1.EnvVar `json:"env,omitempty"`

	// external is an Agent the factory does not run: the account it works as on
	// the Git host, the roles it may fill outside the cluster, and its lease. It
	// is set exactly when harness is external. timeoutMinutes and
	// sessionTokenLimit mean nothing for it.
	// +optional
	External *AgentExternal `json:"external,omitempty"`
}

// AgentStatus is what the operator reports of an Agent.
type AgentStatus struct {
	// image is the image the Agent's next run is made with, or a suspended run
	// resumes on: spec.image, or without one the image of the operator's
	// release. A run that is going on keeps the image it was made with. Empty
	// for an external Agent, and for one without an image while the operator
	// has none to give (no --agent-image): its Tasks then wait, reason
	// AgentImageUnknown.
	// +kubebuilder:validation:MaxLength=512
	// +optional
	Image string `json:"image,omitempty"`

	// external is what the operator knows of an external Agent's connection.
	// +optional
	External *AgentExternalStatus `json:"external,omitempty"`

	// conditions: Connected, for an external Agent, says whether its person's
	// AI is connected, and why not.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// AgentExternalStatus is an external Agent's account on the Git host and the
// last sign of the agent that works as it. thopus can't see whether that agent
// runs, so nothing here says it does (docs/plans/done/plan-with-your-own-ai.md).
type AgentExternalStatus struct {
	// account is the login the rest is about: spec.external.account when the
	// operator last looked, so that a changed one is told from it.
	// +kubebuilder:validation:MaxLength=40
	// +optional
	Account string `json:"account,omitempty"`

	// accountMade says the operator made the account, marked it with the Agent's
	// uid, and closes it with the Agent. Otherwise the account and its token are
	// its holder's, and only they can end the token.
	// +optional
	AccountMade bool `json:"accountMade,omitempty"`

	// codeSecret names the Secret of the last code the operator took up. The
	// operator deletes the Secret once the account is made with it, and spec keeps
	// its name: another name in spec.external.codeSecretRef is a new code.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	CodeSecret string `json:"codeSecret,omitempty"`

	// codeExpiresAt is until when that code works; unset once it is used.
	// +optional
	CodeExpiresAt *metav1.Time `json:"codeExpiresAt,omitempty"`

	// connectedAt is when the operator first saw the account connected.
	// +optional
	ConnectedAt *metav1.Time `json:"connectedAt,omitempty"`

	// lastSignAt is when the agent last gave a sign: a claim, a renewal, a push
	// or a done on the Git host.
	// +optional
	LastSignAt *metav1.Time `json:"lastSignAt,omitempty"`
}

// ConditionConnected is True on an external Agent once its person's AI is
// connected: its account has a token, or gave a sign.
const ConditionConnected = "Connected"

// ConditionConnected's reasons.
const (
	// ReasonAgentConnected is its reason while True.
	ReasonAgentConnected = "Connected"
	// ReasonWaitingForCode: the account is made, and its code isn't used yet.
	ReasonWaitingForCode = "WaitingForCode"
	// ReasonCodeExpired: nobody used the code in its hour.
	ReasonCodeExpired = "CodeExpired"
	// ReasonWaitingForSign: an account the operator didn't make has given no sign.
	ReasonWaitingForSign = "WaitingForSign"
	// ReasonAccountRefused: the operator doesn't use the account, such as one that
	// exists and that it didn't make; the message says why.
	ReasonAccountRefused = "AccountRefused"
	// ReasonCodeRefused: the Secret that codeSecretRef names is no one-time code's.
	ReasonCodeRefused = "CodeRefused"
	// ReasonHostNotReached: the Git host couldn't be asked, or failed, so the
	// account isn't yet what it should be; the message says why, and the operator
	// tries again.
	ReasonHostNotReached = "HostNotReached"
	// ReasonAgentStopped: spec.external.stopped ended the connection.
	ReasonAgentStopped = "Stopped"
)

// AgentExternal is how an agent outside the cluster fills a Crew's spot
// (docs/plans/done/external-agents.md, decisions 5, 7, 9 and 10).
// The admission policy external-agents-by-a-person holds who changes it: its
// delegateOf, and stopped alone, to true, any person who may change Agents.
type AgentExternal struct {
	// account is the agent's own login on the Unit's Git host, one that does
	// not administer the repository. The factory gives it write access to the
	// repository while a Crew names the Agent, and takes it away after; its token
	// is its holder's and never enters the cluster.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=40
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._-]*$`
	// +required
	Account string `json:"account"`

	// roles are the spots the Agent may fill outside the cluster: implementer,
	// specWriter, triager and planner. A reviewer, verifier, a Scorer's judge
	// and a Benchmark's Agent always run in the cluster: an external Agent named
	// there, or in a role it does not list, stops the Crew or the Task with
	// ExternalNotAllowed. So does planner for now: it may be listed, and is
	// planned (#962).
	// +listType=set
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=4
	// +required
	Roles []ExternalRole `json:"roles"`

	// delegateOf is the person, as the API server names them, whose delegate the
	// agent is: the one who registered it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	// +required
	DelegateOf string `json:"delegateOf"`

	// leaseMinutes is how long a claim or a renewal of the agent's holds its run.
	// +kubebuilder:validation:Minimum=10
	// +kubebuilder:validation:Maximum=1440
	// +kubebuilder:default=60
	// +optional
	LeaseMinutes int32 `json:"leaseMinutes,omitempty"`

	// graceMinutes is how long past its lease a silent run is given before the
	// operator ends it.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=60
	// +kubebuilder:default=5
	// +optional
	GraceMinutes int32 `json:"graceMinutes,omitempty"`

	// codeSecretRef names the Secret that holds, under the key code alone, the
	// one-time code its person connects the agent with. On the chart's Git host
	// the operator makes the account with it, and deletes the Secret then, or once
	// it is an hour old, when the code is over; a new code is a new Secret. So it can only be
	// a Secret that a code is stored in, ui-<8 to 40 small letters and digits>,
	// never a token's, which has its address in its name.
	// +kubebuilder:validation:XValidation:rule="self.name.matches('^ui-[a-z0-9]{8,40}$')",message="codeSecretRef names a one-time code's Secret, ui-<8 to 40 small letters and digits>: the operator deletes it"
	// +optional
	CodeSecretRef *LocalRef `json:"codeSecretRef,omitempty"`

	// stopped ends the connection: no work goes to the agent, its access to the
	// Units' repositories is taken away and, for an account the operator made, its
	// token is ended and the account locked. Any person who may change Agents may
	// set it, and only delegateOf may take it away; connecting again takes a new
	// code. The token of an account that the operator didn't make is its holder's
	// to end, on the Git host.
	// +optional
	Stopped bool `json:"stopped,omitempty"`
}

// ExternalRole is a spot an external Agent may fill.
// +kubebuilder:validation:Enum=implementer;specWriter;triager;planner
type ExternalRole string

// External roles.
const (
	ExternalImplementer ExternalRole = "implementer"
	ExternalSpecWriter  ExternalRole = "specWriter"
	ExternalTriager     ExternalRole = "triager"
	ExternalPlanner     ExternalRole = "planner"
)

// AgentApproach is how an Agent's harness is run for its role.
type AgentApproach string

// Agent approaches.
const (
	ApproachDefault AgentApproach = "default"
	ApproachLean    AgentApproach = "lean"
)

// AgentHarness is the agent program an Agent runs.
type AgentHarness string

// Agent harnesses.
const (
	HarnessClaudeCode AgentHarness = "claude-code"
	HarnessStandIn    AgentHarness = "stand-in"
	// HarnessCodex is OpenAI's Codex CLI.
	HarnessCodex AgentHarness = "codex"
	// HarnessOpenCode is OpenCode 2.
	HarnessOpenCode AgentHarness = "opencode"
	// HarnessGeminiCLI is Google's Gemini CLI.
	HarnessGeminiCLI AgentHarness = "gemini-cli"
	// HarnessExternal is an agent the factory does not run: the operator
	// starts nothing and reads the run from the Git host.
	HarnessExternal AgentHarness = "external"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories=thopus;c4catalog
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Display Name",type=string,JSONPath=".spec.displayName"
// +kubebuilder:printcolumn:name="Harness",type=string,JSONPath=".spec.harness"
// +kubebuilder:printcolumn:name="Approach",type=string,JSONPath=".spec.approach",priority=1
// +kubebuilder:printcolumn:name="Model",type=string,JSONPath=".spec.model"
// +kubebuilder:printcolumn:name="Image",type=string,JSONPath=".status.image"
// +kubebuilder:printcolumn:name="Rounds",type=integer,JSONPath=".spec.maxRounds"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// Agent is a catalog entry: an agent that does Tasks in a sandbox. It is owned by
// the Project.
type Agent struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the agent's image, credentials and limits
	// +required
	Spec AgentSpec `json:"spec"`

	// status is what the operator reports of the Agent
	// +optional
	Status AgentStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// AgentList contains a list of Agent
type AgentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Agent `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Agent{}, &AgentList{})
		return nil
	})
}
