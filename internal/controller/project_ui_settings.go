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
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// labelUISettings is on the RoleBinding of the settings grant
// (docs/plans/done/settings-in-the-ui.md, step 8), which lets its people store a token in
// a project's namespace and connect a Git host, an environment, a chat and an Agent
// there. The binding is named after the ClusterRole it binds, <ui>-settings.
//
// The ClusterRole is the install's, not the operator's: it comes and goes with the
// admission policies that bound it. After an uninstall, or a rollback to a release
// without them, the bindings that stay behind give nothing.
const labelUISettings = "factory.thopus.io/ui-settings"

// labelIsSet is the value of a label that says all by being there.
const labelIsSet = "true"

// These the operator needs for its dry runs, and to be let through by the policies
// approval-rules-by-settings and tokens-go-where-settings-say. What the ClusterRole has beyond them, a delete above all,
// it doesn't hold: the install gives it bind on that one ClusterRole
// (<ui>-settings-operator).
// +kubebuilder:rbac:groups=factory.thopus.io,resources=agents;chats;gitproviders,verbs=create
// +kubebuilder:rbac:groups=ui.thopus.io,resources=settings,verbs=use

// ConditionSettingsGranted says whether the people of the settings grant hold it in
// the project's namespace. Absent when the install gives the grant to nobody.
const ConditionSettingsGranted = "SettingsGranted"

// ConditionSettingsGranted's reasons.
const (
	reasonSettingsGranted       = "Granted"
	reasonSettingsPolicyMissing = "PolicyNotEnforced"
	reasonSettingsRoleMissing   = "RoleNotFound"
)

const (
	// DefaultSettingsRecheck is how often the operator asks again whether the
	// policies are enforced, and so how long the grant may outlive one.
	DefaultSettingsRecheck = 5 * time.Minute
	// settingsPolicyWait is the same while one isn't: a policy is enforced some
	// seconds after it is made.
	settingsPolicyWait = 15 * time.Second
	// settingsProbeName names the objects of the dry runs.
	settingsProbeName = "policy-probe"
)

// settingsProbe is an object that an admission policy of config/policy refuses for
// its label, whoever makes it, and the words of that refusal.
type settingsProbe struct {
	policy  string
	refusal string
	object  client.Object
}

// settingsProbes has one for each policy that bounds the settings grant. The number
// is the policy's revision: raise both when the grant needs more of a policy, and
// an operator that is newer than its policies gives no grant.
func settingsProbes(namespace string) []settingsProbe {
	at := metav1.ObjectMeta{Name: settingsProbeName, Namespace: namespace,
		Labels: map[string]string{factoryv1beta1.LabelPolicyProbe: labelIsSet}}
	immutable := true
	ref := factoryv1beta1.LocalRef{Name: settingsProbeName}
	return []settingsProbe{
		{"settings-secrets-are-write-only", "probe of settings-secrets-are-write-only 1",
			&corev1.Secret{ObjectMeta: at, Type: corev1.SecretTypeOpaque, Immutable: &immutable}},
		{"stored-tokens-keep-their-address", "probe of stored-tokens-keep-their-address 1",
			&factoryv1beta1.GitProvider{ObjectMeta: at, Spec: factoryv1beta1.GitProviderSpec{
				Provider: factoryv1beta1.GitProviderGitHub, Owner: settingsProbeName, CredentialsSecretRef: ref}}},
		{"agents-keep-image-and-secrets", "probe of agents-keep-image-and-secrets 1",
			&factoryv1beta1.Agent{ObjectMeta: at, Spec: factoryv1beta1.AgentSpec{Image: settingsProbeName}}},
		{"projects-in-their-own-namespaces", "probe of projects-in-their-own-namespaces 2",
			&factoryv1beta1.Project{ObjectMeta: metav1.ObjectMeta{Name: namespace, Namespace: namespace,
				Labels: at.Labels}}},
		{"approval-rules-by-settings", "probe of approval-rules-by-settings 4",
			&factoryv1beta1.Crew{ObjectMeta: at, Spec: factoryv1beta1.CrewSpec{
				UnitRef: ref, Implementer: ref, Reviewer: ref}}},
		// The one kind of its four that no other policy holds: a refusal names one policy.
		{"tokens-go-where-settings-say", "probe of tokens-go-where-settings-say 1",
			&factoryv1beta1.TestEnvironment{ObjectMeta: at, Spec: factoryv1beta1.TestEnvironmentSpec{
				Local: &factoryv1beta1.TestEnvironmentLocal{Image: settingsProbeName + ":v1"}}}},
	}
}

