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
	"fmt"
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
	"strings"

	_ "golang.org/x/image/webp"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/drawings"
)

// imageFile is an image at its address. Its size keeps its place while it
// loads; it is zero when the image doesn't say.
type imageFile struct {
	Src    string `json:"src"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// The boxes of a drawing that lead to a heading of its page.
	Doors []drawings.Door `json:"doors"`
}

// picture is an image of the pages, with those that stand beside it.
type picture struct {
	imageFile
	Dark      string     `json:"dark"`      // the address of the one for the dark theme, or ""
	Phone     *imageFile `json:"phone"`     // the one for a narrow window, or nil
	PhoneDark *imageFile `json:"phonedark"` // that one's for the dark theme, or nil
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

// landingPicture is a picture of the first page for version v, by its name, nil
// when there is none. The words of that page are the checkout's for every
// version, so its pictures are too, at an address of its own: the version's guides may show what
// the file was then.
func (b *builder) landingPicture(v *version, work, name string) (*picture, error) {
	p, err := b.picture(v, work, b.checkout, name, "landing/"+path.Base(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return &p, err
}

// picture writes the image name of files into the workspace of version v, for
// the address to, with those that stand beside it: x-dark.webp for the dark
// theme, x-phone.webp for a narrow window and x-phone-dark.webp for both.
func (b *builder) picture(v *version, work string, files fs.FS, name, to string) (picture, error) {
	put := func(name, to string) (*imageFile, error) {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		f := &imageFile{Src: (&url.URL{Path: b.url(v, nil) + to}).String()}
		f.Width, f.Height = size(data)
		if path.Ext(name) == ".svg" {
			if f.Doors, err = drawings.Doors(data); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
		return f, write(filepath.Join(work, "static", to), data)
	}
	// beside is put for an image that may be missing, which is nil then.
	beside := func(name, to string) (*imageFile, error) {
		f, err := put(name, to)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return f, err
	}
	own, err := put(name, to)
	if err != nil {
		return picture{}, err
	}
	p := picture{imageFile: *own}
	dark, err := beside(content.Dark(name), content.Dark(to))
	if err != nil {
		return picture{}, err
	}
	if dark != nil {
		p.Dark = dark.Src
	}
	if p.Phone, err = beside(phone(name), phone(to)); err != nil || p.Phone == nil {
		return p, err
	}
	p.PhoneDark, err = beside(content.Dark(phone(name)), content.Dark(phone(to)))
	return p, err
}

// phone is the name of an image's twin for a phone: a-phone.png for a.png.
func phone(name string) string {
	ext := path.Ext(name)
	return strings.TrimSuffix(name, ext) + "-phone" + ext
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
