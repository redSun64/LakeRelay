package charts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestChartTemplatesUseLFAndNormalizedChecksum guards against CRLF line
// endings changing checksum/config and triggering unintended Dagster/Studio
// rollouts, and verifies every checksum annotation normalizes CR before hashing.
func TestChartTemplatesUseLFAndNormalizedChecksum(t *testing.T) {
	root := filepath.Join("lakerelay", "templates")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read chart templates: %v", err)
	}
	checksumFiles := map[string]bool{
		"dagster-code.yaml":      false,
		"dagster-daemon.yaml":    false,
		"dagster-webserver.yaml": false,
		"studio-deployment.yaml": false,
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		path := filepath.Join(root, e.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(raw), "\r") {
			t.Fatalf("%s contains CR characters; chart files must use LF line endings", path)
		}
		text := string(raw)
		if strings.Contains(text, "checksum/config:") {
			if !strings.Contains(text, `checksum/config: {{ include (print $.Template.BasePath "/configmap.yaml") . | replace "\r" "" | sha256sum }}`) {
				t.Fatalf("%s checksum/config must normalize CR before hashing", path)
			}
			if _, ok := checksumFiles[e.Name()]; !ok {
				t.Fatalf("unexpected template with checksum/config: %s", e.Name())
			}
			checksumFiles[e.Name()] = true
		}
	}
	for name, found := range checksumFiles {
		if !found {
			t.Fatalf("expected checksum/config in %s", name)
		}
	}
}
