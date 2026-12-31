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

import "context"

// OutsideAccounts is an optional capability of a Git host's provider, of a host
// where the operator administers the accounts: it makes the account of a
// person's own AI for a one-time code, and ends it
// (docs/plans/done/plan-with-your-own-ai.md, "The code"). Find it with a type
// assertion.
//
// The account is known by a mark, which holds the uid of the Agent it was made
// for and which only an administrator of the host can write or read back. So
// SealOutsideAccount, CloseOutsideAccount and OutsideAccount take that uid and
// no name: an account without the mark can't be reached by them. The mark is
// part of the host's own record of the account, and goes with it into a backup
// and out of it.
//
// A restored host can have an account as it was: its code working again, or its
// token. So a caller holds the host to what it wants each time it looks, and
// not once: it seals an account whose code no longer is anybody's, and closes
// that of an Agent that is stopped.
//
// What the account may write is given and taken with GitHost's GiveWriteAccess
// and RemoveAccountAccess, as any account's.
type OutsideAccounts interface {
	// OpenOutsideAccount makes the account name for the Agent uid, with code as
	// what signs it in, or renews it with a new code. Whatever the Agent had
	// before ends first: its code, its token and its account of another name.
	// A name that is taken, by an account of anybody else, a mark of another
	// Agent or an account that was used otherwise, is an
	// *OutsideAccountRefused, and that account stays as it is.
	OpenOutsideAccount(ctx context.Context, uid, name, code string) error
	// OutsideAccount reads the Agent's account. An *OutsideAccountRefused says
	// that the account isn't as the operator left it, such as one that somebody
	// signed in to: the caller closes it.
	OutsideAccount(ctx context.Context, uid string) (OutsideAccount, error)
	// SealOutsideAccount ends the code and keeps the token made with it, and
	// reports whether there is one. An account without a token is closed. So is
	// one that the code was used on for anything else, with an
	// *OutsideAccountRefused.
	SealOutsideAccount(ctx context.Context, uid string) (connected bool, err error)
	// CloseOutsideAccount ends the Agent's code and token, and locks the
	// account. The account stays, as the author of what it wrote. An Agent
	// that has none is no error.
	CloseOutsideAccount(ctx context.Context, uid string) error
}

// OutsideAccount is the account of a person's own AI, as the host has it.
type OutsideAccount struct {
	// Name is the account's login, "" when the Agent has none.
	Name  string
	State OutsideAccountState
}

// OutsideAccountState is how far an OutsideAccount is.
type OutsideAccountState string

// The states of an OutsideAccount. In OutsideAccountCodeUsed the token is there
// and the code still works: SealOutsideAccount ends the code.
const (
	OutsideAccountNone      OutsideAccountState = ""
	OutsideAccountWaiting   OutsideAccountState = "WaitingForCode"
	OutsideAccountCodeUsed  OutsideAccountState = "CodeUsed"
	OutsideAccountConnected OutsideAccountState = "Connected"
	OutsideAccountClosed    OutsideAccountState = "Closed"
)

// MinCodeLength is the fewest characters a one-time code has: 192 random bits
// in base64url. While it works, the code is all that guards the account.
const MinCodeLength = 32

// OutsideAccountRefused is the error of OutsideAccounts for an account that it
// doesn't use, which no retry changes. Message says why and what to do.
type OutsideAccountRefused struct{ Message string }

func (e *OutsideAccountRefused) Error() string { return e.Message }
