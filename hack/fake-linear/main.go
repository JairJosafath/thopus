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

// Command fake-linear serves the Linear the linear adapter's tests run
// against (internal/adapters/linear/lineartest) to a real operator in a
// throwaway cluster, so hack/cluster-checks.sh can answer a request without
// a Linear workspace (#370):
//
//	go run ./hack/fake-linear -listen :4010 -team ENG -label 'R&D' -item 'Accept me' -item 'Decline me'
//
// /graphql is Linear's endpoint, for the chart's requests.linear.apiURL.
// To this machine alone, /key gives an API key it takes and /items the items
// as they are now, by title. It keeps nothing.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/linear/lineartest"
)

// firstNumber is the last number given before the first item's: 412 is ENG-412.
const firstNumber = 411

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stderr, "fake-linear:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	set := flag.NewFlagSet("fake-linear", flag.ContinueOnError)
	set.SetOutput(stderr)
	listen := set.String("listen", "127.0.0.1:4010", "The address it listens on")
	team := set.String("team", "ENG", "The team's key")
	label := set.String("label", "R&D", "The label each item has")
	var titles []string
	set.Func("item", "The title of an item; may be repeated", func(s string) error {
		titles = append(titles, s)
		return nil
	})
	if err := set.Parse(args); err != nil {
		return err
	}
	handler, err := newHandler(*team, *label, titles)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

// process stands for the test lineartest.New belongs to: the server it starts
// lives as long as the program. Nothing else of testing.TB is called.
type process struct{ testing.TB }

func (process) Helper()        {}
func (process) Cleanup(func()) {}

// newHandler is a fake Linear holding an item per title, each with label.
func newHandler(team, label string, titles []string) (http.Handler, error) {
	fake := lineartest.New(process{})
	fake.Team(team)
	fake.Skip(team, firstNumber)
	numbers := make([]int, 0, len(titles))
	for _, title := range titles {
		numbers = append(numbers, fake.File(lineartest.Item{Team: team, Title: title,
			Description: "Asked by a check of the release.", Labels: []string{label},
			By: lineartest.Maker{User: "Ada"}}))
	}
	key := fake.Account("thopus")
	target, err := url.Parse(fake.URL())
	if err != nil {
		return nil, err
	}
	target.Path = ""
	mux := http.NewServeMux()
	mux.Handle("/graphql", httputil.NewSingleHostReverseProxy(target))
	mux.HandleFunc("GET /key", local(func(w http.ResponseWriter) { _, _ = io.WriteString(w, key) }))
	mux.HandleFunc("GET /items", local(func(w http.ResponseWriter) {
		items := make([]lineartest.Shown, 0, len(numbers))
		for _, n := range numbers {
			items = append(items, fake.Show(team, n))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	}))
	return mux, nil
}

// local answers callers on this machine alone: a pod gets no key from it.
func local(answer func(http.ResponseWriter)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			http.Error(w, "for this machine alone", http.StatusForbidden)
			return
		}
		answer(w)
	}
}
