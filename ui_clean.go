package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
)

type cleanMsg struct {
	gen   int
	tasks []cleanTask
}

// openClean mira qué sobra y lo enseña; no borra nada.
func (m *model) openClean() tea.Cmd {
	if m.demo {
		m.note = tr("En la demo no hay nada que limpiar")
		return nil
	}
	if m.busy() {
		return nil
	}
	m.planning, m.planText = true, tr("Mirando qué se puede limpiar…")
	gen, home, in := m.gen, m.home, m.newInstaller(func(any) {})
	return func() tea.Msg { return cleanMsg{gen, in.inspectClean(home)} }
}

func (m *model) gotClean(msg cleanMsg) {
	if msg.gen != m.gen {
		return
	}
	if m.summary && m.result != nil {
		m.after = m.afterLines()
	}
	m.planning, m.clean, m.cleanCur, m.cleanAsk, m.result = false, msg.tasks, 0, "", nil
	m.summary, m.typing, m.help = false, false, false
	// Tras una incidencia, macupdate no limpia ese componente: aquí sale sin marcar
	any := false
	bad := func(id string) bool { return m.trouble[id] || m.res[id].st == stFail }
	for _, c := range []string{"brew", "mas", "claude", "codex"} {
		any = any || bad(c)
	}
	for i := range m.clean {
		t := &m.clean[i]
		if t.ready && (bad(map[string]string{"brew": "brew", "claude": "claude", "npm": "codex"}[t.id]) || (t.id == "logs" && any)) {
			t.on, t.warn = false, tr("sin marcar: hubo una incidencia al actualizar")
		}
	}
	for i, t := range m.clean {
		if t.ready {
			m.cleanCur = i
			break
		}
	}
}

// afterLines resume la actualización para que no se pierda al abrir la limpieza.
func (m *model) afterLines() []string {
	d := m.result
	icon, tail := bold(m.t.ok, "✔ "), ""
	if d.fails+d.warns > 0 {
		icon, tail = bold(m.t.warn, "⚠ "), tr(" · detalle en Última (2)")
	}
	out := []string{icon + fg(m.t.text, fmt.Sprintf(tr("Actualización: %d de %d · %s%s"), d.ok, len(m.jobRow), clock(d.dur), tail))}
	if len(d.restart) > 0 {
		out = append(out, fg(m.t.warn, tr("  Reinicia: ")+strings.Join(d.restart, ", ")))
	}
	return out
}

// closeClean cierra la limpieza sin hacerla. Si venía de una actualización, lo
// que hay en pantalla está anticuado y se vuelve a consultar.
func (m *model) closeClean(note string) tea.Cmd {
	again := m.after != nil
	m.clean = nil
	if !again {
		m.note = note
		return nil
	}
	m.reset()
	m.note = note
	return m.start()
}

func (m *model) cleanKey(k string) tea.Cmd {
	if m.running {
		if k == "s" {
			m.stop.Store(true)
		}
		return nil
	}
	if m.result != nil { // terminado: cualquier tecla cierra y vuelve a consultar
		m.reset()
		return m.start()
	}
	t := &m.clean[m.cleanCur]
	asked := m.cleanAsk != ""
	m.cleanAsk = ""
	switch k {
	case "esc", "n", "q", "c":
		return m.closeClean(tr("Cancelado: no se ha borrado nada"))
	case "up", "k":
		m.cleanCur = max(0, m.cleanCur-1)
	case "down", "j":
		m.cleanCur = min(m.cleanCur+1, len(m.clean)-1)
	case "space":
		t.on = t.ready && !t.on
	case "enter":
		return m.beginClean(asked)
	}
	return nil
}

// beginClean empieza a limpiar. Con un navegador o Podcasts marcado y abierto, primero
// pide cerrarlo (asked: ya se ha pedido); si sigue abierto, cleanBrowser se lo salta.
func (m *model) beginClean(asked bool) tea.Cmd {
	n := 0
	for _, t := range m.clean {
		if t.on {
			n++
		}
	}
	if n == 0 {
		return m.closeClean(tr("No hay nada marcado para limpiar"))
	}
	tasks := append([]cleanTask(nil), m.clean...)
	if !asked {
		open, err := m.newInstaller(func(any) {}).openBrowsers(tasks)
		if err != nil {
			m.cleanAsk = tr("Ojo: ") + err.Error() + tr(". Ciérralo con ⌘Q y pulsa intro.")
			return nil
		}
		if len(open) > 0 {
			m.cleanAsk = tr("Cierra ") + listed(open) + tr(" con ⌘Q y pulsa intro. Lo que siga abierto no se limpia.")
			return nil
		}
	}
	m.tell("", tr("Limpiando"))
	ch, emit := m.bg.events()
	m.running, m.stop, m.events, m.started, m.elapsed = true, new(atomic.Bool), ch, time.Now(), 0
	in, home := m.newInstaller(emit), m.home
	m.watchStop(in)
	m.bg.wg.Go(func() {
		defer close(ch)
		in.runClean(context.Background(), home, tasks)
	})
	return tea.Batch(m.nextEvent(), liveClock())
}

// listed une nombres: «a», «a y b», «a, b y c».
func listed(names []string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + tr(" y ") + names[last]
}

