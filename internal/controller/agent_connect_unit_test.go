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
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	k8sfake "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// The account of a person's own AI when the operator stops half way (#962): every
// write to the API server and every call to the Git host is, in turn, the last
// one before the operator dies, once undone and once done. The operator that
// starts after it must bring the account to the same end.

var errOperatorDied = errors.New("the operator died")

// dying counts the calls of an operator, and ends it at call at.
type dying struct {
	at, calls int
	// done says that the last call reached its end.
	done, dead bool
}

func (d *dying) call(do func() error) error {
	if d.dead {
		return errOperatorDied
	}
	d.calls++
	if d.calls != d.at {
		return do()
	}
	d.dead = true
	if d.done {
		_ = do()
	}
	return errOperatorDied
}

// connectWorld is a project with a Git host, and an operator that can die.
type connectWorld struct {
	*testing.T
	ctx    context.Context
	client client.WithWatch // the person's
	git    *fake.Git
	life   *dying
	now    time.Time
	op     *AgentConnectReconciler
	codes  []string
	// said is everything the operator logged.
	said   strings.Builder
	events *events.FakeRecorder
}

// dyingHost is the fake Git host as an operator that can die reaches it.
type dyingHost struct {
	*fake.Git
	life *dying
}

func (h dyingHost) Provider(cfg ports.Config) (ports.Provider, error) {
	return dyingHost{h.For(cfg), h.life}, nil
}

func (h dyingHost) OpenOutsideAccount(ctx context.Context, uid, name, code string) error {
	return h.life.call(func() error { return h.Git.OpenOutsideAccount(ctx, uid, name, code) })
}

func (h dyingHost) OutsideAccount(ctx context.Context, uid string) (out ports.OutsideAccount, err error) {
	err = h.life.call(func() (err error) { out, err = h.Git.OutsideAccount(ctx, uid); return err })
	return out, err
}

func (h dyingHost) SealOutsideAccount(ctx context.Context, uid string) (connected bool, err error) {
	err = h.life.call(func() (err error) { connected, err = h.Git.SealOutsideAccount(ctx, uid); return err })
	return connected, err
}

func (h dyingHost) CloseOutsideAccount(ctx context.Context, uid string) error {
	return h.life.call(func() error { return h.Git.CloseOutsideAccount(ctx, uid) })
}

const (
	connectNS      = "webshop"
	connectAccount = "webshop-my-ai"
)

func newConnectWorld(t *testing.T, life *dying) *connectWorld {
	t.Helper()
	git, err := fake.NewGit(filepath.Join("..", "..", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	w := &connectWorld{T: t, git: git, life: life, now: time.Now().Truncate(time.Second),
		events: events.NewFakeRecorder(100)}
	w.ctx = logf.IntoContext(context.Background(), zap.New(zap.WriteTo(&w.said)))
	w.client = k8sfake.NewClientBuilder().WithScheme(problemScheme(t)).WithStatusSubresource(&factoryv1beta1.Agent{}).
		WithObjects(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(connectNS, "forge"),
			Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderDefault, URL: "http://forge", Owner: connectNS,
				CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "forge-credentials"}}},
			&corev1.Secret{ObjectMeta: objectMeta(connectNS, "forge-credentials"),
				Data: map[string][]byte{"username": []byte("c4admin"), "token": []byte(rand.Text())}}).Build()
	w.restart()
	return w
}

// restart starts an operator, whose calls go through w.life.
func (w *connectWorld) restart() {
	w.life.dead = false
	c := interceptor.NewClient(w.client, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, o ...client.PatchOption) error {
			return w.life.call(func() error { return c.Patch(ctx, obj, p, o...) })
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, o ...client.DeleteOption) error {
			return w.life.call(func() error { return c.Delete(ctx, obj, o...) })
		},
		SubResourcePatch: func(ctx context.Context, c client.Client, sub string, obj client.Object, p client.Patch,
			o ...client.SubResourcePatchOption) error {
			return w.life.call(func() error { return c.SubResource(sub).Patch(ctx, obj, p, o...) })
		},
	})
	w.op = &AgentConnectReconciler{Client: c, APIReader: c, Git: dyingHost{w.git, w.life}, Recorder: w.events,
		Now: func() time.Time { return w.now }}
}

