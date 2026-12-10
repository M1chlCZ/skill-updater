package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

type discoveryState struct {
	input         textinput.Model
	query         string
	results       []discoveredSkill
	index, scroll int
	request       *discoveryRequest
	activity      spinner.Model
	err           error
	remote        remoteSkillPreview
	preview       skillPreview
	install       discoveryInstall
}

type discoveryRequest struct {
	cancel context.CancelFunc
	label  string
}

type discoveryResult struct {
	request *discoveryRequest
	query   string
	results []discoveredSkill
	preview remoteSkillPreview
	err     error
}

func (m screen) openDiscovery() (screen, tea.Cmd) {
	m.panel = discoverPanel
	m.preview = skillPreview{}
	m.discovery.input = newSearch()
	m.discovery.input.Placeholder = "Search GitHub"
	width, _ := m.size()
	resizeInput(&m.discovery.input, max(1, min(width, panelMaxWidth)-3))
	m.discovery.input.SetValue(m.discovery.query)
	cmd := m.discovery.input.Focus()
	return m, cmd
}

func (m screen) closeDiscovery() (screen, tea.Cmd) {
	if m.discovery.request != nil {
		m.discovery.request.cancel()
		m.discovery.request = nil
	}
	m.discovery.input.Blur()
	m.discovery.err = nil
	m.panel = dashboardPanel
	if m.resumeSearch {
		return m.focusSearch()
	}
	return m, nil
}

func (m screen) editDiscovery(msg tea.Msg) (screen, tea.Cmd) {
	var cmd tea.Cmd
	m.discovery.input, cmd = m.discovery.input.Update(msg)
	return m, cmd
}

func (m screen) handleDiscovery(msg tea.KeyPressMsg) (screen, tea.Cmd) {
	d := &m.discovery
	key := msg.String()
	if key == "esc" {
		return m.closeDiscovery()
	}
	if d.request != nil {
		return m, nil
	}
	if d.input.Focused() {
		if key != "enter" {
			return m.editDiscovery(msg)
		}
		if query := strings.TrimSpace(d.input.Value()); query != "" && !msg.IsRepeat {
			return m.startDiscovery(query, discoveredSkill{})
		}
		return m, nil
	}
	switch key {
	case "/":
		cmd := d.input.Focus()
		return m, cmd
	case "enter":
		if len(d.results) > 0 && !msg.IsRepeat {
			return m.startDiscovery("", d.results[d.index])
		}
	case "up", "down":
		if len(d.results) > 0 {
			delta := 1
			if key == "up" {
				delta = -1
			}
			d.index = min(len(d.results)-1, max(0, d.index+delta))
			d.scroll = 0
		}
	case "pgup", "pgdown", "home", "end":
		_, view := m.discoveryPage()
		switch key {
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

func (m screen) startDiscovery(query string, result discoveredSkill) (screen, tea.Cmd) {
	ctx, cancel := context.WithTimeout(m.ctx, time.Minute)
	request := &discoveryRequest{cancel: cancel, label: "Fetching SKILL.md…"}
	if query != "" {
		request.label = "Searching GitHub…"
	}
	m.discovery.request, m.discovery.err = request, nil
	m.discovery.input.Blur()
	m.discovery.activity = newActivity()
	return m, tea.Batch(m.discovery.activity.Tick, func() tea.Msg {
		msg := discoveryResult{request: request, query: query}
		if query != "" {
			msg.results, msg.err = searchGitHubSkills(ctx, query)
		} else {
			msg.preview, msg.err = previewGitHubSkill(ctx, result)
		}
		return msg
	})
}

func (m screen) finishDiscovery(msg discoveryResult) screen {
	d := &m.discovery
	if d.request == nil || msg.request != d.request {
		return m
	}
	d.request.cancel()
	d.request, d.err = nil, msg.err
	if msg.err != nil {
		return m
	}
	if msg.query != "" {
		d.query, d.results, d.index, d.scroll = msg.query, msg.results, 0, 0
		return m
	}
	d.remote = msg.preview
	d.preview = skillPreview{markdown: msg.preview.markdown, loaded: true}
	width, _ := m.size()
	d.preview.render(min(width, panelMaxWidth))
	m.panel, m.panelScroll = remotePreviewPanel, 0
	return m
}

func (m screen) discoveryPage() ([]string, viewport.Model) {
	d := m.discovery
	width, height := m.size()
	width = min(width, panelMaxWidth)
	lines := []string{panelTitle(discoverCommand.label), strings.TrimRight(d.input.View(), " ")}
	switch {
	case d.request != nil:
		lines = append(lines, accent("Esc back"), d.activity.View()+" "+d.request.label)
	case d.input.Focused():
		lines = append(lines, accent("Enter search · Esc back"))
	case len(d.results) > 0:
		lines = append(lines, accent("/ search · ↵ preview · Esc back"), muted("↑/↓ result · PgUp/PgDn scroll"))
	default:
		lines = append(lines, accent("/ search · Esc back"))
	}
	if d.err != nil {
		message := wrapLines([]string{d.err.Error()}, width)
		lines = append(lines, message[:min(len(message), max(1, height-len(lines)-5))]...)
	}
	var details []string
	switch {
	case len(d.results) > 0:
		result := d.results[d.index]
		lines = append(lines, muted(fmt.Sprintf("%d/%d · %s", d.index+1, len(d.results), printable(d.query))))
		name := result.SkillName
		if name == "" {
			name = result.Path
		}
		details = []string{name, result.Repo, result.Path}
		if result.installed(m.rows) {
			details = append(details, "Installed")
		}
		if result.Description != "" {
			details = append(details, "", result.Description)
		}
	case d.query != "":
		details = []string{"No skills found for " + d.query}
	}
	view := viewport.New(viewport.WithWidth(width), viewport.WithHeight(max(0, height-len(lines))))
	view.SetContentLines(wrapLines(details, width))
	view.SetYOffset(d.scroll)
	return lines, view
}

func (m screen) discoveryView() string {
	width, height := m.size()
	if height < 3 {
		return centeredPanel([]string{"Esc back"}, width, height)
	}
	lines, view := m.discoveryPage()
	if view.Height() > 0 {
		lines = append(lines, strings.Split(view.View(), "\n")...)
	}
	return centeredPanel(lines, width, height)
}