func (m *model) cleanEvent(ev any) tea.Cmd {
	switch e := ev.(type) {
	case evLog:
		m.addLogs(e)
	case evPhase:
		t := &m.clean[e.idx]
		t.phase, t.text = e.phase, e.text
		if icon := map[phase]string{phDone: "✔", phSkipped: "⚠", phFailed: "✘"}[e.phase]; icon != "" {
			m.tell(icon, t.label+": "+e.text)
		}
	case evDone:
		m.running = false
		if e.err != "" {
			m.tell("✘", e.err)
			return m.closeClean(e.err)
		}
		m.result, m.enter = &e, 0
		m.logs = logFiles(m.home)
		m.loadRun(0)
		m.tellEnd(e, tr("Limpieza"))
	}
	return nil
}

func (m *model) cleanProgress() (frac float64, count string) {
	n, done := 0, 0
	for _, t := range m.clean {
		if t.on {
			n++
			if t.phase >= phDone {
				done++
			}
		}
	}
	return float64(done) / float64(max(1, n)), fmt.Sprintf("%d/%d · %s", done, n, clock(m.elapsed))
}

func (m *model) cleanLines(h int) (title string, out []string) {
	title = tr("Limpieza · nada se borra hasta que confirmes")
	idle := !m.running && m.result == nil
	if m.after != nil {
		out = append(append(out, m.after...), "")
	}
	for i, t := range m.clean {
		box, info := fg(m.t.dim, "○"), fg(m.t.text, t.size)
		switch {
		case t.phase == phInstall:
			box, info = fg(m.t.accent2, m.spinner()), fg(m.t.accent2, t.text+"…")
		case t.phase == phDone:
			box, info = bold(m.t.ok, "✔"), fg(m.t.ok, t.text)
		case t.phase == phSkipped:
			box, info = bold(m.t.warn, "⚠"), fg(m.t.warn, t.text)
		case t.phase == phFailed:
			box, info = bold(m.t.bad, "✘"), fg(m.t.bad, t.text)
		case !t.ready && t.warn != "":
			box, info = fg(m.t.warn, "⚠"), fg(m.t.warn, t.warn)
		case !t.ready:
			box, info = fg(m.t.ok, "✓"), fg(m.t.dim, t.size)
		case t.on:
			box = fg(m.t.accent, "●")
		}
		cur, name := "  ", fg(m.t.text, pad(t.label, 23))
		if idle && i == m.cleanCur {
			cur, name = bold(m.t.accent, "▌ "), bold(m.t.accent, pad(t.label, 23))
		}
		l := cur + box + " " + name + " " + info
		if idle && i == m.cleanCur {
			l = m.t.highlight(l, 66)
		}
		out = append(out, l)
	}
	out = append(out, "")
	if m.result != nil {
		d := m.result
		title = tr("Limpieza terminada")
		if d.fails+d.warns > 0 || d.stopped {
			title = tr("Limpieza con incidencias")
			out = append(out, fg(m.t.accent2, tr("El detalle está en la pestaña Última (2)")))
		}
		freed := tr("El espacio libre no ha cambiado de forma medible")
		if d.freed >= 1<<20 {
			freed = tr("Espacio recuperado: ") + size(d.freed)
		}
		return title, append(out, bold(m.t.ok, freed), "", fg(m.t.dim, tr("Pulsa una tecla para cerrar y volver a consultar")))
	}
	if m.running {
		return tr("Limpiando"), append(out, fg(m.t.dim, tr("Se para con s al acabar la tarea en marcha")))
	}
	t := m.clean[m.cleanCur]
	if m.cleanAsk != "" {
		for _, l := range wrap(m.cleanAsk, 62) {
			out = append(out, bold(m.t.warn, l))
		}
	} else {
		for _, l := range wrap(t.what, 66) {
			out = append(out, fg(m.t.dim, l))
		}
	}
	if t.ready && t.warn != "" && m.cleanAsk == "" {
		out = append(out, fg(m.t.warn, t.warn))
	}
	tail := []string{"", bold(m.t.accent, tr("espacio")) + fg(m.t.dim, tr(" marcar   ")) + bold(m.t.accent, tr("intro")) + fg(m.t.dim, tr(" limpiar   ")) + bold(m.t.accent, "esc") + fg(m.t.dim, tr(" cancelar"))}
	// En una ventana baja sobran antes las líneas en blanco que las teclas
	for i := len(out) - 1; i >= 0 && len(out)+len(tail) > h; i-- {
		if out[i] == "" {
			out = slices.Delete(out, i, i+1)
		}
	}
	out = out[:min(len(out), max(0, h-len(tail)))]
	room := h - len(out) - len(tail)
	for i, it := range t.items {
		if i >= room-1 && len(t.items) > room {
			if room > 0 {
				out = append(out, fg(m.t.dim, fmt.Sprintf(tr("  … y %d más"), len(t.items)-i)))
			}
			break
		}
		if filepath.IsAbs(it) {
			it = filepath.Base(it)
		}
		out = append(out, fg(m.t.accent, "  − ")+fg(m.t.text, pad(it, 60)))
	}
	return title, append(out, tail...)
}
