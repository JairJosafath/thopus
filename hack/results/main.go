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

// Command results writes what quotes the factory's newest report (#66): the
// three numbers in README and on the docs site's first page, and the report's
// own page, all from docs/results/<tag>.json. No one types a number.
//
//	go run ./hack/results              write them
//	go run ./hack/results -check       write nothing, and fail when one differs
//	go run ./hack/results -vet FILE    say why the report in FILE can't be quoted
//
// With no report there are no numbers: README's block is empty and the site's
// file is gone.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

const (
	readme = "README.md"
	// siteNumbers is what docs/site reads for its first page.
	siteNumbers = "docs/site/numbers.yaml"
	command     = "go run ./hack/results"

	begin = "<!-- numbers: " + command + " writes this from " + model.ReportDir + " -->\n"
	end   = "<!-- /numbers -->\n"
)

// release is the name of a release's report; another report, such as a
// month's, is quoted nowhere.
var release = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

func main() {
	root := flag.String("root", ".", "the repository's root")
	check := flag.Bool("check", false, "write nothing, and fail when a file isn't what its report gives")
	vet := flag.String("vet", "", "a report's JSON: write nothing, and fail with the reason when it can't be quoted")
	flag.Parse()
	if err := run(*root, *check, *vet, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "results:", err)
		os.Exit(1)
	}
}

func run(root string, check bool, vet string, stdout io.Writer) error {
	if vet != "" {
		_, err := read(vet)
		return err
	}
	files, err := render(root)
	if err != nil {
		return err
	}
	var stale []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path, want := filepath.Join(root, name), files[name]
		have, err := os.ReadFile(path) //nolint:gosec // a file of the repository
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if bytes.Equal(have, want) && (err == nil) == (want != nil) {
			continue
		}
		stale = append(stale, name)
		switch {
		case check:
			continue
		case want == nil:
			err = os.Remove(path)
		default:
			err = os.WriteFile(path, want, 0o644) //nolint:gosec // a page of the repository
		}
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(stdout, "wrote", name)
	}
	if check && len(stale) > 0 {
		return fmt.Errorf("%s: not what the newest report in %s gives; run `%s` and commit what changed",
			strings.Join(stale, ", "), model.ReportDir, command)
	}
	return nil
}

// render is every file that quotes the newest report under root, by its name;
// nil is a file that must not be there.
func render(root string) (map[string][]byte, error) {
	newest, err := newestReport(filepath.Join(root, model.ReportDir))
	if err != nil {
		return nil, err
	}
	page, err := os.ReadFile(filepath.Join(root, readme)) //nolint:gosec // the repository's own
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{siteNumbers: nil}
	block := ""
	if newest != nil {
		h, err := newest.Headline()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", newest.Name, err)
		}
		pagePath, _, err := model.ReportPaths(model.ReportDir, newest.Name)
		if err != nil {
			return nil, err
		}
		body, err := newest.Markdown()
		if err != nil {
			return nil, err
		}
		files[pagePath] = []byte(body)
		block = "\n" + inReadme(h, newest.Name, pagePath) + "\n"
		files[siteNumbers] = []byte(onSite(h, newest.Name, pagePath))
	}
	if files[readme], err = put(page, block); err != nil {
		return nil, err
	}
	return files, nil
}

// newestReport is the report of a release in dir whose period ends last, nil
// when dir has none.
func newestReport(dir string) (*model.Report, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var newest *model.Report
	for _, name := range names {
		if !release.MatchString(strings.TrimSuffix(filepath.Base(name), ".json")) {
			continue
		}
		r, err := read(name)
		if err != nil {
			return nil, err
		}
		if newest == nil || later(*r, *newest) {
			newest = r
		}
	}
	return newest, nil
}

// later reports whether a's period ends after b's, or with it and a is the
// higher release.
func later(a, b model.Report) bool {
	at := func(r model.Report) time.Time {
		t, _ := time.Parse(time.RFC3339, r.To) // read refused one that is no time
		return t
	}
	c := at(a).Compare(at(b))
	x, y := release.FindStringSubmatch(a.Name), release.FindStringSubmatch(b.Name)
	for i := 1; i <= 3 && c == 0; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		c = cmp.Compare(m, n)
	}
	return c > 0
}

// read is the report in file, which must be named after it and have numbers to
// quote.
func read(file string) (*model.Report, error) {
	b, err := os.ReadFile(file) //nolint:gosec // the file the caller names
	if err != nil {
		return nil, err
	}
	var r model.Report
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("%s is no report: %w", file, err)
	}
	if name := strings.TrimSuffix(filepath.Base(file), ".json"); r.Name != name {
		return nil, fmt.Errorf("%s says it is the report of %q", file, r.Name)
	}
	if err := r.CheckPublish(); err != nil {
		return nil, fmt.Errorf("the report of %s can't be published: %w", r.Name, err)
	}
	return &r, nil
}

// put is page with block between its two marks.
func put(page []byte, block string) ([]byte, error) {
	before, rest, ok := strings.Cut(string(page), begin)
	_, after, closed := strings.Cut(rest, end)
	if !ok || !closed {
		return nil, fmt.Errorf("%s has no place for the numbers: put these two lines back\n%s%s", readme, begin, end)
	}
	return []byte(before + begin + block + end + after), nil
}

func inReadme(h model.ReportHeadline, name, page string) string {
	cell := func(n model.ReportNumber) string { return "**" + n.Value + "** " + n.Text }
	return fmt.Sprintf("%s · %s · %s.\nThat is %s, from [the report of %s](%s).\n",
		cell(h.Merged), cell(h.NoPerson), cell(h.Cost), h.Period, name, page)
}

func onSite(h model.ReportHeadline, name, page string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s writes this from %s/%s.json. Don't edit it.\n", command, model.ReportDir, name)
	fmt.Fprintf(&b, "report: %q\nsource: %q\nperiod: %q\nnumbers:\n", name, page, h.Period)
	for _, n := range []model.ReportNumber{h.Merged, h.NoPerson, h.Cost} {
		fmt.Fprintf(&b, "  - {value: %q, text: %q}\n", n.Value, n.Text)
	}
	return b.String()
}
