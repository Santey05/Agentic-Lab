package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const validLessonCode = "package lesson\n\nfunc IsIncome(kopecks int64) bool { return kopecks > 0 }\n"

func writeFixture(t *testing.T) string {
	root := fixture(t)
	if err := os.MkdirAll(filepath.Join(root, "work", "agent-output", "lesson-03"), 0700); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLessonSourcePolicy(t *testing.T) {
	if err := validateLessonCode(validLessonCode); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		"package lesson; import \"os\"; func IsIncome(kopecks int64) bool { return kopecks > 0 }",
		validLessonCode + "func init() {}",
		strings.Replace(validLessonCode, "kopecks > 0", "kopecks >= 0", 1),
		strings.Replace(validLessonCode, "kopecks > 0", "other()", 1),
		strings.Replace(validLessonCode, "int64", "string", 1),
		strings.Replace(validLessonCode, "package lesson", "package main", 1),
		"package lesson; func IsIncome(kopecks int64) { }",
		"this is not Go",
	} {
		if err := validateLessonCode(source); err == nil {
			t.Fatal("unapproved source accepted")
		}
	}
}

func TestWritePolicyAndNoOverwrite(t *testing.T) {
	root := writeFixture(t)
	for _, path := range []string{"../candidate.go", "secrets/.env", "README.md", "work/agent-output/lesson-03/other.go"} {
		if err := writeLessonFile(root, writeArgs{Path: path, Content: validLessonCode}); err == nil {
			t.Fatal("unapproved path accepted")
		}
	}
	if err := writeLessonFile(root, writeArgs{Path: writePath, Content: strings.Repeat("x", 4097)}); err == nil {
		t.Fatal("oversized content accepted")
	}
	if err := writeLessonFile(root, writeArgs{Path: writePath, Content: validLessonCode}); err != nil {
		t.Fatal(err)
	}
	if err := writeLessonFile(root, writeArgs{Path: writePath, Content: validLessonCode + "\n"}); err == nil {
		t.Fatal("existing file overwritten")
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(writePath)))
	if err != nil || string(data) != validLessonCode {
		t.Fatal("original file changed", err)
	}
}

func TestWriteArgumentPolicy(t *testing.T) {
	for _, args := range []string{`{"path":"README.md","content":"x"}`, `{"path":"work/agent-output/lesson-03/candidate.go","content":"x","command":"anything"}`, `{} {}`, `not json`} {
		if _, err := decodeWrite(call{ID: "1", Type: "function", Function: function{Name: "write_lesson_file", Arguments: args}}); err == nil {
			t.Fatal("invalid write arguments accepted")
		}
	}
}

func TestMCPWriteStdio(t *testing.T) {
	root := writeFixture(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestMCPServerProcess$")
	command.Dir = root
	command.Env = append(os.Environ(), "AGENTIC_MCP_TEST_HELPER=1", "AGENTIC_MCP_TEST_WRITE=1")
	var stderr, trace bytes.Buffer
	command.Stderr = &stderr
	session, _, err := connectMCPTool(ctx, &mcp.CommandTransport{Command: command, MaxLineLength: maxResponse, TerminateDuration: time.Second}, &trace, "write_lesson_file")
	if err != nil {
		t.Fatal(err, stderr.String())
	}
	defer session.Close()
	// Ask the server directly, without the executor's argument guard.
	for _, args := range []map[string]any{
		{"path": "README.md", "content": validLessonCode},
		{"path": writePath, "content": validLessonCode + "func init() {}"},
		{"path": writePath, "content": validLessonCode, "command": "anything"},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "write_lesson_file", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatal("server must deny unsafe write", err)
		}
	}
	params := &mcp.CallToolParams{Name: "write_lesson_file", Arguments: map[string]any{"path": writePath, "content": validLessonCode}}
	result, err := session.CallTool(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	text, err := mcpText(result)
	if err != nil || !strings.Contains(text, writeMarker) {
		t.Fatal("MCP write did not succeed", err)
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(writePath)))
	if err != nil || string(data) != validLessonCode {
		t.Fatal("MCP did not create expected file", err)
	}
	result, err = session.CallTool(ctx, params)
	if err != nil || !result.IsError {
		t.Fatal("MCP allowed overwrite", err)
	}
}
