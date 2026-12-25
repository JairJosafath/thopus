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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// The Gemini CLI harness (docs/plans/harnesses.md, step 7). Its parser is
// written from recorded runs of the CLI on a small model behind LiteLLM, in
// testdata/harness/gemini-cli/recorded: they show the CLI's events, not what
// Google's own server answers it.

// GeminiAgent runs Google's Gemini CLI headless, with its events as JSON lines.
// The sandbox is the fence, so it runs without approvals and without the CLI's
// own sandbox. Its one session runs to its end (decision 2).
type GeminiAgent struct {
	// Command is the CLI and its flags; the prompt goes to its standard input.
	Command []string
	// Env is added to the agent's environment.
	Env []string
	// Model is passed with --model; empty leaves the CLI's default.
	Model string
	// KeyLogin gives the CLI a home with settings that name the login by API
	// key: with another base URL it picks a login that it then refuses.
	KeyLogin bool
}

// DefaultGeminiCommand runs the Gemini CLI once, headless, printing its events
// as JSON lines. A prompt on its standard input makes it headless.
var DefaultGeminiCommand = []string{
	"gemini", "--approval-mode", "yolo", "--skip-trust", "--output-format", "stream-json",
}

// What the Gemini CLI harness sets when the operator hands it the model proxy:
// the proxy's upstream for Google, and a placeholder key the CLI needs to
// start and the proxy drops (decision 4).
const (
	geminiUpstream       = "gemini"
	envGeminiBaseURL     = "GOOGLE_GEMINI_BASE_URL"
	envGeminiAPIKey      = "GEMINI_API_KEY" //nolint:gosec // an environment variable's name
	geminiProxyKeyHolder = "c4-model-proxy" //nolint:gosec // a placeholder the proxy drops, not a credential
	// envGeminiHome is the folder whose .gemini holds the CLI's own settings and
	// sessions. The CLI has a variable for a file of defaults too, but reads the
	// file only when root owns it and every folder above it.
	envGeminiHome  = "GEMINI_CLI_HOME"
	geminiKeyLogin = `{"security": {"auth": {"selectedType": "gemini-api-key"}}}`
	// geminiNoSandbox: the yolo mode turns on the CLI's own sandbox, an image to run.
	geminiNoSandbox = "GEMINI_SANDBOX=false"
)

// geminiCLI is Google's Gemini CLI: the job's model, and with EnvModelBaseURL
// the model proxy's Gemini upstream. With EnvAgentCommand it runs that
// command instead. It loads GEMINI.md by itself and not AGENTS.md, so its
// prompt asks for the read.
var geminiCLI = Harness{
	Name: HarnessGeminiCLI,
	Agent: func(job Job, env func(string) string, _ string) Agent {
		agent := GeminiAgent{Model: job.Model}
		if command := strings.Fields(env(EnvAgentCommand)); len(command) > 0 {
			agent.Command = command
		}
		proxy := geminiProxyEnv(env)
		agent.Env = append([]string{geminiNoSandbox}, proxy...)
		// A home the Agent's own env names has the settings its user wants.
		agent.KeyLogin = proxy != nil && env(envGeminiHome) == ""
		return agent
	},
	Unavailable: geminiUnavailable,
}

// geminiProxyEnv is what a sandbox on the model proxy adds to the Gemini
// CLI's environment: its base URL, the proxy's Gemini upstream or the Agent's
// own (EnvModelUpstream), and a placeholder key when the sandbox has none of
// its own. Without EnvModelBaseURL, none: the CLI talks to Google with the
// Agent's own key.
func geminiProxyEnv(env func(string) string) []string {
	base := strings.TrimRight(env(EnvModelBaseURL), "/")
	if base == "" {
		return nil
	}
	out := []string{envGeminiBaseURL + "=" + base + "/upstreams/" + cmp.Or(env(EnvModelUpstream), geminiUpstream)}
	if env(envGeminiAPIKey) == "" {
		out = append(out, envGeminiAPIKey+"="+geminiProxyKeyHolder)
	}
	return out
}

// Run runs the agent in dir and returns its final answer.
func (a GeminiAgent) Run(ctx context.Context, dir, prompt string) (string, error) {
	answer, _, err := a.RunReportingUsage(ctx, dir, prompt)
	return answer, err
}

