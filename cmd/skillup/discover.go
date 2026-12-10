package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
)

type discoveredSkill struct {
	Repo, Path, SkillName, Description string
}

type remoteSkillPreview struct {
	skill              discoveredSkill
	revision, markdown string
}

func (s discoveredSkill) valid() bool {
	return repoName.MatchString(s.Repo) && fs.ValidPath(s.Path) && path.Base(s.Path) == "SKILL.md" &&
		!strings.ContainsRune(s.Path, '\\') && !strings.ContainsFunc(s.Path, unicode.IsControl)
}

func (s discoveredSkill) installed(rows []*skill) bool {
	return slices.ContainsFunc(rows, func(row *skill) bool {
		switch row.manager {
		case githubCLI, skillsLock, "Skillup":
			if row.githubPath != path.Dir(s.Path) {
				return false
			}
			repo, err := githubSource(row.source)
			return err == nil && strings.EqualFold(repo, s.Repo)
		default:
			return false
		}
	})
}

func searchGitHubSkills(ctx context.Context, query string) ([]discoveredSkill, error) {
	out, err := runGitHubCLI(ctx, nil, "skill", "search", "--json", "repo,path,skillName,description", "--", query)
	if err != nil {
		return nil, err
	}
	var results []discoveredSkill
	if err := json.Unmarshal(out, &results); err != nil {
		return nil, fmt.Errorf("GitHub CLI returned invalid skill search results: %w", err)
	}
	return slices.DeleteFunc(results, func(result discoveredSkill) bool { return !result.valid() }), nil
}

func previewGitHubSkill(ctx context.Context, skill discoveredSkill) (remoteSkillPreview, error) {
	if !skill.valid() {
		return remoteSkillPreview{}, errors.New("Invalid GitHub skill repository or path")
	}
	repo := "repos/" + skill.Repo
	out, err := runGitHubCLI(ctx, nil, "api", "--hostname", "github.com", repo+"/commits/HEAD", "--jq", ".sha")
	if err != nil {
		return remoteSkillPreview{}, err
	}
	revision := strings.TrimSpace(string(out))
	if !validOID(revision) {
		return remoteSkillPreview{}, errors.New("GitHub returned an invalid commit")
	}
	filePath := (&url.URL{Path: skill.Path}).EscapedPath()
	out, err = runGitHubCLI(ctx, nil, "api", "--hostname", "github.com", repo+"/contents/"+filePath+"?ref="+revision)
	if err != nil {
		return remoteSkillPreview{}, err
	}
	var file struct {
		Type, Encoding, Path string
		Content              []byte
	}
	if err := json.Unmarshal(out, &file); err != nil {
		return remoteSkillPreview{}, fmt.Errorf("GitHub returned an invalid SKILL.md response: %w", err)
	}
	if file.Type != "file" || file.Path != skill.Path || file.Encoding != "base64" || file.Content == nil {
		return remoteSkillPreview{}, errors.New("GitHub did not return the requested SKILL.md as a readable file")
	}
	return remoteSkillPreview{skill, revision, string(file.Content)}, nil
}

func runGitHubCLI(ctx context.Context, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = append(cmd.Environ(), "GH_HOST=github.com", "GH_PROMPT_DISABLED=1")
	cmd.Env = append(cmd.Env, env...)
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("Install GitHub CLI (gh) to use GitHub skills")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		message := strings.TrimSpace(string(exit.Stderr))
		lower := strings.ToLower(message)
		switch {
		case strings.Contains(lower, "rate limit"), strings.Contains(lower, "http 429"):
			return nil, errors.New("GitHub rate limit reached. Try again later.")
		case exit.ExitCode() == 4, strings.Contains(lower, "http 401"), strings.Contains(lower, "gh auth login"):
			return nil, errors.New("Sign in with gh auth login to use GitHub skills")
		case message != "":
			return nil, fmt.Errorf("GitHub CLI: %s", message)
		}
	}
	return out, err
}
