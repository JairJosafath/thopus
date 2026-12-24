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
	"image/png"
	"testing"
)

// A picture for a phone stands beside the picture, and has one for the dark
// theme too. The page names it with the size at which it is shown.
func TestPhonePicture(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	draw := func(width, height int) string {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	r.write("docs/images/app.png", draw(40, 20))
	r.write("docs/images/app-dark.png", draw(40, 20))
	r.write("docs/images/app-phone.png", draw(12, 8))
	r.write("docs/images/app-phone-dark.png", draw(12, 8))
	r.write("docs/images/one.png", draw(40, 20))
	r.write("docs/images/one-phone.png", draw(12, 8))
	r.write("docs/linked.md", "# Linked & more\n\n![App](images/app.png)\n\n![One](images/one.png)\n\n## Part two\n")
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	const files = "/thopus/next/files/docs/images/"
	source := func(name string) string {
		return `<picture><source media="(max-width: 47.99rem)" srcset=` + files + name + ` width=6 height=4><img src=`
	}
	wantAll(t, "a page", file(t, out, "next/guides/linked/index.html"),
		source("app-phone.png")+files+"app.png", source("app-phone-dark.png")+files+"app-dark.png", source("one-phone.png")+files+"one.png")
	for _, name := range []string{"app-phone.png", "app-phone-dark.png", "one-phone.png"} {
		file(t, out, "next/files/docs/images/"+name)
	}
}