// settingsPolicies says which of the policies that bound the grant the API server
// doesn't enforce in the namespace. It asks by dry run, which runs admission and
// stores nothing: what counts is that a write is refused, not that an object
// describing the policy exists. An error means that it can't tell.
func (r *ProjectReconciler) settingsPolicies(ctx context.Context, namespace string) ([]string, error) {
	var missing []string
	for _, p := range settingsProbes(namespace) {
		err := r.Create(ctx, p.object, client.DryRunAll)
		switch {
		case err != nil && strings.Contains(err.Error(), p.refusal):
		case err == nil, apierrors.IsForbidden(err), apierrors.IsAlreadyExists(err), apierrors.IsInvalid(err):
			missing = append(missing, p.policy)
		default:
			return nil, fmt.Errorf("ask whether policy %s is enforced: %w", p.policy, err)
		}
	}
	return missing, nil
}

// ensureUISettings gives SettingsSubjects the settings grant in the namespace while
// every policy that bounds it is enforced there, and takes it back when one isn't or
// the install names nobody. project is nil for a namespace made for a project that
// has none yet. It returns what the condition says, nil without a grant, and when to
// ask again.
func (r *ProjectReconciler) ensureUISettings(ctx context.Context, namespace string,
	project *factoryv1beta1.Project) (*metav1.Condition, time.Duration, error) {
	// The cluster's own namespaces are nobody's to set up from a page.
	if len(r.SettingsSubjects) == 0 || strings.HasPrefix(namespace, "kube-") {
		return nil, 0, r.revokeUISettings(ctx, namespace)
	}
	// A Project reconciles often, so one answer that all are enforced holds for as
	// long as it takes to ask again.
	left := time.Duration(0)
	if at, ok := r.settingsAsked.Load(namespace); ok {
		left = time.Until(at.(time.Time).Add(r.settingsRecheck()))
	}
	var missing []string
	if left <= 0 {
		var err error
		if missing, err = r.settingsPolicies(ctx, namespace); err != nil {
			return nil, 0, err
		}
		left = r.settingsRecheck()
		r.settingsAsked.Store(namespace, time.Now())
	}
	if len(missing) > 0 {
		r.settingsAsked.Delete(namespace)
		if err := r.revokeUISettings(ctx, namespace); err != nil {
			return nil, 0, err
		}
		return &metav1.Condition{Status: metav1.ConditionFalse, Reason: reasonSettingsPolicyMissing,
			Message: "nobody may change settings here from the UI: the cluster doesn't enforce the admission policies " +
				strings.Join(missing, ", ")}, min(settingsPolicyWait, r.settingsRecheck()), nil
	}
	if err := r.grantUISettings(ctx, namespace, project); apierrors.IsNotFound(err) {
		return &metav1.Condition{Status: metav1.ConditionFalse, Reason: reasonSettingsRoleMissing,
				Message: "nobody may change settings here from the UI: ClusterRole " + r.SettingsRole + " not found"},
			min(settingsPolicyWait, r.settingsRecheck()), nil
	} else if err != nil {
		return nil, 0, err
	}
	names := make([]string, 0, len(r.SettingsSubjects))
	for _, s := range r.SettingsSubjects {
		names = append(names, s.Kind+" "+s.Name)
	}
	return &metav1.Condition{Status: metav1.ConditionTrue, Reason: reasonSettingsGranted,
		Message: strings.Join(names, ", ") + " may change this project's settings"}, left, nil
}

