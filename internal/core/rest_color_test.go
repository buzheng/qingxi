package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRestBackgroundSettingsCompatibility(t *testing.T) {
	dir := t.TempDir()
	settings := `{"workMinutes":25,"restSeconds":180,"restPolicy":"skippable","language":"en"}`
	must(t, os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0600))
	e, err := Open(dir, time.Now, "en")
	must(t, err)
	if e.Settings.RestBackgroundColor != "#000000" || e.Settings.RestSeconds != 180 {
		t.Fatalf("settings: %+v", e.Settings)
	}
	s := e.Settings
	s.RestBackgroundColor = "#8aC123"
	must(t, e.UpdateSettings(s))
	reopened, err := Open(dir, time.Now, "en")
	must(t, err)
	if reopened.Settings.RestBackgroundColor != s.RestBackgroundColor {
		t.Fatalf("color not persisted: %q", reopened.Settings.RestBackgroundColor)
	}
	for _, bad := range []string{"", "#abc", "123456", "#12345678", "#xyz123", "#12345é"} {
		s.RestBackgroundColor = bad
		if err := e.UpdateSettings(s); err == nil {
			t.Fatalf("accepted invalid color %q", bad)
		}
	}
	reopened, err = Open(dir, time.Now, "en")
	must(t, err)
	if reopened.Settings.RestBackgroundColor != "#8aC123" {
		t.Fatal("invalid update changed persisted settings")
	}
}
