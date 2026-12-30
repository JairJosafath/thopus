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

func TestMadeRepository(t *testing.T) {
	t.Parallel()
	const host = "https://git.example.com/acme/"
	for _, tt := range []struct {
		name string
		unit MadeUnit
		want string
	}{
		{"new", MadeUnit{Named: "orders"}, ""},
		{"not ready, with an address", MadeUnit{Named: "orders", URL: host + "orders"}, ""},
		{"ready", MadeUnit{Named: "orders", Ready: true, Scaffolded: "orders", URL: host + "orders"}, "orders"},
		{"in a shared repository", MadeUnit{Named: "shop", Ready: true, Scaffolded: "shop", URL: host + "shop"}, "shop"},
		{"on its way to another place", MadeUnit{Named: "new-home", Scaffolded: "shop", URL: host + "shop"}, "shop"},
		{"on its way, with the address of the new place", MadeUnit{Named: "new-home", Scaffolded: "shop",
			URL: host + "new-home"}, "shop"},
		// What releases before status.scaffoldedPlace wrote.
		{"ready without a place", MadeUnit{Named: "orders", Ready: true, URL: host + "orders"}, "orders"},
		{"ready without a place, an address with a slash", MadeUnit{Named: "orders", Ready: true, URL: host + "orders/"},
			"orders"},
		{"ready without a place, the host's own spelling", MadeUnit{Named: "orders", Ready: true, URL: host + "Orders"},
			"orders"},
		{"ready without a place or an address", MadeUnit{Named: "orders", Ready: true}, "orders"},
		{"ready without a place, named elsewhere since", MadeUnit{Named: "new-home", Ready: true, URL: host + "orders"},
			"orders"},
	} {
		if got := MadeRepository(tt.unit); got != tt.want {
			t.Errorf("%s: MadeRepository() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
