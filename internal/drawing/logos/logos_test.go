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

package logos

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const site = "../../../docs/site/static/logos"

func TestIn(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Python and Django":        "python",
		"PostgreSQL":               "postgresql",
		"Go, React and TypeScript": "go react typescript",
		"Apache Kafka":             "kafka",
		"Going to the reactor":     "",
		"Django":                   "",
	} {
		var got []string
		for _, i := range In(text) {
			got = append(got, i.Name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: got %v, want %q", text, got, want)
		}
	}
}

// Every logo is there, is the owner's own file, and has its licence written
// down.
func TestFiles(t *testing.T) {
	t.Parallel()
	readme, err := files.ReadDir("files")
	if err != nil {
		t.Fatal(err)
	}
	licences, err := os.ReadFile("files/README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range products {
		if len(In(p.name)) != 1 {
			t.Errorf("%s has no logo", p.name)
		}
	}
	for _, f := range readme {
		here, err := files.ReadFile("files/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		there, err := os.ReadFile(filepath.Join(site, f.Name()))
		if err != nil || !bytes.Equal(here, there) {
			t.Errorf("%s isn't the file in %s: %v", f.Name(), site, err)
		}
		name := strings.TrimSuffix(strings.TrimSuffix(f.Name(), ".svg"), "-dark")
		if !strings.Contains(string(licences), name) {
			t.Errorf("nothing says what the licence of %s allows", f.Name())
		}
	}
}
