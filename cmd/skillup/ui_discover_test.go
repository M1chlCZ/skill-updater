package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestDiscoverPreservesResultsAndInventoryAcrossRequests(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	row := &skill{name: "local", status: modified, manager: githubCLI, source: "https://github.com/example/demo", githubPath: "a"}
	m := screen{ctx: context.Background(), width: 32, height: 12, rows: []*skill{row}, selected: row,
		filter: modified, search: newSearch()}
	m.search.SetValue("loc")
	send := func(msg tea.Msg) tea.Cmd { next, cmd := m.Update(msg); m = next.(screen); return cmd }
	key := func(code rune) tea.Cmd { return send(tea.KeyPressMsg{Code: code}) }
	see := func(parts ...string) {
		t.Helper()
		content := m.View().Content
		for _, line := range strings.Split(content, "\n") {
			if ansi.StringWidth(line) > m.width {
				t.Fatalf("content exceeds terminal width: %q", line)
			}
		}
		if len(strings.Split(content, "\n")) > m.height ||
			strings.NewReplacer("\x1b[7m", "", "\x1b[m", "").Replace(content) != ansi.Strip(content) {
			t.Fatalf("content exceeds height or contains ANSI: %s", content)
		}
		for _, part := range parts {
			if !strings.Contains(content, part) {
				t.Fatalf("missing %q:\n%s", part, content)
			}
		}
	}

	send(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	send(tea.PasteMsg{Content: "discover"})
	see("Discover Skills")
	key(tea.KeyEnter)
	send(tea.PasteMsg{Content: "demo"})
	if m.discovery.request != nil {
		t.Fatal("sent a query before Enter")
	}
	if key(tea.KeyEnter) == nil || m.discovery.request == nil {
		t.Fatal("Enter should send the query")
	}
	see("Searching GitHub", "Esc")
	first := discoveredSkill{Repo: "example/demo", Path: "a/SKILL.md", SkillName: "same", Description: "First description"}
	other := discoveredSkill{Repo: "example/demo", Path: "b/SKILL.md", SkillName: "same", Description: "Other description"}
	send(discoveryResult{request: m.discovery.request, query: "demo", results: []discoveredSkill{first, other}})
	see("same", "Installed", "example/demo", "a/SKILL.md", "First description")
	key(tea.KeyDown)
	see("b/SKILL.md", "Other description")
	if strings.Contains(m.View().Content, "Installed") {
		t.Fatal("a different path appeared installed")
	}
	key('/')
	send(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	send(tea.PasteMsg{Content: "limited"})
	key(tea.KeyEnter)
	send(discoveryResult{request: m.discovery.request, err: errors.New("GitHub rate limit reached")})
	see("rate limit", "b/SKILL.md")
	key(tea.KeyEnter)
	see("Fetching SKILL.md", "Esc")
	send(discoveryResult{request: m.discovery.request, preview: remoteSkillPreview{other, discoveryRevision, "# Remote preview\n\nRead-only body."}})
	see("SKILL.md", "Read-only body.")
	send(tea.WindowSizeMsg{Width: 105, Height: 17})
	see(discoveryRevision, "example/demo", "b/SKILL.md")
	key(tea.KeyEscape)
	see("b/SKILL.md")
	key(tea.KeyEnter)
	abandoned := m.discovery.request
	key(tea.KeyEscape)
	send(discoveryResult{request: abandoned, preview: remoteSkillPreview{other, discoveryRevision, "late"}})
	see("Skillup", "/ loc")
	if m.selected != row || m.filter != modified || m.discovery.request != nil {
		t.Fatalf("leaving discovery changed the inventory: %+v", m)
	}
}
