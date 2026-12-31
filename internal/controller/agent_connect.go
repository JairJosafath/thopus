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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The account of a person's own AI (#962; docs/plans/done/plan-with-your-own-ai.md,
// step 7). A person makes a Secret with a one-time code and names it in
// spec.external.codeSecretRef. On a Git host whose accounts the operator
// administers (ports.OutsideAccounts), the operator makes the account with that
// code, ends the code once it is used or its hour is over, and closes the
// account when the Agent is stopped or deleted.
//
// The operator needs the code for one call. So its Secret goes right after that
// call, and at the latest when its hour is over, whatever the host does. The
// code is in no status, event, log line or error: every text of the host goes
// through said, which takes it out.

// outsideAccountFinalizer holds an Agent that asked for an account until the
// account is closed.
const outsideAccountFinalizer = "factory.thopus.io/outside-account"

// codeSecretKey is the one key of a one-time code's Secret.
const codeSecretKey = "code"

const codeLife = model.CodeLifeMinutes * time.Minute

const (
	// connectWaitLook is how often an account whose code isn't used yet is
	// looked at: a person waits for it, and the code works until it is seen.
	connectWaitLook = 10 * time.Second
	// connectHoldLook is how often the host is held to what is due there.
	connectHoldLook = 10 * time.Minute
	// connectRetry is how soon a host that failed is asked again.
	connectRetry = 30 * time.Second
	// defaultAccountCloseTimeout is how long a deleted Agent tries to close
	// its account, as a deleted Unit tries to take an account's access away.
	defaultAccountCloseTimeout = 10 * time.Minute
)

// eventOutsideAccountLeft is the reason of the Event of an account that is
// still open on the host when its Agent goes.
const eventOutsideAccountLeft = "OutsideAccountLeft"

