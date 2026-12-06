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

// Package sessionclient is the heart of the Session client that runs inside a
// devcontainer: it registers a Session on the Unit the repository belongs
// to, sends a heartbeat every 30 seconds, and deletes the Session on the way out.
// The operator marks it Stale if the heartbeats stop without that.
package sessionclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// DefaultHeartbeat is how often the client reports in. The operator marks a
// Session Stale after two minutes without one.
const DefaultHeartbeat = 30 * time.Second

// Options say which Unit a Session is for and who is working.
type Options struct {
	// Namespace is the project, which is also its namespace.
	Namespace string
	// Unit is the Unit being worked on.
	Unit  string
	Actor factoryv1beta1.Actor
	// Summary is a one-line description of the work.
	Summary   string
	Heartbeat time.Duration
	Log       *slog.Logger
}

// FromIdentity fills Namespace and Unit from a repository's identity file.
func (o *Options) FromIdentity(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // the identity file the developer names
	if err != nil {
		return err
	}
	id, err := scaffold.ParseIdentity(data)
	if err != nil {
		return err
	}
	if id.Unit == "" {
		// The root of a shared repository: each Unit has its own in its folder.
		names := make([]string, 0, len(id.Units))
		for _, u := range id.Units {
			names = append(names, u.Name+" in "+u.Path+"/")
		}
		return fmt.Errorf("%s is a shared repository's: it holds the Units %s; work in a Unit's folder",
			path, strings.Join(names, ", "))
	}
	o.Namespace, o.Unit = id.Project, id.Unit
	return nil
}

// FindIdentity returns the nearest .thopus.yaml in dir or above it.
func FindIdentity(dir string) (string, error) {
	start, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	dir = start
	for {
		candidate := filepath.Join(dir, scaffold.IdentityPath)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s in %s or above; is this a repository thopus scaffolded?",
				scaffold.IdentityPath, start)
		}
		dir = parent
	}
}

// Run registers a Session and keeps it alive until ctx is done, then deletes it.
// If someone deletes the Session meanwhile, it registers a new one.
func Run(ctx context.Context, c client.Client, opts Options) error {
	if opts.Namespace == "" || opts.Unit == "" {
		return errors.New("namespace and unit are required")
	}
	if opts.Heartbeat <= 0 {
		opts.Heartbeat = DefaultHeartbeat
	}
	if opts.Actor == "" {
		opts.Actor = factoryv1beta1.ActorHuman
	}
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}

	name, err := register(ctx, c, opts, log)
	if err != nil {
		return err
	}
	log.Info("Registered Session", "session", name, "unit", opts.Unit, "namespace", opts.Namespace,
		"actor", opts.Actor)

	ticker := time.NewTicker(opts.Heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if name == "" {
				return nil
			}
			// ctx is done, so clean up with a short context of our own.
			cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := c.Delete(cleanup, &factoryv1beta1.Session{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: opts.Namespace},
			})
			if client.IgnoreNotFound(err) != nil {
				return fmt.Errorf("delete Session %s: %w", name, err)
			}
			log.Info("Deleted Session", "session", name)
			return nil
		case <-ticker.C:
			if name == "" {
				// The last registration failed; try again rather than give up.
				if name, err = register(ctx, c, opts, log); err != nil {
					log.Error("Could not register Session", "error", err)
				} else {
					log.Info("Registered Session", "session", name, "unit", opts.Unit)
				}
				continue
			}
			err := heartbeat(ctx, c, opts.Namespace, name)
			switch {
			case apierrors.IsNotFound(err) && !deleted(ctx, c, opts.Namespace, name):
				log.Error("Could not send heartbeat; retrying", "session", name, "error", err)
			case apierrors.IsNotFound(err):
				log.Info("Session was deleted; registering a new one", "session", name)
				if name, err = register(ctx, c, opts, log); err != nil {
					log.Error("Could not register Session", "error", err)
				}
			case err != nil && ctx.Err() == nil:
				// Keep trying: a missed heartbeat or two is what Stale is for.
				log.Error("Could not send heartbeat", "session", name, "error", err)
			}
		}
	}
}

// register creates the Session and sends its first heartbeat.
func register(ctx context.Context, c client.Client, opts Options, log *slog.Logger) (string, error) {
	session := &factoryv1beta1.Session{
		ObjectMeta: metav1.ObjectMeta{GenerateName: opts.Unit + "-", Namespace: opts.Namespace},
		Spec: factoryv1beta1.SessionSpec{
			UnitRef: factoryv1beta1.LocalRef{Name: opts.Unit},
			Actor:   opts.Actor,
			Summary: opts.Summary,
		},
	}
	if err := c.Create(ctx, session); err != nil {
		return "", fmt.Errorf("register Session on Unit %s/%s: %w", opts.Namespace, opts.Unit, err)
	}
	// The Session exists now; a first heartbeat that fails is retried on the next tick.
	if err := heartbeat(ctx, c, opts.Namespace, session.Name); err != nil {
		log.Error("Could not send the first heartbeat; retrying", "session", session.Name, "error", err)
	}
	return session.Name, nil
}

// deleted reports whether the Session is really gone, rather than its status
// endpoint answering 404 for a moment.
func deleted(ctx context.Context, c client.Client, namespace, name string) bool {
	err := c.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &factoryv1beta1.Session{})
	return apierrors.IsNotFound(err)
}

// heartbeat marks the Session Active now. It is a merge patch of the status
// alone, so it needs no read and never conflicts.
func heartbeat(ctx context.Context, c client.Client, namespace, name string) error {
	patch, err := json.Marshal(map[string]any{"status": map[string]any{
		"phase":         factoryv1beta1.SessionActive,
		"lastHeartbeat": metav1.Now().UTC().Format(time.RFC3339),
	}})
	if err != nil {
		return err
	}
	session := &factoryv1beta1.Session{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	return c.Status().Patch(ctx, session, client.RawPatch(types.MergePatchType, patch))
}
