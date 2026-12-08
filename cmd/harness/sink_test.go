package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestConsoleSinkToolResultDisplay(t *testing.T) {
	var out, diag bytes.Buffer
	c := &consoleSink{out: &out, diag: &diag}

	c.OnToolCall("fs_read", []byte(`{"path":"/tmp/secret.txt"}`))
	c.OnToolResult("fs_read", "line one\nline two", false)

	got := diag.String()
	if !strings.Contains(got, `--> fs_read {"path":"/tmp/secret.txt"}`) {
		t.Errorf("call line missing filename: %q", got)
	}
	if strings.Contains(got, "line one") {
		t.Errorf("fs_read contents leaked to console: %q", got)
	}
	if !strings.Contains(got, "<-- fs_read\n") {
		t.Errorf("fs_read completion line missing: %q", got)
	}

	c.OnToolCall("fs_search", []byte(`{"pattern":"foo"}`))
	c.OnToolResult("fs_search", "a.go:1: foo\nb.go:2: foo", false)
	if strings.Contains(diag.String(), "a.go:1") {
		t.Errorf("fs_search contents leaked to console: %q", diag.String())
	}
	if !strings.Contains(diag.String(), "<-- fs_search\n") {
		t.Errorf("fs_search completion line missing: %q", diag.String())
	}

	c.OnToolResult("shell_exec", "exit output", true)
	if !strings.Contains(diag.String(), "<-- shell_exec [error]") {
		t.Errorf("error marker missing: %q", diag.String())
	}
	if strings.Contains(diag.String(), "exit output") {
		t.Errorf("error result contents leaked to console: %q", diag.String())
	}
}
