package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type panelMode int

const (
	dashboardPanel panelMode = iota
	skillPanel
	commandPanel
	helpPanel
	menuPanel
	sourcePanel
	previewPanel
	discoverPanel
	remotePreviewPanel
	installTargetPanel
	installConfirmPanel
	panelMaxWidth = 74
)

type commandAction int

const (
	commandNone commandAction = iota
	commandSelected
	commandRefresh
	commandAll
	commandSearch
	commandHelp
	commandDetails
	commandLinkSource
	commandDiscover
)

type panelCommand struct {
	action commandAction
	label  string
	key    string
}

var (
	selectedUpdateCommand = panelCommand{commandSelected, "Update selected skill", "u"}
	refreshCommand        = panelCommand{commandRefresh, "Check for updates", "r"}
	allUpdatesCommand     = panelCommand{commandAll, "Update all available skills", "a"}
	searchCommand         = panelCommand{commandSearch, "Search skills", "/"}
	helpCommand           = panelCommand{commandHelp, "Show keyboard shortcuts", "?"}
	detailsCommand        = panelCommand{commandDetails, "View details", ""}
	linkSourceCommand     = panelCommand{commandLinkSource, "Link GitHub source", ""}
	discoverCommand       = panelCommand{commandDiscover, "Discover Skills", ""}
)

func (m screen) canUpdateAll() bool {
	return !m.busy && slices.ContainsFunc(m.rows, func(row *skill) bool { return row.status == available })
}

func (m screen) canUpdateSelected() bool {
	return !m.busy && m.selected != nil && m.selected.status == available
}

func (m *screen) beginSelectedUpdate() {
	if !m.canUpdateSelected() {
		return
	}
	scope := scopeFor(m.selected, m.rows)
	m.selection = skillSelection{name: m.selected.name, path: m.selected.path, approved: &scope}
	m.confirm, m.confirmOffset = true, 0
}

func (m *screen) beginAllUpdates() {
	if m.canUpdateAll() {
		m.confirm, m.confirmOffset = true, 0
	}
}

func (m screen) focusSearch() (screen, tea.Cmd) {
	m.panel, m.autoSelect = dashboardPanel, false
	m.preview = skillPreview{}
	cmd := m.search.Focus()
	return m, cmd
}

func resizeInput(input *textinput.Model, width int) {
	position := input.Position()
	input.SetWidth(width)
	input.CursorEnd()
	input.SetCursor(position)
}

func (m screen) openCommands() (screen, tea.Cmd) {
	m.resumeSearch = m.search.Focused()
	m.search.Blur()
	m.panel, m.commandReturn = commandPanel, m.panel
	m.autoSelect = false
	m.commandSearch = newSearch()
	m.commandSearch.Prompt = "› "
	m.commandSearch.Placeholder = "Type to filter actions"
	m.commandChoice = firstCommand(m.commands())
	width, _ := m.size()
	resizeInput(&m.commandSearch, max(1, min(width, panelMaxWidth)-3))
	cmd := m.commandSearch.Focus()
	return m, cmd
}

func (m screen) closeCommands() (screen, tea.Cmd) {
	m.panel = m.commandReturn
	if m.resumeSearch {
		return m.focusSearch()
	}
	return m, nil
}

func (m screen) updateCommands() []panelCommand {
	var commands []panelCommand
	if m.canUpdateSelected() {
		commands = append(commands, selectedUpdateCommand)
	}
	if m.canUpdateAll() {
		commands = append(commands, allUpdatesCommand)
	}
	if !m.busy {
		commands = append(commands, refreshCommand)
	}
	return commands
}

func (m screen) commands() []panelCommand {
	commands := m.updateCommands()
	for _, action := range m.menuItems() {
		if action.action != commandSelected {
			commands = append(commands, action)
		}
	}
	commands = append(commands, searchCommand, discoverCommand, helpCommand)
	query := strings.ToLower(strings.TrimSpace(m.commandSearch.Value()))
	return slices.DeleteFunc(commands, func(command panelCommand) bool {
		return !strings.Contains(strings.ToLower(command.label), query)
	})
}

func firstCommand(commands []panelCommand) commandAction {
	if len(commands) == 0 {
		return commandNone
	}
	return commands[0].action
}

func commandIndex(commands []panelCommand, choice commandAction) int {
	return max(0, slices.IndexFunc(commands, func(command panelCommand) bool { return command.action == choice }))
}

