package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	previewKey  = "v"
	previewHint = previewKey + " View SKILL.md"
)

type skillPreview struct {
	markdown, content   string
	width, detailScroll int
	loaded              bool
}

func (m screen) hasLocalPreview() bool {
	return m.selected != nil && m.selected.path != ""
}

func (m screen) previewHintVisible() bool {
	width, height := m.size()
	return m.panel == skillPanel && m.hasLocalPreview() && width >= len(previewHint) && height >= 6
}

func (m *screen) openLocalPreview() {
	m.preview = skillPreview{detailScroll: m.panelScroll}
	m.panel, m.panelScroll = previewPanel, 0
	filename := filepath.Join(m.selected.path, "SKILL.md")
	data, err := readLocalSkillFile(filename)
	if err != nil {
		reason := err.Error()
		var pathError *os.PathError
		if errors.Is(err, os.ErrNotExist) {
			reason = "File not found."
		} else if errors.As(err, &pathError) {
			reason = pathError.Err.Error()
		}
		m.preview.content = "Could not read SKILL.md\n\n" + printable(reason) + "\n" + printable(filename)
		return
	}
	m.preview.markdown, m.preview.loaded = string(data), true
	width, _ := m.size()
	m.preview.render(min(width, panelMaxWidth))
}

func readLocalSkillFile(filename string) ([]byte, error) {
	info, err := os.Stat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("Not a regular file")
	}
	return os.ReadFile(filename)
}

func (p *skillPreview) render(width int) {
	p.width = width
	// Very small widths can leave no space inside Markdown lists and tables.
	// The viewport wraps the result again where it is narrower.
	renderer, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(max(24, width)))
	if err == nil {
		var content string
		content, err = renderer.Render(p.markdown)
		if err == nil {
			p.content = terminalMarkdown(content)
			if strings.TrimSpace(ansi.Strip(p.content)) == "" {
				p.content = "SKILL.md is empty."
			}
			return
		}
	}
	p.content = "Could not render SKILL.md\n\n" + printable(err.Error())
}

var markdownStyle = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

func terminalMarkdown(content string) string {
	plain := func(text string) string {
		return strings.Map(func(r rune) rune {
			if r != '\n' && unicode.IsControl(r) {
				return ' '
			}
			return r
		}, ansi.Strip(text))
	}
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor {
		return strings.Trim(plain(content), "\n")
	}
	// Preserve rendition (SGR) as the only terminal escape sequence in the preview.
	var safe strings.Builder
	start := 0
	for _, indexes := range markdownStyle.FindAllStringIndex(content, -1) {
		safe.WriteString(plain(content[start:indexes[0]]))
		safe.WriteString(content[indexes[0]:indexes[1]])
		start = indexes[1]
	}
	safe.WriteString(plain(content[start:]))
	return strings.Trim(safe.String(), "\n")
}
