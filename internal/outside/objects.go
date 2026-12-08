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

package outside

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// Objects are the cluster's objects the client reads: the Crews whose
// spots it may fill, their Units, and the GitProviders the Units are on.
type Objects struct {
	Crews        []factoryv1beta1.Crew
	Units        []factoryv1beta1.Unit
	GitProviders []factoryv1beta1.GitProvider
}

// The kinds Objects keeps.
const (
	kindCrew        = "Crew"
	kindUnit        = "Unit"
	kindGitProvider = "GitProvider"
)

// ReadObjects reads what kubectl get -o yaml prints, a List or a stream of
// objects, and keeps the Crews, Units and GitProviders of the factory's
// group. Any other object is skipped, so a person can hand it the whole
// namespace's export. An object of a kept kind that does not decode is an
// error naming it.
func ReadObjects(data []byte) (Objects, error) {
	var objs Objects
	docs, err := readDocuments(data)
	if err != nil {
		return Objects{}, err
	}
	for _, doc := range docs {
		var head struct {
			APIVersion string `json:"apiVersion"`
			Kind       string `json:"kind"`
			Metadata   struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if err := yaml.Unmarshal(doc, &head); err != nil {
			return Objects{}, err
		}
		if group, _, _ := strings.Cut(head.APIVersion, "/"); group != factoryv1beta1.GroupVersion.Group {
			continue
		}
		var err error
		switch head.Kind {
		case kindCrew:
			err = add(&objs.Crews, doc)
		case kindUnit:
			err = add(&objs.Units, doc)
		case kindGitProvider:
			err = add(&objs.GitProviders, doc)
		default:
			continue
		}
		if err != nil {
			return Objects{}, fmt.Errorf("%s %s: %w", head.Kind, head.Metadata.Name, err)
		}
	}
	if len(objs.Crews) == 0 {
		return Objects{}, errors.New("the objects hold no Crew: an outside agent answers a Crew's offers, so " +
			"export the Crew whose spot it fills, with its Unit and the Unit's GitProvider")
	}
	return objs, nil
}

func add[T any](list *[]T, doc []byte) error {
	var obj T
	if err := yaml.Unmarshal(doc, &obj); err != nil {
		return err
	}
	*list = append(*list, obj)
	return nil
}

// readDocuments are the objects of a YAML stream, each as JSON, the items
// of a List each on its own.
func readDocuments(data []byte) ([][]byte, error) {
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(data)))
	var out [][]byte
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		var obj map[string]any
		if err := yaml.Unmarshal(doc, &obj); err != nil {
			return nil, err
		}
		if obj == nil {
			continue // an empty document, or one of comments only
		}
		if kind, _ := obj["kind"].(string); kind == "List" || strings.HasSuffix(kind, "List") {
			items, _ := obj["items"].([]any)
			for _, item := range items {
				data, err := yaml.Marshal(item)
				if err != nil {
					return nil, err
				}
				out = append(out, data)
			}
			continue
		}
		out = append(out, doc)
	}
}