// AgentConnectReconciler makes and ends the accounts of external Agents, and
// says in their status whether they are connected.
type AgentConnectReconciler struct {
	client.Client
	// APIReader reads the codes' Secrets and the credentials, which the
	// operator doesn't cache.
	APIReader client.Reader
	Git       GitClient
	Recorder  events.EventRecorder
	// Recheck replaces every interval between two looks, when set.
	Recheck time.Duration
	// CloseTimeout is how long a deleted Agent tries to close its account;
	// 0 means 10 minutes.
	CloseTimeout time.Duration
	// Now is the clock of the codes' hour; nil means the real one.
	Now func() time.Time

	// newest tells a cache that is behind the reconciler's own last write (#969).
	newest newestSeen
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=agents,verbs=get;list;watch;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=agents/status,verbs=get;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=gitproviders,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;delete
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get

// Reconcile looks at one external Agent's account and does the one step that
// model.ConnectNext says. A step that breaks off is taken up by the next look.
func (r *AgentConnectReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var agent factoryv1beta1.Agent
	if err := getNewest(ctx, &r.newest, r.Client, r.APIReader, req.NamespacedName, &agent); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	defer r.newest.saw(&agent)
	if agent.Spec.External == nil {
		return ctrl.Result{}, nil
	}
	held := controllerutil.ContainsFinalizer(&agent, outsideAccountFinalizer)
	hostCtx, cancel := context.WithTimeout(ctx, eventsHostTimeout)
	defer cancel()
	var result ctrl.Result
	var err error
	switch {
	case !agent.DeletionTimestamp.IsZero():
		if held {
			result, err = r.release(ctx, hostCtx, &agent)
		}
	case agent.Spec.External.CodeSecretRef == nil && !held:
		err = r.write(ctx, &agent, ownAccount(&agent, ""), false)
	default:
		if !held {
			// Before the account is there, so that no Agent goes without closing it.
			if err = r.hold(ctx, &agent, true); err != nil {
				break
			}
		}
		result, err = r.look(ctx, hostCtx, &agent)
	}
	if apierrors.IsConflict(err) {
		// Somebody wrote the Agent meanwhile: read it again.
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	return result, client.IgnoreNotFound(err)
}

// connectLook is one look at an Agent's account.
type connectLook struct {
	r *AgentConnectReconciler
	// host is the context of the calls to the Git host.
	host   context.Context
	agent  *factoryv1beta1.Agent
	status *factoryv1beta1.AgentStatus
	// asked is the name of the code's Secret in spec, "" for none.
	asked string
	code  agentCode
	// secret is the code's value, for said alone: it outlives code.
	secret string
	hosts  []accountHost
	// on is the host of the account, and found the account there.
	on    accountHost
	found ports.OutsideAccount
}

// agentCode is what a code's Secret holds.
type agentCode struct {
	// there says that there is such a Secret, and secret that it is a code's.
	there  bool
	secret *corev1.Secret
}

func (c agentCode) value() string {
	if c.secret == nil {
		return ""
	}
	return string(c.secret.Data[codeSecretKey])
}

func (c agentCode) until() time.Time { return c.secret.CreationTimestamp.Add(codeLife) }

// accountHost is a GitProvider's host that makes accounts for a code.
type accountHost struct {
	gitAccess
	accounts ports.OutsideAccounts
}

func (l *connectLook) external() *factoryv1beta1.AgentExternalStatus { return l.status.External }

func (r *AgentConnectReconciler) look(ctx, hostCtx context.Context, agent *factoryv1beta1.Agent) (ctrl.Result, error) {
	l := &connectLook{r: r, host: hostCtx, agent: agent, status: agent.Status.DeepCopy()}
	if l.status.External == nil {
		l.status.External = &factoryv1beta1.AgentExternalStatus{}
	}
	if ref := agent.Spec.External.CodeSecretRef; ref != nil {
		l.asked = ref.Name
		var err error
		if l.code, err = r.readCode(ctx, agent.Namespace, l.asked); err != nil {
			return ctrl.Result{}, err
		}
		l.secret = l.code.value()
	}
	// Whatever the host does: no code is held for longer than its hour, nor one
	// that was replaced, nor one of an Agent that is stopped.
	if err := l.dropTaken(ctx); err != nil {
		return ctrl.Result{}, err
	}
	if l.code.secret != nil && (agent.Spec.External.Stopped || !r.now().Before(l.code.until())) {
		if err := l.dropCode(ctx); err != nil {
			return ctrl.Result{}, err
		}
	}

	hosts, providers, err := r.hosts(ctx, agent.Namespace)
	l.hosts = hosts
	switch {
	case err != nil:
		return l.unreached(ctx, err)
	case providers == 0:
		return l.unreached(ctx, errors.New("the project has no GitProvider yet"))
	case len(hosts) == 0:
		// The account and its token are its holder's, and nothing takes a code.
		if err := l.dropCode(ctx); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.write(ctx, agent, ownAccount(agent, l.asked), false)
	}
	refused, err := l.find()
	if err != nil {
		return l.unreached(ctx, err)
	}
	if l.asked == "" {
		// The Agent works as an account of its holder's now.
		if err := l.closeAll(); err != nil {
			return l.unreached(ctx, err)
		}
		if err := r.write(ctx, agent, ownAccount(agent, ""), false); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.hold(ctx, agent, false)
	}
	return l.step(ctx, l.next(refused != ""), refused)
}

// next is model.ConnectNext of what the look found.
func (l *connectLook) next(refused bool) model.ConnectStep {
	ext, was := l.agent.Spec.External, l.external()
	state := l.found.State
	return model.ConnectNext(model.ConnectFacts{
		Stopped:     ext.Stopped,
		NewCode:     l.asked != was.CodeSecret,
		Moved:       !strings.EqualFold(was.Account, ext.Account),
		Waiting:     was.CodeExpiresAt != nil,
		Over:        was.CodeExpiresAt != nil && !l.r.now().Before(was.CodeExpiresAt.Time),
		Connected:   was.ConnectedAt != nil,
		Secret:      l.code.secret != nil,
		HostCode:    state == ports.OutsideAccountWaiting || state == ports.OutsideAccountCodeUsed,
		HostToken:   state == ports.OutsideAccountConnected || state == ports.OutsideAccountCodeUsed,
		HostRefused: refused,
	})
}

func (l *connectLook) step(ctx context.Context, step model.ConnectStep, refused string) (ctrl.Result, error) {
	account := l.agent.Spec.External.Account
	switch step {
	case model.ConnectStop:
		return l.end(ctx, factoryv1beta1.ReasonAgentStopped, fmt.Sprintf(
			"Stopped: account %s is locked, and its token and code are ended. Connecting again takes a new code", account))
	case model.ConnectTakeUp:
		return l.takeUp(ctx)
	case model.ConnectMoved:
		return l.end(ctx, factoryv1beta1.ReasonCodeExpired, fmt.Sprintf(
			"The Agent names another account, %s, without a new code for it. Connect it again, with a new code", account))
	case model.ConnectRefuse:
		return l.end(ctx, factoryv1beta1.ReasonAccountRefused, refused)
	case model.ConnectLost:
		return l.end(ctx, factoryv1beta1.ReasonAccountRefused, fmt.Sprintf(
			"The Git host no longer has the connection of account %s. Connect it again, with a new code", account))
	case model.ConnectExpire:
		return l.end(ctx, factoryv1beta1.ReasonCodeExpired, codeOver(account))
	case model.ConnectOpen:
		return l.open(ctx)
	case model.ConnectClose, model.ConnectRest:
		return l.rest(ctx, step == model.ConnectClose)
	}
	// The host has the code or is past it: its Secret has no use any more.
	if err := l.dropCode(ctx); err != nil {
		return ctrl.Result{}, err
	}
	l.external().AccountMade = true
	switch step {
	case model.ConnectSeal:
		return l.seal(ctx)
	case model.ConnectHold:
		return l.connected(ctx)
	}
	return l.waits(ctx)
}

func codeOver(account string) string {
	return fmt.Sprintf("Nobody used the code of account %s in its hour. Connect it again, with a new code", account)
}

// takeUp ends what the Agent had, and records its new code before the host
// hears of it, so that a look after a break knows whose code the host has.
func (l *connectLook) takeUp(ctx context.Context) (ctrl.Result, error) {
	account := l.agent.Spec.External.Account
	switch {
	case !l.code.there:
		// Not taken up, as it may still come: a file can hold the Agent first.
		taken := l.external().CodeSecret
		return l.endAs(ctx, taken, factoryv1beta1.ReasonCodeExpired, fmt.Sprintf(
			"The code in Secret %s is over, or was never there. Connect account %s again, with a new code", l.asked, account))
	case l.code.secret == nil:
		return l.end(ctx, factoryv1beta1.ReasonCodeRefused, fmt.Sprintf(
			"Secret %s isn't a one-time code's, so it is left alone: one has the type Opaque and the key %s alone, "+
				"with %d characters or more", l.asked, codeSecretKey, ports.MinCodeLength))
	}
	if err := l.closeAll(); err != nil {
		return l.unreached(ctx, err)
	}
	was := l.external()
	until := metav1.NewTime(l.code.until())
	l.status.External = &factoryv1beta1.AgentExternalStatus{Account: account, CodeSecret: l.asked, CodeExpiresAt: &until,
		AccountMade: was.AccountMade && strings.EqualFold(was.Account, account)}
	l.condition(metav1.ConditionFalse, factoryv1beta1.ReasonWaitingForCode, fmt.Sprintf("Making account %s", account))
	if err := l.r.write(ctx, l.agent, l.status, true); err != nil {
		return ctrl.Result{}, err
	}
	l.status = l.agent.Status.DeepCopy()
	return l.open(ctx)
}

// open makes the account with the code, and deletes the code's Secret.
func (l *connectLook) open(ctx context.Context) (ctrl.Result, error) {
	ext := l.agent.Spec.External
	refused, err := l.claimed(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	if refused == "" {
		err := l.on.accounts.OpenOutsideAccount(l.host, string(l.agent.UID), ext.Account, l.code.value())
		if no, ok := errors.AsType[*ports.OutsideAccountRefused](err); ok {
			refused = no.Message
		} else if err != nil {
			return l.unreached(ctx, err)
		}
	}
	if refused != "" {
		// The status first: without the Secret, the next look couldn't say why.
		l.external().CodeExpiresAt, l.external().AccountMade = nil, false
		l.condition(metav1.ConditionFalse, factoryv1beta1.ReasonAccountRefused, l.said(refused))
		if err := l.r.write(ctx, l.agent, l.status, false); err != nil {
			return ctrl.Result{}, err
		}
		return l.again(connectHoldLook), l.dropCode(ctx)
	}
	if err := l.dropCode(ctx); err != nil {
		return ctrl.Result{}, err
	}
	l.external().AccountMade = true
	return l.waits(ctx)
}

// claimed says why the account's name may not be the Agent's, "" when it may:
// the operator's, a bot's or one that another Agent of the project names
// (model.AccountClaimed). Another Agent that names an account which is this one's
// already takes nothing from it.
func (l *connectLook) claimed(ctx context.Context) (string, error) {
	ext := l.agent.Spec.External
	var others []model.OutsideAccount
	if !strings.EqualFold(l.found.Name, ext.Account) {
		var agents factoryv1beta1.AgentList
		if err := l.r.List(ctx, &agents, client.InNamespace(l.agent.Namespace)); err != nil {
			return "", err
		}
		for _, a := range agents.Items {
			if a.Spec.External != nil {
				others = append(others, model.OutsideAccount{Agent: a.Name, Account: a.Spec.External.Account})
			}
		}
	}
	mine := model.OutsideAccount{Agent: l.agent.Name, Account: ext.Account}
	for _, operator := range []string{l.on.creds.Username, l.on.gitProvider.Status.OperatorLogin} {
		if _, message := model.AccountClaimed(mine, operator, l.agent.Namespace, others); message != "" {
			return message, nil
		}
	}
	return "", nil
}

func (l *connectLook) waits(ctx context.Context) (ctrl.Result, error) {
	until := l.external().CodeExpiresAt
	l.condition(metav1.ConditionFalse, factoryv1beta1.ReasonWaitingForCode, fmt.Sprintf(
		"Account %s is made. Its code works once, until %s", l.agent.Spec.External.Account,
		until.UTC().Format(time.RFC3339)))
	return l.again(min(connectWaitLook, max(time.Second, until.Sub(l.r.now())))), l.r.write(ctx, l.agent, l.status, false)
}

// seal ends the code. What was done with it until now decides.
func (l *connectLook) seal(ctx context.Context) (ctrl.Result, error) {
	account := l.agent.Spec.External.Account
	connected, err := l.on.accounts.SealOutsideAccount(l.host, string(l.agent.UID))
	refused, isRefused := errors.AsType[*ports.OutsideAccountRefused](err)
	switch {
	case isRefused:
		return l.end(ctx, factoryv1beta1.ReasonAccountRefused, refused.Message)
	case err != nil:
		return l.unreached(ctx, err)
	case connected:
		return l.connected(ctx)
	case l.external().ConnectedAt != nil:
		return l.step(ctx, model.ConnectLost, "")
	}
	return l.end(ctx, factoryv1beta1.ReasonCodeExpired, codeOver(account))
}

func (l *connectLook) connected(ctx context.Context) (ctrl.Result, error) {
	ext := l.external()
	ext.CodeExpiresAt = nil
	if ext.ConnectedAt == nil {
		now := metav1.NewTime(l.r.now().Truncate(time.Second))
		ext.ConnectedAt = &now
	}
	l.condition(metav1.ConditionTrue, factoryv1beta1.ReasonAgentConnected, fmt.Sprintf(
		"Account %s is connected. thopus can't see whether its AI runs", l.agent.Spec.External.Account))
	return l.again(connectHoldLook), l.r.write(ctx, l.agent, l.status, false)
}

// end closes the account and says why. The code's Secret goes first, so a look
// after a break never opens the account with it again.
func (l *connectLook) end(ctx context.Context, reason, message string) (ctrl.Result, error) {
	return l.endAs(ctx, l.asked, reason, message)
}

// endAs is end with taken as the code last taken up.
func (l *connectLook) endAs(ctx context.Context, taken, reason, message string) (ctrl.Result, error) {
	if err := l.dropCode(ctx); err != nil {
		return ctrl.Result{}, err
	}
	if err := l.closeAll(); err != nil {
		return l.unreached(ctx, err)
	}
	ext, account := l.external(), l.agent.Spec.External.Account
	if !strings.EqualFold(ext.Account, account) {
		ext.AccountMade, ext.LastSignAt = false, nil
	}
	ext.Account, ext.CodeSecret, ext.CodeExpiresAt, ext.ConnectedAt = account, taken, nil, nil
	l.condition(metav1.ConditionFalse, reason, l.said(message))
	return l.again(connectHoldLook), l.r.write(ctx, l.agent, l.status, false)
}

// rest is the look at an Agent that has no connection: open says that the host
// has one all the same, and a Secret of the code that is over goes too.
func (l *connectLook) rest(ctx context.Context, open bool) (ctrl.Result, error) {
	if err := l.dropCode(ctx); err != nil {
		return ctrl.Result{}, err
	}
	if open {
		if err := l.closeAll(); err != nil {
			return l.unreached(ctx, err)
		}
		logf.FromContext(ctx).Info("Closed an outside account that was open again", "account", l.found.Name)
	}
	final := []string{factoryv1beta1.ReasonCodeExpired, factoryv1beta1.ReasonAccountRefused,
		factoryv1beta1.ReasonCodeRefused}
	if c := apimeta.FindStatusCondition(l.status.Conditions, factoryv1beta1.ConditionConnected); c == nil ||
		!slices.Contains(final, c.Reason) {
		// It was stopped, and may start again, or the host failed when it ended.
		l.condition(metav1.ConditionFalse, factoryv1beta1.ReasonCodeExpired, fmt.Sprintf(
			"Account %s isn't connected. Connect it again, with a new code", l.agent.Spec.External.Account))
	}
	return l.again(connectHoldLook), l.r.write(ctx, l.agent, l.status, false)
}

// unreached says that the Git host couldn't be asked, or didn't do it, and
// tries again. A connection that nobody wants to end is still taken for one.
func (l *connectLook) unreached(ctx context.Context, err error) (ctrl.Result, error) {
	why := l.said(err.Error())
	logf.FromContext(ctx).Info("Could not bring the outside account up to date on the Git host; trying again",
		"account", l.agent.Spec.External.Account, "error", why)
	if step := l.next(false); step == model.ConnectStop || step == model.ConnectTakeUp ||
		step == model.ConnectMoved || l.external().ConnectedAt == nil {
		l.condition(metav1.ConditionFalse, factoryv1beta1.ReasonHostNotReached, fmt.Sprintf(
			"The account's state on the Git host isn't what it should be yet: %s. Trying again", why))
	}
	wait := connectRetry
	if l.code.secret != nil {
		wait = min(wait, max(time.Second, l.code.until().Sub(l.r.now())))
	}
	return l.again(wait), l.r.write(ctx, l.agent, l.status, false)
}

// said is a text of the host's without the code and the operator's tokens.
func (l *connectLook) said(text string) string {
	secrets := make([]string, 0, 1+len(l.hosts))
	secrets = append(secrets, l.secret)
	for _, h := range l.hosts {
		secrets = append(secrets, h.creds.Token)
	}
	return model.HostErrorText(text, secrets...)
}

// condition sets Connected.
func (l *connectLook) condition(status metav1.ConditionStatus, reason, message string) {
	setCondition(&l.status.Conditions, l.agent.Generation, factoryv1beta1.ConditionConnected, status, reason, message)
}

func (l *connectLook) again(d time.Duration) ctrl.Result {
	if l.r.Recheck > 0 {
		d = l.r.Recheck
	}
	return ctrl.Result{RequeueAfter: d}
}

// find looks for the Agent's account on every host, the oldest GitProvider's
// first, which is where one is made. refused says that it isn't as the operator
// left it.
func (l *connectLook) find() (refused string, err error) {
	l.on = l.hosts[0]
	for _, h := range l.hosts {
		found, err := h.accounts.OutsideAccount(l.host, string(l.agent.UID))
		no, isRefused := errors.AsType[*ports.OutsideAccountRefused](err)
		if err != nil && !isRefused {
			return "", err
		}
		if isRefused {
			l.on, l.found = h, found
			return no.Message, nil
		}
		if found.State != ports.OutsideAccountNone && found.State != ports.OutsideAccountClosed {
			l.on, l.found = h, found
			if was := l.external().Account; !strings.EqualFold(found.Name, was) {
				return fmt.Sprintf("The Git host's account %s is named %s now, so it isn't as the operator left it. "+
					"Connect the AI again, with a new code and another name", was, found.Name), nil
			}
			return "", nil
		}
		if l.found.Name == "" && found.Name != "" {
			l.on, l.found = h, found
		}
	}
	return "", nil
}

// closeAll closes the Agent's account wherever it is.
func (l *connectLook) closeAll() error { return closeOutside(l.host, l.hosts, l.agent) }

func closeOutside(ctx context.Context, hosts []accountHost, agent *factoryv1beta1.Agent) error {
	var failed error
	for _, h := range hosts {
		failed = errors.Join(failed, h.accounts.CloseOutsideAccount(ctx, string(agent.UID)))
	}
	return failed
}

// dropCode deletes the Secret of the code that spec names, if it is a code's.
func (l *connectLook) dropCode(ctx context.Context) error {
	if l.code.secret == nil {
		return nil
	}
	if err := l.r.deleteCode(ctx, l.code.secret); err != nil {
		return err
	}
	l.code = agentCode{}
	return nil
}

// dropTaken deletes the Secret of the code taken up before, once spec names
// another.
func (l *connectLook) dropTaken(ctx context.Context) error {
	taken := l.external().CodeSecret
	if taken == "" || taken == l.asked {
		return nil
	}
	return l.r.dropNamed(ctx, l.agent.Namespace, taken)
}

func (r *AgentConnectReconciler) dropNamed(ctx context.Context, namespace, name string) error {
	code, err := r.readCode(ctx, namespace, name)
	if err != nil || code.secret == nil {
		return err
	}
	return r.deleteCode(ctx, code.secret)
}

// readCode reads the Secret name. It is a code's only when it is Opaque and has
// the key code alone, so the operator takes, and deletes, no other.
func (r *AgentConnectReconciler) readCode(ctx context.Context, namespace, name string) (agentCode, error) {
	secret := &corev1.Secret{}
	if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, secret); err != nil {
		return agentCode{}, client.IgnoreNotFound(err)
	}
	if secret.Type != corev1.SecretTypeOpaque || len(secret.Data) != 1 ||
		len(secret.Data[codeSecretKey]) < ports.MinCodeLength {
		return agentCode{there: true}, nil
	}
	return agentCode{there: true, secret: secret}, nil
}

// deleteCode deletes the Secret as it was read, and no other of its name.
func (r *AgentConnectReconciler) deleteCode(ctx context.Context, secret *corev1.Secret) error {
	uid, version := secret.UID, secret.ResourceVersion
	if err := r.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: secret.Namespace, Name: secret.Name}},
		client.Preconditions{UID: &uid, ResourceVersion: &version}); err != nil {
		return client.IgnoreNotFound(err)
	}
	logf.FromContext(ctx).Info("Deleted the Secret of a one-time code", "secret", secret.Name)
	return nil
}

