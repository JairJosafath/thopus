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

import "testing"

// #962: every look at the account of a person's own AI, the ones after a look that
// broke off included.
func TestConnectNext962(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		facts ConnectFacts
		want  ConnectStep
	}{
		"a first code":                {ConnectFacts{NewCode: true}, ConnectTakeUp},
		"a new code while one waits":  {ConnectFacts{NewCode: true, Waiting: true, HostCode: true}, ConnectTakeUp},
		"a new code while connected":  {ConnectFacts{NewCode: true, Connected: true, HostToken: true}, ConnectTakeUp},
		"a new code and a new name":   {ConnectFacts{NewCode: true, Moved: true, Connected: true}, ConnectTakeUp},
		"stopped wins of a new code":  {ConnectFacts{Stopped: true, NewCode: true}, ConnectStop},
		"stopped while connected":     {ConnectFacts{Stopped: true, Connected: true, HostToken: true}, ConnectStop},
		"another name without a code": {ConnectFacts{Moved: true, Connected: true, HostToken: true}, ConnectMoved},

		"taken up, the host never asked": {ConnectFacts{Waiting: true, Secret: true}, ConnectOpen},
		"opened, the Secret still there": {ConnectFacts{Waiting: true, Secret: true, HostCode: true}, ConnectWait},
		"waiting for the person":         {ConnectFacts{Waiting: true, HostCode: true}, ConnectWait},
		"the code is used":               {ConnectFacts{Waiting: true, HostCode: true, HostToken: true}, ConnectSeal},
		"used in its last moment": {ConnectFacts{Waiting: true, Over: true, HostCode: true,
			HostToken: true}, ConnectSeal},
		"nobody used it in its hour":       {ConnectFacts{Waiting: true, Over: true, HostCode: true}, ConnectSeal},
		"sealed, not recorded":             {ConnectFacts{Waiting: true, HostToken: true}, ConnectHold},
		"the host failed for the hour":     {ConnectFacts{Waiting: true, Over: true, Secret: true}, ConnectExpire},
		"over and closed, not recorded":    {ConnectFacts{Waiting: true, Over: true}, ConnectExpire},
		"closed on the host while waiting": {ConnectFacts{Waiting: true}, ConnectLost},
		"used for something else":          {ConnectFacts{Waiting: true, HostCode: true, HostRefused: true}, ConnectRefuse},

		"connected":                         {ConnectFacts{Connected: true, HostToken: true}, ConnectHold},
		"connected, then used otherwise":    {ConnectFacts{Connected: true, HostToken: true, HostRefused: true}, ConnectRefuse},
		"connected, the host has nothing":   {ConnectFacts{Connected: true}, ConnectLost},
		"restored, the code works again":    {ConnectFacts{Connected: true, HostCode: true}, ConnectSeal},
		"restored, code and token are back": {ConnectFacts{Connected: true, HostCode: true, HostToken: true}, ConnectSeal},

		"over":                           {ConnectFacts{}, ConnectRest},
		"over, restored with a code":     {ConnectFacts{HostCode: true}, ConnectClose},
		"over, restored with a token":    {ConnectFacts{HostToken: true}, ConnectClose},
		"over, and somebody unlocked it": {ConnectFacts{HostToken: true, HostRefused: true}, ConnectClose},
		// A Secret made again under a name that was used opens nothing.
		"over, its Secret made again": {ConnectFacts{Secret: true}, ConnectRest},
	} {
		if got := ConnectNext(tc.facts); got != tc.want {
			t.Errorf("%s: ConnectNext(%+v) = %s, want %s", name, tc.facts, got, tc.want)
		}
	}
}