// settle has the operator look until nothing is left to do, starting it again
// when it died, and checks what must hold after every look.
func (w *connectWorld) settle() {
	w.Helper()
	for range 6 {
		_, err := w.op.Reconcile(w.ctx, requestFor(connectNS, "my-ai"))
		died := w.life.dead
		if err != nil && !died {
			w.Fatalf("Reconcile() = %v", err)
		}
		if err != nil {
			w.said.WriteString(err.Error())
		}
		w.nothingSaysTheCode()
		if died {
			w.restart()
		}
	}
}

func (w *connectWorld) nothingSaysTheCode() {
	w.Helper()
	text := w.said.String()
	if agent := w.agent(); agent != nil {
		text += fmt.Sprintf("%+v", agent)
	}
	for len(w.events.Events) > 0 {
		text += <-w.events.Events
	}
	w.said.Reset()
	w.said.WriteString(text)
	for _, code := range w.codes {
		if strings.Contains(text, code) {
			w.Fatal("the operator said the code")
		}
	}
}

// newCode stores a code in Secret name, made age ago.
func (w *connectWorld) newCode(name string, age time.Duration) string {
	w.Helper()
	code := rand.Text() + rand.Text()
	w.codes = append(w.codes, code)
	w.must(w.client.Create(w.ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: connectNS, Name: name,
		UID: types.UID(rand.Text()), CreationTimestamp: metav1.NewTime(w.now.Add(-age))}, Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{codeSecretKey: []byte(code)}}))
	return code
}

func (w *connectWorld) must(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w *connectWorld) register() {
	w.Helper()
	w.must(w.client.Create(w.ctx, &factoryv1beta1.Agent{
		ObjectMeta: metav1.ObjectMeta{Namespace: connectNS, Name: "my-ai", UID: types.UID("uid-" + rand.Text())},
		Spec: factoryv1beta1.AgentSpec{Harness: factoryv1beta1.HarnessExternal, External: &factoryv1beta1.AgentExternal{
			Account: connectAccount, DelegateOf: "ada", CodeSecretRef: &factoryv1beta1.LocalRef{Name: firstCode}}}}))
}

func (w *connectWorld) agent() *factoryv1beta1.Agent {
	w.Helper()
	agent := &factoryv1beta1.Agent{}
	err := w.client.Get(w.ctx, key(connectNS, "my-ai"), agent)
	if apierrors.IsNotFound(err) {
		return nil
	}
	w.must(err)
	return agent
}

func (w *connectWorld) change(mutate func(*factoryv1beta1.AgentExternal)) {
	w.Helper()
	agent := w.agent()
	orig := agent.DeepCopy()
	mutate(agent.Spec.External)
	w.must(w.client.Patch(w.ctx, agent, client.MergeFrom(orig)))
}

func (w *connectWorld) connect(code string) ports.Credentials {
	w.Helper()
	creds, err := w.git.ConnectWithCode(w.ctx, connectAccount, code)
	w.must(err)
	return creds
}

// works reports whether the token still lets the AI in.
func (w *connectWorld) works(creds ports.Credentials) bool {
	_, err := w.git.For(ports.Config{Credentials: creds}).WritableRepositories(w.ctx)
	return err == nil
}

// is fails unless the Agent says reason, the host has state and no Secret of
// a code is left.
func (w *connectWorld) is(reason string, state ports.OutsideAccountState) {
	w.Helper()
	agent := w.agent()
	c := condition(agent.Status.Conditions, factoryv1beta1.ConditionConnected)
	if c == nil || c.Reason != reason {
		w.Fatalf("Connected = %+v, want reason %s", c, reason)
	}
	w.hostHas(string(agent.UID), state)
}

func (w *connectWorld) hostHas(uid string, state ports.OutsideAccountState) {
	w.Helper()
	found, err := w.git.OutsideAccount(w.ctx, uid)
	if _, refused := errors.AsType[*ports.OutsideAccountRefused](err); err != nil && !refused {
		w.Fatal(err)
	}
	if found.State != state {
		w.Fatalf("the host has the account as %q, want %q", found.State, state)
	}
	var secrets corev1.SecretList
	w.must(w.client.List(w.ctx, &secrets))
	for _, s := range secrets.Items {
		if strings.HasPrefix(s.Name, factoryv1beta1.UISecretPrefix) {
			w.Fatalf("Secret %s of a code is left", s.Name)
		}
	}
}

