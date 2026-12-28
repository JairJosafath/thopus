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

package logo

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"maps"
	"os"
	slash "path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

var repository = os.DirFS(filepath.Join("..", "..", "..", ".."))

// made is what the source makes, once for all tests.
var made = sync.OnceValues(func() (map[string][]byte, error) { return Files(repository) })

// #879: every file with the logo is what logo.yaml says.
func TestFilesAreTheSources(t *testing.T) {
	t.Parallel()
	all, err := made()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		have, err := fs.ReadFile(repository, name)
		if err != nil || !same(t, name, have, all[name]) {
			t.Errorf("%s isn't what %s/logo.yaml says (%v): run `go run . logo` in docs/site", name, Dir, err)
		}
	}
	// Nothing is left of a variation that is gone.
	err = fs.WalkDir(repository, Dir, func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && all[name] == nil && slash.Dir(name) != Dir {
			t.Errorf("%s is made from nothing: delete it", name)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

// same compares the pixels of a PNG: another machine may round one a little
// differently, and another Go may pack them in other bytes.
func same(t *testing.T, name string, a, b []byte) bool {
	t.Helper()
	if slash.Ext(name) != ".png" {
		return bytes.Equal(a, b)
	}
	one, err := png.Decode(bytes.NewReader(a))
	if err != nil {
		return false
	}
	other, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if one.Bounds() != other.Bounds() {
		return false
	}
	for y := range one.Bounds().Dy() {
		for x := range one.Bounds().Dx() {
			if !near(one, other, x, y) {
				return false
			}
		}
	}
	return true
}

func near(one, other image.Image, x, y int) bool {
	r, g, b, a := one.At(x, y).RGBA()
	R, G, B, A := other.At(x, y).RGBA()
	for _, d := range [][2]uint32{{r, R}, {g, G}, {b, B}, {a, A}} {
		if max(d[0], d[1])-min(d[0], d[1]) > 3*0x101 {
			return false
		}
	}
	return true
}

// #879: the guidelines give the colours that the logo has, and link to every
// file there is to download.
func TestGuidelines(t *testing.T) {
	t.Parallel()
	page, err := fs.ReadFile(repository, "docs/help/logo.md")
	if err != nil {
		t.Fatal(err)
	}
	l, err := read(repository)
	if err != nil {
		t.Fatal(err)
	}
	for set, colours := range l.Colours {
		for part, colour := range colours {
			if !bytes.Contains(page, []byte("`"+colour+"`")) {
				t.Errorf("docs/help/logo.md lacks %s, the colour of %s %s", colour, part, set)
			}
		}
	}
	all, err := made()
	if err != nil {
		t.Fatal(err)
	}
	for name := range all {
		file, ours := strings.CutPrefix(name, "docs/")
		if ours && strings.HasPrefix(name, Dir) && !strings.HasPrefix(name, Dir+"/examples/") && !bytes.Contains(page, []byte("(../"+file+")")) {
			t.Errorf("docs/help/logo.md has no link to %s", name)
		}
	}
}

// One flat colour is that colour and nothing else.
func TestOneColour(t *testing.T) {
	t.Parallel()
	all, err := made()
	if err != nil {
		t.Fatal(err)
	}
	for set, want := range map[string]uint32{black: 0, white: 0xffff} {
		img, err := png.Decode(bytes.NewReader(all[Dir+"/mark/thopus-mark-"+set+".png"]))
		if err != nil {
			t.Fatal(err)
		}
		seen := 0
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				r, g, b, a := img.At(x, y).RGBA()
				if a == 0xffff {
					seen++
					if r != want || g != want || b != want {
						t.Fatalf("%s has another colour at %d,%d", set, x, y)
					}
				}
			}
		}
		if seen == 0 {
			t.Errorf("%s has nothing on it", set)
		}
	}
}

func TestPath(t *testing.T) {
	t.Parallel()
	p, err := parse("M1 2H5V6L1 6C1 5 1 4 1 2Z")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := p.place(2, 1, 0).String(), "M3 4L11 4L11 12L3 12C3 10 3 8 3 4Z"; got != want {
		t.Errorf("the path is %s, not %s", got, want)
	}
	for _, bad := range []string{"M1", "m1 2", "A1 2 3 4 5 6 7", "M1 2L3"} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%q is read as a path", bad)
		}
	}
}

func TestBadSource(t *testing.T) {
	t.Parallel()
	good, err := fs.ReadFile(repository, Dir+"/logo.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for old, bad := range map[string]string{`"#cd7843"`: "orange", "mark-16:": "mark-15:"} {
		text := strings.Replace(string(good), old, bad, 1)
		if _, err := read(fstest.MapFS{Dir + "/logo.yaml": {Data: []byte(text)}}); err == nil {
			t.Errorf("a source with %s for %s is read", bad, old)
		}
	}
}
