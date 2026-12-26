package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// loadRun abre un log guardado: 0 es el más reciente.
func (m *model) loadRun(i int) {
	m.run, m.runErr, m.runIdx, m.runOff, m.runList = nil, "", i, 0, list{}
	text := demoLog
	if inEnglish {
		text = demoLogEN
	}
	if !m.demo {
		if len(m.logs) == 0 {
			return
		}
		data, err := os.ReadFile(m.logs[i])
		if err != nil {
			m.runErr = err.Error()
			return
		}
		text = string(data)
	}
	r := parseRunLog(text)
	m.run = &r
	f, w, rec := r.counts()
	m.runAll = f+w+rec == 0 // sin incidencias, se enseña todo
}

// runEntries son las líneas visibles: solo incidencias o todas.
func (m *model) runEntries() []entry {
	if m.run == nil {
		return nil
	}
	if m.runAll {
		return m.run.entries
	}
	var out []entry
	for _, e := range m.run.entries {
		if e.lv >= lvRecovered && !e.summary() {
			out = append(out, e)
		}
	}
	return out
}

const runHeadH = 3

func (m *model) runListH() int { // alto del marco de la lista
	h := m.bodyH() - runHeadH
	if m.wide() {
		return h
	}
	return max(5, h*2/5)
}

func (m *model) runMove(d int) {
	m.runList.move(d, len(m.runEntries()), max(1, m.runListH()-2))
	m.runOff = 0
}

func (m *model) levelStyle(l level) (string, color.Color, string) {
	switch l {
	case lvFail:
		return "✘", m.t.bad, tr("Error")
	case lvWarn:
		return "⚠", m.t.warn, tr("Aviso")
	case lvRecovered:
		return "↺", m.t.accent2, tr("Falló, pero se recuperó")
	case lvInfo:
		return "•", m.t.dim, tr("Sin efecto")
	}
	return "✔", m.t.ok, tr("Correcto")
}

func (m *model) viewRun() []string {
	h := m.bodyH()
	if m.run == nil {
		msg := fg(m.t.dim, tr("Todavía no hay logs de macupdate"))
		if m.runErr != "" {
			msg = bold(m.t.bad, tr("✘ No se puede leer el log: ")+m.runErr)
		}
		return m.t.panel(bold(m.t.text, tr("Última actualización")), "", m.w, h, m.t.glow(), []string{"", msg})
	}
	out := m.runHead()
	lh, lw, dw := m.runListH(), m.w, m.w
	if m.wide() {
		lw = m.w * 2 / 5
		dw = m.w - lw
	}
	es := m.runEntries()
	title, y := tr("Incidencias"), m.headH()+2+len(out)
	if m.runAll {
		title = tr("Todos los pasos")
	}
	var lines []string
	for i := m.runList.top; i < len(es) && i < m.runList.top+lh-2; i++ {
		e := es[i]
		icon, col, _ := m.levelStyle(e.lv)
		name, indent := tr(e.comp), ""
		if e.name != "" {
			name = e.name
			if m.runAll {
				indent = "  "
			}
		}
		cur, txt := "  ", fg(m.t.text, pad(name, 17))
		if i == m.runList.cursor {
			cur, txt = bold(m.t.accent, "▌ "), bold(m.t.accent, pad(name, 17))
		}
		line := cur + indent + bold(col, icon) + " " + txt + " " + fg(m.t.dim, e.msg)
		if i == m.runList.cursor {
			line = m.t.highlight(line, lw-4)
		}
		m.zones = append(m.zones, zone{0, lw, y + len(lines), false, i})
		lines = append(lines, line)
	}
	if len(es) == 0 {
		lines = []string{bold(m.t.ok, tr("✔ Sin incidencias")), fg(m.t.dim, tr("f para ver todos los pasos"))}
	}
	left := m.t.panel(bold(m.t.text, title), fg(m.t.dim, itoa(len(es))), lw, lh, m.t.glow().scroll(m.runList.top, len(es)), lines)

	dh := h - runHeadH
	if !m.wide() {
		dh -= lh
	}
	var detail []string
	dtitle := tr("Detalle")
	if m.runList.cursor < len(es) {
		e := es[m.runList.cursor]
		dtitle = tr(e.comp)
		if e.name != "" {
			dtitle += " › " + e.name
		}
		detail = m.runDetail(e, dw-4)
	}
	m.runOff = max(0, min(m.runOff, len(detail)-(dh-2)))
	right := ""
	if len(detail) > dh-2 {
		right = fg(m.t.dim, fmt.Sprintf(tr("RePág/AvPág · %d de %d"), min(len(detail), m.runOff+dh-2), len(detail)))
	}
	d := m.t.panel(bold(m.t.text, dtitle), right, dw, dh, m.t.glow().scroll(m.runOff, len(detail)), detail[min(m.runOff, len(detail)):])
	if m.wide() {
		return append(out, beside(left, d)...)
	}
	return append(append(out, left...), d...)
}

