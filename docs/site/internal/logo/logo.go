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

// Package logo makes every file with thopus's logo from one source,
// docs/images/logo/logo.yaml: the downloads, the favicons, the mark in the
// site's bar and in the UI, and the logo in the banners and on the picture that
// a link to the repository shows. The files are committed, and a test fails
// when the source has changed since.
package logo

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Dir has the source and the downloads, from the repository's root.
const Dir = "docs/images/logo"

const (
	onLight = "on-light"
	onDark  = "on-dark"
	black   = "black"
	white   = "white"
	name    = "name"
)

// parts are those of the mark, in the order they are drawn.
var parts = []string{"top", "left", "right", "upper", "lower"}

// source is logo.yaml, which says what each field is.
type source struct {
	Colours map[string]map[string]string `yaml:"colours"`
	Mark    map[string]string            `yaml:"mark"`
	Flat    map[string]string            `yaml:"mark-one-colour"`
	Mark32  map[string]string            `yaml:"mark-32"`
	Mark16  map[string]string            `yaml:"mark-16"`
	Name    string                       `yaml:"name"`
}

// shape is a part of a drawing, with the part of the logo it has its colour of.
type shape struct {
	part string
	path path
}

// drawing is some shapes on a sheet that ends where they do.
type drawing struct {
	width, height float64
	shapes        []shape
}

// logo is the source, read.
type logo struct {
	source
	mark, flat, mark32, mark16, name []shape
}

func read(files fs.FS) (*logo, error) {
	b, err := fs.ReadFile(files, Dir+"/logo.yaml")
	if err != nil {
		return nil, err
	}
	l := &logo{}
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if err := decoder.Decode(&l.source); err != nil {
		return nil, fmt.Errorf("%s/logo.yaml: %w", Dir, err)
	}
	for _, set := range []string{onLight, onDark} {
		for _, part := range append([]string{name, "background"}, parts...) {
			if _, err := hex(l.Colours[set][part]); err != nil {
				return nil, fmt.Errorf("%s/logo.yaml: colours.%s.%s: %w", Dir, set, part, err)
			}
		}
	}
	for _, set := range []struct {
		from map[string]string
		to   *[]shape
	}{{l.Mark, &l.mark}, {l.Flat, &l.flat}, {l.Mark32, &l.mark32}, {l.Mark16, &l.mark16}, {map[string]string{name: l.Name}, &l.name}} {
		for _, part := range append([]string{name}, parts...) {
			if set.from[part] == "" {
				continue
			}
			p, err := parse(set.from[part])
			if err != nil {
				return nil, fmt.Errorf("%s/logo.yaml: %s: %w", Dir, part, err)
			}
			*set.to = append(*set.to, shape{part, p})
		}
		if len(*set.to) == 0 {
			return nil, fmt.Errorf("%s/logo.yaml: a drawing has no parts", Dir)
		}
	}
	return l, nil
}

// colour is that of a part on a background, or the one there is.
func (l *logo) colour(part, set string) string {
	switch set {
	case black:
		return "#000000"
	case white:
		return "#ffffff"
	}
	return l.Colours[set][part]
}

func hex(s string) (color.RGBA, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, fmt.Errorf("%q is no colour such as #1459a6", s)
	}
	return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, nil //nolint:gosec // a byte each
}

func place(shapes []shape, scale, x, y float64) []shape {
	placed := make([]shape, len(shapes))
	for i, s := range shapes {
		placed[i] = shape{s.part, s.path.place(scale, x, y)}
	}
	return placed
}

func box(shapes []shape) (low, high point) {
	low, high = shapes[0].path.box()
	for _, s := range shapes[1:] {
		a, b := s.path.box()
		low, high = point{min(low.x, a.x), min(low.y, a.y)}, point{max(high.x, b.x), max(high.y, b.y)}
	}
	return low, high
}

// at is shapes, high units high, with their left top corner at x and y.
func at(shapes []shape, high, x, y float64) (placed []shape, width float64) {
	low, end := box(shapes)
	scale := high / (end.y - low.y)
	return place(shapes, scale, x-low.x*scale, y-low.y*scale), (end.x - low.x) * scale
}

// The name's letters are from its ascender to its baseline this high, and the
// mark beside it is a little higher.
const (
	letters  = 100.4
	baseline = 204
	markHigh = 112
)

// markOf is the mark that a colouring takes: in one colour, the one with gaps.
func (l *logo) markOf(set string) []shape {
	if set == black || set == white {
		return l.flat
	}
	return l.mark
}