// hosts are the Git hosts of the namespace's GitProviders that make accounts
// for a code, the oldest first, and providers how many GitProviders there are.
// One that can't be used is an error, beside the hosts of the others: it may be
// the one that has the account.
func (r *AgentConnectReconciler) hosts(ctx context.Context, namespace string) (hosts []accountHost, providers int,
	failed error) {
	var list factoryv1beta1.GitProviderList
	if err := r.List(ctx, &list, client.InNamespace(namespace)); err != nil {
		return nil, 0, err
	}
	slices.SortFunc(list.Items, func(a, b factoryv1beta1.GitProvider) int {
		return cmp.Or(a.CreationTimestamp.Compare(b.CreationTimestamp.Time), strings.Compare(a.Name, b.Name))
	})
	for _, gp := range list.Items {
		git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, namespace, gp.Name)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if accounts, ok := git.provider.(ports.OutsideAccounts); ok {
			hosts = append(hosts, accountHost{gitAccess: git, accounts: accounts})
		}
	}
	return hosts, len(list.Items), failed
}

// ownAccount is the status of an Agent whose account is its holder's: taken is
// the code it named all the same, which nothing uses.
func ownAccount(agent *factoryv1beta1.Agent, taken string) *factoryv1beta1.AgentStatus {
	status := agent.Status.DeepCopy()
	account := agent.Spec.External.Account
	ext := &factoryv1beta1.AgentExternalStatus{Account: account, CodeSecret: taken}
	if was := status.External; was != nil && strings.EqualFold(was.Account, account) && !was.AccountMade {
		ext.LastSignAt, ext.ConnectedAt = was.LastSignAt, was.ConnectedAt
	}
	status.External = ext
	cond, reason := metav1.ConditionFalse, factoryv1beta1.ReasonWaitingForSign
	message := fmt.Sprintf("Account %s is its holder's, and so is its token. It has given no sign yet", account)
	switch {
	case agent.Spec.External.Stopped:
		ext.ConnectedAt = nil
		reason, message = factoryv1beta1.ReasonAgentStopped, fmt.Sprintf("Stopped: no work goes to account %s. "+
			"thopus didn't make it, so its holder ends its token on the Git host", account)
	case ext.LastSignAt != nil:
		if ext.ConnectedAt == nil {
			ext.ConnectedAt = ext.LastSignAt
		}
		cond, reason = metav1.ConditionTrue, factoryv1beta1.ReasonAgentConnected
		message = fmt.Sprintf("Account %s gave a sign. thopus can't see whether its AI runs", account)
	}
	setCondition(&status.Conditions, agent.Generation, factoryv1beta1.ConditionConnected, cond, reason, message)
	return status
}

