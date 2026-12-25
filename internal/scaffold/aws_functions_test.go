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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// callingCombos are the Units in a cluster that a function on AWS lets in.
var callingCombos = []struct {
	typ    string
	layers []side
}{
	{model.TypeService, []side{{model.SideFramework, "python-fastapi"}, {model.SideStandard, "python-standard"},
		{model.SideCompute, "small"}, {model.SideDeployment, "k8s-manifests"}, {model.SideConnector, "postgres"}}},
	{model.TypeWorker, []side{{model.SideFramework, "python-cli"}, {model.SideDeployment, "k8s-manifests"}}},
	{model.TypeJob, []side{{model.SideFramework, "python-cli"}, {model.SideDeployment, "k8s-manifests"}}},
}

// objectsIn is the YAML documents of r's file path by kind.
func objectsIn(t *testing.T, r Result, path string) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for doc := range strings.SplitSeq(string(r.Files[path].Data), "\n---\n") {
		var o map[string]any
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if kind, ok := o["kind"].(string); ok {
			out[kind] = o
		}
	}
	return out
}

// at walks nested maps and first items of lists.
func at(o any, path ...string) any {
	for _, p := range path {
		if l, ok := o.([]any); ok && len(l) > 0 {
			o = l[0]
		}
		m, _ := o.(map[string]any)
		o = m[p]
	}
	return o
}

// A Unit in a cluster that uses functions on AWS runs as a ServiceAccount of
// its own, shows AWS a token that expires, reads each function's address from
// a ConfigMap that is empty in the repository, and holds no key (#817).
func TestCallerManifests817(t *testing.T) {
	t.Parallel()
	for _, c := range callingCombos {
		t.Run(c.typ, func(t *testing.T) {
			t.Parallel()
			in, layers := loadCombo(t, c.typ, c.layers, "")
			in.AWSFunctions = []string{"orders-api", "stock"}
			r, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			objects := objectsIn(t, r, model.AWSFunctionsFile)
			if got := at(objects["ServiceAccount"], "metadata", "name"); got != in.Unit {
				t.Errorf("ServiceAccount %v, want %s, which the function's role trusts", got, in.Unit)
			}
			if got := at(objects["ConfigMap"], "metadata", "name"); got != model.AWSFunctionsConfigMap(in.Unit) {
				t.Errorf("ConfigMap %v, want %s, which the operator patches", got, model.AWSFunctionsConfigMap(in.Unit))
			}
			data, _ := at(objects["ConfigMap"], "data").(map[string]any)
			want := model.AWSFunctionsConfig(model.AWSFunctionsFacts{Unit: in.Unit, Login: in.AWSFunctions}, model.ClusterTarget{})
			if len(data) != len(want) {
				t.Errorf("ConfigMap data %v, want the keys of %v", data, want)
			}
			for key := range want {
				if v, ok := data[key]; !ok || v != "" {
					t.Errorf("ConfigMap has %s = %v, want it there and empty", key, v)
				}
			}
			if objects["NetworkPolicy"] == nil {
				t.Error("no NetworkPolicy")
			}
			if k := string(r.Files["deploy/k8s/kustomization.yaml"].Data); !strings.Contains(k, "- aws-functions.yaml\n") {
				t.Errorf("kustomization.yaml doesn't list aws-functions.yaml:\n%s", k)
			}

			workload, kind := "deploy/k8s/deployment.yaml", "Deployment"
			if c.typ == model.TypeJob {
				workload, kind = "deploy/k8s/job.yaml", "Job"
			}
			pod := at(objectsIn(t, r, workload)[kind], "spec", "template", "spec")
			if at(pod, "serviceAccountName") != in.Unit || at(pod, "automountServiceAccountToken") != false {
				t.Errorf("the pod runs as %v, Kubernetes token %v; want %s and none", at(pod, "serviceAccountName"),
					at(pod, "automountServiceAccountToken"), in.Unit)
			}
			token := at(pod, "volumes", "projected", "sources", "serviceAccountToken")
			if at(token, "audience") != "sts.amazonaws.com" || at(token, "expirationSeconds") != 3600 {
				t.Errorf("the pod's token is %v, want one for AWS that expires within the hour", token)
			}
			for path, f := range r.Files {
				if strings.HasPrefix(path, "deploy/") && bytes.Contains(f.Data, []byte("AWS_SECRET_ACCESS_KEY")) {
					t.Errorf("%s names a long-lived key", path)
				}
			}
			if app := string(r.Files["app/aws_functions.py"].Data); !strings.Contains(app, "AWS_FUNCTION_TOKEN_FILE") {
				t.Error("no app/aws_functions.py that reads the token")
			}
			if _, ok := r.Files["tests/test_aws_functions.py"]; !ok {
				t.Error("no test of app/aws_functions.py")
			}
		})
	}
}

