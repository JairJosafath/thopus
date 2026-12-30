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
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrlfake "sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// slowOwner is a Git host whose calls on an owner take a second each, but two
// for a secret of project shop, so that another project's calls that overlap
// come after some of shop's and before others. It counts the registration
// token calls that were there at once.
type slowOwner struct {
	*fake.Git
	secret       time.Duration
	asking, most *atomic.Int32
}

func (s slowOwner) Provider(cfg ports.Config) (ports.Provider, error) {
	secret := time.Second
	if cfg.Packages.NpmScope == "@shop" {
		secret = 2 * time.Second
	}
	return slowOwner{s.For(cfg), secret, s.asking, s.most}, nil
}

func (s slowOwner) SetActionsVariable(ctx context.Context, name, value string) error {
	time.Sleep(time.Second)
	return s.Git.SetActionsVariable(ctx, name, value)
}

func (s slowOwner) DeleteActionsVariable(ctx context.Context, name string) error {
	time.Sleep(time.Second)
	return s.Git.DeleteActionsVariable(ctx, name)
}

func (s slowOwner) SetActionsSecret(ctx context.Context, name, value string) error {
	time.Sleep(s.secret)
	return s.Git.SetActionsSecret(ctx, name, value)
}

func (s slowOwner) DeleteActionsSecret(ctx context.Context, name string) error {
	time.Sleep(s.secret)
	return s.Git.DeleteActionsSecret(ctx, name)
}

func (s slowOwner) RunnerRegistrationToken(ctx context.Context) (string, error) {
	now := s.asking.Add(1)
	defer s.asking.Add(-1)
	for most := s.most.Load(); now > most && !s.most.CompareAndSwap(most, now); most = s.most.Load() {
	}
	time.Sleep(time.Second)
	return s.Git.RunnerRegistrationToken(ctx)
}

// ownedProject is a namespace's Project, its GitProvider of owner with its own
// npm registry, and their Secrets.
func ownedProject(ns, owner string) (*factoryv1beta1.Project, factoryv1beta1.GitProvider, []corev1.Secret) {
	return &factoryv1beta1.Project{ObjectMeta: objectMeta(ns, ns)},
		factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forge"), Spec: factoryv1beta1.GitProviderSpec{
			Provider: factoryv1beta1.GitProviderGitHub, URL: "http://forge.example:3000", Owner: owner,
			CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "forge-credentials"},
			Packages: &factoryv1beta1.PackagesSpec{NPM: &factoryv1beta1.NpmPackagesSpec{Scope: "@" + ns,
				Registry: "https://" + ns + ".example/", CredentialsSecretRef: &factoryv1beta1.LocalRef{Name: "npm"}}},
		}},
		[]corev1.Secret{
			{ObjectMeta: objectMeta(ns, "forge-credentials"),
				Data: map[string][]byte{"username": []byte("c4admin"), "token": []byte("of-" + ns)}},
			{ObjectMeta: objectMeta(ns, "npm"), Data: map[string][]byte{"readToken": []byte("read-" + ns)}},
		}
}

// Projects reconcile side by side (#992), and two may name one owner of a Git
// host: what they write on it goes one project after the other, never mixed.
func TestProjectsTakeTurnsOnOneOwner992(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		owners   [2]string
		took     time.Duration
		mostAsks int32
	}{
		// Three variables and two secrets each: seven seconds for shop, and
		// five for blog, which starts half a second later.
		"one owner, in turn":           {[2]string{"acme", "acme"}, 12 * time.Second, 1},
		"one owner, spelt otherwise":   {[2]string{"acme", "Acme"}, 12 * time.Second, 1},
		"two owners, at the same time": {[2]string{"acme", "globex"}, 7 * time.Second, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			git := fake.New()
			scheme := runtime.NewScheme()
			for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, factoryv1beta1.AddToScheme} {
				if err := add(scheme); err != nil {
					t.Fatal(err)
				}
			}
			builder := ctrlfake.NewClientBuilder().WithScheme(scheme)
			projects, providers := [2]*factoryv1beta1.Project{}, [2]factoryv1beta1.GitProvider{}
			for i, ns := range []string{"shop", "blog"} {
				var secrets []corev1.Secret
				projects[i], providers[i], secrets = ownedProject(ns, tc.owners[i])
				builder.WithObjects(projects[i], &providers[i], &secrets[0], &secrets[1])
			}
			c := builder.Build()

			synctest.Test(t, func(t *testing.T) {
				var asking, most atomic.Int32
				r := &ProjectReconciler{Client: c, APIReader: c, Scheme: scheme, Git: slowOwner{Git: git, asking: &asking, most: &most}}
				start := time.Now()
				both(func(i int) {
					if err := r.ensurePackagesActions(t.Context(), projects[i], providers[i:i+1]); err != nil {
						t.Error(err)
					}
				})
				if took := time.Since(start); took != tc.took {
					t.Errorf("both took %s, want %s", took, tc.took)
				}
				for _, owner := range tc.owners {
					got, secrets := git.ActionsVariables(owner), git.ActionsSecrets(owner)
					ns := strings.TrimPrefix(got[ActionsVarNpmScope], "@")
					if got[ActionsVarNpmScope] != "@"+ns || got[ActionsVarNpmRegistry] != "https://"+ns+".example/" ||
						!reflect.DeepEqual(secrets, map[string]string{ActionsSecretNpmToken: "read-" + ns}) {
						t.Errorf("owner %s holds a mix of two projects' registries: %v, secrets %v", owner, got, secrets)
					}
				}
				both(func(i int) {
					if _, _, _, err := r.runnerToken(t.Context(), projects[i].Namespace, "forge", map[string]bool{}); err != nil {
						t.Error(err)
					}
				})
				if most.Load() != tc.mostAsks {
					t.Errorf("%d asked for a registration token at once, want %d", most.Load(), tc.mostAsks)
				}
			})
		})
	}
}

// both runs do(0) and, half a second later, do(1), and waits for them.
func both(do func(i int)) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(time.Second / 2)
		do(1)
	}()
	do(0)
	<-done
}
