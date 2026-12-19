package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newReadServer(root string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "agentic-lab-read-only", Version: "0.1.0"}, nil)
	definition := readToolDefinition()["function"].(map[string]any)
	server.AddTool(&mcp.Tool{Name: "read_project_file", Description: definition["description"].(string), InputSchema: definition["parameters"]},
		func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			text, err := invoke(root, call{ID: "mcp", Type: "function", Function: function{Name: req.Params.Name, Arguments: string(req.Params.Arguments)}})
			if err != nil {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "read denied by server policy"}}}, nil
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
		})
	return server
}

func serveMCP(ctx context.Context, root string) error {
	// Stdout is exclusively for MCP JSON-RPC; diagnostics belong on stderr.
	return newReadServer(root).Run(ctx, &mcp.StdioTransport{MaxLineLength: maxResponse})
}

func connectReadMCP(ctx context.Context, transport mcp.Transport, out io.Writer) (*mcp.ClientSession, map[string]any, error) {
	return connectMCPTool(ctx, transport, out, "read_project_file")
}

func connectMCPTool(ctx context.Context, transport mcp.Transport, out io.Writer, expectedName string) (*mcp.ClientSession, map[string]any, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "agentic-lab-lesson-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, nil, errors.New("MCP initialization failed")
	}
	tools, err := session.ListTools(ctx, nil)
	if err != nil || tools == nil || len(tools.Tools) != 1 || tools.NextCursor != "" || tools.Tools[0].Name != expectedName || tools.Tools[0].InputSchema == nil {
		session.Close()
		return nil, nil, errors.New("unexpected MCP tools/list result")
	}
	tool := tools.Tools[0]
	definition := map[string]any{"type": "function", "function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.InputSchema}}
	fmt.Fprintln(out, "MCP INITIALIZED:", session.InitializeResult().ProtocolVersion)
	fmt.Fprintln(out, "MCP tools/list:", tool.Name)
	return session, definition, nil
}

func mcpText(result *mcp.CallToolResult) (string, error) {
	if result == nil || result.IsError || result.NeedsInput() || len(result.Content) != 1 {
		return "", errors.New("MCP tool did not return one successful text result")
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || text == nil || len(text.Text) > 4096 {
		return "", errors.New("unexpected MCP tool content")
	}
	return text.Text, nil
}

func invokeMCP(ctx context.Context, session *mcp.ClientSession, c call, out io.Writer) (string, error) {
	if _, err := callPath(c); err != nil {
		return "", err
	}
	fmt.Fprintln(out, "MCP tools/call:", c.Function.Name)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: c.Function.Name, Arguments: json.RawMessage(c.Function.Arguments)})
	if err != nil {
		return "", errors.New("MCP tools/call failed")
	}
	return mcpText(result)
}

func runMCP(ctx context.Context, client *http.Client, root, model string, out io.Writer) error {
	executable, err := os.Executable()
	if err != nil {
		return errors.New("cannot locate fixed MCP executable")
	}
	// Fixed executable and argument: neither is supplied by the model. No shell.
	command := exec.CommandContext(ctx, executable, "-mcp-server")
	command.Dir = root
	command.Stderr = os.Stderr
	transport := &mcp.CommandTransport{Command: command, MaxLineLength: maxResponse, TerminateDuration: time.Second}
	session, definition, err := connectReadMCP(ctx, transport, out)
	if err != nil {
		return err
	}
	defer session.Close()
	return runAgent(ctx, client, "http://127.0.0.1:1234", model, out, definition, func(c call) (string, error) { return invokeMCP(ctx, session, c, out) })
}
