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

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	host = "github.example.test"
	api  = "https://" + host + "/api/v3/repos/acme/orders"
)

// standin is a running stand-in, and what its registry was asked last.
type standin struct {
	dir   string
	http  *http.Client
	token string
	asked http.Header
}

func start(t *testing.T) *standin {
	t.Helper()
	s := &standin{dir: t.TempDir()}
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked = r.Header.Clone()
		_, _ = io.WriteString(w, "the registry's "+r.URL.Path)
	}))
	t.Cleanup(registry.Close)

	checkout := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-q", "--allow-empty", "-m", "Scaffold"},
		{"tag", "v0.1.0"},
	} {
		//nolint:gosec // the test's own arguments
		git := exec.CommandContext(t.Context(), "git", append([]string{"-C", checkout}, args...)...)
		if out, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
	}

	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	_ = ln.Close()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-dir", s.dir, "-host", host, "-listen", address, "-registry", registry.URL,
			"-repository", "acme/orders=" + checkout}, io.Discard)
	}()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for i := 0; ; i++ {
		if _, err := os.Stat(filepath.Join(s.dir, "ready")); err == nil {
			break
		}
		select {
		case err := <-done:
			done <- nil
			t.Fatalf("it ended: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		if i == 400 {
			t.Fatal("not ready in 20 seconds")
		}
	}

	ca, err := os.ReadFile(filepath.Join(s.dir, "ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := os.ReadFile(filepath.Join(s.dir, "token"))
	if err != nil {
		t.Fatal(err)
	}
	s.token = string(token)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca)
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	s.http = &http.Client{Transport: &http.Transport{DialContext: dial,
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	return s
}

// call sends one request and returns its status and body.
func (s *standin) call(t *testing.T, method, url, authorization, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data
}

// TestStandinRelease375: what a rendered release job calls, in its order, on
// a repository pushed at the start: the release made once, a file attached,
// refused under a name that is there, and replaced.
func TestStandinRelease375(t *testing.T) {
	job := rand.Text()
	t.Setenv("GITHUB_STANDIN_TOKEN", job)
	s := start(t)
	expect := func(method, url, token, body string, want int) []byte {
		t.Helper()
		auth := ""
		if token != "" {
			auth = "Bearer " + token
		}
		got, data := s.call(t, method, url, auth, body)
		if got != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, url, got, want, data)
		}
		return data
	}
	expect(http.MethodGet, api, "", "", http.StatusUnauthorized)
	expect(http.MethodGet, api+"/commits/v0.1.0", job, "", http.StatusOK)
	expect(http.MethodGet, api+"/releases/tags/v0.1.0", job, "", http.StatusNotFound)

	const release = `{"tag_name": "v0.1.0", "name": "v0.1.0"}`
	var made struct {
		Upload string `json:"upload_url"`
	}
	answer := expect(http.MethodPost, api+"/releases", job, release, http.StatusCreated)
	if err := json.Unmarshal(answer, &made); err != nil {
		t.Fatal(err)
	}
	expect(http.MethodPost, api+"/releases", job, release, http.StatusUnprocessableEntity)
	upload, _, _ := strings.Cut(made.Upload, "{")
	if !strings.HasPrefix(upload, "https://"+host+"/api/uploads/repos/acme/orders/releases/") {
		t.Fatalf("upload_url is %s, want the instance's own address", made.Upload)
	}
	var file struct {
		ID int64 `json:"id"`
	}
	answer = expect(http.MethodPost, upload+"?name=SHA256SUMS", job, "one", http.StatusCreated)
	if err := json.Unmarshal(answer, &file); err != nil {
		t.Fatal(err)
	}
	expect(http.MethodPost, upload+"?name=SHA256SUMS", job, "two", http.StatusUnprocessableEntity)
	expect(http.MethodDelete, api+"/releases/assets/"+strconv.FormatInt(file.ID, 10), job, "", http.StatusNoContent)
	expect(http.MethodPost, upload+"?name=SHA256SUMS", job, "two", http.StatusCreated)
	answer = expect(http.MethodGet, api+"/releases/tags/v0.1.0", s.token, "", http.StatusOK)
	if bytes.Count(answer, []byte(`"SHA256SUMS"`)) != 1 {
		t.Errorf("the release is %s, want one SHA256SUMS", answer)
	}
}

// TestStandinRegistry375: the container registry hands a bearer token to a
// credential it takes, refuses another, and passes on no credential.
func TestStandinRegistry375(t *testing.T) {
	t.Parallel()
	s := start(t)
	const registry = "https://containers." + host
	basic := func(password string) string {
		req := &http.Request{Header: http.Header{}}
		req.SetBasicAuth("x", password)
		return req.Header.Get("Authorization")
	}
	if status, _ := s.call(t, http.MethodGet, registry+"/token", basic(rand.Text()), ""); status != http.StatusForbidden {
		t.Errorf("a token for a wrong credential: %d, want 403", status)
	}
	if status, _ := s.call(t, http.MethodGet, registry+"/v2/", "", ""); status != http.StatusUnauthorized {
		t.Errorf("no credential: %d, want 401", status)
	}
	var answer struct {
		Token string `json:"token"`
	}
	status, data := s.call(t, http.MethodGet, registry+"/token?scope=repository:acme/orders:pull", basic(s.token), "")
	if err := json.Unmarshal(data, &answer); err != nil || status != http.StatusOK || answer.Token == "" {
		t.Fatalf("a token: %d, %v", status, err)
	}
	status, data = s.call(t, http.MethodGet, registry+"/v2/acme/orders/tags/list", "Bearer "+answer.Token, "")
	if status != http.StatusOK || string(data) != "the registry's /v2/acme/orders/tags/list" {
		t.Errorf("with it: %d %s, want the registry's own answer", status, data)
	}
	if s.asked.Get("Authorization") != "" {
		t.Error("the registry got the credential")
	}
}

// TestStandinServesWhileAFileDownloads375: thopus pushes an image while it
// still reads the archive from the release, so a file no one has read to its
// end holds up no other call. On GitHub's runner one held up every call.
func TestStandinServesWhileAFileDownloads375(t *testing.T) {
	t.Parallel()
	s := start(t)
	auth := "Bearer " + s.token
	call := func(method, url, body string, want int, into any) {
		t.Helper()
		status, data := s.call(t, method, url, auth, body)
		if status != want {
			t.Fatalf("%s %s = %d, want %d", method, url, status, want)
		}
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatal(err)
		}
	}
	var made struct {
		Upload string `json:"upload_url"`
	}
	call(http.MethodPost, api+"/releases", `{"tag_name": "v0.1.0"}`, http.StatusCreated, &made)
	upload, _, _ := strings.Cut(made.Upload, "{")
	var file struct {
		ID int64 `json:"id"`
	}
	// More than the connections between them hold.
	call(http.MethodPost, upload+"?name=image.oci.tar", strings.Repeat("x", 64<<20), http.StatusCreated, &file)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		api+"/releases/assets/"+strconv.FormatInt(file.ID, 10), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := s.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.ContentLength != 64<<20 {
		t.Fatalf("the file: %d, %d bytes", resp.StatusCode, resp.ContentLength)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	other, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"/releases/tags/v0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	other.Header.Set("Authorization", auth)
	answer, err := s.http.Do(other)
	if err != nil {
		t.Fatalf("a call while the file downloads: %v", err)
	}
	_ = answer.Body.Close()
}
