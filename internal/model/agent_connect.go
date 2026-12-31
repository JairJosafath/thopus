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

package model

// The account of a person's own AI, which the operator makes for a one-time
// code (docs/plans/done/plan-with-your-own-ai.md, step 7). ConnectNext decides one
// look at it, from what is recorded and what the Git host has, so a look that
// broke off anywhere is taken up by the next.

// CodeLifeMinutes is how long a one-time code works, from when it was made.
const CodeLifeMinutes = 60

// ConnectFacts is what one look at an external Agent's account sees.
type ConnectFacts struct {
	// Stopped is spec.external.stopped.
	Stopped bool
	// NewCode: the Agent names another code than the one last taken up.
	NewCode bool
	// Moved: the Agent names another account than the one last taken up.
	Moved bool
	// Waiting: a code was taken up, and is neither used nor over as recorded.
	Waiting bool
	// Over: the time of that code has passed.
	Over bool
	// Connected: the account was seen connected, as recorded.
	Connected bool
	// Secret: the code last taken up is still in its Secret. It is deleted once
	// the host has the code, and before an account is closed, so the host
	// never got a code that is still there, or took it a moment ago.
	Secret bool

	// HostCode and HostToken are what works on the host now.
	HostCode, HostToken bool
	// HostRefused: the account isn't as the operator left it.
	HostRefused bool
}

// ConnectStep is what a look does.
type ConnectStep string

// The steps of ConnectNext.
const (
	// ConnectStop ends the account because its person, or another, stopped it.
	ConnectStop ConnectStep = "Stop"
	// ConnectTakeUp ends what was before and takes up the new code.
	ConnectTakeUp ConnectStep = "TakeUp"
	// ConnectMoved ends the account because the Agent names another, without a
	// code for it.
	ConnectMoved ConnectStep = "Moved"
	// ConnectRefuse ends an account that was used for something else.
	ConnectRefuse ConnectStep = "Refuse"
	// ConnectOpen makes the account with the code.
	ConnectOpen ConnectStep = "Open"
	// ConnectWait waits for the person to use the code.
	ConnectWait ConnectStep = "Wait"
	// ConnectSeal ends the code, and keeps the token when there is one.
	ConnectSeal ConnectStep = "Seal"
	// ConnectHold finds the account connected.
	ConnectHold ConnectStep = "Hold"
	// ConnectExpire ends a code whose time has passed before the host had it.
	ConnectExpire ConnectStep = "Expire"
	// ConnectLost ends a connection that the host no longer has.
	ConnectLost ConnectStep = "Lost"
	// ConnectClose ends what the host has although nothing is due there, as
	// after it was restored from a backup.
	ConnectClose ConnectStep = "Close"
	// ConnectRest finds nothing on the host, as it should be.
	ConnectRest ConnectStep = "Rest"
)

// ConnectNext is the next step. The host is held to what is recorded at every
// look, not once: a restored one can have a code or a token back that was ended.
func ConnectNext(f ConnectFacts) ConnectStep {
	live := f.HostCode || f.HostToken
	switch {
	case f.Stopped:
		return ConnectStop
	case f.NewCode:
		return ConnectTakeUp
	case f.Moved:
		return ConnectMoved
	case !f.Waiting && !f.Connected:
		if live || f.HostRefused {
			return ConnectClose
		}
		return ConnectRest
	case f.HostRefused:
		return ConnectRefuse
	case f.HostToken && !f.HostCode:
		return ConnectHold
	case f.HostToken:
		return ConnectSeal
	case f.HostCode:
		// A code that works though it was used is a restored host's.
		if f.Connected || f.Over {
			return ConnectSeal
		}
		return ConnectWait
	case !f.Waiting:
		return ConnectLost
	case f.Over:
		return ConnectExpire
	case f.Secret:
		return ConnectOpen
	}
	return ConnectLost
}