func (m screen) editCommands(msg tea.Msg) (screen, tea.Cmd) {
	before := m.commandSearch.Value()
	var cmd tea.Cmd
	m.commandSearch, cmd = m.commandSearch.Update(msg)
	if m.commandSearch.Value() != before {
		m.commandChoice = firstCommand(m.commands())
	}
	return m, cmd
}

func (m screen) handlePanel(msg tea.KeyPressMsg) (screen, tea.Cmd) {
	key := msg.String()
	if key == "esc" || m.panel == helpPanel && key == helpCommand.key {
		if m.panel == commandPanel {
			return m.closeCommands()
		} else if m.panel == helpPanel {
			m.panel, m.panelScroll = m.helpReturn, m.helpScroll
		} else if m.panel == remotePreviewPanel {
			m.panel = discoverPanel
			m.discovery.remote, m.discovery.preview = remoteSkillPreview{}, skillPreview{}
		} else if m.panel == previewPanel {
			m.panel, m.panelScroll = skillPanel, m.preview.detailScroll
			m.preview = skillPreview{}
			view := m.panelViewport()
			m.panelScroll = view.YOffset()
		} else {
			m.panel = dashboardPanel
		}
		return m, nil
	}
	if key == helpCommand.key && m.panel != commandPanel {
		m.openHelp()
		return m, nil
	}
	if m.panel == menuPanel {
		return m.handleMenu(msg)
	}
	if m.panel == commandPanel {
		commands := m.commands()
		index := commandIndex(commands, m.commandChoice)
		switch key {
		case "up", "down":
			if len(commands) > 0 {
				delta := 1
				if key == "up" {
					delta = -1
				}
				index = min(len(commands)-1, max(0, index+delta))
				m.commandChoice = commands[index].action
			}
		case "enter":
			if len(commands) > 0 && !msg.IsRepeat {
				m.panel = m.commandReturn
				return m.runCommand(commands[index].action)
			}
		default:
			return m.editCommands(msg)
		}
		return m, nil
	}
	if m.panel == remotePreviewPanel && key == installKey && !msg.IsRepeat {
		m.panel = installTargetPanel
		m.discovery.install = discoveryInstall{}
		return m, nil
	}
	if m.panel == skillPanel && !msg.IsRepeat {
		switch key {
		case "enter":
			return m.runCommand(commandSelected)
		case previewKey:
			if m.hasLocalPreview() {
				m.openLocalPreview()
			}
			return m, nil
		}
	}
	view := m.panelViewport()
	switch key {
	case "home":
		view.GotoTop()
	case "end":
		view.GotoBottom()
	default:
		next, cmd := view.Update(msg)
		m.panelScroll = next.YOffset()
		return m, cmd
	}
	m.panelScroll = view.YOffset()
	return m, nil
}

func (m *screen) openHelp() {
	if m.panel != helpPanel {
		m.helpReturn, m.helpScroll = m.panel, m.panelScroll
		m.panel, m.panelScroll = helpPanel, 0
	}
}

func (m screen) runCommand(action commandAction) (screen, tea.Cmd) {
	switch action {
	case commandSelected:
		m.beginSelectedUpdate()
	case commandRefresh:
		if !m.busy {
			return m.start(false)
		}
	case commandAll:
		m.beginAllUpdates()
	case commandSearch:
		return m.focusSearch()
	case commandHelp:
		m.openHelp()
	case commandDetails:
		m.preview = skillPreview{}
		m.panel, m.panelScroll = skillPanel, 0
	case commandLinkSource:
		return m.openSource()
	case commandDiscover:
		return m.openDiscovery()
	}
	return m, nil
}

func (m screen) handleConfirmation(msg tea.KeyPressMsg) (screen, tea.Cmd) {
	switch msg.String() {
	case "enter", "y":
		width, height := m.size()
		if !msg.IsRepeat && width >= 18 && height >= 3 &&
			(msg.String() == "y" || m.enterConfirms()) {
			m.confirm = false
			return m.start(true)
		}
	case "n", "esc", "q", "ctrl+c":
		m.confirm = false
		m.selection = skillSelection{}
	case "down", "j", "up", "k":
		_, _, maxOffset := m.confirmationPage()
		delta := 1
		if msg.String() == "up" || msg.String() == "k" {
			delta = -1
		}
		m.confirmOffset = min(maxOffset, max(0, m.confirmOffset+delta))
	}
	return m, nil
}

func (m screen) enterConfirms() bool {
	return m.selection.approved != nil && m.selection.approved.checkout == ""
}