// horizontal is the mark with the name beside it. The mark's middle is the
// middle of the letters.
func (l *logo) horizontal(set string) drawing {
	mark, width := at(l.markOf(set), markHigh, 0, 0)
	low, high := box(l.name)
	x, y := width+24-low.x, markHigh/2+letters/2-baseline
	return drawing{math.Ceil(high.x + x), math.Ceil(high.y + y), append(mark, place(l.name, 1, x, y)...)}
}

// stacked is the mark with the name below it.
func (l *logo) stacked(set string) drawing {
	const mark, gap = 208, 34
	low, high := box(l.name)
	width := high.x - low.x
	_, markWidth := at(l.markOf(set), mark, 0, 0)
	above, _ := at(l.markOf(set), mark, (width-markWidth)/2, 0)
	y := mark + gap - low.y
	return drawing{math.Ceil(width), math.Ceil(high.y + y), append(above, place(l.name, 1, -low.x, y)...)}
}

func (l *logo) alone(string) drawing {
	low, high := box(l.name)
	return drawing{math.Ceil(high.x - low.x), math.Ceil(high.y - low.y), place(l.name, 1, -low.x, -low.y)}
}

func (l *logo) square(set string) drawing { return drawing{64, 64, l.markOf(set)} }

// svg is the drawing in the colours of set.
func (l *logo) svg(d drawing, set string) []byte {
	return fmt.Appendf(nil, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 %s %[2]s\" width=\"%[1]s\" height=\"%[2]s\" role=\"img\"><title>thopus</title>%[3]s</svg>\n",
		number(d.width), number(d.height), l.group(d.shapes, set))
}

func (l *logo) group(shapes []shape, set string) string {
	var b strings.Builder
	for _, s := range shapes {
		fmt.Fprintf(&b, `<path fill="%s" d="%s"/>`, l.colour(s.part, set), s.path)
	}
	return b.String()
}

// finer is how many times larger a PNG is painted first.
const finer = 4

// picture is the drawing in pixels, on a background when there is one.
func (l *logo) picture(d drawing, set string, width int, background string) (*image.NRGBA, error) {
	scale := float64(width) / d.width
	img := image.NewRGBA(image.Rect(0, 0, width*finer, int(math.Round(d.height*scale))*finer))
	if background != "" {
		c, err := hex(background)
		if err != nil {
			return nil, err
		}
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	}
	for _, s := range d.shapes {
		c, err := hex(l.colour(s.part, set))
		if err != nil {
			return nil, err
		}
		s.path.paint(img, scale*finer, c)
	}
	return smaller(img, finer), nil
}

func encode(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img)
	return b.Bytes(), err
}

// avatar is the mark on a square of a colour, with room for a round crop.
func (l *logo) avatar(set string) (drawing, []byte) {
	d := drawing{512, 512, place(l.mark, 4.75, 256-32*4.75, 256-32*4.75)}
	svg := l.svg(d, set)
	ground := fmt.Sprintf(`</title><rect width="512" height="512" fill="%s"/>`, l.Colours[set]["background"])
	return d, bytes.Replace(svg, []byte("</title>"), []byte(ground), 1)
}

// Files are all files made from the source in files, by their names from the
// repository's root. Those that hold more than the logo keep the rest.
func Files(files fs.FS) (map[string][]byte, error) {
	l, err := read(files)
	if err != nil {
		return nil, err
	}
	all := map[string][]byte{}
	pixels := func(name string, d drawing, set string, width int, background string) error {
		img, err := l.picture(d, set, width, background)
		if err == nil {
			all[name], err = encode(img)
		}
		return err
	}
	for _, v := range []struct {
		name  string
		of    func(string) drawing
		width int
	}{{"horizontal", l.horizontal, 1024}, {"stacked", l.stacked, 640}, {name, l.alone, 1024}, {"mark", l.square, 512}} {
		for _, set := range []string{onLight, onDark, black, white} {
			file := fmt.Sprintf("%s/%s/thopus-%s-%s", Dir, v.name, v.name, set)
			all[file+".svg"] = l.svg(v.of(set), set)
			if err := pixels(file+".png", v.of(set), set, v.width, ""); err != nil {
				return nil, err
			}
		}
	}
	for _, set := range []string{onLight, onDark} {
		for size, mark := range map[string][]shape{"16": l.mark16, "32": l.mark32} {
			all[fmt.Sprintf("%s/mark/thopus-mark-%s-%s.svg", Dir, size, set)] = l.svg(drawing{64, 64, mark}, set)
		}
		file := fmt.Sprintf("%s/avatar/thopus-avatar-%s", Dir, set)
		d, svg := l.avatar(set)
		all[file+".svg"] = svg
		if err := pixels(file+".png", d, set, 512, l.Colours[set]["background"]); err != nil {
			return nil, err
		}
	}
	touch, _ := l.avatar(onLight)
	if err := errors.Join(
		pixels("docs/site/static/favicon-32.png", drawing{64, 64, l.mark32}, onLight, 32, ""),
		pixels("docs/site/static/apple-touch-icon.png", touch, onLight, 180, l.Colours[onLight]["background"]),
	); err != nil {
		return nil, err
	}
	all["docs/site/static/favicon.svg"] = l.favicon()
	all["ui/public/favicon.svg"] = l.favicon()
	all["docs/site/layouts/_partials/logo.html"] = l.partial()
	all["ui/src/components/logo.ts"] = l.typescript()
	maps.Copy(all, l.examples())
	return all, l.within(files, all)
}

