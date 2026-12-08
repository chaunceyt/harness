// Package history tracks operator task submissions in an append-only JSONL
// artifact at ~/.harness/history.jsonl. Each record captures one submitted
// task: display text (multi-line submissions collapse to a paste
// placeholder), retained pasted content, submission timestamp, project
// directory, and session identifier. Records are never rewritten.
package history

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PasteType is the content kind recorded in pastedContents.
const PasteType = "text"

// PastedContent retains one pasted block referenced from Record.Display.
type PastedContent struct {
	ID      int    `json:"id"`
	Type    string `json:"type"`
	Content string `json:"content"`
}

// Record is one history line. Field order fixes the on-disk key order:
// the conversational fields lead; invocation provenance follows.
type Record struct {
	Display        string                   `json:"display"`
	PastedContents map[string]PastedContent `json:"pastedContents"`
	Timestamp      int64                    `json:"timestamp"`
	Project        string                   `json:"project"`
	SessionID      string                   `json:"sessionId"`
	Vector         string                   `json:"vector"` // task|workflow|compete|orchestrate
	Mode           string                   `json:"mode"`
	Judge          bool                     `json:"judge"`
	Plan           string                   `json:"plan,omitempty"`
}

// Collapse renders a submitted task for history storage. Single-line tasks
// stay literal; multi-line submissions collapse wholesale into a paste
// placeholder with the full text retained under pastedContents.
func Collapse(task string) (string, map[string]PastedContent) {
	if lines := strings.Split(task, "\n"); len(lines) > 1 {
		return fmt.Sprintf("[Pasted text #1 +%d lines]", len(lines)), map[string]PastedContent{
			"1": {ID: 1, Type: PasteType, Content: task},
		}
	}
	return task, map[string]PastedContent{}
}

// Path is the history artifact location: ~/.harness/history.jsonl. Empty if
// no home directory resolves.
func Path() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".harness", "history.jsonl")
}

// Append appends one record as a single JSONL line. Separate invocations
// share the file: each record is one O_APPEND write, so lines do not
// interleave in practice.
func Append(r Record) error {
	path := Path()
	if path == "" {
		return fmt.Errorf("history: no home directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("history: prepare directory: %w", err)
	}
	if r.PastedContents == nil {
		r.PastedContents = map[string]PastedContent{}
	}
	line, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("history: encode record: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("history: open: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return fmt.Errorf("history: write: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("history: close: %w", err)
	}
	return nil
}

// NewID returns a random session identifier (UUIDv4 shape).
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("history: id: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