func (w *connectWorld) name() {
	w.Helper()
	w.change(func(e *factoryv1beta1.AgentExternal) { e.CodeSecretRef.Name = secondCode })
}

const firstCode, secondCode = "ui-firstcode", "ui-secondcode"

// connectStories are what a person does, each checked with an operator that
// dies at every one of its calls.
var connectStories = map[string]func(w *connectWorld){
	"connects": func(w *connectWorld) {
		code := w.newCode(firstCode, time.Minute)
		w.register()
		w.settle()
		w.is(factoryv1beta1.ReasonWaitingForCode, ports.OutsideAccountWaiting)
		creds := w.connect(code)
		w.settle()
		w.is(factoryv1beta1.ReasonAgentConnected, ports.OutsideAccountConnected)
		if ext := w.agent().Status.External; !ext.AccountMade || ext.ConnectedAt == nil || ext.CodeExpiresAt != nil {
			w.Errorf("status.external = %+v", ext)
		}
		if !w.works(creds) {
			w.Error("the token doesn't work")
		}
	},
	"never uses the code": func(w *connectWorld) {
		code := w.newCode(firstCode, time.Minute)
		w.register()
		w.settle()
		w.now = w.now.Add(codeLife)
		w.settle()
		w.is(factoryv1beta1.ReasonCodeExpired, ports.OutsideAccountClosed)
		if _, err := w.git.ConnectWithCode(w.ctx, connectAccount, code); !errors.Is(err, ports.ErrCodeRefused) {
			w.Error("the code still works")
		}
	},
	"comes with a code that is over": func(w *connectWorld) {
		w.newCode(firstCode, codeLife)
		w.register()
		w.settle()
		w.is(factoryv1beta1.ReasonCodeExpired, ports.OutsideAccountNone)
	},
	"presses New code": func(w *connectWorld) {
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.settle()
		code = w.newCode(secondCode, 0)
		w.name()
		w.settle()
		w.is(factoryv1beta1.ReasonWaitingForCode, ports.OutsideAccountWaiting)
		if w.works(creds) {
			w.Error("the token before still works")
		}
		creds = w.connect(code)
		w.settle()
		w.is(factoryv1beta1.ReasonAgentConnected, ports.OutsideAccountConnected)
		if !w.works(creds) {
			w.Error("the new token doesn't work")
		}
	},
	"replaces a code that nobody used": func(w *connectWorld) {
		first := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		second := w.newCode(secondCode, 0)
		w.name()
		w.settle()
		if _, err := w.git.ConnectWithCode(w.ctx, connectAccount, first); !errors.Is(err, ports.ErrCodeRefused) {
			w.Error("the first code still works")
		}
		w.connect(second)
		w.settle()
		w.is(factoryv1beta1.ReasonAgentConnected, ports.OutsideAccountConnected)
	},
	"stops, and starts with a new code": func(w *connectWorld) {
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.settle()
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Stopped = true })
		w.settle()
		w.is(factoryv1beta1.ReasonAgentStopped, ports.OutsideAccountClosed)
		if w.works(creds) {
			w.Error("the token works after a Stop")
		}
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Stopped = false })
		w.settle()
		w.is(factoryv1beta1.ReasonCodeExpired, ports.OutsideAccountClosed)
		w.newCode(secondCode, 0)
		w.name()
		w.settle()
		w.is(factoryv1beta1.ReasonWaitingForCode, ports.OutsideAccountWaiting)
	},
	"stops before the code is taken up": func(w *connectWorld) {
		w.newCode(firstCode, 0)
		w.register()
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Stopped = true })
		w.settle()
		w.is(factoryv1beta1.ReasonAgentStopped, ports.OutsideAccountNone)
	},
	"names somebody's account": func(w *connectWorld) {
		w.git.AddAccount(connectAccount)
		w.newCode(firstCode, 0)
		w.register()
		w.settle()
		w.is(factoryv1beta1.ReasonAccountRefused, ports.OutsideAccountNone)
		if w.agent().Status.External.AccountMade || notConnectable(w.agent()) == "" {
			w.Error("the account counts as the Agent's")
		}
	},
	"uses the account otherwise": func(w *connectWorld) {
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.git.MisuseOutsideAccount(connectAccount, "was signed in to in a browser")
		w.settle()
		w.is(factoryv1beta1.ReasonAccountRefused, ports.OutsideAccountClosed)
		if w.works(creds) {
			w.Error("the token still works")
		}
	},
	"deletes the Agent": func(w *connectWorld) {
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.settle()
		w.newCode(secondCode, 0)
		w.name()
		uid := string(w.agent().UID)
		w.must(w.client.Delete(w.ctx, w.agent()))
		w.settle()
		if w.agent() != nil {
			w.Fatal("the Agent is still there")
		}
		w.hostHas(uid, ports.OutsideAccountClosed)
		if w.works(creds) {
			w.Error("the token still works")
		}
	},
	"works as an account of their own": func(w *connectWorld) {
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.settle()
		w.change(func(e *factoryv1beta1.AgentExternal) { e.CodeSecretRef, e.Account = nil, "ada-ai" })
		w.settle()
		w.is(factoryv1beta1.ReasonWaitingForSign, ports.OutsideAccountClosed)
		if w.works(creds) || len(w.agent().Finalizers) > 0 {
			w.Error("the account before isn't closed, or still holds the Agent")
		}
	},
	"names another account without a code": func(w *connectWorld) {
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.settle()
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Account = "ada-ai" })
		w.settle()
		w.is(factoryv1beta1.ReasonCodeExpired, ports.OutsideAccountClosed)
		if w.works(creds) {
			w.Error("the token still works")
		}
	},
}

