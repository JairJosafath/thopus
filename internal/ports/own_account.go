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

// OwnAccount is a Git host as an account sees it with its own credential,
// whoever owns the repositories: what `thopus` on a person's machine asks, which
// knows its account and no owner (docs/plans/done/plan-with-your-own-ai.md, step 3).
type OwnAccount interface {
	// WritableRepositories returns the repositories the credential's account
	// may write, sorted by owner and name, each with the addresses its owner's
	// GitHost.Repository gives. What it may only read, an archived repository
	// and an invitation nobody accepted are left out. It reads every page and
	// fails rather than return a part. It says what the host says and no more:
	// an account's own repositories and those it administers are in it, so who
	// reads offers there checks who wrote them.
	WritableRepositories(ctx context.Context) ([]Repository, error)
}

// The one token an account gets for its person's code (CodeExchange): its name
// on the host, and its scopes, comma-separated, which are those that
// docs/guides/external-agents.md names. An account with any other token isn't
// what the operator made (OutsideAccounts).
const (
	ConnectTokenName   = "thopus-connect"
	ConnectTokenScopes = "write:repository,write:issue,read:user"
)

// CodeExchange is the person's side of OutsideAccounts, on a host that has it:
// it turns the one-time code into the account's token, on the person's machine.
type CodeExchange interface {
	// ConnectWithCode makes the account's one token with code and returns it.
	// The host holds no copy, so what is returned is the only one. The error is
	// ErrCodeRefused for a code that is wrong, used or over, and never holds
	// the code.
	ConnectWithCode(ctx context.Context, account, code string) (Credentials, error)
}

// ErrCodeRefused is ConnectWithCode's error for a code that no longer works, or
// never did, and for one that made its token already. A new code is the way on.
var ErrCodeRefused = errors.New("the Git host doesn't take this code: it was used, it is over, or it is mistyped")
