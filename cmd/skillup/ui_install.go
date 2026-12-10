package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

const installKey = "i"

type discoveryInstall struct {
	agent, scroll int
	plan          githubInstall
	err           error
}

type discoveryInstallResult struct {
	request *discoveryRequest
	err     error
}

func (m screen) handleInstall(msg tea.KeyPressMsg) (screen, tea.Cmd) {
	if m.discovery.request != nil {
		return m, nil
	}
	d := &m.discovery.install
	width, height := m.size()
	if m.panel == installTargetPanel {
		switch msg.String() {
		case "esc":
			m.panel = remotePreviewPanel
		case "up":
			d.agent = max(0, d.agent-1)
		case "down":
			d.agent = min(len(installAgents)-1, d.agent+1)
		case "enter":
			if msg.IsRepeat || width < 19 || height < 5 {
				return m, nil
			}
			d.plan, d.err = planGitHubInstall(m.cfg, m.discovery.remote, installAgents[d.agent])
			if d.err == nil {
				m.panel, d.scroll = installConfirmPanel, 0
			}
		}
		return m, nil
	}
	switch msg.String() {
	case "n", "esc":
		m.panel, d.err = installTargetPanel, nil
	case "y":
		if !msg.IsRepeat && !m.busy && width >= 19 && height >= 4 {
			return m.startInstall()
		}
	default:
		_, view := m.installPage()
		switch msg.String() {
		case "home":
			view.GotoTop()
		case "end":
			view.GotoBottom()
		default:
			view, _ = view.Update(msg)
		}
		d.scroll = view.YOffset()
	}
	return m, nil
}

func (m screen) startInstall() (screen, tea.Cmd) {
	ctx, cancel := context.WithTimeout(m.ctx, 2*time.Minute)
	request := &discoveryRequest{cancel: cancel, label: "Installing pinned skill…"}
	m.discovery.request = request
	m.discovery.activity = newActivity()
	m.discovery.install.err = nil
	plan := m.discovery.install.plan
	return m, tea.Batch(m.discovery.activity.Tick, func() tea.Msg {
		return discoveryInstallResult{request, installGitHubSkill(ctx, m.cfg, plan)}
	})
}

func (m screen) finishInstall(result discoveryInstallResult) (screen, tea.Cmd) {
	if m.discovery.request == nil || result.request != m.discovery.request {
		return m, nil
	}
	m.discovery.request.cancel()
	m.discovery.request = nil
	if result.err != nil {
		m.discovery.install.err, m.discovery.install.scroll = result.err, 0
		return m, nil
	}
	name := filepath.Base(m.discovery.install.plan.destination)
	m.discovery.remote, m.discovery.preview = remoteSkillPreview{}, skillPreview{}
	m.discovery.install = discoveryInstall{}
	next, cmd := m.start(false)
	next.notice = fmt.Sprintf("Installed %s · Pinned", printable(name))
	if next.resumeSearch {
		var focus tea.Cmd
		next, focus = next.focusSearch()
		cmd = tea.Batch(cmd, focus)
	}
	return next, cmd
}

func (m screen) installPage() ([]string, viewport.Model) {
	width, height := m.size()
	width = min(width, panelMaxWidth)
	d := m.discovery.install
	headers := []string{panelTitle("Confirm installation")}
	switch {
	case m.discovery.request != nil:
		headers = append(headers, m.discovery.activity.View()+" "+m.discovery.request.label)
	case m.busy:
		headers = append(headers, accent("Esc back · Checking…"))
	default:
		headers = append(headers, accent("y install · Esc back"))
	}
	headers = append(headers, muted("↑/↓ scroll details"))

	preview := d.plan.preview
	details := []string{
		"Pinned to the reviewed commit.",
		"Repository  " + preview.skill.Repo,
		"Skill path  " + preview.skill.Path,
		"Commit  " + preview.revision,
		"Manager  " + githubCLI,
		"Agent  " + d.plan.agent.label,
		"User destination  " + d.plan.destination,
	}
	if d.err != nil {
		details = append([]string{d.err.Error(), ""}, details...)
	}
	view := viewport.New(viewport.WithWidth(width), viewport.WithHeight(max(0, height-len(headers))))
	view.SetContentLines(wrapLines(details, width))
	view.SetYOffset(d.scroll)
	return headers, view
}

func (m screen) installView() string {
	width, height := m.size()
	if width < 19 || height < 4 || m.panel == installTargetPanel && height < 5 {
		line := "Esc back"
		if m.discovery.request != nil {
			line = "Installing…"
		}
		return centeredPanel([]string{line}, width, height)
	}
	if m.panel == installTargetPanel {
		lines := []string{panelTitle("Choose target agent"), accent("↑/↓ choose · Enter · Esc back")}
		if width < 30 {
			lines[1] = accent("↑/↓ · ↵ · Esc back")
		}
		for index, agent := range installAgents {
			line := "  " + agent.label
			if index == m.discovery.install.agent {
				line = highlighted("› " + agent.label)
			}
			lines = append(lines, line)
		}
		if err := m.discovery.install.err; err != nil {
			lines = append(lines, wrapLines([]string{err.Error()}, min(width, panelMaxWidth))...)
		}
		return centeredPanel(lines, width, height)
	}
	lines, view := m.installPage()
	return centeredPanel(append(lines, strings.Split(view.View(), "\n")...), width, height)
}
