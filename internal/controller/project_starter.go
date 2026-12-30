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
	"fmt"
	"maps"
	"strconv"
	"time"

	batchv1 "k8s.io/api/batch/v1"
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
	"github.com/JairJosafath/thopus/internal/model"
)

// A project's starter (docs/design.md, "Settings and Account settings"; #944): for a
// Project with spec.starter the operator makes a Job from the suspended CronJob that
// the install has for it (--starter-cronjob). The CronJob holds everything the Job may
// do and every credential it uses. The operator adds two annotations to its pod, the
// project's name and UID, and changes nothing else of it.
//
// No RBAC marker here: a marker grants in every namespace. The chart grants, where the
// starter is on, get on that one CronJob and get and create on Jobs in its
// namespace, and bind on the one ClusterRole that the Job has in a project while it
// runs (dist/chart/templates/gitea/_starter.tpl).

// Started's reasons (factoryv1beta1.ConditionStarted).
const (
	reasonStarted             = "Started"
	reasonStarterNeedsGitHost = "NeedsGitHost"
	reasonStarterUpdateFailed = "UpdateFailed"
	reasonStarterNoUpdates    = "NoUpdates"
	reasonStarting            = "Starting"
	reasonStartFailed         = "StartFailed"
	reasonStarterNotAvailable = "NotAvailable"
	reasonStarterNotMadeForIt = "NotMadeForIt"
)

const (
	// DefaultStarterRecheck is how often a Project with a starter looks whether an
	// upgrade changed the install's CronJob. The operator may not watch it.
	DefaultStarterRecheck = 5 * time.Minute
	// defaultStarterPoll is how often it looks at a Job under way.
	defaultStarterPoll = 5 * time.Second
)

// errStarterTemplate is a CronJob that no Job is made from.
var errStarterTemplate = errors.New("the starter's CronJob names no ServiceAccount")

// ensureStarter brings the Project's starter on its way: at most one Job at a time, one
// for each release and each try. It writes the condition Started and
// status.starter itself, before it makes a Job, and returns when to look again.
func (r *ProjectReconciler) ensureStarter(ctx context.Context, project *factoryv1beta1.Project,
	status *factoryv1beta1.ProjectStatus) (time.Duration, error) {
	if project.Spec.Starter == "" {
		// The record stays: a starter that is taken away and set again waits for its last Job too.
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionStarted)
		return 0, r.unbindStarter(ctx, project.Namespace)
	}
	made, err := r.madeInUI(ctx, project.Namespace)
	if err != nil {
		return 0, err
	}
	if !made {
		reportStarted(project, status, metav1.ConditionFalse, reasonStarterNotMadeForIt,
			"nothing was set up: a starter is only for a project whose namespace was made for it, with the label "+
				factoryv1beta1.LabelMadeIn+"="+factoryv1beta1.MadeInUI)
		return 0, r.unbindStarter(ctx, project.Namespace)
	}
	cron, err := r.starterCronJob(ctx)
	if err != nil {
		return 0, err
	}
	if cron == nil {
		if status.Starter != nil && status.Starter.StartedAt != nil {
			reportStarted(project, status, metav1.ConditionTrue, reasonStarterNoUpdates,
				"the project is set up, but this install no longer updates its catalog and agents: whoever runs it "+
					"turns that on again with who may change settings, or adds the project to gitea.projects")
		} else {
			reportStarted(project, status, metav1.ConditionFalse, reasonStarterNotAvailable,
				"this install can't set a project up from here: whoever runs it adds the project to gitea.projects "+
					"or catalog.projects")
		}
		return r.starterRecheck(), r.unbindStarter(ctx, project.Namespace)
	}
	return r.runStarter(ctx, project, status, cron)
}