func (m *model) runHead() []string {
	r := m.run
	fails, warns, rec := r.counts()
	icon, col, word := "✔", m.t.ok, tr("Todo bien")
	switch {
	case !r.finished:
		icon, col, word = "✘", m.t.bad, tr("Sin terminar")
	case fails > 0:
		icon, col, word = "✘", m.t.bad, tr("Con errores")
	case warns > 0:
		icon, col, word = "⚠", m.t.warn, tr("Con avisos")
	}
	parts := []string{bold(col, icon+" "+word)}
	n := func(k int, one, many string, c color.Color) {
		if k == 1 {
			parts = append(parts, fg(c, "1 "+one))
		} else if k > 1 {
			parts = append(parts, fg(c, itoa(k)+" "+many))
		}
	}
	n(fails, tr("error"), tr("errores"), m.t.bad)
	n(warns, tr("aviso"), tr("avisos"), m.t.warn)
	n(rec, tr("fallo recuperado"), tr("fallos recuperados"), m.t.accent2)
	if r.dur != "" {
		parts = append(parts, fg(m.t.dim, r.dur))
	}
	if r.restart != "" {
		parts = append(parts, fg(m.t.dim, tr("reinicia: ")+r.restart))
	}
	title, which := tr("Última actualización"), ""
	if m.runIdx > 0 {
		title = tr("Actualización anterior")
	}
	if !m.demo {
		which = fg(m.t.dim, fmt.Sprintf(tr("%s · %d de %d"), filepath.Base(m.logs[m.runIdx]), m.runIdx+1, len(m.logs)))
	}
	return m.t.panel(bold(m.t.text, title)+fg(m.t.dim, " · "+strings.TrimPrefix(r.title, "macupdate ")), which, m.w, runHeadH, flat(col),
		[]string{strings.Join(parts, fg(m.t.dim, "  ·  "))})
}

// runNow dice cómo está hoy lo que falló, según las consultas de esta sesión.
func (m *model) runNow(e entry) string {
	if id := map[string]string{"claude": "claude", "codex": "codex", "macOS": "macos"}[e.comp]; id != "" && e.name == "" {
		if r, ok := m.res[id]; ok {
			return r.text
		}
	}
	if m.inv == nil || e.name == "" {
		return ""
	}
	for _, r := range m.rows {
		if r.name == e.name {
			return tr("sigue pendiente: ") + r.old + " → " + r.new
		}
	}
	for _, p := range m.inv.pkgs {
		if p.name == e.name && (p.kind == "mas") == (e.comp == "App Store") {
			s := tr("instalada la ") + p.version
			if id := map[bool]string{true: "mas", false: "brew"}[p.kind == "mas"]; m.res[id].st == stOK || m.res[id].st == stPending {
				s += tr(", sin nada pendiente")
			}
			return s
		}
	}
	return ""
}

func (m *model) runDetail(e entry, w int) []string {
	var out []string
	para := func(c color.Color, prefix, s string) {
		in := ansi.StringWidth(prefix)
		for i, l := range wrap(s, w-in) {
			if i > 0 {
				prefix = strings.Repeat(" ", in)
			}
			out = append(out, fg(c, prefix+l))
		}
	}
	head := func(s string) { out = append(out, "", bold(m.t.accent, s)) }

	icon, col, word := m.levelStyle(e.lv)
	out = append(out, bold(col, icon+" "+word))
	para(m.t.text, "", e.msg)
	for _, x := range e.extra {
		para(m.t.text, "  ", x)
	}
	if len(e.why) > 0 {
		head(tr("QUÉ PASÓ"))
		for _, x := range e.why {
			para(m.t.text, "• ", x)
		}
	}
	if len(e.hints) > 0 {
		head(tr("QUÉ SIGNIFICA"))
		for _, x := range e.hints {
			para(m.t.text, "• ", x)
		}
	}
	if now := m.runNow(e); now != "" && e.lv != lvOK {
		head(tr("AHORA MISMO"))
		para(m.t.ok, "• ", now)
	}
	show := func(title string, failed bool) {
		n := 0
		for _, c := range e.cmds {
			if c.failed() != failed {
				continue
			}
			if n++; n == 1 {
				head(title)
			} else {
				out = append(out, "")
			}
			mark, mc := "✔", m.t.ok
			if failed {
				mark, mc = "✘", m.t.bad
			}
			para(mc, mark+" ", c.cmd)
			out = append(out, fg(m.t.dim, fmt.Sprintf(tr("  código %d"), c.code)))
			for _, l := range c.out {
				for _, x := range wrap(l, w-4) {
					out = append(out, fg(m.t.border, "  │ ")+m.paint(x))
				}
			}
		}
	}
	show(tr("DÓNDE FALLÓ"), true) // lo que falló, delante de todo lo demás
	show(tr("ÓRDENES Y SALIDA"), false)
	return out
}