// release closes a deleted Agent's account, then lets the Agent go. A host that
// fails is asked again until the namespace is terminating or CloseTimeout has
// passed since the deletion; then an OutsideAccountLeft Event names the account.
func (r *AgentConnectReconciler) release(ctx, hostCtx context.Context, agent *factoryv1beta1.Agent) (ctrl.Result, error) {
	names := []string{}
	if ref := agent.Spec.External.CodeSecretRef; ref != nil {
		names = append(names, ref.Name)
	}
	if was := agent.Status.External; was != nil && was.CodeSecret != "" {
		names = append(names, was.CodeSecret)
	}
	for _, name := range names {
		if err := r.dropNamed(ctx, agent.Namespace, name); err != nil {
			return ctrl.Result{}, err
		}
	}
	if was := agent.Status.External; was == nil || was.CodeSecret == "" && !was.AccountMade {
		// No host ever heard of the Agent: its code is recorded before that.
		return ctrl.Result{}, r.hold(ctx, agent, false)
	}
	hosts, providers, err := r.hosts(ctx, agent.Namespace)
	failed := errors.Join(err, closeOutside(hostCtx, hosts, agent))
	why := ""
	made := agent.Status.External != nil && agent.Status.External.AccountMade
	switch {
	case providers == 0 && err == nil && made:
		why = "the project has no GitProvider any more, so no host could be asked"
	case failed != nil:
		l := connectLook{hosts: hosts}
		text := l.said(failed.Error())
		up := r.giveUp(ctx, agent)
		if up == "" {
			logf.FromContext(ctx).Info("Could not close a deleted Agent's account; trying again", "error", text)
			left := time.Until(agent.DeletionTimestamp.Add(r.closeTimeout()))
			wait := min(connectRetry, max(time.Second, left))
			if r.Recheck > 0 {
				wait = min(wait, r.Recheck)
			}
			return ctrl.Result{RequeueAfter: wait}, nil
		}
		why = fmt.Sprintf("closing it failed (%s), and %s", text, up)
	}
	if why != "" {
		note := fmt.Sprintf("Left account %s of deleted Agent %s as it is on the Git host: %s. Lock it there by hand",
			agent.Spec.External.Account, agent.Name, why)
		logf.FromContext(ctx).Info("Left a deleted Agent's account on the Git host", "account",
			agent.Spec.External.Account, "reason", why)
		r.event(agent, corev1.EventTypeWarning, eventOutsideAccountLeft, note)
	}
	return ctrl.Result{}, r.hold(ctx, agent, false)
}

