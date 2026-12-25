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

package agentrunner

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// The OpenCode harness (docs/plans/harnesses.md, step 6). Its parser is
// written from recorded runs of OpenCode 2 on a small model Ollama served, in
// testdata/harness/opencode/recorded: they show OpenCode's events, not what
// a vendor's own server answers it.

// OpenCodeAgent runs OpenCode 2 headless, `opencode run --format json`, with a
// server of its own. The sandbox is the fence, so it runs without asking. Its
// one session runs to its end: OpenCode compacts its own context (decision 2).
type OpenCodeAgent struct {
	// Command is the CLI and its flags; the prompt goes to its standard input.
	Command []string
	// Env is added to the agent's environment.
	Env []string
	// Model is passed with --model, as provider/model. OpenCode has no default.
	Model string
}

// DefaultOpenCodeCommand runs OpenCode once, headless, printing its events as
// JSON lines. --standalone keeps it off a server that runs already, and
// --title spares a call: without one OpenCode asks the model for a title, which
// no event shows.
var DefaultOpenCodeCommand = []string{
	"opencode", "run", "--standalone", "--auto", "--format", "json", "--title", "thopus",
}

// What the OpenCode harness sets when the operator hands it the model proxy:
// the proxy's upstream, as a provider of OpenCode's configuration.
const (
	openCodeUpstream  = "openai"
	openCodeProvider  = "thopus"
	envOpenCodeConfig = "OPENCODE_CONFIG_CONTENT"
	// envOpenCodeNoFetch stops the download of the models OpenCode knows: on the
	// proxy its one model is in its configuration.
	envOpenCodeNoFetch = "OPENCODE_DISABLE_MODELS_FETCH"
)

// openCode is OpenCode 2: the job's model, and with EnvModelBaseURL a provider
// that is the model proxy's upstream, which serves OpenAI's Chat Completions.
// With EnvAgentCommand it runs that command instead.
var openCode = Harness{
	Name: HarnessOpenCode,
	Agent: func(job Job, env func(string) string, _ string) Agent {
		agent := OpenCodeAgent{Model: job.Model}
		if command := strings.Fields(env(EnvAgentCommand)); len(command) > 0 {
			agent.Command = command
		}
		if proxy := openCodeProxyEnv(env, job.Model); proxy != nil {
			agent.Env, agent.Model = proxy, openCodeProvider+"/"+job.Model
		}
		return agent
	},
	Unavailable: openCodeUnavailable,
	// OpenCode reads AGENTS.md into its context by itself.
	LoadsAgentsGuide: true,
}

// openCodeProxyEnv is what a sandbox on the model proxy adds to OpenCode's
// environment: a configuration whose one provider is the proxy's OpenAI
// upstream, or the Agent's own (EnvModelUpstream), with the Agent's model.
// The provider gets no key, as the proxy adds it. Without EnvModelBaseURL, or
// without a model, none: OpenCode talks to the provider its model names, with
// the Agent's own key.
func openCodeProxyEnv(env func(string) string, modelName string) []string {
	base := strings.TrimRight(env(EnvModelBaseURL), "/")
	if base == "" || modelName == "" {
		return nil
	}
	type object = map[string]any
	config, err := json.Marshal(object{
		"share":  "disabled",
		"update": "disable",
		"providers": object{openCodeProvider: object{
			"package":  "@opencode/ai/providers/openai-compatible",
			"models":   object{modelName: object{"name": modelName}},
			"settings": object{"baseURL": base + "/upstreams/" + cmp.Or(env(EnvModelUpstream), openCodeUpstream)},
		}},
	})
	if err != nil {
		return nil // strings in maps: it can't fail
	}
	return []string{envOpenCodeConfig + "=" + string(config), envOpenCodeNoFetch + "=1"}
}

// Run runs the agent in dir and returns its final answer.
func (a OpenCodeAgent) Run(ctx context.Context, dir, prompt string) (string, error) {
	answer, _, err := a.RunReportingUsage(ctx, dir, prompt)
	return answer, err
}

