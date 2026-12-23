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
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestAWSTablesPassPrettier669 checks that the Markdown tables of a Unit on
// each AWS Framework have rows of one width, as Prettier, which the Unit's
// make check runs over them, wants. Renaming a word in one row (AWS's
// Container Insights, #508) failed every new Fargate Unit's check. It also
// checks that no file names that product wrongly.
func TestAWSTablesPassPrettier669(t *testing.T) {
	t.Parallel()
	for _, framework := range []string{"aws-ec2-ts", "aws-event-ts", "aws-fargate-ts", "aws-lambda-go", "aws-lambda-py",
		"aws-lambda-ts", "aws-queue-ts", "aws-schedule-ts", "aws-static-site-ts"} {
		t.Run(framework, func(t *testing.T) {
			t.Parallel()
			in, layers := loadCombo(t, "service", []side{
				{model.SideFramework, framework},
				{model.SideStandard, "aws-standard"},
				{model.SideDeployment, model.DeploymentHostRelease},
			}, "")
			result, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range result.Files.Paths() {
				data := result.Files[p].Data
				if bytes.Contains(data, []byte("Unit Insights")) || bytes.Contains(data, []byte("Unit-Insights")) {
					t.Errorf("%s calls AWS's Container Insights Unit Insights", p)
				}
				if !strings.HasSuffix(p, ".md") {
					continue
				}
				width := 0
				for i, line := range strings.Split(string(data), "\n") {
					if !strings.HasPrefix(line, "|") {
						width = 0
						continue
					}
					n := utf8.RuneCountInString(line)
					if width != 0 && n != width {
						t.Errorf("%s:%d: the table's row is %d wide, the one above it %d", p, i+1, n, width)
					}
					width = n
				}
			}
		})
	}
}
