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
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JairJosafath/thopus/internal/buildinfo"
	"github.com/JairJosafath/thopus/internal/contextcli"
	"github.com/JairJosafath/thopus/internal/outside"
)

// thopus mcp: the commands as MCP tools over stdio, for an agent that
// takes MCP tools. There is no merge tool: the operator merges.

// The tools' inputs.
type (
	nextIn struct {
		Wait int `json:"wait,omitempty" jsonschema:"how many seconds to wait for an offer when there is none, 50 at most"`
	}
	claimIn struct {
		Task    string `json:"task" jsonschema:"the Task, as thopus_next names it"`
		Session string `json:"session" jsonschema:"your session's name: one word, the same in every call"`
	}
	doneIn struct {
		Task    string `json:"task" jsonschema:"the Task, as thopus_next names it"`
		Session string `json:"session" jsonschema:"your session's name, as you claimed with"`
		Commit  string `json:"commit,omitempty" jsonschema:"an implementer's or planner's: the commit pushed to the branch"`
		Summary string `json:"summary" jsonschema:"what you did; a triager ends it with its decision"`
	}
)

type (
	contextIn struct {
		Task string   `json:"task" jsonschema:"the claimed plan's Task, whose clone in work/ is read"`
		Args []string `json:"args" jsonschema:"the words after context, such as get and sell-bread; -h shows them"`
	}
	checkIn struct {
		Task string `json:"task" jsonschema:"the claimed plan's Task, whose clone in work/ is read"`
	}
)

// tools are thopus mcp's tools, each reading where to look afresh.
type tools struct {
	env    outside.Env
	source func() (outside.Source, error)
	// dir is the client's folder, that of work/.
	dir string
}

// result is out as a tool's result; an error is the tool's, said to the
// caller, never a protocol error.
//
//nolint:unparam // the SDK's handler returns an error too
func result[O any](out O, err error) (*mcp.CallToolResult, O, error) {
	if err != nil {
		var zero O
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, zero,
			nil
	}
	return nil, out, nil
}

func (t tools) next(ctx context.Context, _ *mcp.CallToolRequest, in nextIn) (*mcp.CallToolResult,
	outside.NextResult, error) {
	src, err := t.source()
	if err != nil {
		return result(outside.NextResult{}, err)
	}
	return result(outside.Next(ctx, t.env, src, time.Duration(in.Wait)*time.Second))
}

func (t tools) claim(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	src, err := t.source()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Claim(ctx, t.env, src, in.Task, in.Session))
}

func (t tools) heartbeat(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	src, err := t.source()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Heartbeat(ctx, t.env, src, in.Task, in.Session))
}

func (t tools) release(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	src, err := t.source()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Release(ctx, t.env, src, in.Task, in.Session))
}

func (t tools) done(ctx context.Context, _ *mcp.CallToolRequest, in doneIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	src, err := t.source()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Done(ctx, t.env, src, in.Task, in.Session, in.Commit, in.Summary))
}

// context answers in text, as the command does. What an AI passes here can come
// from words that strangers wrote, so nothing outside the clone is read.
func (t tools) context(_ context.Context, _ *mcp.CallToolRequest, in contextIn) (*mcp.CallToolResult, any, error) {
	clone, err := outside.OpenWork(t.dir, in.Task)
	if err != nil {
		return result[any](nil, err)
	}
	defer func() { _ = clone.Close() }()
	var said strings.Builder
	code := contextcli.CLI{Program: program, Root: clone}.Main(in.Args, &said, &said)
	return &mcp.CallToolResult{IsError: code != 0, Content: []mcp.Content{&mcp.TextContent{Text: said.String()}}}, nil, nil
}

func (t tools) check(_ context.Context, _ *mcp.CallToolRequest, in checkIn) (*mcp.CallToolResult, outside.PlanCheck,
	error) {
	clone, err := outside.OpenWork(t.dir, in.Task)
	if err != nil {
		return result(outside.PlanCheck{}, err)
	}
	defer func() { _ = clone.Close() }()
	return result(outside.CheckPlan(clone))
}

// runContext is thopus context in folder, and returns the exit code.
func runContext(folder string, args []string, out, errOut io.Writer) int {
	root, err := os.OpenRoot(folder)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "thopus context: %v\n", err)
		return 1
	}
	defer func() { _ = root.Close() }()
	return contextcli.CLI{Program: program, Root: root}.Main(args, out, errOut)
}

// errWrong is a plan that thopus check refuses.
var errWrong = errors.New("the operator would refuse this plan: put right what is wrong, and check again")

// check is thopus check, of task's clone under dir, or of dir itself.
func check(dir, task string, out io.Writer) error {
	open := os.OpenRoot
	if task != "" {
		open = func(dir string) (*os.Root, error) { return outside.OpenWork(dir, task) }
	}
	clone, err := open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = clone.Close() }()
	res, err := outside.CheckPlan(clone)
	if err != nil {
		return err
	}
	for _, w := range res.Wrong {
		if _, err := fmt.Fprintln(out, w); err != nil {
			return err
		}
	}
	if len(res.Wrong) > 0 {
		return errWrong
	}
	_, err = fmt.Fprintln(out, res.Says)
	return err
}

// ToolNames are thopus mcp's tools: no merge among them.
var ToolNames = []string{"thopus_next", "thopus_claim", "thopus_heartbeat", "thopus_release", "thopus_done",
	"thopus_context", "thopus_check"}

// mcpServer is thopus mcp's server.
func mcpServer(t tools) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "thopus", Version: buildinfo.Version}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[0], Description: "Returns the operator's open offers to your " +
		"account, each with its work order. With wait it waits for one, so call it again instead of sleeping."}, t.next)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[1], Description: "Your first call on an offer: claims the Task " +
		"for your session, and clones its branch into work/<task>. Work only when it says held."}, t.claim)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[2], Description: "Renews your claim when under half its lease is " +
		"left. Call it when half the lease passed without a thopus call."}, t.heartbeat)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[3], Description: "Gives your claim up: the operator offers the " +
		"run again."}, t.release)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[4], Description: "Ends your turn: a planner's, an implementer's " +
		"or a spec writer's pushed commit and summary, or a triager's summary ending with its decision as JSON."}, t.done)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[5], Description: "Asks the context of the app you plan a question, " +
		"as thopus context does in your clone. Use it where PLANNER.md says thopus-agent context."}, t.context)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[6], Description: "Says what is wrong with the plan in your clone, " +
		"as far as the files tell. Call it before thopus_done; it changes nothing."}, t.check)
	return s
}

// serveMCP serves thopus mcp over stdin and stdout until the client goes.
func serveMCP(ctx context.Context, t tools, d deps) error {
	err := mcpServer(t).Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(d.stdin),
		Writer: nopWriteCloser{d.stdout}})
	if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