// giveUp says why a deleted Agent stops trying to close its account, "" while
// it goes on.
func (r *AgentConnectReconciler) giveUp(ctx context.Context, agent *factoryv1beta1.Agent) string {
	var ns corev1.Namespace
	if err := r.APIReader.Get(ctx, client.ObjectKey{Name: agent.Namespace}, &ns); err == nil &&
		(!ns.DeletionTimestamp.IsZero() || ns.Status.Phase == corev1.NamespaceTerminating) {
		return fmt.Sprintf("namespace %s is terminating", agent.Namespace)
	}
	if time.Since(agent.DeletionTimestamp.Time) >= r.closeTimeout() {
		return fmt.Sprintf("the Agent has waited %s for it", r.closeTimeout())
	}
	return ""
}

func (r *AgentConnectReconciler) closeTimeout() time.Duration {
	if r.CloseTimeout > 0 {
		return r.CloseTimeout
	}
	return defaultAccountCloseTimeout
}

func (r *AgentConnectReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// hold puts outsideAccountFinalizer on the Agent, or takes it off.
func (r *AgentConnectReconciler) hold(ctx context.Context, agent *factoryv1beta1.Agent, on bool) error {
	orig := agent.DeepCopy()
	if on {
		controllerutil.AddFinalizer(agent, outsideAccountFinalizer)
	} else {
		controllerutil.RemoveFinalizer(agent, outsideAccountFinalizer)
	}
	return r.Patch(ctx, agent, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{}))
}