func (m screen) confirmationPage() (details []string, room, maxOffset int) {
	width, height := m.size()
	lines := []string{"All available updates", "Includes skills hidden by search or filters."}
	if scope := m.selection.approved; scope != nil {
		lines = scope.installationDescriptions()
		if scope.checkout != "" {
			affected := []string{"Whole Git checkout"}
			for _, row := range scope.rows {
				affected = append(affected, "• "+row.name)
			}
			affected = append(affected, "These skills update together.", "Checkout  "+scope.checkout)
			lines = append(affected, lines...)
		}
	}
	details = wrapLines(lines, min(width, panelMaxWidth))
	room = max(0, height-1)
	if height >= 5 {
		room-- // Keep the dialog title separate from the scrollable scope.
	}
	if len(details) > room && height >= 4 {
		room--
	}
	return details, room, max(0, len(details)-max(1, room))
}

func (m screen) confirmationView() string {
	width, height := m.size()
	details, room, maxOffset := m.confirmationPage()
	controls := "y apply · Esc back"
	if m.enterConfirms() {
		controls = "Enter apply · Esc back"
	}
	if width < 18 || height < 3 {
		return centeredPanel([]string{"Esc back"}, width, height)
	}
	if width < 24 && m.enterConfirms() {
		controls = "↵ apply · Esc back"
	}
	offset := min(m.confirmOffset, maxOffset)
	lines := []string{accent(controls)}
	if height >= 5 {
		lines = append([]string{panelTitle("Confirm update")}, lines...)
	}
	if maxOffset > 0 && height >= 4 {
		lines = append(lines, muted("↑/↓ scroll scope"))
	}
	lines = append(lines, details[offset:min(len(details), offset+room)]...)
	return centeredPanel(lines, width, height)
}

func updateNotice(rows []*skill) string {
	var names []string
	var failures int
	var lastFailure *skill
	for _, row := range rows {
		switch row.status {
		case updated:
			names = append(names, printable(row.name))
		case failed:
			failures++
			lastFailure = row
		}
	}
	switch {
	case failures == 1 && len(names) == 0:
		return "Update failed for " + printable(lastFailure.name) + " · " + printable(lastFailure.detail)
	case failures > 0:
		return fmt.Sprintf("%d updated · %d failed", len(names), failures)
	case len(names) == 0:
		return "No skills updated"
	case len(names) == 1:
		return "Updated " + names[0]
	default:
		return fmt.Sprintf("%d skills updated", len(names))
	}
}

func (m screen) helpLines() []string {
	switch m.helpReturn {
	case menuPanel:
		lines := []string{"↑/↓ or j/k  Choose an action", "Enter       Run highlighted action"}
		for _, action := range m.menuItems() {
			lines = append(lines, "  "+action.label)
		}
		return append(lines, "Ctrl+P      Open command palette", "q           Quit")
	case remotePreviewPanel:
		return []string{"↑/↓ or PgUp/PgDn  Scroll SKILL.md", "Home/End          First/last line", installKey + "    Install pinned skill", "Esc  Return to discovery results", "q    Quit"}
	case previewPanel:
		return []string{"↑/↓ or PgUp/PgDn  Scroll SKILL.md", "Home/End          First/last line", "Esc  Return to skill details", "Ctrl+P Open command palette", "q      Quit"}
	case skillPanel:
		lines := []string{"↑/↓ or PgUp/PgDn  Scroll details", "Home/End          First/last line"}
		if m.hasLocalPreview() {
			lines = append(lines, previewHint)
		}
		if m.canUpdateSelected() {
			lines = append(lines, "Enter  "+selectedUpdateCommand.label)
		}
		return append(lines, "Ctrl+P Open command palette", "q      Quit")
	default:
		lines := []string{"Ctrl+P Open command palette", "q      Quit"}
		if m.selected != nil {
			lines = append(lines, "↑/↓    Move between skills", "Enter  Open selected skill actions")
		}
		for _, action := range m.updateCommands() {
			lines = append(lines, action.key+"      "+action.label)
		}
		return append(lines, searchCommand.key+"      "+searchCommand.label+" by name or location",
			"f      Cycle status filter", "Esc    Clear search, then filter")
	}
}

