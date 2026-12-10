package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestDiscoverInstallConfirmation(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	home := t.TempDir()
	m := screen{cfg: config{home: home, codex: filepath.Join(home, ".codex"), claude: filepath.Join(home, ".claude")},
		ctx: context.Background(), panel: remotePreviewPanel, width: 32, height: 12, panelScroll: 2}
	m.discovery.remote = remoteSkillPreview{
		discoveredSkill{Repo: "sample/skills", Path: "one/two/demo/SKILL.md", SkillName: "demo"},
		discoveryRevision, "# Reviewed content",
	}
	m.discovery.preview.content = "# Reviewed content"
	send := func(msg tea.Msg) tea.Cmd { next, cmd := m.Update(msg); m = next.(screen); return cmd }
	key := func(code rune) tea.Cmd { return send(tea.KeyPressMsg{Code: code}) }
	see := func(parts ...string) {
		t.Helper()
		content := ansi.Strip(m.View().Content)
		lines := strings.Split(content, "\n")
		if len(lines) > m.height {
			t.Fatalf("view exceeds terminal height: %s", content)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > m.width {
				t.Fatalf("line exceeds terminal width: %q", line)
			}
		}
		for _, part := range parts {
			if !strings.Contains(content, part) {
				t.Fatalf("missing %q:\n%s", part, content)
			}
		}
	}

	key('i')
	see("Choose target agent", "› Codex", "Claude Code", "Esc back")
	key(tea.KeyDown)
	key(tea.KeyEnter)
	see("Confirm installation", "Pinned", "sample/skills", "one/two/demo/", "SKILL.md", "GitHub CLI", "y install")
	key(tea.KeyEnd)
	see("Claude Code", "User destination", "demo", "y install")
	key(tea.KeyEnter)
	if m.discovery.request != nil {
		t.Fatal("Enter confirmed the install")
	}
	key(tea.KeyEscape)
	see("Choose target agent", "› Claude Code")
	key(tea.KeyEscape)
	if m.panel != remotePreviewPanel || m.panelScroll != 2 || m.discovery.request != nil {
		t.Fatalf("cancelling lost the preview: %+v", m)
	}
	send(tea.WindowSizeMsg{Width: 105, Height: 17})
	key('i')
	key(tea.KeyEnter)
	see(discoveryRevision, "User destination")
	content := strings.Join(strings.Fields(ansi.Strip(m.View().Content)), "")
	if !strings.Contains(content, filepath.Join(home, ".agents", "skills", "demo")) {
		t.Fatalf("missing shared Codex destination: %s", m.View().Content)
	}
	if key('y') == nil || m.discovery.request == nil {
		t.Fatal("y did not start the install")
	}
	see("Installing pinned skill")
	key(tea.KeyEscape)
	if m.panel != installConfirmPanel {
		t.Fatal("view closed while installation was running")
	}
	send(discoveryInstallResult{m.discovery.request, errors.New("fixture installer failed")})
	see("fixture installer failed", "y install")
	key('y')
	if send(discoveryInstallResult{request: m.discovery.request}) == nil || !m.busy || m.panel != dashboardPanel {
		t.Fatal("success did not refresh the inventory")
	}
	see("Installed demo · Pinned")
}
