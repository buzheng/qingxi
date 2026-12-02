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
