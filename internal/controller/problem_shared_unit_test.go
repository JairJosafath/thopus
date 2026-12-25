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

package controller

import (
	"context"
	"errors"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

// Which list the operator asks for, and that a project whose list is none
// sees no request go out (#816).
func TestSharedLooks816(t *testing.T) {
	t.Parallel()
	need := model.TemplateNeed{Template: model.TemplateWanted{Name: "terminal-tool", For: "greeter", What: "A command in POSIX shell."},
		Parts: []model.Part{{Name: "greeter", Type: model.TypeCLI}}}
	for name, tt := range map[string]struct {
		setting, text string
		asked         string
		fit           int
	}{
		"unset":               {"", sharedList, templatelist.Public, 1},
		"its own":             {" https://git.example/list.yaml ", sharedList, "https://git.example/list.yaml", 1},
		"none":                {"none", sharedList, "", 0},
		"a file":              {"/var/run/secrets/list.yaml", sharedList, "", 0},
		"http":                {"http://localhost:8080/list.yaml", sharedList, "", 0},
		"one that is no list": {"", "<html>", templatelist.Public, 0},
		"one out of reach":    {"", "", templatelist.Public, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			project := &factoryv1beta1.Project{ObjectMeta: objectMeta("apps", "apps")}
			if tt.setting != "" {
				project.Annotations = map[string]string{factoryv1beta1.AnnotationTemplateList: tt.setting}
			}
			asked := ""
			r := &ProblemReconciler{Client: fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(project).Build(),
				SharedList: func(_ context.Context, address string) ([]byte, error) {
					asked = address
					if tt.text == "" {
						return nil, errors.New("no route to host")
					}
					return []byte(tt.text), nil
				}}
			looks, _, err := r.sharedLooks(context.Background(), "apps", need)
			if err != nil || len(looks) != tt.fit || asked != tt.asked {
				t.Errorf("sharedLooks = %v, %v after asking %q; want %d after %q", looks, err, asked, tt.fit, tt.asked)
			}
		})
	}
}
