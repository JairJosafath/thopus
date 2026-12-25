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

// Command github-standin serves the fake GitHub of the adapter's tests
// (internal/adapters/github/githubtest) as a GitHub Enterprise Server to the
// programs of one job, curl, docker and thopus's own code among them, for On
// GitHub (.github/workflows/on-github.yml, #375): a release run needs a
// release to attach files to, and this repository is to get none.
//
//	github-standin -dir DIR -host github.example.test -registry http://127.0.0.1:5000 \
//	  -repository owner/name=CHECKOUT [-repository ...]
//
// It listens on -listen with a certificate for the host and its container
// registry, containers.<host>, from an authority it makes as it starts, and
// hands the registry's calls to the one at -registry. Each -repository is
// made and gets the checkout's main and tags pushed. DIR gets ca.pem, the
// authority on top of the system's own, and token, which only its user reads:
// the operator's token, made as it starts too. ready is written last. With
// GITHUB_STANDIN_TOKEN, a second account holds that token: a job's own, which
// may write to the repositories and administers none.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "github-standin:", err)
		os.Exit(1) //nolint:gocritic // the process ends, and its signals with it
	}
}

// systemCAs is where Debian, Ubuntu and the toolchain images keep theirs.
const systemCAs = "/etc/ssl/certs/ca-certificates.crt"

func run(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("github-standin", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "where ca.pem, token and ready go")
	host := flags.String("host", "", "the instance's host")
	listen := flags.String("listen", "127.0.0.1:443", "the address to listen on")
	registry := flags.String("registry", "", "the container registry's address")
	repositories := map[string]string{}
	flags.Func("repository", "OWNER/NAME=CHECKOUT: a repository to make; more than once", func(value string) error {
		name, from, ok := strings.Cut(value, "=")
		if !ok || strings.Count(name, "/") != 1 {
			return errors.New("want OWNER/NAME=CHECKOUT")
		}
		repositories[name] = from
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	images, err := url.Parse(*registry)
	if *dir == "" || *host == "" || err != nil || images.Host == "" {
		return errors.New("-dir, -host and -registry are required")
	}
	if err := os.MkdirAll(*dir, 0o755); err != nil { //nolint:gosec // docker and curl read ca.pem there
		return err
	}
	root, err := os.MkdirTemp("", "github-standin-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()

	token := rand.Text()
	gh, err := githubtest.Start(root, "operator", token)
	if err != nil {
		return err
	}
	defer gh.Close()
	gh.SetAddress("https://" + *host)
	gh.SetImages(proxy(images, images.Host))
	if job := os.Getenv("GITHUB_STANDIN_TOKEN"); job != "" {
		gh.AddUser("job", job)
	}
	for name, from := range repositories {
		if err := push(ctx, gh, token, name, from); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	cert, ca, err := certificate(*host, "containers."+*host)
	if err != nil {
		return err
	}
	system, err := os.ReadFile(systemCAs)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	instance, err := url.Parse(gh.URL())
	if err != nil {
		return err
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", *listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: proxy(instance, ""), ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
	for name, file := range map[string]struct {
		data []byte
		mode os.FileMode
	}{"ca.pem": {append(append(system, '\n'), ca...), 0o644}, "token": {[]byte(token), 0o600}} {
		if err := os.WriteFile(filepath.Join(*dir, name), file.data, file.mode); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(*dir, "ready"), nil, 0o600); err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	if err := srv.ServeTLS(ln, "", ""); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// proxy hands each request to the server at to, with host as its Host, or
// the one it came with for none.
func proxy(to *url.URL, host string) http.Handler {
	return &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(to)
		r.Out.Host = host
		if host == "" {
			r.Out.Host = r.In.Host
			return
		}
		// The fake has checked the credential, which is no account there.
		r.Out.Header.Del("Authorization")
	}}
}

// push makes the repository owner/name, private and empty, and pushes the
// checkout's main and tags to it.
func push(ctx context.Context, gh *githubtest.Server, token, name, from string) error {
	owner, repo, _ := strings.Cut(name, "/")
	gh.AddOrg(owner)
	body, err := json.Marshal(map[string]any{"name": repo, "private": true})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gh.URL()+"/api/v3/orgs/"+owner+"/repos",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // the fake's own address
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("making it: HTTP %d", resp.StatusCode)
	}
	//nolint:gosec // the job's own arguments
	git := exec.CommandContext(ctx, "git", "-C", from, "push", "-q", gh.URL()+"/"+name+".git",
		"HEAD:refs/heads/main", "refs/tags/*:refs/tags/*")
	// The credential goes in the environment, on no command line.
	git.Env = append(os.Environ(), "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=http.extraHeader",
		"GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("operator:"+token)),
		"GIT_CONFIG_KEY_1=safe.directory", "GIT_CONFIG_VALUE_1=*")
	if out, err := git.CombinedOutput(); err != nil {
		return fmt.Errorf("pushing %s: %w: %s", from, err, out)
	}
	return nil
}

// certificate makes an authority and a certificate of it for hosts, and
// returns the certificate and the authority's in PEM. Both keys stay in
// memory.
func certificate(hosts ...string) (tls.Certificate, []byte, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	from, until := time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "github-standin"},
		NotBefore: from, NotAfter: until, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: hosts[0]}, DNSNames: hosts,
		NotBefore: from, NotAfter: until, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), nil
}
