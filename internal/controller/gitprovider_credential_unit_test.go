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
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

// credentialLook is a GitProvider whose Secret names its user, as the seed's
// does, on the fake host, and the reconciler that looks at it.
type credentialLook struct {
	t    *testing.T
	c    client.Client
	git  *portsfake.Git
	r    *GitProviderReconciler
	req  ctrl.Request
	logs strings.Builder
}

func newCredentialLook(t *testing.T) *credentialLook {
	t.Helper()
	const ns = "apps"
	l := &credentialLook{t: t, git: portsfake.New(),
		req: ctrl.Request{NamespacedName: client.ObjectKey{Namespace: ns, Name: "git"}}}
	scheme := problemScheme(t)
	l.c = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.GitProvider{}).
		WithObjects(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "git"), Spec: factoryv1beta1.GitProviderSpec{
			URL: "https://git.example", Owner: ns,
			CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "git-credentials"}}}).Build()
	l.r = &GitProviderReconciler{Client: l.c, Scheme: scheme, APIReader: l.c, Git: fakeGitClient{l.git}}
	return l
}

// token puts a new token in the Secret, making the Secret when it is missing.
func (l *credentialLook) token() string {
	l.t.Helper()
	token := rand.Text()
	l.secret(map[string][]byte{"username": []byte("thopus-admin"), "token": []byte(token)})
	return token
}

func (l *credentialLook) secret(data map[string][]byte) {
	l.t.Helper()
	secret := corev1.Secret{ObjectMeta: objectMeta(l.req.Namespace, "git-credentials")}
	err := l.c.Get(l.t.Context(), client.ObjectKeyFromObject(&secret), &secret)
	secret.Data = data
	if err != nil {
		err = l.c.Create(l.t.Context(), &secret)
	} else {
		err = l.c.Update(l.t.Context(), &secret)
	}
	if err != nil {
		l.t.Fatal(err)
	}
}

// look reconciles once and returns CredentialsValid, nil when there is none.
func (l *credentialLook) look() *metav1.Condition {
	l.t.Helper()
	ctx := logf.IntoContext(context.Background(), funcr.New(func(prefix, args string) {
		_, _ = fmt.Fprintln(&l.logs, prefix, args)
	}, funcr.Options{}))
	res, err := l.r.Reconcile(ctx, l.req)
	if err != nil {
		l.t.Fatal(err)
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > time.Minute {
		l.t.Errorf("the next look is after %s, want within a minute (#981)", res.RequeueAfter)
	}
	return apimeta.FindStatusCondition(l.provider().Status.Conditions,
		factoryv1beta1.ConditionGitProviderCredentialsValid)
}

func (l *credentialLook) provider() *factoryv1beta1.GitProvider {
	l.t.Helper()
	var gp factoryv1beta1.GitProvider
	if err := l.c.Get(l.t.Context(), l.req.NamespacedName, &gp); err != nil {
		l.t.Fatal(err)
	}
	return &gp
}

func (l *credentialLook) want(status metav1.ConditionStatus, reason string) {
	l.t.Helper()
	cond := l.look()
	if cond == nil || cond.Status != status || cond.Reason != reason {
		l.t.Fatalf("CredentialsValid = %+v, want %s with reason %s (#981)", cond, status, reason)
	}
}

// #981: a good token replaced in the same Secret by one the host refuses is
// said at the next look, and so is a good one after it. The login that worked
// last stays.
func TestARefusedTokenShowsAndGoesAgain981(t *testing.T) {
	t.Parallel()
	l := newCredentialLook(t)
	l.token()
	l.want(metav1.ConditionTrue, model.GitCredentialValid)

	refused := l.token()
	l.git.RefuseCredential(refused)
	l.want(metav1.ConditionFalse, model.GitCredentialRefused)
	if login := l.provider().Status.OperatorLogin; login != "thopus-admin" {
		t.Errorf("operatorLogin = %q, want the last one kept", login)
	}

	l.token()
	l.want(metav1.ConditionTrue, model.GitCredentialValid)
	if strings.Contains(l.logs.String(), refused) {
		t.Error("the log holds the token")
	}
}

// #981: a missing Secret and one without a token are told apart.
func TestAMissingTokenShows981(t *testing.T) {
	t.Parallel()
	l := newCredentialLook(t)
	l.want(metav1.ConditionFalse, model.GitCredentialSecretMissing)
	l.secret(map[string][]byte{"username": []byte("thopus-admin")})
	l.want(metav1.ConditionFalse, model.GitCredentialSecretIncomplete)
	l.secret(map[string][]byte{"token": []byte(rand.Text() + "\n")})
	l.want(metav1.ConditionFalse, model.GitCredentialSecretIncomplete)
	if message := l.look().Message; !strings.Contains(message, "line break") {
		t.Errorf("CredentialsValid says %q of a token with a line break", message)
	}
	l.token()
	l.want(metav1.ConditionTrue, model.GitCredentialValid)
}

// #981: a host that doesn't answer changes no verdict, a good one or a bad
// one, and makes none; its words reach the log without the token.
func TestAHostThatIsDownChangesNoVerdict981(t *testing.T) {
	t.Parallel()
	l := newCredentialLook(t)
	down := func(token string) { l.git.FailCredentialCheck(token, errors.New("503\n for "+token)) }
	first := l.token()
	down(first)
	if cond := l.look(); cond != nil {
		t.Fatalf("CredentialsValid = %+v before the host answered, want none", cond)
	}
	l.token()
	l.want(metav1.ConditionTrue, model.GitCredentialValid)
	second := l.token()
	down(second)
	l.want(metav1.ConditionTrue, model.GitCredentialValid)
	refused := l.token()
	l.git.RefuseCredential(refused)
	l.want(metav1.ConditionFalse, model.GitCredentialRefused)
	third := l.token()
	down(third)
	l.want(metav1.ConditionFalse, model.GitCredentialRefused)
	for _, token := range []string{first, second, refused, third} {
		if strings.Contains(l.logs.String(), token) {
			t.Error("the log holds a token")
		}
	}
	if !strings.Contains(l.logs.String(), "503 for [redacted]") {
		t.Errorf("the log lacks the host's error:\n%s", l.logs.String())
	}
}

// #981: the Secret is read each minute, and the host asked only when it
// changed or the interval passed.
func TestTheHostIsAskedOnceAnInterval981(t *testing.T) {
	t.Parallel()
	l := newCredentialLook(t)
	token := l.token()
	for range 3 {
		l.want(metav1.ConditionTrue, model.GitCredentialValid)
	}
	if n := l.git.CredentialChecks(token); n != 1 {
		t.Errorf("the host was asked %d times in three looks at one token, want 1", n)
	}
	// A token revoked on the host, its Secret as it was: the next interval.
	l.git.RefuseCredential(token)
	l.r.EnsureInterval = time.Nanosecond
	l.want(metav1.ConditionFalse, model.GitCredentialRefused)
}

// #981: what an adapter refuses besides the token keeps its own reason.
func TestAnAdaptersOwnRefusalKeepsItsReason981(t *testing.T) {
	t.Parallel()
	l := newCredentialLook(t)
	l.git.FailCredentialCheck(l.token(), &ports.CredentialRefusedError{Reason: "AppRefused", Message: "Fix the App.", Status: 401})
	l.want(metav1.ConditionFalse, "AppRefused")
}
