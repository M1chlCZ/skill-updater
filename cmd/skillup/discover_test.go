package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const discoveryRevision = "a2e5290fb623f189fd78b631d755e295a454ee42"

func TestGitHubDiscoveryUsesExactPathAtCommit(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "gh"), `#!/bin/sh
set -eu
[ "$GH_HOST" = github.com ]
[ "$GH_PROMPT_DISABLED" = 1 ]
case "$*" in
  'skill search --json repo,path,skillName,description -- --example query')
    printf '%s\n' '[{"repo":"example/skills","path":"one #/SKILL.md","skillName":"demo","description":"Example"}, {"repo":"another/skills","path":"other/SKILL.md","skillName":"demo"}]' ;;
  'api --hostname github.com repos/example/skills/commits/HEAD --jq .sha')
    echo `+discoveryRevision+` ;;
  'api --hostname github.com repos/example/skills/contents/one%20%23/SKILL.md?ref=`+discoveryRevision+`')
    echo '{"type":"file","encoding":"base64","path":"one #/SKILL.md","content":"IyBQcmV2aWV3Cg=="}' ;;
  'skill search --json repo,path,skillName,description -- empty')
    echo '[]' ;;
  'skill search --json repo,path,skillName,description -- limited')
    echo 'HTTP 403: API rate limit exceeded' >&2
    exit 1 ;;
  'skill search --json repo,path,skillName,description -- login')
    exit 4 ;;
  *)
    echo 'Unexpected gh arguments' >&2
    exit 1 ;;
esac
`)
	if err := os.Chmod(filepath.Join(dir, "gh"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	t.Setenv("PATH", dir)
	t.Setenv("GH_HOST", "example.ghe.com")
	results, err := searchGitHubSkills(ctx, "--example query")
	if err != nil || len(results) != 2 || results[0].Path != "one #/SKILL.md" ||
		results[0].Description != "Example" || results[1].Repo != "another/skills" {
		t.Fatalf("search = %+v, %v", results, err)
	}
	preview, err := previewGitHubSkill(ctx, results[0])
	if err != nil || preview.revision != discoveryRevision || preview.markdown != "# Preview\n" {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	if results, err := searchGitHubSkills(ctx, "empty"); err != nil || len(results) != 0 {
		t.Fatalf("empty search = %+v, %v", results, err)
	}
	for query, want := range map[string]string{"limited": "rate limit", "login": "gh auth login"} {
		if _, err := searchGitHubSkills(ctx, query); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s search error = %v", query, err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := searchGitHubSkills(ctx, "demo"); err == nil || !strings.Contains(err.Error(), "Install GitHub CLI") {
		t.Fatalf("missing gh error = %v", err)
	}
}

func TestDiscoveryInstalledMatchesRepositoryAndPath(t *testing.T) {
	rows := []*skill{
		{name: "local-name", manager: githubCLI, source: "https://github.com/Example/Skills", githubPath: "a/demo"},
		{name: "demo", manager: githubCLI, source: "https://org.ghe.com/example/skills", githubPath: "b/demo"},
		{name: "demo", manager: "Unknown", source: "https://github.com/example/skills", githubPath: "c/demo"},
	}
	for _, test := range []struct {
		repo, path string
		want       bool
	}{
		{"example/skills", "a/demo/SKILL.md", true},
		{"example/other", "a/demo/SKILL.md", false},
		{"example/skills", "a/Demo/SKILL.md", false},
		{"example/skills", "b/demo/SKILL.md", false},
		{"example/skills", "c/demo/SKILL.md", false},
	} {
		result := discoveredSkill{SkillName: "demo", Repo: test.repo, Path: test.path}
		if result.installed(rows) != test.want {
			t.Errorf("%s %s: wanted Installed=%t", test.repo, test.path, test.want)
		}
	}
}
