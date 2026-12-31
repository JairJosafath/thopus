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

package outside_test

import (
	"go/build"
	"os/exec"
	"strings"
	"testing"
)

// #310: the client of an agent outside the cluster links the API's types,
// apimachinery, the business rules, modelfacts and the ports, and nothing of
// controller-runtime or client-go, the controllers or the adapters.
func TestImports(t *testing.T) {
	t.Parallel()
	const module = "github.com/JairJosafath/thopus/"
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkg.Imports {
		switch rel := strings.TrimPrefix(p, module); {
		case rel == "api/v1beta1", rel == "internal/model", rel == "internal/modelfacts", rel == "internal/ports",
			rel == "internal/scaffold",
			p == "sigs.k8s.io/yaml", strings.HasPrefix(p, "k8s.io/apimachinery/"):
		case strings.HasPrefix(p, module), strings.Contains(p, "k8s.io/"):
			t.Errorf("internal/outside imports %s", p)
		}
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if strings.HasPrefix(dep, "sigs.k8s.io/controller-runtime") || strings.HasPrefix(dep, "k8s.io/client-go") {
			t.Errorf("internal/outside depends on %s", dep)
		}
	}
}
