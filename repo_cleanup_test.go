package main

import (
	"os"
	"strings"
	"testing"
)

func TestRepoCleanup_RemovesPythonArtifactsAndLegacyDocs(t *testing.T) {
	removedFiles := []string{
		"main.py",
		"pyproject.toml",
		"uv.lock",
		".python-version",
	}

	for _, path := range removedFiles {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("expected %s to be removed", path)
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat %s: %v", path, err)
		}
	}

	readmeBytes, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readme := string(readmeBytes)
	for _, needle := range []string{"main.py", "uv run", "bleak", "pynput", "Markov"} {
		if strings.Contains(readme, needle) {
			t.Fatalf("README.md still contains legacy reference %q", needle)
		}
	}

	gitignoreBytes, err := os.ReadFile(".gitignore")
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	gitignore := string(gitignoreBytes)
	for _, needle := range []string{"__pycache__", "*.py[oc]", ".venv", "*.egg-info", "wheels/"} {
		if strings.Contains(gitignore, needle) {
			t.Fatalf(".gitignore still contains Python-era ignore %q", needle)
		}
	}
}
