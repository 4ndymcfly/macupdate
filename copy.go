package main

import (
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const copyZone = -1 // zona del botón «copiar»

type copiedMsg struct {
	lines int
	err   error
}

// toClipboard usa pbcopy; las pruebas lo sustituyen para no tocar el portapapeles.
var toClipboard = func(s string) error { return pbcopy(s) }

func pbcopy(s string, args ...string) error {
	c := exec.Command("/usr/bin/pbcopy", args...)
	c.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8") // sin esto puede estropear los acentos
	c.Stdin = strings.NewReader(s)
	return c.Run()
}

// copyText es el registro que se está viendo, entero, sin colores ni recortes.
func (m *model) copyText() string {
	const w = 110
	var lines []string
	file := ""
	switch {
	case m.tab == tabRun:
		if m.run == nil {
			return ""
		}
		lines = m.humanRun(*m.run, w)
		if !m.demo && m.runIdx < len(m.logs) {
			file = m.logs[m.runIdx]
		}
	case m.raw:
		for _, l := range m.logSource() {
			lines = append(lines, clean(l))
		}
	case m.logIdx == 0:
		lines = m.sessionLines(w)
	default:
		lines = m.humanRun(parseRunLog(strings.Join(m.logSource(), "\n")), w)
	}
	if m.tab == tabLog && m.logIdx > 0 {
		file = m.logs[m.logIdx-1]
	}
	for i, l := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(l), " ")
	}
	s := strings.TrimSpace(strings.Join(lines, "\n"))
	if s != "" && file != "" {
		s += tr("\n\nLog completo: ") + file
	}
	return s
}

func (m *model) copyLog() tea.Cmd {
	if m.tab != tabLog && m.tab != tabRun {
		return nil
	}
	s := m.copyText()
	if s == "" {
		m.note = tr("Todavía no hay nada que copiar")
		return nil
	}
	return func() tea.Msg { return copiedMsg{strings.Count(s, "\n") + 1, toClipboard(s)} }
}