// favicon follows the browser's theme by itself.
func (l *logo) favicon() []byte {
	var light, dark, shapes strings.Builder
	for _, s := range l.mark16 {
		fmt.Fprintf(&light, ".%s{fill:%s}", s.part, l.colour(s.part, onLight))
		fmt.Fprintf(&dark, ".%s{fill:%s}", s.part, l.colour(s.part, onDark))
		fmt.Fprintf(&shapes, `<path class="%s" d="%s"/>`, s.part, s.path)
	}
	return fmt.Appendf(nil, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 64 64\"><style>%s@media(prefers-color-scheme:dark){%s}</style>%s</svg>\n",
		&light, &dark, &shapes)
}

// partial is the mark in the site's bar. custom.css picks the colour of the theme.
func (l *logo) partial() []byte {
	var b strings.Builder
	b.WriteString("{{- /* Made from " + Dir + "/logo.yaml by `go run . logo`. */ -}}\n" +
		`<svg class="site-logo" viewBox="0 0 64 64" width="24" height="24" aria-hidden="true">`)
	for _, s := range l.mark16 {
		fmt.Fprintf(&b, `<path style="--on-light:%s;--on-dark:%s" d="%s"/>`,
			l.colour(s.part, onLight), l.colour(s.part, onDark), s.path)
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}

// typescript is the mark for the UI, in the form that Prettier gives it.
func (l *logo) typescript() []byte {
	var b strings.Builder
	b.WriteString("// Made from " + Dir + "/logo.yaml by `go run . logo` in docs/site. Don't edit it.\n\n" +
		"/** thopus's mark for small sizes, on a square of 64. */\nexport const MARK = [\n")
	for _, s := range l.mark16 {
		fmt.Fprintf(&b, "  { onLight: '%s', onDark: '%s', d: '%s' },\n",
			l.colour(s.part, onLight), l.colour(s.part, onDark), s.path)
	}
	b.WriteString("]\n")
	return []byte(b.String())
}

var within = regexp.MustCompile(`(?s)<g id="logo">.*?</g>`)

// SocialPreview is the picture that a link to the repository shows.
const SocialPreview = "docs/images/social-preview.png"

// within puts the logo into the pictures that have more on them.
func (l *logo) within(files fs.FS, all map[string][]byte) error {
	for file, set := range map[string]string{"docs/images/banner.svg": onLight, "docs/images/banner-dark.svg": onDark} {
		b, err := fs.ReadFile(files, file)
		if err != nil {
			return err
		}
		if n := len(within.FindAll(b, -1)); n != 1 {
			return fmt.Errorf(`%s has %d <g id="logo">, and needs one`, file, n)
		}
		logo := `<g id="logo">` + l.group(place(l.horizontal(set).shapes, 1, 70, 97.8), set) + "</g>"
		all[file] = within.ReplaceAllLiteral(b, []byte(logo))
	}
	b, err := fs.ReadFile(files, SocialPreview)
	if err != nil {
		return err
	}
	old, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%s: %w", SocialPreview, err)
	}
	// The logo's place is empty but for the logo.
	d := l.horizontal(onLight)
	spot := image.Rect(60, 76, 640, 218)
	d.shapes, d.width, d.height = place(d.shapes, .955, 8, 9), float64(spot.Dx()), float64(spot.Dy())
	logo, err := l.picture(d, onLight, spot.Dx(), l.Colours[onLight]["background"])
	if err != nil {
		return err
	}
	img := image.NewRGBA(old.Bounds())
	draw.Draw(img, img.Bounds(), old, old.Bounds().Min, draw.Src)
	draw.Draw(img, spot, logo, image.Point{}, draw.Src)
	all[SocialPreview], err = encode(img)
	return err
}

// Write writes the files into the repository in dir.
func Write(dir string) error {
	all, err := Files(os.DirFS(dir))
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec // a folder of the repository
			return err
		}
		if err := os.WriteFile(file, all[name], 0o644); err != nil { //nolint:gosec // a picture
			return err
		}
	}
	return nil
}
