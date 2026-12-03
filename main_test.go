package main

import (
	"path/filepath"
	"testing"
)

func TestDataLocations(t *testing.T) {
	root := t.TempDir()
	if dir := dataLocation(root, ""); dir != filepath.Join(root, "app.qingxi") {
		t.Fatalf("default location: %q", dir)
	}
	if dir := dataLocation(root, "custom"); dir != "custom" {
		t.Fatalf("custom location: %q", dir)
	}
}

func TestConfigVersion(t *testing.T) {
	if v := configVersion(projectConfig); v == "" {
		t.Fatal("embedded mygo.json has no version")
	}
	if v := configVersion([]byte("not json")); v != "" {
		t.Fatalf("invalid config: %q", v)
	}
}