// Without a function, none of it is there, a Unit of today renders as before.
func TestNoCallerManifestsWithoutFunctions817(t *testing.T) {
	t.Parallel()
	for _, c := range callingCombos {
		_, r := renderCombo(t, c.typ, c.layers)
		for path, f := range r.Files {
			if strings.Contains(path, "aws_functions") || strings.Contains(path, "aws-functions") ||
				bytes.Contains(f.Data, []byte("botocore")) || bytes.Contains(f.Data, []byte("AWS_FUNCTION")) {
				t.Errorf("%s: %s is of a Unit that calls a function on AWS", c.typ, path)
			}
		}
	}
}

// A function on AWS renders each caller, and says none without one.
func TestFunctionRendersItsCallers817(t *testing.T) {
	t.Parallel()
	callers := model.CallersAt("web", []model.ClusterTarget{
		{Tier: model.DeployTierDevelopment, Issuer: "https://oidc.example.com/id/dev", Namespace: "shop-dev"}})
	for _, framework := range []string{"aws-lambda-ts", "aws-lambda-go", "aws-lambda-py"} {
		in, layers := loadCombo(t, model.TypeFunction, []side{{model.SideFramework, framework},
			{model.SideStandard, "aws-standard"}}, "")
		for _, set := range []model.CallerSet{"", model.Callers(callers)} {
			in.Operations.Callers = set
			r, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			got := string(r.Files[model.OperationsFile].Data)
			_, got, _ = strings.Cut(got, "export const CALLERS")
			want := ": readonly Caller[] = Object.freeze([\n  // None.\n]);\n"
			if set != "" {
				want = ": readonly Caller[] = Object.freeze([\n  Object.freeze({\n    id: '" + callers[0].ID() +
					"',\n    unit: 'web',\n    tier: 'development',\n    issuer: 'https://oidc.example.com/id/dev',\n" +
					"    namespace: 'shop-dev',\n    serviceAccount: 'web',\n  }),\n]);\n"
			}
			if got != want {
				t.Errorf("%s renders CALLERS%s\nwant%s", framework, got, want)
			}
		}
	}
}

// The files the templates of one side share are the same, so a fix to one
// reaches the others.
func TestSharedCallFilesAreTheSame817(t *testing.T) {
	t.Parallel()
	for file, templates := range map[string][]string{
		"infra/callers.ts":                 {"aws-lambda-ts", "aws-lambda-go", "aws-lambda-py"},
		"infra/callers.test.ts":            {"aws-lambda-ts", "aws-lambda-go", "aws-lambda-py"},
		"app/aws_functions.py.tmpl":        {"python-fastapi", "python-cli"},
		"tests/test_aws_functions.py.tmpl": {"python-fastapi", "python-cli"},
	} {
		var first []byte
		for i, name := range templates {
			data, err := os.ReadFile(filepath.Join(templatesDir, name, filepath.FromSlash(file)))
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				first = data
			} else if !bytes.Equal(first, data) {
				t.Errorf("templates/%s/%s differs from templates/%s's", name, file, templates[0])
			}
		}
	}
}