func TestConnectWhereverTheOperatorDies962(t *testing.T) {
	t.Parallel()
	for name, story := range connectStories {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			whole := &dying{}
			story(newConnectWorld(t, whole))
			if whole.calls == 0 {
				t.Fatal("the operator made no call")
			}
			for at := 1; at <= whole.calls; at++ {
				for _, done := range []bool{false, true} {
					t.Run(fmt.Sprintf("at call %d, done %v", at, done), func(t *testing.T) {
						t.Parallel()
						story(newConnectWorld(t, &dying{at: at, done: done}))
					})
				}
			}
		})
	}
}

// #962: a Git host restored from a backup can have a code or a token that was
// ended. Each look holds it to what is due.
func TestConnectHoldsARestoredHost962(t *testing.T) {
	t.Parallel()
	t.Run("the code used", func(t *testing.T) {
		t.Parallel()
		w := newConnectWorld(t, &dying{})
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		restore := w.git.BackUpOutsideAccount(connectAccount)
		w.connect(code)
		w.settle()
		restore()
		w.settle()
		w.is(factoryv1beta1.ReasonAccountRefused, ports.OutsideAccountClosed)
	})
	t.Run("the token of a stopped Agent, and of one whose code ran out", func(t *testing.T) {
		t.Parallel()
		w := newConnectWorld(t, &dying{})
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		creds := w.connect(code)
		w.settle()
		restore := w.git.BackUpOutsideAccount(connectAccount)
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Stopped = true })
		w.settle()
		restore()
		w.settle()
		w.is(factoryv1beta1.ReasonAgentStopped, ports.OutsideAccountClosed)
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Stopped = false })
		w.settle()
		restore()
		w.settle()
		w.is(factoryv1beta1.ReasonCodeExpired, ports.OutsideAccountClosed)
		if w.works(creds) {
			t.Error("the restored token works")
		}
	})
}

// failingHost fails every call with a text that repeats what it was sent.
type failingHost struct{ dyingHost }

func (h failingHost) Provider(cfg ports.Config) (ports.Provider, error) {
	return failingHost{dyingHost{h.For(cfg), h.life}}, nil
}

func (h failingHost) OpenOutsideAccount(_ context.Context, _, _, code string) error {
	return errors.New("no account with password " + code)
}