// runStarter finds the run that is due, and starts it or follows it to its end.
func (r *ProjectReconciler) runStarter(ctx context.Context, project *factoryv1beta1.Project,
	status *factoryv1beta1.ProjectStatus, cron *batchv1.CronJob) (time.Duration, error) {
	due := model.StarterRun{Project: project.Name, UID: string(project.UID),
		Template: string(cron.UID) + "/" + strconv.FormatInt(cron.Generation, 10),
		Retry:    project.Annotations[factoryv1beta1.AnnotationRetry]}.JobName()
	if status.Starter == nil {
		status.Starter = &factoryv1beta1.ProjectStarterStatus{}
	}
	last := status.Starter

	// The last Job first, also when another is due by now: never two at once.
	if last.Job != "" && last.Result == "" {
		var job batchv1.Job
		err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: cron.Namespace, Name: last.Job}, &job)
		switch {
		case apierrors.IsNotFound(err):
			// Never made, or gone with its result unseen: what is due runs, the same again or a new one.
		case err != nil:
			return 0, err
		default:
			ended, failed := starterEnded(&job)
			if !ended {
				reportStarting(project, status)
				// The binding again, in case the operator stopped before it was there.
				return r.starterPoll(), r.bindStarter(ctx, project, cron)
			}
			if err := r.endStarter(ctx, project, status, &job, failed); err != nil {
				return 0, err
			}
			last = status.Starter
		}
	}
	if last.Result != "" && last.Job == due {
		if err := r.reportStarterEnd(ctx, project, status); err != nil {
			return 0, err
		}
		return r.starterRecheck(), r.unbindStarter(ctx, project.Namespace)
	}
	if !project.DeletionTimestamp.IsZero() {
		return 0, r.unbindStarter(ctx, project.Namespace)
	}

	if last.Job != due || last.Result != "" {
		last.Job, last.Result = due, ""
		reportStarting(project, status)
	}
	// On record before it is there: an operator that restarts in between, or one that reads
	// an old Project, makes this Job and no other.
	if err := r.recordStarter(ctx, project, status); err != nil {
		return 0, err
	}
	err := r.bindStarter(ctx, project, cron)
	if err == nil {
		err = client.IgnoreAlreadyExists(r.Create(ctx, starterJob(project, cron, due)))
	}
	if err != nil {
		reportFailed(project, status, "thopus can't start it, and tries again by itself; whoever runs this install finds why "+
			"in the operator's log")
		return 0, fmt.Errorf("start the project's starter as Job %s/%s: %w", cron.Namespace, due, err)
	}
	reportStarting(project, status)
	logf.FromContext(ctx).Info("Started the project's starter", "job", cron.Namespace+"/"+due)
	return r.starterPoll(), nil
}

// starterJob is the CronJob's Job for the project. The project is in two annotations of
// its pod, which the CronJob's container reads as environment variables: never in its
// command, its arguments, a volume or a name of anything the pod uses.
func starterJob(project *factoryv1beta1.Project, cron *batchv1.CronJob, name string) *batchv1.Job {
	template := cron.Spec.JobTemplate.DeepCopy()
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cron.Namespace,
			Labels: map[string]string{}, Annotations: template.Annotations},
		Spec: template.Spec,
	}
	maps.Copy(job.Labels, template.Labels)
	maps.Copy(job.Labels, projectLabels(project.Name))
	pod := &job.Spec.Template
	if pod.Annotations == nil {
		pod.Annotations = map[string]string{}
	}
	pod.Annotations[factoryv1beta1.AnnotationStarterProject] = project.Name
	pod.Annotations[factoryv1beta1.AnnotationStarterProjectUID] = string(project.UID)
	return job
}

// starterEnded says whether the Job is over, and whether it failed.
func starterEnded(job *batchv1.Job) (ended, failed bool) {
	for _, c := range job.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		switch c.Type {
		case batchv1.JobComplete:
			return true, false
		case batchv1.JobFailed:
			return true, true
		}
	}
	return false, false
}

