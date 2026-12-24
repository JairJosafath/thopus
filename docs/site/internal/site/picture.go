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

package site

import (
	"bytes"
	"image"
	_ "image/gif" // the formats that size reads
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"

	_ "golang.org/x/image/webp"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

// picture is an image of the pages. Its size keeps its place while it loads;
// it is zero when the file doesn't say.
type picture struct {
	Src    string `json:"src"`  // its address
	Dark   string `json:"dark"` // that of its twin for the dark theme, or ""
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// pictures writes the images of version v into its workspace, and returns them
// by their names.
func (b *builder) pictures(v *version, work string) (map[string]picture, error) {
	address := func(name string) string {
		return (&url.URL{Path: b.url(v, nil) + imageURL(name)}).String()
	}
	all := map[string]picture{}
	for name := range v.pages.Images {
		data, err := fs.ReadFile(v.tree, name)
		if err != nil {
			return nil, err
		}
		p := picture{Src: address(name)}
		if dark := content.Dark(name); v.pages.Images[dark] {
			p.Dark = address(dark)
		}
		p.Width, p.Height = size(data)
		all[name] = p
		if err := write(filepath.Join(work, "static", imageURL(name)), data); err != nil {
			return nil, err
		}
	}
	return all, nil
}

var svgSize = regexp.MustCompile(`<svg\b[^>]*?\swidth="(\d+)"[^>]*?\sheight="(\d+)"`)

func size(data []byte) (width, height int) {
	if m := svgSize.FindSubmatch(data); m != nil {
		width, _ = strconv.Atoi(string(m[1]))
		height, _ = strconv.Atoi(string(m[2]))
		return width, height
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return c.Width, c.Height
}
