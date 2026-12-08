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
	"io"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JairJosafath/thopus/internal/buildinfo"
	"github.com/JairJosafath/thopus/internal/outside"
)

// thopus mcp: the commands as MCP tools over stdio, for an agent that
// takes MCP tools. There is no merge tool: the operator merges.

// The tools' inputs.
type (
	nextIn  struct{}
	claimIn struct {
		Task    string `json:"task" jsonschema:"the Task, as thopus_next names it"`
		Session string `json:"session" jsonschema:"your session's name: one word, the same in every call"`
	}
	doneIn struct {
		Task    string `json:"task" jsonschema:"the Task, as thopus_next names it"`
		Session string `json:"session" jsonschema:"your session's name, as you claimed with"`
		Commit  string `json:"commit,omitempty" jsonschema:"an implementer's: the commit pushed to the Task's branch"`
		Summary string `json:"summary" jsonschema:"what you did; a triager ends it with its decision"`
	}
)

// tools are thopus mcp's tools, each reading the objects file afresh.
type tools struct {
	env     outside.Env
	objects func() (outside.Objects, error)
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

func (t tools) next(ctx context.Context, _ *mcp.CallToolRequest, _ nextIn) (*mcp.CallToolResult,
	outside.NextResult, error) {
	objs, err := t.objects()
	if err != nil {
		return result(outside.NextResult{}, err)
	}
	return result(outside.Next(ctx, t.env, objs))
}

func (t tools) claim(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	objs, err := t.objects()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Claim(ctx, t.env, objs, in.Task, in.Session))
}

func (t tools) heartbeat(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	objs, err := t.objects()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Heartbeat(ctx, t.env, objs, in.Task, in.Session))
}

func (t tools) release(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	objs, err := t.objects()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Release(ctx, t.env, objs, in.Task, in.Session))
}

func (t tools) done(ctx context.Context, _ *mcp.CallToolRequest, in doneIn) (*mcp.CallToolResult,
	outside.ClaimResult, error) {
	objs, err := t.objects()
	if err != nil {
		return result(outside.ClaimResult{}, err)
	}
	return result(outside.Done(ctx, t.env, objs, in.Task, in.Session, in.Commit, in.Summary))
}

// ToolNames are thopus mcp's tools: no merge among them.
var ToolNames = []string{"thopus_next", "thopus_claim", "thopus_heartbeat", "thopus_release", "thopus_done"}

// mcpServer is thopus mcp's server.
func mcpServer(env outside.Env, objects func() (outside.Objects, error)) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "thopus", Version: buildinfo.Version}, nil)
	t := tools{env: env, objects: objects}
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[0], Description: "Returns the operator's open offers to your " +
		"account, each with its work order."}, t.next)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[1], Description: "Your first call on an offer: claims the Task " +
		"for your session, and clones its branch into work/<task>. Work only when it says held."}, t.claim)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[2], Description: "Renews your claim when under half its lease is " +
		"left. Call it when half the lease passed without a thopus call."}, t.heartbeat)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[3], Description: "Gives your claim up: the operator offers the " +
		"run again."}, t.release)
	mcp.AddTool(s, &mcp.Tool{Name: ToolNames[4], Description: "Ends your turn: an implementer's or a spec " +
		"writer's pushed commit and summary, or a triager's summary ending with its decision as JSON."}, t.done)
	return s
}

// serveMCP serves thopus mcp over stdin and stdout until the client goes.
func serveMCP(ctx context.Context, env outside.Env, objects func() (outside.Objects, error), d deps) error {
	err := mcpServer(env, objects).Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(d.stdin),
		Writer: nopWriteCloser{d.stdout}})
	if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
