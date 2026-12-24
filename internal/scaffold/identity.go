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

package scaffold

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// Identity is the content of .thopus.yaml: which Unit a repository, or a
// folder of a shared one, is. The Session client reads the nearest one to
// register Sessions on the right Unit. At a shared repository's root it
// names no Unit but every Unit of the repository, in Units.
type Identity struct {
	Project string `yaml:"project"`
	Problem string `yaml:"problem"`
	Unit    string `yaml:"unit,omitempty"`
	// Units are the Units of a shared repository, each with its folder;
	// only the root's .thopus.yaml of a shared repository has them.
	Units          []RepositoryUnit `yaml:"units,omitempty"`
	Type           string           `yaml:"type,omitempty"`
	ScaffoldedFrom []string         `yaml:"scaffoldedFrom"`
	// Checks is when CI ran the full check as the Standard's files were
	// scaffolded: EveryChange or BeforeRelease. Only a Unit with a Standard
	// has it.
	Checks string `yaml:"checks,omitempty"`
	// License is the SPDX id of the LICENSE the operator wrote, when a
	// license was set as the repository was scaffolded.
	License string `yaml:"license,omitempty"`
	// Connectors are the Connectors a Unit in a folder of a shared
	// repository was scaffolded with, which a scaffold recovered from main
	// records: its pull request's commit is no longer the newest.
	Connectors []string `yaml:"connectors,omitempty"`
	// Image says a release of the Unit builds a container image
	// (model.BuildsImage). The release workflow of the repository, which the
	// Units of a shared one have in common, reads it in the folder a tag
	// names, as a line "image: true" (#753).
	Image bool `yaml:"image,omitempty"`
}

const identityHeader = "# Written once by thopus when this repository was scaffolded.\n" +
	"# The Session client reads it to find this repository's Unit.\n"

// Marshal returns the identity file's content.
func (id Identity) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(id)
	if err != nil {
		return nil, err
	}
	return append([]byte(identityHeader), data...), nil
}

// ParseIdentity reads an identity file.
func ParseIdentity(data []byte) (Identity, error) {
	var id Identity
	if err := yaml.Unmarshal(data, &id); err != nil {
		return Identity{}, fmt.Errorf("parse %s: %w", IdentityPath, err)
	}
	if id.Project == "" || (id.Unit == "") == (len(id.Units) == 0) {
		return Identity{}, fmt.Errorf("parse %s: project and either unit or units are required", IdentityPath)
	}
	return id, nil
}

// Commit trailers that mark the operator's own initial commit.
const (
	trailerUnit        = "thopus-Unit"
	trailerFrom        = "Scaffolded-From"
	trailerConnector   = "Applied-Connector"
	trailerBundle      = "Scaffolded-Bundle"
	trailerDomain      = "Scaffolded-Domain"
	trailerCIImageGo   = "Scaffolded-CI-Image-Go"
	trailerCIImageBase = "Scaffolded-CI-Image-Base"
)

// Author of the initial commit.
const (
	AuthorName  = "thopus"
	AuthorEmail = "factory@factory.thopus.io"
)

// CommitMessage is the message of the single initial commit. Its trailers let the
// operator recognise its own commit when it retries, and recover what it recorded.
func CommitMessage(in Input, scaffoldedFrom, connectors []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Scaffold %s\n\n", in.Unit)
	fmt.Fprintf(&b, "Created by thopus for Unit %s of Problem %s.\n", in.Unit, in.Problem)
	b.WriteString("Scaffolding happens once; from here on the repository is yours.\n\n")
	fmt.Fprintf(&b, "%s: %s/%s\n", trailerUnit, in.Project, in.Unit)
	for _, from := range scaffoldedFrom {
		fmt.Fprintf(&b, "%s: %s\n", trailerFrom, from)
	}
	for _, c := range connectors {
		fmt.Fprintf(&b, "%s: %s\n", trailerConnector, c)
	}
	if checks := scaffoldedChecks(in); checks != "" {
		fmt.Fprintf(&b, "%s: %s\n", trailerChecks, checks)
	}
	if in.Standard != "" {
		// #287: the images the Standard's files were rendered with, which a
		// recovered scaffold records.
		images := in.CIImages.OrDefault()
		fmt.Fprintf(&b, "%s: %s\n", trailerCIImageGo, images.Go)
		fmt.Fprintf(&b, "%s: %s\n", trailerCIImageBase, images.Base)
	}
	if in.Bundle != "" {
		fmt.Fprintf(&b, "%s: %s\n", trailerBundle, scaffoldedBundle(in))
	}
	for _, d := range in.Domains {
		fmt.Fprintf(&b, "%s: %s\n", trailerDomain, d)
	}
	return b.String()
}

