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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// reshapedUnit is Unit orders in folder store of repository shop, taking
// part in a reshape of kind from Unit from at repository/path.
func reshapedUnit(kind, from, repository, path, url string) *factoryv1beta1.Unit {
	return &factoryv1beta1.Unit{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "orders"},
		Spec: factoryv1beta1.UnitSpec{Place: &factoryv1beta1.UnitPlace{Repository: "shop", Path: "store"},
			Reshape: &factoryv1beta1.UnitReshape{Round: 2, Kind: kind, From: factoryv1beta1.UnitReshapeSource{
				Unit: from, Repository: repository, Path: path, RepositoryURL: url}}}}
}

// #503: a moving Unit's agents may change its old folder only when it is
// in the same repository; a split's or a merge's never.
func TestMovedFrom503(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		unit *factoryv1beta1.Unit
		want string
	}{
		{"a move between folders", reshapedUnit(model.ReshapeMove, "orders", "shop", "orders", ""), "orders"},
		{"a move from another repository", reshapedUnit(model.ReshapeMove, "orders", "orders", "", "u"), ""},
		{"a split", reshapedUnit(model.ReshapeSplit, "catalog", "shop", "catalog", ""), ""},
		{"no reshape", &factoryv1beta1.Unit{}, ""},
	} {
		if got := movedFrom(tc.unit); got != tc.want {
			t.Errorf("%s: movedFrom = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// #503: a Unit's agents read where a reshape's code comes from: in their own
// clone, or another repository cloned beside it.
func TestUnitContextNamesTheReshape503(t *testing.T) {
	t.Parallel()
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).Build()
	same := unitContext(context.Background(), c, reshapedUnit(model.ReshapeSplit, "catalog", "shop", "catalog", "w"))
	if len(same.RelatedRepositories()) != 0 {
		t.Errorf("a split in the same repository clones %v", same.RelatedRepositories())
	}
	other := unitContext(context.Background(), c, reshapedUnit(model.ReshapeMove, "orders", "orders", "", "https://x/orders"))
	if got := other.RelatedRepositories()["orders-before-move"]; got != "https://x/orders" {
		t.Errorf("a move from another repository: related = %v", other.RelatedRepositories())
	}
	if text := other.Text(); !strings.Contains(text, "moving here from orders, cloned read-only beside this one") {
		t.Errorf("Text() = %q", text)
	}
}
