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

package ports

import (
	"context"
	"errors"
)

// AgentTokenScopes are what an agent bot's token may do, comma-separated: push
// to its repository, and read the owner's packages, where the go command
// fetches the factory's released modules (Gitea answers a token without it
// with a 401, which stops the go command where a 404 lets it go on). A token
// made with other scopes is out of date.
const AgentTokenScopes = "write:repository,read:package"

// AgentAccess is the agent credential port (docs/architecture.md, "Ports"):
// a credential that writes to one repository and no other, minted for an
// agent's sandboxes from the operator's own, revoked when the agent's work
// is done.
type AgentAccess interface {
	// EnsureAgentAccess makes user a bot that can write to repo only, and returns
	// a fresh token for it.
	EnsureAgentAccess(ctx context.Context, repo Repository, user string) (Credentials, error)
	// RemoveAgentAccess takes away what EnsureAgentAccess gave user on repo: a
	// host where user is a bot account deletes it, and its tokens with it. One
	// that the host won't delete loses both all the same and is locked, stays
	// the operator's (AgentAccounts), and works again after EnsureAgentAccess,
	// with its new token alone. A call that failed can be done again. A user
	// already gone is no error.
	RemoveAgentAccess(ctx context.Context, repo Repository, user string) error
	// RevokeOldAgentTokens revokes the tokens EnsureAgentAccess made for user
	// before an upgrade changed their scopes, and keeps the current one. A user
	// that doesn't exist is no error.
	RevokeOldAgentTokens(ctx context.Context, user string) error
}

// AgentAccounts is an optional capability of AgentAccess, of a host where an
// agent works as an account with a name anybody may have there, such as the
// in-cluster host's bot users. The adapter uses only the accounts it made.
// Every method of AgentAccess on any other account changes nothing and returns
// an *AgentAccessUnavailable that says what to do. Find it with a type
// assertion.
type AgentAccounts interface {
	// HasAgentAccount reports whether the host has the account user that
	// EnsureAgentAccess made. For one it didn't make it returns that error.
	HasAgentAccount(ctx context.Context, user string) (bool, error)
	// ClaimAgentAccount returns the account holder's agents work as on repo:
	// the one holder has already, else the first of its Users that is free,
	// which it makes, or that only holder has worked as. The host notes whose
	// it is, where no agent can change it, so no two holders get the same.
	// live says whether current, the credential kept from before, is that
	// account's and still writes to repo; EnsureAgentAccess mints another
	// if not. When none can be had, or the first is an account the
	// operator didn't make, it returns an *AgentAccessUnavailable.
	ClaimAgentAccount(ctx context.Context, repo Repository, holder AgentHolder, current Credentials) (user string,
		live bool, err error)
	// FindAgentAccount returns the account holder has on repo, "" for none,
	// and changes nothing.
	FindAgentAccount(ctx context.Context, repo Repository, holder AgentHolder) (user string, err error)
}

// AgentHolder is whose agents work as an account: one Unit, or one Problem.
type AgentHolder struct {
	// Name is the holder's alone.
	Name string
	// Users are the names its account may have, best first. Another holder
	// may have the first of them too; the rest are this holder's alone.
	Users []string
}

// AgentAccessUnavailable is the error of an AgentAccess that can't mint a
// credential as its provider is configured, which no retry changes. Reason
// is the reason of the provider's condition, CamelCase, and Message says
// what is missing and where to add it.
type AgentAccessUnavailable struct {
	Reason  string
	Message string
}

func (e *AgentAccessUnavailable) Error() string { return e.Message }

// AgentAccessChecker is an AgentAccess that can say whether it mints as it
// is configured, without minting and without calling its host: nil, or an
// *AgentAccessUnavailable.
type AgentAccessChecker interface {
	CheckAgentAccess() error
}

// OperatorOpensPullRequests is an AgentAccess that can say whether its
// agents' credentials open no pull request, so the operator's account opens
// a Task's in the agent's place (#369). An AgentAccess that is none gives
// credentials that open them. Find it with a type assertion.
type OperatorOpensPullRequests interface {
	OperatorOpensPullRequests() bool
}

// ReadAccess is an optional capability of AgentAccess, of a host whose agent
// credential reaches one repository, such as a GitHub App's installation
// token: a second credential that reads repos and does nothing else, so a
// run or a CI job can fetch a Go module or clone a related repository of the
// project from another private repository (#418). A host whose agents read
// the owner's repositories already, as the in-cluster host's bots do, has no
// need of it.
// Find it with a type assertion.
type ReadAccess interface {
	// EnsureReadAccess returns a fresh credential, named user, that reads
	// the contents of repos and nothing else. Its Expires says when it runs
	// out; it is not revoked.
	EnsureReadAccess(ctx context.Context, repos []Repository, user string) (Credentials, error)
}

// RepositoryActions is an optional capability of the CI port: the Actions
// secrets of one repository, which only its own workflows read (#418). A
// CI that has it implements it too; find it with a type assertion.
type RepositoryActions interface {
	// SetRepositoryActionsSecret creates or updates repo's secret name.
	SetRepositoryActionsSecret(ctx context.Context, repo Repository, name, value string) error
	// DeleteRepositoryActionsSecret removes repo's secret name; one that
	// isn't there, or whose repository isn't, is removed already.
	DeleteRepositoryActionsSecret(ctx context.Context, repo Repository, name string) error
}

// The reasons of a provider's agent access that every host shares; a host
// that lacks something of its own names it in an AgentAccessUnavailable.
const (
	ReasonAgentAccessAvailable   = "Available"
	ReasonAgentAccessCheckFailed = "CheckFailed"
)

// AgentAccessState says what a provider's condition says of its agent
// access: whether agents get credentials there, the reason and a message.
// An AgentAccess that is no AgentAccessChecker always mints. Where they get
// none, the provider still scaffolds and reads issues, and no Task starts.
func AgentAccessState(access AgentAccess) (available bool, reason, message string) {
	checker, ok := access.(AgentAccessChecker)
	if !ok {
		return true, ReasonAgentAccessAvailable, "Agents get a credential of their own for each repository."
	}
	err := checker.CheckAgentAccess()
	if err == nil {
		return true, ReasonAgentAccessAvailable, "Agents get a credential of their own for each repository."
	}
	if unavailable, ok := errors.AsType[*AgentAccessUnavailable](err); ok {
		return false, unavailable.Reason, unavailable.Message
	}
	return false, ReasonAgentAccessCheckFailed, err.Error()
}