// endStarter puts the Job's end on record.
func (r *ProjectReconciler) endStarter(ctx context.Context, project *factoryv1beta1.Project,
	status *factoryv1beta1.ProjectStatus, job *batchv1.Job, failed bool) error {
	last := status.Starter
	if failed {
		why, err := r.starterFailure(ctx, job)
		if err != nil {
			return err
		}
		last.Result = factoryv1beta1.StarterFailed
		reportFailed(project, status, model.StarterFailure(why, project.Name, job.Namespace+"/"+job.Name))
		logf.FromContext(ctx).Info("The project's starter failed", "job", job.Namespace+"/"+job.Name, "why", why)
	} else {
		last.Result = factoryv1beta1.StarterSucceeded
		if last.StartedAt == nil {
			last.StartedAt = new(metav1.NewTime(r.now()))
		}
		if err := r.reportStarterEnd(ctx, project, status); err != nil {
			return err
		}
	}
	return r.recordStarter(ctx, project, status)
}

// reportStarterEnd says how the last Job ended. A failure keeps the words it got when it
// was seen: the Job and its pods are gone later.
func (r *ProjectReconciler) reportStarterEnd(ctx context.Context, project *factoryv1beta1.Project,
	status *factoryv1beta1.ProjectStatus) error {
	if status.Starter.Result == factoryv1beta1.StarterFailed {
		c := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionStarted)
		if c == nil || c.Reason != reasonStartFailed && c.Reason != reasonStarterUpdateFailed {
			reportFailed(project, status, model.StarterFailure("", project.Name, r.Starter.Namespace+"/"+status.Starter.Job))
		}
		return nil
	}
	hosted, err := r.hasGitProvider(ctx, project.Namespace)
	if err != nil {
		return err
	}
	if !hosted {
		reportStarted(project, status, metav1.ConditionTrue, reasonStarterNeedsGitHost,
			"the project has its catalog. It still needs a Git host: connect one in Settings, Git hosts")
		return nil
	}
	reportStarted(project, status, metav1.ConditionTrue, reasonStarted, "the project is set up")
	return nil
}

// hasGitProvider asks the API server when the cache has none: the Job made it a moment ago.
func (r *ProjectReconciler) hasGitProvider(ctx context.Context, namespace string) (bool, error) {
	for _, reader := range []client.Reader{r.Client, r.APIReader} {
		var list factoryv1beta1.GitProviderList
		if err := reader.List(ctx, &list, client.InNamespace(namespace), client.Limit(1)); err != nil {
			return false, err
		}
		if len(list.Items) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// starterFailure is the word that the Job's last pod left for why it failed.
func (r *ProjectReconciler) starterFailure(ctx context.Context, job *batchv1.Job) (string, error) {
	for _, c := range job.Status.Conditions {
		if c.Type == batchv1.JobFailed && c.Reason == batchv1.JobReasonDeadlineExceeded {
			return model.StarterTimeout, nil
		}
	}
	var pods corev1.PodList
	if err := r.APIReader.List(ctx, &pods, client.InNamespace(job.Namespace),
		client.MatchingLabels{batchv1.JobNameLabel: job.Name}); err != nil {
		return "", err
	}
	why, at := "", metav1.Time{}
	for _, pod := range pods.Items {
		for _, cs := range pod.Status.ContainerStatuses {
			if t := cs.State.Terminated; t != nil && t.ExitCode != 0 && !t.FinishedAt.Before(&at) {
				why, at = t.Message, t.FinishedAt
			}
		}
	}
	return why, nil
}

// starterCronJob is the install's CronJob, nil when it has none.
func (r *ProjectReconciler) starterCronJob(ctx context.Context) (*batchv1.CronJob, error) {
	if r.Starter.Name == "" {
		return nil, nil //nolint:nilnil // no starter is an answer, not an error
	}
	var cron batchv1.CronJob
	if err := r.APIReader.Get(ctx, r.Starter, &cron); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil //nolint:nilnil // the same
		}
		return nil, fmt.Errorf("read the starter's CronJob: %w", err)
	}
	if cron.Spec.JobTemplate.Spec.Template.Spec.ServiceAccountName == "" {
		return nil, fmt.Errorf("%w: %s", errStarterTemplate, r.Starter)
	}
	return &cron, nil
}

