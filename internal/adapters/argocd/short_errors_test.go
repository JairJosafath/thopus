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

package argocd

import (
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
)

// A proxy's page before the API server stays out of the error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	hosttest.ShortErrors(t, nil, func(t *testing.T, url string) error {
		mapper := meta.NewDefaultRESTMapper(nil)
		mapper.Add(AppProjectGVK, meta.RESTScopeNamespace)
		c, err := client.New(&rest.Config{Host: url}, client.Options{Mapper: mapper})
		if err != nil {
			t.Fatal(err)
		}
		return New(c).Check(t.Context(), target("argocd"))
	})
}
