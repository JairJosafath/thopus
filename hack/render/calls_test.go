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


package main

import (
	"slices"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// -aws-function and -caller take what the operator would render, and refuse
// the rest (#817).
func TestCallFlags817(t *testing.T) {
	t.Parallel()
	var functions functionFlags
	for _, name := range []string{"stock-fn", "price-fn", "stock-fn"} {
		if err := functions.Set(name); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"price-fn", "stock-fn"}; !slices.Equal(functions, want) {
		t.Errorf("functions = %v, want %v", functions, want)
	}
	if err := functions.Set("Price Fn"); err == nil {
		t.Error("-aws-function takes a name no Unit can have")
	}

	var callers callerFlags
	if err := callers.Set("web,production,https://oidc.example.com/id/prod,shop,web"); err != nil {
		t.Fatal(err)
	}
	if want := (model.Caller{Unit: "web", Tier: model.DeployTierProduction, Issuer: "https://oidc.example.com/id/prod",
		Namespace: "shop", ServiceAccount: "web"}); len(callers) != 1 || callers[0] != want {
		t.Errorf("callers = %v, want %v", callers, want)
	}
	for _, bad := range []string{"", "web,production", "web,staging,https://a.example.com,shop,web",
		"web,production,,shop,web"} {
		if err := callers.Set(bad); err == nil {
			t.Errorf("-caller takes %q", bad)
		}
	}
}
