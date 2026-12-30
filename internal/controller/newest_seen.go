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
	"sync"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/resourceversion"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// newestSeen remembers, for each object a reconciler writes, the newest
// resourceVersion it has read or written, so getNewest can tell a cache that
// is behind it (#969). A reconciler that compares a status with the cached one
// and isn't started by its own status write needs it: compared with a copy
// from before its last write, a status that changed back looks unchanged, and
// nothing corrects it. The zero value is ready to use.
//
// controller-runtime's own answer, the client option
// EnableReadYourWritesConsistency, is per client and not per kind: it starts
// an informer for every kind the client writes, Secrets too, which the
// operator never caches, and it holds a worker until the cache follows.
type newestSeen struct {
	mu       sync.Mutex
	versions map[types.NamespacedName]string
}

// getNewest reads the object key into obj from cached, and again from live
// when the cache is behind what n has seen of it. So a read costs a request
// only between a write and the moment the cache shows it. The caller hands
// obj to n.saw once it is done with it. An object that is gone is forgotten.
func getNewest[T any, P interface {
	*T
	client.Object
}](ctx context.Context, n *newestSeen, cached, live client.Reader, key types.NamespacedName, obj P) error {
	err := cached.Get(ctx, key, obj)
	if err == nil && n.behind(key, obj.GetResourceVersion()) {
		// A live read decodes over what obj holds: a field that is gone would stay.
		*obj = *new(T)
		err = live.Get(ctx, key, obj)
	}
	if apierrors.IsNotFound(err) {
		n.forget(key)
	}
	return err
}

// saw records obj's version when it is newer than those seen before. A write
// puts the version it made in obj, so one call at the end of a reconcile
// covers its reads and its writes.
func (n *newestSeen) saw(obj client.Object) {
	key, version := client.ObjectKeyFromObject(obj), obj.GetResourceVersion()
	n.mu.Lock()
	defer n.mu.Unlock()
	if !olderVersion(n.versions[key], version) {
		return
	}
	if n.versions == nil {
		n.versions = map[types.NamespacedName]string{}
	}
	n.versions[key] = version
}

// behind reports whether version is older than the newest seen of key.
func (n *newestSeen) behind(key types.NamespacedName, version string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return olderVersion(version, n.versions[key])
}

func (n *newestSeen) forget(key types.NamespacedName) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.versions, key)
}

// olderVersion reports whether resourceVersion a is older than b. None is
// older than any, and two that can't be ordered count as older when they
// differ, which costs a live read and never a stale one.
func olderVersion(a, b string) bool {
	if a == "" || b == "" {
		return b != ""
	}
	order, err := resourceversion.CompareResourceVersion(a, b)
	if err != nil {
		return a != b
	}
	return order < 0
}