// madeInUI is whether the namespace was made for a project with the settings grant. Only
// whoever may change namespaces can give that label to one that was there.
func (r *ProjectReconciler) madeInUI(ctx context.Context, namespace string) (bool, error) {
	ns := &metav1.PartialObjectMetadata{}
	ns.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Namespace"))
	if err := r.Get(ctx, client.ObjectKey{Name: namespace}, ns); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return ns.Labels[factoryv1beta1.LabelMadeIn] == factoryv1beta1.MadeInUI, nil
}

// bindStarter gives the Job's ServiceAccount its ClusterRole in the project's namespace,
// for as long as the Job runs.
func (r *ProjectReconciler) bindStarter(ctx context.Context, project *factoryv1beta1.Project, cron *batchv1.CronJob) error {
	binding := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: r.StarterRole, Namespace: project.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, binding, func() error {
		binding.Labels = projectLabels(project.Namespace)
		binding.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: r.StarterRole}
		binding.Subjects = []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: cron.Namespace,
			Name: cron.Spec.JobTemplate.Spec.Template.Spec.ServiceAccountName}}
		return controllerutil.SetControllerReference(project, binding, r.Scheme)
	})
	if err != nil {
		return fmt.Errorf("let the starter's Job into the project: %w", err)
	}
	return nil
}

// unbindStarter takes that away. The operator may not delete RoleBindings, and an empty
// one gives nothing.
func (r *ProjectReconciler) unbindStarter(ctx context.Context, namespace string) error {
	if r.StarterRole == "" {
		return nil
	}
	var binding rbacv1.RoleBinding
	if err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: r.StarterRole}, &binding); err != nil {
		return client.IgnoreNotFound(err)
	}
	if len(binding.Subjects) == 0 {
		return nil
	}
	binding.Subjects = nil
	return r.Update(ctx, &binding)
}

// recordStarter writes the status under the optimistic lock: a record made from an old
// Project would bring back a run that is over.
func (r *ProjectReconciler) recordStarter(ctx context.Context, project *factoryv1beta1.Project,
	status *factoryv1beta1.ProjectStatus) error {
	if equality.Semantic.DeepEqual(&project.Status, status) {
		return nil
	}
	orig := project.DeepCopy()
	project.Status = *status.DeepCopy()
	err := r.Status().Patch(ctx, project, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{}))
	if apierrors.IsConflict(err) {
		return fmt.Errorf("%w: %w", errStaleProject, err)
	}
	if err == nil {
		*status = *project.Status.DeepCopy()
	}
	return err
}

// reportStarting says that a Job is under way.
func reportStarting(project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus) {
	if status.Starter.StartedAt == nil {
		reportStarted(project, status, metav1.ConditionFalse, reasonStarting,
			"the install is setting the project up; this usually takes a minute")
		return
	}
	reportStarted(project, status, metav1.ConditionTrue, reasonStarted,
		"the project is set up; its catalog and agents are being updated")
}

// reportFailed says why there is no starter, or that the one there is wasn't updated.
func reportFailed(project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus, words string) {
	if status.Starter.StartedAt == nil {
		reportStarted(project, status, metav1.ConditionFalse, reasonStartFailed, "the project couldn't be set up: "+words)
		return
	}
	reportStarted(project, status, metav1.ConditionTrue, reasonStarterUpdateFailed,
		"the project works, but its catalog and agents couldn't be updated: "+words)
}

func reportStarted(project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus, state metav1.ConditionStatus,
	reason, message string) {
	setCondition(&status.Conditions, project.Generation, factoryv1beta1.ConditionStarted, state, reason, message)
}

func (r *ProjectReconciler) starterRecheck() time.Duration {
	if r.StarterRecheck > 0 {
		return r.StarterRecheck
	}
	return DefaultStarterRecheck
}

func (r *ProjectReconciler) starterPoll() time.Duration {
	return min(defaultStarterPoll, r.starterRecheck())
}