func (r *ProjectReconciler) grantUISettings(ctx context.Context, namespace string,
	project *factoryv1beta1.Project) error {
	if err := r.emptyUISettings(ctx, namespace, r.SettingsRole); err != nil {
		return err
	}
	binding := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: r.SettingsRole, Namespace: namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, binding, func() error {
		binding.Labels = projectLabels(namespace)
		binding.Labels[labelUISettings] = labelIsSet
		binding.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: r.SettingsRole}
		binding.Subjects = slices.Clone(r.SettingsSubjects)
		if project == nil {
			return nil
		}
		return controllerutil.SetControllerReference(project, binding, r.Scheme)
	})
	return err
}

// revokeUISettings takes the grant back where there is one.
func (r *ProjectReconciler) revokeUISettings(ctx context.Context, namespace string) error {
	return r.emptyUISettings(ctx, namespace, "")
}

// emptyUISettings takes the subjects from every binding of the grant but keep, such as
// one to the ClusterRole of an install that had another name. The operator may not
// delete RoleBindings, and an empty one gives nothing.
func (r *ProjectReconciler) emptyUISettings(ctx context.Context, namespace, keep string) error {
	var bindings rbacv1.RoleBindingList
	if err := r.List(ctx, &bindings, client.InNamespace(namespace), client.HasLabels{labelUISettings}); err != nil {
		return err
	}
	for i := range bindings.Items {
		b := &bindings.Items[i]
		if b.Name == keep || len(b.Subjects) == 0 {
			continue
		}
		b.Subjects = nil
		if err := r.Update(ctx, b); apierrors.IsNotFound(err) {
			// The binding went, or its ClusterRole did, as when the install stops giving
			// the grant: the API server then takes no change to the binding from who
			// may not bind that role. It gives nothing meanwhile (#1022).
			continue
		} else if err != nil {
			return err
		}
		logf.FromContext(ctx).Info("Took the settings grant back", "roleBinding", b.Name)
	}
	return nil
}

// settingsBeforeProject gives the grant in a namespace made for a project
// (LabelMadeIn) that has none yet, so that who made it may make the Project there and
// nowhere else.
func (r *ProjectReconciler) settingsBeforeProject(ctx context.Context, namespace string) (time.Duration, error) {
	var ns corev1.Namespace
	if err := r.APIReader.Get(ctx, client.ObjectKey{Name: namespace}, &ns); err != nil {
		return 0, client.IgnoreNotFound(err)
	}
	if !ns.DeletionTimestamp.IsZero() {
		return 0, nil
	}
	if ns.Labels[factoryv1beta1.LabelMadeIn] != factoryv1beta1.MadeInUI {
		return 0, r.revokeUISettings(ctx, namespace)
	}
	_, recheck, err := r.ensureUISettings(ctx, namespace, nil)
	return recheck, err
}

// reportSettings writes the condition, or takes it away with the grant.
func reportSettings(project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus, c *metav1.Condition) {
	if c == nil {
		meta.RemoveStatusCondition(&status.Conditions, ConditionSettingsGranted)
		return
	}
	setCondition(&status.Conditions, project.Generation, ConditionSettingsGranted, c.Status, c.Reason, c.Message)
}

func (r *ProjectReconciler) settingsRecheck() time.Duration {
	if r.SettingsRecheck != nil {
		return r.SettingsRecheck()
	}
	return DefaultSettingsRecheck
}

// SettingsSubjects are the users and groups the install gives the settings grant.
// No system: name: a grant to system:authenticated or to a ServiceAccount is never
// what an install means.
func SettingsSubjects(users, groups []string) ([]rbacv1.Subject, error) {
	var out []rbacv1.Subject
	add := func(kind string, names []string) error {
		for _, name := range names {
			if name == "" || strings.HasPrefix(name, "system:") {
				return fmt.Errorf("%s %q can't have the settings grant: name a person or a group of people", kind, name)
			}
			s := rbacv1.Subject{APIGroup: rbacv1.GroupName, Kind: kind, Name: name}
			if !slices.ContainsFunc(out, func(o rbacv1.Subject) bool { return equality.Semantic.DeepEqual(o, s) }) {
				out = append(out, s)
			}
		}
		return nil
	}
	if err := add(rbacv1.UserKind, users); err != nil {
		return nil, err
	}
	return out, add(rbacv1.GroupKind, groups)
}