// RunReportingUsage runs the Gemini CLI in dir and returns its last words and
// the tokens it used, from its events. The CLI reports no cost: the manager's
// price table may work one out (decision 7).
func (a GeminiAgent) RunReportingUsage(ctx context.Context, dir, prompt string) (string, Usage, error) {
	command := a.Command
	if len(command) == 0 {
		command = DefaultGeminiCommand
	}
	command = slices.Clone(command)
	if a.Model != "" {
		command = append(command, "--model", a.Model)
	}
	env := a.Env
	if a.KeyLogin {
		home, err := os.MkdirTemp("", "gemini-home-")
		if err != nil {
			return "", Usage{}, err
		}
		defer func() { _ = os.RemoveAll(home) }()
		settings := filepath.Join(home, ".gemini")
		if err := os.Mkdir(settings, 0o700); err != nil {
			return "", Usage{}, err
		}
		if err := os.WriteFile(filepath.Join(settings, "settings.json"), []byte(geminiKeyLogin), 0o600); err != nil {
			return "", Usage{}, err
		}
		env = append(slices.Clone(env), envGeminiHome+"="+home)
	}
	stdout, stderr, runErr := runCLI(ctx, dir, command, env, prompt)

	out := parseGeminiOutput(stdout)
	usage := Usage{Tokens: out.tokens}
	switch {
	case runErr != nil || out.failed:
		if runErr == nil {
			runErr = fmt.Errorf("its session failed")
		}
		// Its standard error ends in a stack trace, and says the status; the events say why.
		why := strings.Join(append([]string{tail(stderr, 1000)}, out.errors...), "\n")
		return "", usage, fmt.Errorf("%s failed: %v: %s", command[0], runErr, tail(why, 1500))
	case !out.streamed:
		// Plain text output, from a custom command.
		return strings.TrimSpace(string(stdout)), usage, nil
	case !out.ended:
		return "", usage, fmt.Errorf("%s ended without a result: %s", command[0],
			tail(string(stdout)+"\n"+stderr, 1500))
	}
	return out.answer, usage, nil
}

// geminiEvent is one line of `gemini --output-format stream-json`.
type geminiEvent struct {
	Type string `json:"type"`
	// Role, Content and Delta are a message's: the model's words come in pieces.
	Role    string `json:"role"`
	Content string `json:"content"`
	Delta   bool   `json:"delta"`
	// Message is an error event's, which doesn't end the session.
	Message string `json:"message"`
	// Status, Error and Stats are the result's, the last event.
	Status string `json:"status"`
	Error  *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
	Stats *struct {
		// TotalTokens counts the model's thoughts too, which OutputTokens leaves out.
		TotalTokens int64 `json:"total_tokens"`
		// InputTokens counts the Cached ones too.
		InputTokens  int64 `json:"input_tokens"`
		OutputTokens int64 `json:"output_tokens"`
		Cached       int64 `json:"cached"`
	} `json:"stats"`
}

// geminiOutput is what a run's events say.
type geminiOutput struct {
	// answer is what the model said after its last tool.
	answer string
	// tokens is nil when the result says none.
	tokens *model.TokenUsage
	// ended means a result came; failed that it is an error; errors say why.
	ended, failed bool
	errors        []string
	// streamed means the output had events at all.
	streamed bool
}

// parseGeminiOutput reads the Gemini CLI's JSON lines. The result adds up the
// session's calls, so no event says how full the session got.
func parseGeminiOutput(stdout []byte) geminiOutput {
	var out geminiOutput
	var words strings.Builder
	for raw := range bytes.SplitSeq(stdout, []byte("\n")) {
		var e geminiEvent
		if json.Unmarshal(raw, &e) != nil || e.Type == "" {
			continue
		}
		out.streamed = true
		switch e.Type {
		case "message":
			if e.Role != "assistant" {
				continue
			}
			if !e.Delta {
				words.Reset()
			}
			words.WriteString(e.Content)
			// Words with none after a tool leave the last ones said standing.
			if text := strings.TrimSpace(words.String()); text != "" {
				out.answer = text
			}
		case "tool_use", "tool_result":
			words.Reset()
		case eventError:
			if e.Message != "" {
				out.errors = appendNew(out.errors, e.Message)
			}
		case eventResult:
			out.ended = true
			if s := e.Stats; s != nil && s.TotalTokens > 0 {
				cached := min(s.Cached, s.InputTokens)
				out.tokens = &model.TokenUsage{Input: s.InputTokens - cached, CacheRead: cached,
					Output: max(s.OutputTokens, s.TotalTokens-s.InputTokens)}
			}
			if e.Status == eventError {
				out.failed = true
				if e.Error != nil {
					out.errors = appendNew(out.errors, e.Error.Message)
				}
			}
		}
	}
	return out
}

// geminiUnavailableSigns are what the Gemini CLI and Google's API say when the
// service, not the agent, can't go on, after the CLI's own retries: a rate
// limit or a spent quota, a server error or overload, a connection it can't
// make, and a key the service refuses. The recorded runs show the overload;
// the rest is in the CLI's program and Google's documentation of its errors.
var geminiUnavailableSigns = regexp.MustCompile(`(?i)\b(?:status|code)"?: ?(?:401|403|429|5\d\d)\b|` +
	`\bRESOURCE_EXHAUSTED\b|\bUNAVAILABLE\b|\bPERMISSION_DENIED\b|\bUNAUTHENTICATED\b|model is overloaded|` +
	`rate limit|quota exceeded|exceeded your (?:current|daily) quota|exhausted your (?:capacity|daily quota)|` +
	`api key not valid|\bfetch failed\b`)

// geminiUnavailable reports whether output says Google's service is
// unavailable. The CLI says no time it is back.
func geminiUnavailable(output string, _ time.Time) (bool, time.Time) {
	return geminiUnavailableSigns.MatchString(output), time.Time{}
}