func (m screen) panelViewport() viewport.Model {
	width, height := m.size()
	width = min(width, panelMaxWidth)
	var lines []string
	header := 2
	switch m.panel {
	case helpPanel:
		lines = m.helpLines()
	case skillPanel:
		header++ // Status badge.
		if m.previewHintVisible() {
			header++
		}
		if m.selected != nil {
			lines = skillDetails(m.selected, "", true)
		}
	}
	if m.busy {
		header++
	}
	view := viewport.New(viewport.WithWidth(width), viewport.WithHeight(max(0, height-header)))
	switch m.panel {
	case previewPanel:
		view.SetContent(ansi.Hardwrap(m.preview.content, max(1, width), true))
	case remotePreviewPanel:
		remote := m.discovery.remote
		source := wrapLines([]string{remote.skill.Repo, remote.skill.Path, "Commit " + remote.revision}, width)
		view.SetContent(strings.Join(source, "\n") + "\n\n" + ansi.Hardwrap(m.discovery.preview.content, max(1, width), true))
	default:
		view.SetContentLines(wrapLines(lines, width))
	}
	view.SetYOffset(m.panelScroll)
	return view
}

func (m screen) detailsView() string {
	width, height := m.size()
	if height < 3 {
		return centeredPanel([]string{"Esc back"}, width, height)
	}
	view := m.panelViewport()
	title := "Keyboard shortcuts"
	var header []string
	controls := "Esc back · ↑/↓ scroll"
	if m.panel == helpPanel && width >= 32 {
		controls = "? or Esc back · ↑/↓ scroll"
	}
	if m.panel == previewPanel && m.selected != nil {
		title = "SKILL.md · " + printable(m.selected.name)
	}
	if m.panel == remotePreviewPanel {
		title = "SKILL.md · " + printable(m.discovery.remote.skill.SkillName)
		controls = installKey + " install · Esc back · ↑/↓ scroll"
		if width < 33 {
			controls = installKey + " install · Esc back · ↑/↓"
		}
		if width < 25 {
			controls = installKey + " install · Esc back"
		}
	}
	if m.panel == skillPanel && m.selected != nil {
		title = printable(m.selected.name)
		header = append(header, statusBadge(m.selected.status, width < 25))
		if m.canUpdateSelected() {
			switch {
			case width >= 55:
				controls = "Enter " + selectedUpdateCommand.label + " · Esc back · ↑/↓ scroll"
			case width >= 32:
				controls = "↵ update · Esc back · ↑/↓ scroll"
			case width >= 19:
				controls = "↵ update · Esc back"
			default:
				controls = "Esc back"
			}
		}
		if width >= 55 && ansi.StringWidth(controls+" · ? help") <= width {
			controls += " · ? help"
		}
	}
	lines := append([]string{panelTitle(title)}, header...)
	cue := accent(controls)
	if strings.HasPrefix(controls, "Enter ") {
		cue = highlighted("Enter") + accent(strings.TrimPrefix(controls, "Enter"))
	}
	lines = append(lines, cue)
	if m.busy {
		lines = append(lines, m.activityLine())
	}
	if view.Height() > 0 {
		lines = append(lines, strings.Split(view.View(), "\n")...)
	}
	if m.previewHintVisible() {
		lines = append(lines, accent(previewHint))
	}
	return centeredPanel(lines, width, height)
}

func (m screen) commandsView() string {
	width, height := m.size()
	if height < 3 {
		return centeredPanel([]string{"Esc back"}, width, height)
	}
	innerWidth := min(width, panelMaxWidth)
	lines := []string{panelTitle("Command palette"), strings.TrimRight(m.commandSearch.View(), " ")}
	footer := "↑/↓ · Enter run · Esc back"
	if width < 27 {
		footer = "↵ run · Esc back"
	}
	lines = append(lines, muted(footer))
	if m.busy {
		lines = append(lines, m.activityLine())
	}
	commands := m.commands()
	if len(commands) == 0 {
		lines = append(lines, "No matching actions")
	}
	index := commandIndex(commands, m.commandChoice)
	space := max(0, height-len(lines))
	start := max(0, index-space+1)
	for i := start; i < min(len(commands), start+space); i++ {
		command := commands[i]
		cursor := "  "
		if i == index {
			cursor = "› "
		}
		key := ""
		if m.commandReturn == dashboardPanel {
			key = command.key
		}
		line := spaced(cursor+command.label, key, innerWidth)
		if i == index {
			line = highlighted(line)
		}
		lines = append(lines, line)
	}
	return centeredPanel(lines, width, height)
}

func centeredPanel(lines []string, width, height int) string {
	innerWidth := min(width, panelMaxWidth)
	inset := strings.Repeat(" ", (width-innerWidth)/2)
	for i, line := range lines[:min(height, len(lines))] {
		lines[i] = inset + strings.TrimRight(ansi.Truncate(line, innerWidth, "…"), " ")
	}
	return strings.Join(lines[:min(height, len(lines))], "\n")
}

func panelTitle(title string) string {
	return styled(title, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6")))
}
