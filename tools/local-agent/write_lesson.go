package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const writePath = "work/agent-output/lesson-03/candidate.go"
const writeMarker = "AGENTIC-LAB-WRITE-03"

type writeArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func decodeWrite(c call) (writeArgs, error) {
	var args writeArgs
	if c.ID == "" || c.Type != "function" || c.Function.Name != "write_lesson_file" {
		return args, errors.New("unsupported write tool")
	}
	decoder := json.NewDecoder(strings.NewReader(c.Function.Arguments))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&args); err != nil {
		return args, errors.New("invalid write arguments")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || args.Path != writePath || len(args.Content) > 4096 {
		return args, errors.New("write outside lesson limits")
	}
	return args, nil
}

func ident(node ast.Expr, name string) bool {
	id, ok := node.(*ast.Ident)
	return ok && id.Name == name
}

// Accept only one pure expression function. This parses code; it never runs it.
func validateLessonCode(source string) error {
	f, err := parser.ParseFile(token.NewFileSet(), "candidate.go", source, 0)
	if err != nil || f.Name.Name != "lesson" || len(f.Decls) != 1 || len(f.Imports) != 0 || strings.Contains(source, "//go:") {
		return errors.New("unexpected lesson source")
	}
	fn, ok := f.Decls[0].(*ast.FuncDecl)
	if !ok || fn.Name.Name != "IsIncome" || fn.Recv != nil || fn.Type.TypeParams != nil || fn.Body == nil || len(fn.Body.List) != 1 {
		return errors.New("unexpected lesson function")
	}
	params, results := fn.Type.Params.List, fn.Type.Results
	if len(params) != 1 || len(params[0].Names) != 1 || params[0].Names[0].Name != "kopecks" || !ident(params[0].Type, "int64") || results == nil || len(results.List) != 1 || len(results.List[0].Names) != 0 || !ident(results.List[0].Type, "bool") {
		return errors.New("unexpected function signature")
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return errors.New("expected pure return")
	}
	expr, ok := ret.Results[0].(*ast.BinaryExpr)
	if !ok || expr.Op != token.GTR || !ident(expr.X, "kopecks") {
		return errors.New("expected positive amount comparison")
	}
	zero, ok := expr.Y.(*ast.BasicLit)
	if !ok || zero.Kind != token.INT || zero.Value != "0" {
		return errors.New("expected comparison with zero")
	}
	return nil
}

func writeLessonFile(root string, args writeArgs) error {
	if args.Path != writePath || len(args.Content) > 4096 {
		return errors.New("write outside lesson limits")
	}
	if err := validateLessonCode(args.Content); err != nil {
		return err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return errors.New("invalid project root")
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil || !strings.EqualFold(abs, resolved) {
		return errors.New("linked project root denied")
	}
	dirPath := abs
	for _, part := range []string{"", "work", "agent-output", "lesson-03"} {
		dirPath = filepath.Join(dirPath, part)
		info, err := os.Lstat(dirPath)
		if err != nil || !info.IsDir() {
			return errors.New("prepare the lesson output directory first")
		}
		reparse, err := isReparse(dirPath)
		if err != nil || reparse || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("linked output directory denied")
		}
	}
	dir, err := os.OpenRoot(dirPath)
	if err != nil {
		return errors.New("cannot open lesson directory")
	}
	defer dir.Close()
	f, err := dir.OpenFile("candidate.go", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("cannot create lesson file; existing files are never overwritten")
	}
	_, writeErr := io.WriteString(f, args.Content)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		return errors.New("write failed; inspect any partial lesson file before retrying")
	}
	return nil
}

func writeDefinition() map[string]any {
	return map[string]any{"type": "function", "function": map[string]any{
		"name": "write_lesson_file", "description": "Create one validated pure Go lesson file. Existing files are never overwritten.",
		"parameters": map[string]any{"type": "object", "properties": map[string]any{
			"path":    map[string]any{"type": "string", "enum": []string{writePath}},
			"content": map[string]any{"type": "string", "maxLength": 4096},
		}, "required": []string{"path", "content"}, "additionalProperties": false},
	}}
}

func newWriteServer(root string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "agentic-lab-one-file-writer", Version: "0.1.0"}, nil)
	definition := writeDefinition()["function"].(map[string]any)
	server.AddTool(&mcp.Tool{Name: "write_lesson_file", Description: definition["description"].(string), InputSchema: definition["parameters"]}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := decodeWrite(call{ID: "mcp", Type: "function", Function: function{Name: req.Params.Name, Arguments: string(req.Params.Arguments)}})
		if err == nil {
			err = writeLessonFile(root, args)
		}
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "write denied: " + err.Error()}}}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Created " + writePath + "; AST policy passed; source was not executed. Verification marker: " + writeMarker}}}, nil
	})
	return server
}

func serveWriteMCP(ctx context.Context, root string) error {
	return newWriteServer(root).Run(ctx, &mcp.StdioTransport{MaxLineLength: maxResponse})
}

func runWriteMCP(ctx context.Context, client *http.Client, root, model string, out io.Writer) error {
	executable, err := os.Executable()
	if err != nil {
		return errors.New("cannot locate fixed MCP executable")
	}
	command := exec.CommandContext(ctx, executable, "-mcp-server", "-write-lesson")
	command.Dir, command.Stderr = root, os.Stderr
	session, definition, err := connectMCPTool(ctx, &mcp.CommandTransport{Command: command, MaxLineLength: maxResponse, TerminateDuration: time.Second}, out, "write_lesson_file")
	if err != nil {
		return err
	}
	defer session.Close()
	goal := agentGoal{
		System: "You are a local Go developer in a constrained lesson. Call write_lesson_file exactly once. Its content must be valid Go source in package lesson, containing only func IsIncome(kopecks int64) bool { return kopecks > 0 }. No imports, init, other declarations, markdown fences or commands. After tool success, return the verification marker from the tool result. Never claim success without the tool. /no_think",
		User:   "Create the requested Go function at " + writePath + " using write_lesson_file.",
		Marker: writeMarker, Path: writePath, Action: "write",
	}
	return runAgentFor(ctx, client, "http://127.0.0.1:1234", model, out, definition, func(c call) (string, error) {
		if _, err := decodeWrite(c); err != nil {
			return "", err
		}
		fmt.Fprintln(out, "MCP tools/call:", c.Function.Name)
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: c.Function.Name, Arguments: json.RawMessage(c.Function.Arguments)})
		if err != nil {
			return "", errors.New("MCP write call failed")
		}
		return mcpText(result)
	}, goal)
}
