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

package contextcli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Every file that a question reads is read here, by the path it was named with.

// folder is the folder path, as the files in it are read. One that isn't there
// fails at its first read.
func (c CLI) folder(path string) (fs.FS, error) {
	if c.Root == nil {
		return os.DirFS(path), nil
	}
	if path = filepath.Clean(path); !filepath.IsLocal(path) {
		return nil, outsideRoot(path)
	}
	return fs.Sub(c.Root.FS(), filepath.ToSlash(path))
}

// pathIn is err with the path from folder on, as an fs.FS names it, made the one
// that the question would name.
func pathIn(folder string, err error) error {
	if at := new(fs.PathError); errors.As(err, &at) {
		return &fs.PathError{Op: at.Op, Path: filepath.Join(folder, at.Path), Err: at.Err}
	}
	return err
}

func (c CLI) readFile(path string) ([]byte, error) {
	if c.Root == nil {
		return os.ReadFile(path) //nolint:gosec // G304: reading the file the agent names is the command's job
	}
	if path = filepath.Clean(path); !filepath.IsLocal(path) {
		return nil, outsideRoot(path)
	}
	return c.Root.ReadFile(path)
}

// outsideRoot says that path leaves Root by its name; os.Root says the same of
// a link that does.
func outsideRoot(path string) error {
	return &fs.PathError{Op: "read", Path: path, Err: errOutside}
}

var errOutside = errors.New("it is outside the folder of the plan, and nothing there is read")