// CommitInfo is what the operator reads back from its own commit.
type CommitInfo struct {
	// Unit is project/unit.
	Unit           string
	ScaffoldedFrom []string
	// Connectors are the Connectors the scaffold applied.
	Connectors []string
	// Checks is when CI runs the full check as the Standard's files were
	// scaffolded; commits made before it was recorded, or of a Unit without
	// a Standard, leave it empty.
	Checks string
	// Bundle is the Bundle the Unit's entries were expanded from, as they
	// were at the scaffold; nil for a Unit naming its sides, or a commit
	// made before it was recorded.
	Bundle *model.Bundle
	// Domains are the Domains the scaffold wrote, by name, sorted; empty for a
	// Unit whose Problem named none.
	Domains []string
	// CIImages are the toolchain images the Standard's files were rendered
	// with (#287); nil for a Unit without a Standard, or a commit made
	// before they were recorded, which was rendered with
	// model.LegacyCIImages.
	CIImages *model.CIImages
}

// ErrNotOurs means a commit wasn't made by the operator.
var ErrNotOurs = errors.New("commit was not made by thopus")

// ParseCommitMessage reads the trailers of an initial commit, or returns ErrNotOurs.
func ParseCommitMessage(msg string) (CommitInfo, error) {
	var info CommitInfo
	scanner := bufio.NewScanner(strings.NewReader(msg))
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), ": ")
		if !ok {
			continue
		}
		switch key {
		case trailerUnit:
			info.Unit = strings.TrimSpace(value)
		case trailerFrom:
			info.ScaffoldedFrom = append(info.ScaffoldedFrom, strings.TrimSpace(value))
		case trailerConnector:
			info.Connectors = append(info.Connectors, strings.TrimSpace(value))
		case trailerChecks:
			info.Checks = strings.TrimSpace(value)
		case trailerBundle:
			bundle := model.ParseBundle(value)
			info.Bundle = &bundle
		case trailerDomain:
			info.Domains = append(info.Domains, strings.TrimSpace(value))
		case trailerCIImageGo:
			info.ciImages().Go = strings.TrimSpace(value)
		case trailerCIImageBase:
			info.ciImages().Base = strings.TrimSpace(value)
		}
	}
	if info.Unit == "" {
		return CommitInfo{}, ErrNotOurs
	}
	return info, nil
}

// ciImages is info's CI images, made on first use.
func (info *CommitInfo) ciImages() *model.CIImages {
	if info.CIImages == nil {
		info.CIImages = &model.CIImages{}
	}
	return info.CIImages
}

// RenderedCIImages are the toolchain images the Standard's files in the
// scaffold commit were rendered with: its trailers', each one missing
// model.LegacyCIImages', as a commit without them was scaffolded at 0.32.0
// (#287).
func (info CommitInfo) RenderedCIImages() model.CIImages {
	if info.CIImages == nil {
		return model.LegacyCIImages()
	}
	return info.CIImages.OrLegacy()
}

// scaffoldedChecks is when CI runs the full check as in's Standard files
// render, or "" for a Unit without a Standard.
func scaffoldedChecks(in Input) string {
	if in.Standard == "" {
		return ""
	}
	return model.StandardVersion{Checks: in.Checks}.Normal().Checks
}

// scaffoldedBundle is the Bundle in's entries were expanded from, as the
// commit records it.
func scaffoldedBundle(in Input) model.Bundle {
	return model.Bundle{Name: in.Bundle, Framework: in.Framework, Standard: in.Standard,
		Compute: in.Compute, Deployment: in.Deployment}
}
