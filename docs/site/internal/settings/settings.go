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

// Package settings reads site.yaml.
package settings

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/kubernetes"
	"github.com/JairJosafath/thopus/docs/site/internal/noform"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

// Settings is site.yaml; its comments say what each field is for.
type Settings struct {
	GitHub   string   `yaml:"github"`
	Branch   string   `yaml:"branch"`
	Minors   int      `yaml:"minors"`
	Oldest   string   `yaml:"oldest"`
	Unlisted []string `yaml:"unlisted"`
	Strict   bool     `yaml:"strict"`

	Kubernetes kubernetes.List `yaml:"kubernetes"`
	NoForm     noform.List     `yaml:"noForm"`
}

// Read reads the settings from file.
func Read(file string) (Settings, error) {
	b, err := os.ReadFile(file) //nolint:gosec // the file the caller names
	if err != nil {
		return Settings{}, err
	}
	s, err := parse(b)
	if err != nil {
		return s, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

func parse(b []byte) (Settings, error) {
	var s Settings
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return s, err
	}
	s.GitHub = strings.TrimSuffix(s.GitHub, "/")
	switch _, isMinor := versions.ParseMinor(s.Oldest); {
	case s.GitHub == "" || s.Branch == "":
		return s, fmt.Errorf("github and branch must be set")
	case s.Minors < 1:
		return s, fmt.Errorf("minors is %d, and must be at least 1", s.Minors)
	case !isMinor:
		return s, fmt.Errorf("oldest is %q, and must be a minor such as v0.33", s.Oldest)
	}
	for page, n := range s.Kubernetes.Pages {
		if n < 1 {
			return s, fmt.Errorf("kubernetes.pages has %s with %d: a page without such lines leaves the list", page, n)
		}
	}
	for _, item := range s.NoForm.Stays {
		if item.What == "" || item.Page == "" {
			return s, fmt.Errorf("noForm.stays has an entry with what %q and page %q, and needs both", item.What, item.Page)
		}
	}
	return s, nil
}

// MayBeUnlisted reports whether the guide at path needs no place in the
// navigation.
func (s Settings) MayBeUnlisted(path string) bool {
	for _, u := range s.Unlisted {
		if path == u || strings.HasSuffix(u, "/") && strings.HasPrefix(path, u) {
			return true
		}
	}
	return false
}
