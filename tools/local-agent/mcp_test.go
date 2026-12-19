package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The child runs the same server implementation over real stdin/stdout pipes.
func TestMCPServerProcess(t *testing.T) {
	if os.Getenv("AGENTIC_MCP_TEST_HELPER") != "1" {
		return
	}
	root, err := os.Getwd()
	if err != nil {
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var serverErr error
	if os.Getenv("AGENTIC_MCP_TEST_WRITE") == "1" {
		serverErr = serveWriteMCP(ctx, root)
	} else {
		serverErr = serveMCP(ctx, root)
	}
	if serverErr != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestMCPReadStdio(t *testing.T) {
	root := fixture(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestMCPServerProcess$")
	command.Dir = root
	command.Env = append(os.Environ(), "AGENTIC_MCP_TEST_HELPER=1")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	var trace bytes.Buffer
	session, definition, err := connectReadMCP(ctx, &mcp.CommandTransport{Command: command, MaxLineLength: maxResponse, TerminateDuration: time.Second}, &trace)
	if err != nil {
		t.Fatal(err, stderr.String())
	}
	defer session.Close()
	schema, err := json.Marshal(definition)
	if err != nil || !bytes.Contains(schema, []byte(allowedPath)) || !strings.Contains(trace.String(), "MCP tools/list: read_project_file") {
		t.Fatal("tool schema not discovered")
	}
	c := call{ID: "read-1", Type: "function", Function: function{Name: "read_project_file", Arguments: `{"path":"lessons/01-lm-studio/task.txt"}`}}
	text, err := invokeMCP(ctx, session, c, &trace)
	if err != nil || !strings.Contains(text, marker) {
		t.Fatal("MCP read failed", err)
	}
	// Bypass the client policy deliberately to verify that the server enforces it too.
	for _, args := range []map[string]any{
		{"path": "secrets/.env"},
		{"path": "../outside.txt"},
		{"path": allowedPath, "command": "not permitted"},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_project_file", Arguments: args})
		if err != nil {
			t.Fatal("expected a tool error result, got protocol error", err)
		}
		if !result.IsError {
			t.Fatal("server accepted forbidden arguments")
		}
		if _, err := mcpText(result); err == nil {
			t.Fatal("tool error treated as success")
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "shell", Arguments: map[string]any{}})
	if err == nil && (result == nil || !result.IsError) {
		t.Fatal("unknown tool accepted")
	}
}

func TestMCPResultValidation(t *testing.T) {
	for _, result := range []*mcp.CallToolResult{
		nil,
		{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: marker}}},
		{Content: []mcp.Content{}},
		{Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat("x", 4097)}}},
	} {
		if _, err := mcpText(result); err == nil {
			t.Fatal("invalid MCP result accepted")
		}
	}
}