// RunReportingUsage runs OpenCode in dir and returns its last words, and the
// tokens and the cost its steps report. OpenCode reports a cost of 0 for a
// model it has no price for: that is no cost, and the manager's price table
// may work one out (decision 7).
func (a OpenCodeAgent) RunReportingUsage(ctx context.Context, dir, prompt string) (string, Usage, error) {
	command := a.Command
	if len(command) == 0 {
		command = DefaultOpenCodeCommand
	}
	command = slices.Clone(command)
	if a.Model != "" {
		command = append(command, "--model", a.Model)
	}
	stdout, stderr, runErr := runCLI(ctx, dir, command, a.Env, prompt)

	out := parseOpenCodeOutput(stdout)
	var usage Usage
	if out.steps > 0 {
		usage.Tokens = &out.tokens
	}
	if out.cost > 0 {
		usage.MilliUSD, usage.Reported = int64(math.Round(out.cost*1000)), true
	}
	switch {
	case runErr != nil || out.failed:
		if runErr == nil {
			runErr = fmt.Errorf("its session failed")
		}
		why := strings.Join(append([]string{tail(stderr, 1000)}, out.errors...), "\n")
		return "", usage, fmt.Errorf("%s failed: %v: %s", command[0], runErr, tail(why, 1500))
	case !out.streamed:
		// Plain text output, from a custom command.
		return strings.TrimSpace(string(stdout)), usage, nil
	case out.steps == 0:
		return "", usage, fmt.Errorf("%s ended without a finished step: %s", command[0],
			tail(string(stdout)+"\n"+stderr, 1500))
	}
	return out.answer, usage, nil
}

// openCodeEvent is one line of `opencode run --format json`.
type openCodeEvent struct {
	Type string `json:"type"`
	Part *struct {
		// Text is a text event's: a whole block of the model's words.
		Text string `json:"text"`
		// Cost and Tokens are a step_finish's: one call of the model.
		Cost   float64 `json:"cost"`
		Tokens *struct {
			// Input leaves out what the cache held, and Output the reasoning.
			Input     int64 `json:"input"`
			Output    int64 `json:"output"`
			Reasoning int64 `json:"reasoning"`
			Cache     struct {
				Read  int64 `json:"read"`
				Write int64 `json:"write"`
			} `json:"cache"`
		} `json:"tokens"`
	} `json:"part"`
	// Error is an error event's, which ends the session, and a retry's, which doesn't.
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Status  int    `json:"status"`
	} `json:"error"`
}

// openCodeOutput is what a run's events say.
type openCodeOutput struct {
	// answer is the last text with words.
	answer string
	tokens model.TokenUsage
	// cost is in US dollars, as OpenCode works it out.
	cost float64
	// steps counts the finished steps.
	steps int
	// failed means the session failed; errors say why.
	failed bool
	errors []string
	// streamed means the output had events at all.
	streamed bool
}

// parseOpenCodeOutput reads OpenCode's JSON lines. A step's input, cached or
// not, is its prompt, how full the session got: the largest is LargestSession.
func parseOpenCodeOutput(stdout []byte) openCodeOutput {
	var out openCodeOutput
	for raw := range bytes.SplitSeq(stdout, []byte("\n")) {
		var e openCodeEvent
		if json.Unmarshal(raw, &e) != nil || e.Type == "" {
			continue
		}
		out.streamed = true
		switch {
		case e.Type == eventText && e.Part != nil:
			if text := strings.TrimSpace(e.Part.Text); text != "" {
				out.answer = text
			}
		case e.Type == "step_finish" && e.Part != nil:
			out.steps++
			out.cost += e.Part.Cost
			if t := e.Part.Tokens; t != nil {
				out.tokens.Add(model.TokenUsage{Input: t.Input, Output: t.Output + t.Reasoning,
					CacheRead: t.Cache.Read, CacheWrite: t.Cache.Write,
					LargestSession: t.Input + t.Cache.Read + t.Cache.Write})
			}
		case e.Type == eventError:
			out.failed = true
			if e.Error != nil {
				why := e.Error.Type + ": " + e.Error.Message
				if e.Error.Status != 0 {
					why += fmt.Sprintf(" (status %d)", e.Error.Status)
				}
				out.errors = appendNew(out.errors, why)
			}
		}
	}
	return out
}

// openCodeUnavailableSigns are the kinds of error OpenCode gives when the
// service, not the agent, can't go on, after its own retries: a rate limit,
// a spent quota, a server error, a connection it can't make or keep, and a
// key the service refuses. The kinds are in OpenCode's program; the recorded
// runs show provider.internal.
var openCodeUnavailableSigns = regexp.MustCompile(
	`\bprovider\.(?:rate-limit|quota|internal|transport|timeout|auth): |\(status (?:401|429|5\d\d)\)`)

// openCodeUnavailable reports whether output says the model's service is
// unavailable. OpenCode says no time it is back.
func openCodeUnavailable(output string, _ time.Time) (bool, time.Time) {
	return openCodeUnavailableSigns.MatchString(output), time.Time{}
}
