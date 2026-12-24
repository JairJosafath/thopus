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
	"errors"
	"image"
	_ "image/gif" // the formats that size reads
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/url"
	"path"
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
	all := map[string]picture{}
	for name := range v.pages.Images {
		p, err := b.picture(v, work, v.tree, name, imageURL(name))
		if err != nil {
			return nil, err
		}
		all[name] = p
	}
	return all, nil
}

// landingPicture is the first page's picture for version v, nil when there is
// none. The words of that page are the checkout's for every version, so its
// picture is too, at an address of its own: the version's guides may show what
// the file was then.
func (b *builder) landingPicture(v *version, work string) (*picture, error) {
	name := b.landing.Picture.Source
	p, err := b.picture(v, work, b.checkout, name, "landing/"+path.Base(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return &p, err
}

// picture writes the image name of files, and the one for the dark theme that
// stands beside it, into the workspace of version v, for the address to.
func (b *builder) picture(v *version, work string, files fs.FS, name, to string) (picture, error) {
	put := func(name, to string) (data []byte, address string, err error) {
		if data, err = fs.ReadFile(files, name); err != nil {
			return nil, "", err
		}
		address = (&url.URL{Path: b.url(v, nil) + to}).String()
		return data, address, write(filepath.Join(work, "static", to), data)
	}
	data, address, err := put(name, to)
	if err != nil {
		return picture{}, err
	}
	p := picture{Src: address}
	p.Width, p.Height = size(data)
	if _, p.Dark, err = put(content.Dark(name), content.Dark(to)); errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return p, err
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
