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
	"maps"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
)

// resolve reads the objects the Unit's scaffold needs and works out
// what they resolve to (modelfacts.Resolve). missing names the ones that
// don't exist yet, such as "Framework python-fastapi".
func (r *UnitReconciler) resolve(ctx context.Context, unit *factoryv1beta1.Unit,
	problem *factoryv1beta1.Problem) (modelfacts.Resolved, []string, error) {
	objs, err := r.scaffoldObjects(ctx, unit)
	if err != nil {
		return modelfacts.Resolved{}, nil, err
	}
	res, missing := modelfacts.Resolve(unit, problem, objs)
	return res, missing, nil
}

// scaffoldObjects lists the Unit's namespace's objects of each kind its
// scaffold reads, and the credentials of its GitProvider's Secret.
func (r *UnitReconciler) scaffoldObjects(ctx context.Context,
	unit *factoryv1beta1.Unit) (modelfacts.Objects, error) {
	var objs modelfacts.Objects
	in := client.InNamespace(unit.Namespace)
	var (
		providers   factoryv1beta1.GitProviderList
		bundles     factoryv1beta1.BundleList
		frameworks  factoryv1beta1.FrameworkList
		standards   factoryv1beta1.StandardList
		computes    factoryv1beta1.ComputeList
		deployments factoryv1beta1.DeploymentList
		connectors  factoryv1beta1.ConnectorList
		domains     factoryv1beta1.DomainList
	)
	// The lists are read-only, so they share the cache's objects rather
	// than deep-copy every object of nine kinds on each reconcile (#314):
	// nothing here or in modelfacts writes to them
	// (TestScaffoldWritesNoListedObject314), and the Resolved this returns
	// points into them only for reading.
	for _, list := range []client.ObjectList{&providers, &bundles, &frameworks, &standards, &computes,
		&deployments, &connectors, &domains} {
		if err := r.List(ctx, list, in, client.UnsafeDisableDeepCopy); err != nil {
			return objs, err
		}
	}
	objs = modelfacts.Objects{GitProviders: providers.Items, Bundles: bundles.Items, Frameworks: frameworks.Items,
		Standards: standards.Items, Computes: computes.Items, Deployments: deployments.Items,
		Connectors: connectors.Items, Domains: domains.Items}
	if provider := modelfacts.Find(objs.GitProviders, unit.Spec.GitProviderRef.Name); provider != nil {
		creds, ok, err := r.credentials(ctx, provider)
		if err != nil {
			return objs, err
		}
		if ok {
			objs.Secrets = map[string]ports.Credentials{provider.Spec.CredentialsSecretRef.Name: creds}
		}
	}
	return objs, nil
}

// credentials reads a GitProvider's Secret. It goes straight to the API server
// rather than through the cache, so the operator never caches every Secret.
func (r *UnitReconciler) credentials(ctx context.Context, provider *factoryv1beta1.GitProvider) (ports.Credentials, bool, error) {
	return readCredentials(ctx, r.APIReader, provider)
}

// readCredentials reads a GitProvider's Secret without caching it.
func readCredentials(ctx context.Context, apiReader client.Reader, provider *factoryv1beta1.GitProvider) (ports.Credentials, bool, error) {
	creds, _, found, err := readProviderSecret(ctx, apiReader, provider)
	return creds, found, err
}

// readProviderSecret reads a GitProvider's Secret without caching it: the
// operator's credentials, and what else it holds, by key (ports.Config's
// Secret), such as the GitHub App that mints a GitHub provider's agent
// credentials (#81).
func readProviderSecret(ctx context.Context, apiReader client.Reader,
	provider *factoryv1beta1.GitProvider) (ports.Credentials, map[string][]byte, bool, error) {
	var secret corev1.Secret
	err := apiReader.Get(ctx, types.NamespacedName{
		Namespace: provider.Namespace, Name: provider.Spec.CredentialsSecretRef.Name,
	}, &secret)
	if apierrors.IsNotFound(err) {
		return ports.Credentials{}, nil, false, nil
	}
	if err != nil {
		return ports.Credentials{}, nil, false, err
	}
	creds, extra := providerSecret(&secret)
	return creds, extra, true, nil
}

// providerSecret is what a GitProvider's Secret holds: the operator's
// credentials, and the rest by key.
func providerSecret(secret *corev1.Secret) (ports.Credentials, map[string][]byte) {
	extra := maps.Clone(secret.Data)
	creds := ports.Credentials{Username: string(extra["username"]), Token: string(extra["token"])}
	delete(extra, "username")
	delete(extra, "token")
	return creds, extra
}

// lookup gets a named object and reports whether it exists.
func (r *UnitReconciler) lookup(ctx context.Context, ns, name string, obj client.Object) (bool, error) {
	err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, obj)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}