// #962: a host that fails for the whole hour gets no code after it, its Secret
// goes on time, and an error that repeats the code is said without it.
func TestConnectHostFailsForTheHour962(t *testing.T) {
	t.Parallel()
	w := newConnectWorld(t, &dying{})
	w.op.Git = failingHost{dyingHost{w.git, w.life}}
	w.newCode(firstCode, 0)
	w.register()
	w.settle()
	c := condition(w.agent().Status.Conditions, factoryv1beta1.ConditionConnected)
	if c == nil || c.Reason != factoryv1beta1.ReasonHostNotReached || !strings.Contains(c.Message, "[redacted]") {
		t.Fatalf("Connected = %+v", c)
	}
	w.now = w.now.Add(codeLife)
	w.settle()
	w.is(factoryv1beta1.ReasonCodeExpired, ports.OutsideAccountNone)
}

// #962: spec can name a Secret that holds something else. The operator
// neither takes nor deletes it.
func TestConnectTakesNoOtherSecret962(t *testing.T) {
	t.Parallel()
	for name, secret := range map[string]corev1.Secret{
		"another key":  {Type: corev1.SecretTypeOpaque, Data: map[string][]byte{"token": []byte(rand.Text() + rand.Text())}},
		"one key more": {Type: corev1.SecretTypeOpaque, Data: map[string][]byte{"code": []byte(rand.Text() + rand.Text()), "a": nil}},
		"another type": {Type: corev1.SecretTypeBasicAuth, Data: map[string][]byte{"code": []byte(rand.Text() + rand.Text())}},
		"a short code": {Type: corev1.SecretTypeOpaque, Data: map[string][]byte{"code": []byte(rand.Text())}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newConnectWorld(t, &dying{})
			secret.ObjectMeta = objectMeta(connectNS, firstCode)
			w.must(w.client.Create(w.ctx, &secret))
			w.register()
			w.settle()
			c := condition(w.agent().Status.Conditions, factoryv1beta1.ConditionConnected)
			if c == nil || c.Reason != factoryv1beta1.ReasonCodeRefused {
				t.Errorf("Connected = %+v", c)
			}
			w.must(w.client.Delete(w.ctx, w.agent()))
			w.settle()
			if w.agent() != nil {
				t.Error("the Agent is still there")
			}
			w.must(w.client.Get(w.ctx, key(connectNS, firstCode), &corev1.Secret{}))
		})
	}
}

// #962: the operator's name, a bot's and one that another Agent names open
// nothing, and an Agent that names a connected one's account takes nothing from it.
func TestConnectClaimedNames962(t *testing.T) {
	t.Parallel()
	other := func(w *connectWorld) {
		w.must(w.client.Create(w.ctx, &factoryv1beta1.Agent{ObjectMeta: objectMeta(connectNS, "other"),
			Spec: factoryv1beta1.AgentSpec{Harness: factoryv1beta1.HarnessExternal,
				External: &factoryv1beta1.AgentExternal{Account: strings.ToUpper(connectAccount)}}}))
	}
	t.Run("another Agent's", func(t *testing.T) {
		t.Parallel()
		w := newConnectWorld(t, &dying{})
		other(w)
		w.newCode(firstCode, 0)
		w.register()
		w.settle()
		w.is(factoryv1beta1.ReasonAccountRefused, ports.OutsideAccountNone)
	})
	t.Run("the operator's", func(t *testing.T) {
		t.Parallel()
		w := newConnectWorld(t, &dying{})
		w.newCode(firstCode, 0)
		w.register()
		w.change(func(e *factoryv1beta1.AgentExternal) { e.Account = "C4admin" })
		w.settle()
		w.is(factoryv1beta1.ReasonAccountRefused, ports.OutsideAccountNone)
	})
	t.Run("its own, that another names since", func(t *testing.T) {
		t.Parallel()
		w := newConnectWorld(t, &dying{})
		code := w.newCode(firstCode, 0)
		w.register()
		w.settle()
		w.connect(code)
		w.settle()
		other(w)
		w.settle()
		w.is(factoryv1beta1.ReasonAgentConnected, ports.OutsideAccountConnected)
		w.newCode(secondCode, 0)
		w.name()
		w.settle()
		w.is(factoryv1beta1.ReasonWaitingForCode, ports.OutsideAccountWaiting)
	})
}
