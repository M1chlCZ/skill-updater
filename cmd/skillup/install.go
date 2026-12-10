package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type installAgent struct {
	id, label string
}

var installAgents = [...]installAgent{
	{"codex", "Codex"},
	{"claude-code", "Claude Code"},
}

type githubInstall struct {
	preview     remoteSkillPreview
	agent       installAgent
	destination string
}

func planGitHubInstall(cfg config, preview remoteSkillPreview, agent installAgent) (githubInstall, error) {
	if !preview.skill.valid() || !validOID(preview.revision) {
		return githubInstall{}, errors.New("Invalid GitHub skill repository, path or commit")
	}
	name := path.Base(path.Dir(preview.skill.Path))
	if !validName(name) {
		return githubInstall{}, errors.New("GitHub CLI needs a named skill directory for installation")
	}

	// GitHub CLI uses the shared user directory for Codex and honors
	// CLAUDE_CONFIG_DIR for Claude Code.
	root := filepath.Join(cfg.home, ".agents", "skills")
	if agent.id == "claude-code" {
		root = filepath.Join(cfg.claude, "skills")
	}
	dest, err := filepath.Abs(filepath.Join(root, name))
	return githubInstall{preview, agent, dest}, err
}

func (p githubInstall) checkConflicts(cfg config) error {
	name := filepath.Base(p.destination)
	targets := []string{p.destination}
	if shared := filepath.Join(cfg.home, ".agents", "skills", name); shared != p.destination {
		targets = append(targets, shared)
	}
	if p.agent.id == "codex" {
		targets = append(targets, filepath.Join(cfg.codex, "skills", name))
	}
	for _, target := range targets {
		// A dangling symlink or an empty directory still claims this name.
		if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return fmt.Errorf("cannot check install target %s: %w", target, err)
			}
			return fmt.Errorf("install conflict: %s already exists", target)
		}
	}
	root := filepath.Dir(p.destination)
	if _, err := os.Lstat(filepath.Join(root, "SKILL.md")); err == nil {
		return fmt.Errorf("install conflict: %s is itself a skill directory", root)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lock, err := readLock(cfg.lock)
	if err != nil {
		return err
	}
	if lock != nil {
		if _, exists := lock.skills[name]; exists {
			return fmt.Errorf("install conflict: %q is recorded in %s", name, cfg.lock)
		}
	}
	return nil
}

func installGitHubSkill(ctx context.Context, cfg config, plan githubInstall) error {
	lock := filepath.Join(cfg.home, ".skillup.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return fmt.Errorf("cannot acquire update lock: %w", err)
	}
	defer os.Remove(lock)
	if err := plan.checkConflicts(cfg); err != nil {
		return err
	}

	root := filepath.Dir(plan.destination)
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root, ".skillup-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	// A private home keeps gh's shared lockfile writes out of the user's
	// inventory. Keep gh's usual authentication configuration available.
	stagedSkills := filepath.Join(stage, "skills")
	env := []string{"HOME=" + stage, "GH_CONFIG_DIR=" + githubConfigDir(cfg.home), "GH_FORCE_TTY="}
	preview := plan.preview
	selector := preview.skill.Path
	if strings.Contains(selector, "@") {
		// gh splits off the last @version before deciding this is a path.
		selector += "@" + preview.revision
	}
	if _, err := runGitHubCLI(ctx, env, "skill", "install", "--agent", plan.agent.id, "--scope", "user",
		"--pin", preview.revision, "--dir", stagedSkills, "--", preview.skill.Repo, selector); err != nil {
		return fmt.Errorf("install failed: %w", err)
	}

	staged := filepath.Join(stagedSkills, filepath.Base(plan.destination))
	row := &skill{path: staged}
	row.readInstallerMetadata()
	if row.manager != githubCLI || row.githubRef != preview.revision || row.githubPin != preview.revision ||
		!preview.skill.installed([]*skill{row}) {
		return errors.New("GitHub CLI install metadata does not match the reviewed skill and commit")
	}
	if err := plan.checkConflicts(cfg); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := publishInstall(staged, plan.destination); err != nil {
		return fmt.Errorf("cannot publish installed skill at %s: %w", plan.destination, err)
	}
	return nil
}

func githubConfigDir(home string) string {
	if dir := os.Getenv("GH_CONFIG_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(envPath("XDG_CONFIG_HOME", home, ".config"), "gh")
}
