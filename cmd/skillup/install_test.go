package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallGitHubSkill(t *testing.T) {
	for _, scenario := range []string{"pinned", "target collision", "shared symlink", "collision during install", "installer error", "wrong revision"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			home := t.TempDir()
			cfg := config{home: home, codex: filepath.Join(home, ".codex"), claude: filepath.Join(home, "claude-custom"),
				lock: filepath.Join(home, ".agents", ".skill-lock.json")}
			t.Setenv("GH_CONFIG_DIR", filepath.Join(home, "gh-config"))
			t.Setenv("INSTALL_LOG", filepath.Join(home, "argv"))
			t.Setenv("INSTALL_SCENARIO", scenario)

			preview := remoteSkillPreview{
				skill:    discoveredSkill{Repo: "sample/skills", Path: "group@one/skills/demo/SKILL.md", SkillName: "display-name"},
				revision: discoveryRevision, markdown: "# Reviewed version",
			}
			plan, err := planGitHubInstall(cfg, preview, installAgents[1])
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(cfg.claude, "skills", "demo")
			if plan.destination != want {
				t.Fatalf("destination = %s, want %s", plan.destination, want)
			}
			t.Setenv("INSTALL_DESTINATION", want)
			shared := filepath.Join(home, ".agents", "skills", "demo")
			switch scenario {
			case "target collision":
				write(t, filepath.Join(want, "SKILL.md"), "existing")
			case "shared symlink":
				if err := os.MkdirAll(filepath.Dir(shared), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(home, "missing"), shared); err != nil {
					t.Fatal(err)
				}
			}
			write(t, cfg.lock, `{"version":3,"skills":{}}`)
			bin := t.TempDir()
			fake := filepath.Join(bin, "gh")
			write(t, fake, fmt.Sprintf(`#!/bin/sh
set -eu
[ "$GH_HOST" = github.com ]
[ "$GH_PROMPT_DISABLED" = 1 ]
[ "$GH_CONFIG_DIR" = "%s/gh-config" ]
[ "$HOME" != "%s" ]
printf '%%s\n' "$@" > "$INSTALL_LOG"
[ "$1 $2 $3 $4 $5 $6 $7 $8" = "skill install --agent claude-code --scope user --pin %s" ]
[ "$9" = "--dir" ]
stage="${10}/demo"
[ "${11}" = -- ]
[ "${12}" = sample/skills ]
[ "${13}" = group@one/skills/demo/SKILL.md@%s ]
mkdir -p "$stage" "$HOME/.agents"
echo ephemeral > "$HOME/.agents/.skill-lock.json"
echo partial > "$stage/partial"
if [ "$INSTALL_SCENARIO" = "installer error" ]; then
	echo 'fixture installer failed' >&2
	exit 1
fi
if [ "$INSTALL_SCENARIO" = "collision during install" ]; then
	mkdir -p "$INSTALL_DESTINATION"
	echo existing > "$INSTALL_DESTINATION/SKILL.md"
fi
ref=%s
if [ "$INSTALL_SCENARIO" = "wrong revision" ]; then
	ref=0123456789012345678901234567890123456789
fi
cat > "$stage/SKILL.md" <<YAML
---
name: demo
metadata:
  github-repo: https://github.com/sample/skills
  github-path: group@one/skills/demo
  github-ref: "$ref"
  github-pinned: "%s"
  github-tree-sha: "1111111111111111111111111111111111111111"
---
# Reviewed version
YAML
`, home, home, discoveryRevision, discoveryRevision, discoveryRevision, discoveryRevision))
			if err := os.Chmod(fake, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			err = installGitHubSkill(ctx, cfg, plan)
			if scenario == "pinned" {
				if err != nil {
					t.Fatal(err)
				}
				rows, _, err := inventory(ctx, cfg)
				if err != nil || len(rows) != 1 || rows[0].status != "Pinned" || rows[0].manager != githubCLI ||
					rows[0].githubPin != discoveryRevision || !preview.skill.installed(rows) {
					t.Fatalf("inventory = %+v, %v", rows, err)
				}
			} else {
				wantError := map[string]string{
					"target collision": want, "shared symlink": shared, "collision during install": want,
					"installer error": "fixture installer failed", "wrong revision": "metadata",
				}[scenario]
				if err == nil || !strings.Contains(err.Error(), wantError) {
					t.Fatalf("error = %v, want %q", err, wantError)
				}
				if scenario == "target collision" || scenario == "shared symlink" {
					if _, err := os.Lstat(os.Getenv("INSTALL_LOG")); !os.IsNotExist(err) {
						t.Fatalf("installer ran after a collision: %v", err)
					}
				}
				if scenario == "target collision" || scenario == "collision during install" {
					content, err := os.ReadFile(filepath.Join(want, "SKILL.md"))
					if err != nil || strings.TrimSpace(string(content)) != "existing" {
						t.Fatalf("existing install changed: %q, %v", content, err)
					}
				} else if _, err := os.Lstat(want); !os.IsNotExist(err) {
					t.Fatalf("unsuccessful installation created %s: %v", want, err)
				}
			}
			if raw, err := os.ReadFile(cfg.lock); err != nil || string(raw) != `{"version":3,"skills":{}}` {
				t.Fatalf("shared lock changed: %q, %v", raw, err)
			}
			if files, _ := filepath.Glob(filepath.Join(filepath.Dir(want), ".skillup-install-*")); len(files) != 0 {
				t.Fatalf("temporary files remain: %v", files)
			}
		})
	}
}
