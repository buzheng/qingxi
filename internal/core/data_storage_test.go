package core

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenPreservesExistingSettingsAndOtherFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "current")
	other := filepath.Join(root, "other")
	s := DefaultSettings()
	s.WorkMinutes, s.RestMessages = 25, "keep this message"
	must(t, (Store{dir}).Write("settings.json", s))
	must(t, (Store{dir}).Write("settings.json", s))
	must(t, (Store{other}).Write("settings.json", DefaultSettings()))
	must(t, os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("keep"), 0600))
	files := []string{filepath.Join(dir, "settings.json"), filepath.Join(dir, "settings.json.bak"), filepath.Join(dir, "extra.txt"), filepath.Join(other, "settings.json")}
	before := make([][]byte, len(files))
	for i, path := range files {
		var err error
		before[i], err = os.ReadFile(path)
		must(t, err)
	}
	e, err := Open(dir, time.Now, "en")
	must(t, err)
	if e.Settings.WorkMinutes != 25 || e.Settings.RestMessages != s.RestMessages {
		t.Fatalf("unexpected settings: %+v", e.Settings)
	}
	for i, path := range files {
		after, err := os.ReadFile(path)
		must(t, err)
		if !bytes.Equal(before[i], after) {
			t.Fatalf("file changed: %s", path)
		}
	}
}
