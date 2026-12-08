package main

import (
	"path/filepath"
	"testing"
)

func TestDefaultStorePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := defaultStorePath(), filepath.Join(home, ".harness", "storage", "storage.db"); got != want {
		t.Errorf("defaultStorePath %q, want %q", got, want)
	}
}

func TestTranscriptsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := transcriptsDir(), filepath.Join(home, ".harness", "transcripts"); got != want {
		t.Errorf("transcriptsDir %q, want %q", got, want)
	}
}