// write patches what changed in the Agent's status, and posts an Event when
// Connected has another reason. locked has it fail when the Agent changed since
// it was read: a new code is taken up only from what spec says now.
func (r *AgentConnectReconciler) write(ctx context.Context, agent *factoryv1beta1.Agent,
	status *factoryv1beta1.AgentStatus, locked bool) error {
	if equality.Semantic.DeepEqual(&agent.Status, status) {
		return nil
	}
	orig := agent.DeepCopy()
	agent.Status = *status
	from := client.MergeFrom(orig)
	if locked {
		from = client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})
	}
	if err := r.Status().Patch(ctx, agent, from); err != nil {
		return err
	}
	was := apimeta.FindStatusCondition(orig.Status.Conditions, factoryv1beta1.ConditionConnected)
	is := apimeta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionConnected)
	if is == nil || was != nil && was.Reason == is.Reason {
		return nil
	}
	kind := corev1.EventTypeNormal
	if is.Reason == factoryv1beta1.ReasonAccountRefused || is.Reason == factoryv1beta1.ReasonCodeRefused ||
		is.Reason == factoryv1beta1.ReasonHostNotReached {
		kind = corev1.EventTypeWarning
	}
	r.event(agent, kind, "Agent"+is.Reason, is.Message)
	return nil
}

func (r *AgentConnectReconciler) event(agent *factoryv1beta1.Agent, kind, reason, note string) {
	if r.Recorder != nil {
		r.Recorder.Eventf(agent, nil, kind, reason, "Connect", "%s", note)
	}
}

// signed passes a sign of the agent that somebody else recorded.
func signed(e event.UpdateEvent) bool {
	old, okOld := e.ObjectOld.(*factoryv1beta1.Agent)
	cur, okNew := e.ObjectNew.(*factoryv1beta1.Agent)
	sign := func(a *factoryv1beta1.Agent) *metav1.Time {
		if a.Status.External == nil {
			return nil
		}
		return a.Status.External.LastSignAt
	}
	return okOld && okNew && !sign(old).Equal(sign(cur))
}

// SetupWithManager sets up the controller with the Manager. No Secret is
// watched, as the operator caches none: a code comes with the Agent that names it.
func (r *AgentConnectReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Agent{}, builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{},
			predicate.Funcs{UpdateFunc: signed}))).
		Named("agent-connect").
		Complete(r)
}
