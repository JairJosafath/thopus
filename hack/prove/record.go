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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"strings"

	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The files of a draft's proof/, beside a log per command.
const (
	recordFile = "proof.json"
	readmeFile = "README.md"
)

// record is proof.json: what was proven, of what, and what is left to a
// person.
type record struct {
	Proven bool   `json:"proven"`
	Date   string `json:"date"`
	// Release is the thopus release this checkout's toolchain images are of.
	Release string             `json:"thopusRelease"`
	Unit    scaffold.ProofUnit `json:"unit"`
	Layers  []layerRecord      `json:"layers"`
	// SpecDigest is of proof.yaml and its prepare script.
	SpecDigest string `json:"specDigest"`
	// RanIn is "container", or "host" with -on-host.
	RanIn     string       `json:"ranIn"`
	Image     string       `json:"image,omitempty"`
	PassedEnv []string     `json:"passedEnv,omitempty"`
	Steps     []stepRecord `json:"steps"`
	// AgentGuides are the draft's files that other agents would follow.
	AgentGuides []string               `json:"agentGuides"`
	ForAPerson  []scaffold.PersonCheck `json:"forAPerson"`
}

type layerRecord struct {
	Side     string `json:"side"`
	Template string `json:"template"`
	// From is "draft", or "catalog" for a template of this checkout.
	From   string `json:"from"`
	Digest string `json:"digest"`
}

type stepRecord struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Why     string `json:"why,omitempty"`
	Seconds int    `json:"seconds"`
	Log     string `json:"log,omitempty"`
}

func (s stepRecord) String() string {
	if s.OK {
		return fmt.Sprintf("ok    %s (%ds)", s.Name, s.Seconds)
	}
	return fmt.Sprintf("FAIL  %s (%ds): %s", s.Name, s.Seconds, s.Why)
}

// summary is the proof in a few lines.
func (r record) summary() string {
	var b strings.Builder
	if r.Proven {
		b.WriteString("Proven: it renders, builds, passes its check, and the check catches every planted mistake.\n")
	} else {
		b.WriteString("Not proven.\n")
	}
	if len(r.ForAPerson) > 0 {
		b.WriteString("\nFor a person, since this can't show it:\n")
		for _, c := range r.ForAPerson {
			fmt.Fprintf(&b, "- (%s) %s\n", c.Needs, c.What)
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// readme is the proof for people.
func (r record) readme() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Proof of %s\n\nWritten by `hack/prove` on %s; run it again rather than edit it.\n\n",
		r.Unit.Name, r.Date)
	b.WriteString(r.summary() + "\n\n## What ran\n\n")
	if r.RanIn == "container" {
		fmt.Fprintf(&b, "In a container of `%s`, each step from nothing.\n\n", r.Image)
	} else {
		b.WriteString("On the host, without a container, each step from nothing.\n\n")
	}
	for _, s := range r.Steps {
		fmt.Fprintf(&b, "- %s", s)
		if s.Log != "" {
			fmt.Fprintf(&b, " [output](%s)", s.Log)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## What it is of\n\n")
	for _, l := range r.Layers {
		fmt.Fprintf(&b, "- %s `%s`, from the %s: `%s`\n", l.Side, l.Template, l.From, l.Digest)
	}
	return b.String()
}

// removeProof removes the draft's last proof, and nothing that isn't one.
func removeProof(draft *os.Root) error {
	info, err := draft.Lstat(scaffold.ProofDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		_, err = draft.Lstat(path.Join(scaffold.ProofDir, recordFile))
	}
	if !info.IsDir() || err != nil {
		return fmt.Errorf("%s in the draft is no proof of an earlier run (it has no %s); move it away",
			scaffold.ProofDir, recordFile)
	}
	return draft.RemoveAll(scaffold.ProofDir)
}

func writeProof(draft *os.Root, r record, logs map[string]string) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := draft.Mkdir(scaffold.ProofDir, 0o755); err != nil { //nolint:gosec // for people to read
		return err
	}
	files := map[string]string{recordFile: string(data) + "\n", readmeFile: r.readme()}
	maps.Copy(files, logs)
	for name, text := range files {
		//nolint:gosec // for people to read
		if err := draft.WriteFile(path.Join(scaffold.ProofDir, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}
