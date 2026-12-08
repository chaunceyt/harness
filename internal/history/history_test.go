package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollapseSingleLine(t *testing.T) {
	display, pasted := Collapse("fix the build")
	if display != "fix the build" {
		t.Errorf("display %q", display)
	}
	if len(pasted) != 0 {
		t.Errorf("pasted %v", pasted)
	}
}

func TestCollapseMultiLine(t *testing.T) {
	task := "line one\nline two\nline three"
	display, pasted := Collapse(task)
	if want := "[Pasted text #1 +3 lines]"; display != want {
		t.Errorf("display %q, want %q", display, want)
	}
	pc, ok := pasted["1"]
	if !ok {
		t.Fatalf("pasted[1] missing: %v", pasted)
	}
	if pc.ID != 1 || pc.Type != PasteType || pc.Content != task {
		t.Errorf("pasted[1] = %+v", pc)
	}
}

func TestPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := Path(), filepath.Join(home, ".harness", "history.jsonl"); got != want {
		t.Errorf("Path %q, want %q", got, want)
	}
}

func TestAppendJSONLShape(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	rec := Record{
		Display:   "single line task",
		Timestamp: 1795041105598,
		Project:   "/sandbox/demo",
		SessionID: NewID(),
	}
	if err := Append(rec); err != nil {
		t.Fatalf("Append: %v", err)
	}
	raw, err := os.ReadFile(Path())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d lines: %q", len(lines), raw)
	}
	var prev int
	for i, key := range []string{`"display":`, `"pastedContents":`, `"timestamp":`, `"project":`, `"sessionId":`} {
		pos := strings.Index(lines[0], key)
		if pos < 0 {
			t.Fatalf("key %s absent", key)
		}
		if i > 0 && pos <= prev {
			t.Fatalf("key order broken at %s", key)
		}
		prev = pos
	}
	var decoded Record
	if err := json.Unmarshal([]byte(lines[0]), &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Display != rec.Display || decoded.PastedContents == nil || len(decoded.PastedContents) != 0 ||
		decoded.Timestamp != rec.Timestamp || decoded.Project != rec.Project || decoded.SessionID != rec.SessionID {
		t.Errorf("round-trip mismatch: %+v", decoded)
	}
}

func TestAppendAccumulates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	task := "a\nb"
	display, pasted := Collapse(task)
	rec := Record{Display: display, PastedContents: pasted, Timestamp: 1, Project: "/p", SessionID: NewID()}
	if err := Append(rec); err != nil {
		t.Fatalf("Append: %v", err)
	}
	rec2 := Record{Display: "second", Timestamp: 2, Project: "/p", SessionID: NewID()}
	if err := Append(rec2); err != nil {
		t.Fatalf("Append: %v", err)
	}
	raw, err := os.ReadFile(Path())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(lines))
	}
	var decoded Record
	if err := json.Unmarshal([]byte(lines[0]), &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if pc := decoded.PastedContents["1"]; pc.Content != task || pc.Type != PasteType {
		t.Errorf("pasted[1] = %+v", pc)
	}
}

func TestNewIDShape(t *testing.T) {
	id := NewID()
	if len(id) != 36 || id[14] != '4' {
		t.Errorf("NewID %q", id)
	}
	if NewID() == id {
		t.Error("NewID not unique")
	}
}
