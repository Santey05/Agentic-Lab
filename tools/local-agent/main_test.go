package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	// Keep all test files inside this project, rather than the OS temporary folder.
	dir, err := os.MkdirTemp(".", ".test-")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	if err := os.MkdirAll(filepath.Join(root, "lessons", "01-lm-studio"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(allowedPath)), []byte("Verification marker: "+marker), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestReadPolicy(t *testing.T) {
	root := fixture(t)
	if text, err := readAllowed(root, allowedPath); err != nil || !strings.Contains(text, marker) {
		t.Fatal("allowed read failed", err)
	}
	for _, path := range []string{"../secrets/.env", "secrets/.env", "samples/input.pdf", "AGENTS.md", "/etc/passwd", `C:\Windows\win.ini`, "lessons/01-lm-studio/../task.txt"} {
		if _, err := readAllowed(root, path); err == nil {
			t.Fatal("forbidden path accepted")
		}
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(allowedPath)), bytes.Repeat([]byte("x"), 4097), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readAllowed(root, allowedPath); err == nil {
		t.Fatal("oversized file accepted")
	}
}

func TestLinkedFileDenied(t *testing.T) {
	root := fixture(t)
	path := filepath.Join(root, filepath.FromSlash(allowedPath))
	other := filepath.Join(root, "other.txt")
	if err := os.WriteFile(other, []byte("do not read"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Skip("creating symbolic links is unavailable")
	}
	if _, err := readAllowed(root, allowedPath); err == nil {
		t.Fatal("linked file accepted")
	}
}

func TestInvalidCallsDenied(t *testing.T) {
	root := fixture(t)
	for _, c := range []call{
		{ID: "1", Type: "function", Function: function{Name: "shell", Arguments: `{}`}},
		{ID: "1", Type: "function", Function: function{Name: "read_project_file", Arguments: `{"path":"secrets/.env"}`}},
		{ID: "1", Type: "function", Function: function{Name: "read_project_file", Arguments: `{"path":"lessons/01-lm-studio/task.txt","command":"anything"}`}},
		{ID: "1", Type: "function", Function: function{Name: "read_project_file", Arguments: `{"path":"lessons/01-lm-studio/task.txt"} {}`}},
	} {
		if _, err := invoke(root, c); err == nil {
			t.Fatal("invalid call accepted")
		}
	}
}

func TestToolCycle(t *testing.T) {
	root := fixture(t)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
			t.Error("unexpected request")
		}
		var input struct {
			Messages []message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		answer := message{Role: "assistant", Content: marker}
		if requests == 1 {
			answer = message{Role: "assistant", ToolCalls: []call{{ID: "read-1", Type: "function", Function: function{Name: "read_project_file", Arguments: `{"path":"lessons/01-lm-studio/task.txt"}`}}}}
		} else {
			last := input.Messages[len(input.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "read-1" || !strings.Contains(last.Content, marker) {
				t.Error("tool result not returned to model")
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": answer}}})
	}))
	defer server.Close()
	var out bytes.Buffer
	if err := run(context.Background(), server.Client(), server.URL, root, "test-model", &out); err != nil {
		t.Fatal(err)
	}
	if requests != 2 || !strings.Contains(out.String(), "VERIFIED:") {
		t.Fatal("incomplete tool cycle")
	}
}

func TestInventedAnswerWithoutToolRejected(t *testing.T) {
	root := fixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message{Role: "assistant", Content: marker}}}})
	}))
	defer server.Close()
	if err := run(context.Background(), server.Client(), server.URL, root, "test-model", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "verified read-tool cycle") {
		t.Fatal("expected rejection of invented marker, got", err)
	}
}
