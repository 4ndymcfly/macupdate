package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
)

// can dice si una fila se puede actualizar desde el panel. macOS solo se avisa.
func (m *model) can(r row) bool { return !r.manual }

func (m *model) busy() bool { return m.running || m.planning || m.updating }

func (m *model) newInstaller(emit func(any)) *installer {
	src, _ := readConfig(m.config)
	return &installer{r: newRunner(context.Background(), m.config), src: src, log: io.Discard, emit: emit, stop: func() bool { return false }}
}

// openPlan mira qué apps están abiertas y pide confirmación.
func (m *model) openPlan() tea.Cmd {
	var items []item
	m.jobRow = nil
	for i, r := range m.rows {
		if r.on && m.can(r) {
			items = append(items, r.item)
			m.jobRow = append(m.jobRow, i)
		}
	}
	m.planning, m.planText = true, tr("Mirando qué apps están abiertas…")
	gen, in := m.gen, m.newInstaller(func(any) {})
	return func() tea.Msg {
		parents := in.ancestors()
		jobs := make([]job, len(items))
		for i, it := range items {
			jobs[i] = in.inspect(it, parents)
		}
		return planMsg{gen, jobs}
	}
}

func (m *model) planKey(k string) tea.Cmd {
	ask := m.planAsks()
	switch k {
	case "esc", "n", "q":
		m.plan = nil
		m.note = tr("Cancelado: no se ha tocado nada")
	case "up", "k":
		m.planCur = max(0, m.planCur-1)
	case "down", "j":
		m.planCur = max(0, min(m.planCur+1, len(ask)-1))
	case "space":
		if m.planCur < len(ask) {
			j := &m.plan[ask[m.planCur]]
			j.close = !j.close
		}
	case "enter":
		return m.beginInstall()
	}
	return nil
}

// planAsks son los trabajos que necesitan permiso para cerrar una app.
func (m *model) planAsks() (out []int) {
	for i, j := range m.plan {
		if j.asks() != "" && !j.host {
			out = append(out, i)
		}
	}
	return
}

func (m *model) beginInstall() tea.Cmd {
	jobs := m.plan
	m.tell("", tr("Actualizando ")+plural(len(jobs), tr("paquete"), tr("paquetes")))
	stop := new(atomic.Bool)
	ch, emit := m.bg.events()
	m.plan, m.running, m.stop, m.events = nil, true, stop, ch
	m.speed, m.elapsed, m.lastGot, m.started, m.result = nil, 0, 0, time.Now(), nil
	in := m.newInstaller(emit)
	m.watchStop(in)
	home := m.home
	// Contexto propio: repetir una consulta no debe cortar una instalación
	m.bg.wg.Go(func() {
		defer close(ch)
		in.runJobs(context.Background(), home, jobs)
	})
	return tea.Batch(m.nextEvent(), liveClock())
}

// watchStop hace que el instalador pare con la tecla s o al cerrarse la ventana.
func (m *model) watchStop(in *installer) {
	stop, bg := m.stop, m.bg
	in.stop = func() bool { return stop.Load() || bg.closed.Load() }
	in.closed = bg.closed.Load
}

func (m *model) nextEvent() tea.Cmd {
	ch := m.events
	return func() tea.Msg {
		if e, ok := <-ch; ok {
			return eventMsg{e}
		}
		return nil
	}
}

func liveClock() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return liveTick{} })
}

// updateIndex descarga la lista de versiones de Homebrew. Al abrir el panel (auto)
// solo se consulta después Homebrew; con la tecla u, todo.
func (m *model) updateIndex(auto bool) tea.Cmd {
	if m.demo || m.busy() {
		return nil
	}
	m.updating = true
	in, home := m.newInstaller(func(any) {}), m.home
	got := make(chan indexMsg, 1)
	m.bg.wg.Go(func() {
		lk, err := lock(home)
		if err != nil {
			got <- indexMsg{auto: auto, err: err}
			return
		}
		defer lk.Close()
		out, code := in.act(context.Background(), nil, "brew", "update")
		got <- indexMsg{auto: auto, out: out, code: code}
	})
	return func() tea.Msg { return <-got }
}

func (m *model) queryBrewNow() tea.Cmd {
	gen, ctx, config := m.gen, m.ctx, m.config
	return func() tea.Msg { return resultMsg{gen, query(ctx, components[0], config)} }
}

func (m *model) handleInstall(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case cleanMsg:
		m.gotClean(msg)
	case planMsg:
		if msg.gen == m.gen {
			m.planning, m.plan, m.planCur = false, msg.jobs, 0
		}
	case indexMsg:
		m.updating = false
		if msg.err == nil && msg.code != 0 {
			c := cmdRec{out: strings.Split(msg.out, "\n")}
			msg.err = errors.New(tr("brew update falló: ") + c.cause())
		}
		if msg.err != nil {
			m.note = msg.err.Error()
			m.tell("✘", m.note)
			if msg.auto {
				return m.queryBrewNow()
			}
			return nil
		}
		if msg.auto {
			m.addLogs(append([]string{tr("$ brew update  (código 0)")}, strings.Split(msg.out, "\n")...))
			m.tell("✔", tr("Homebrew ha descargado la lista de versiones más reciente"))
			return m.queryBrewNow()
		}
		m.reset()
		m.addLogs(append([]string{tr("$ brew update  (código 0)")}, strings.Split(msg.out, "\n")...))
		m.note = tr("Índices de Homebrew actualizados")
		m.tell("✔", tr("Homebrew ha descargado la lista de versiones más reciente"))
		return m.start()
	case liveTick:
		if !m.running {
			return nil
		}
		m.elapsed = time.Since(m.started)
		got := 0.0
		for _, r := range m.rows {
			got += min(1, r.done/0.8) * r.mb
		}
		m.speed = append(m.speed, max(0, got-m.lastGot)/0.25)
		m.lastGot = got
		return liveClock()
	case eventMsg:
		return tea.Batch(m.event(msg.ev), m.nextEvent())
	}
	return nil
}

func (m *model) event(ev any) tea.Cmd {
	if m.clean != nil {
		return m.cleanEvent(ev)
	}
	rowOf := func(i int) *row { return &m.rows[m.jobRow[i]] }
	switch e := ev.(type) {
	case evLog:
		m.addLogs(e)
	case evBytes:
		r := rowOf(e.idx)
		r.mb = float64(e.total) / 1e6
		r.done = max(0.001, 0.8*min(1, float64(e.got)/float64(e.total)))
	case evFrac:
		rowOf(e.idx).done = max(0.001, 0.8*min(1, e.frac))
	case evPhase:
		r := rowOf(e.idx)
		if app, ok := cutAny(e.text, "cerrando "); ok {
			m.tell("·", tr("Se cierra ")+app+tr(" para actualizarla"))
		}
		r.phase, r.text = e.phase, e.text
		if e.phase == phDone && e.text != "" {
			r.new = e.text // la que ha quedado de verdad
		}
		switch e.phase {
		case phDownload:
			r.done = 0.001
		case phInstall:
			r.done = 0.8
		case phDone, phSkipped, phFailed:
			r.done = 1
		}
	case evDone:
		m.running = false
		if e.err != "" {
			m.note = e.err
			m.tell("✘", e.err)
			return nil
		}
		m.result, m.summary, m.enter = &e, true, 0
		m.trouble = map[string]bool{}
		for _, i := range m.jobRow {
			if r := m.rows[i]; r.phase == phFailed || r.phase == phSkipped {
				m.trouble[r.comp] = true
			}
		}
		m.logs = logFiles(m.home)
		m.loadRun(0)
		for _, i := range m.jobRow {
			switch r := m.rows[i]; r.phase {
			case phDone:
				m.tell("✔", shortName(r.name)+"  "+shortVer(r.old)+" → "+shortVer(r.new))
			case phSkipped:
				m.tell("⚠", shortName(r.name)+": "+r.text)
			case phFailed:
				m.tell("✘", shortName(r.name)+": "+r.text)
			}
		}
		m.tellEnd(e, tr("Actualización"))
		if !e.stopped { // si la paró el usuario, que decida él
			return m.openClean()
		}
	}
	return nil
}

// --- Dibujo -----------------------------------------------------------------

func (m *model) planLines(h int) []string {
	var out []string
	asks := m.planAsks()
	if len(asks) > 0 {
		out = append(out, bold(m.t.warn, tr("Hay apps abiertas. Guarda tus datos y marca las que puedo cerrar:")))
		for n, i := range asks {
			j := m.plan[i]
			box, what := fg(m.t.dim, "○"), fg(m.t.dim, tr("se salta"))
			if j.close {
				box, what = bold(m.t.ok, "●"), fg(m.t.ok, tr("se cierra, se actualiza y se reabre"))
			}
			line := "  " + box + " " + fg(m.t.text, pad(j.asks(), 24)) + " " + what
			if n == m.planCur {
				line = m.t.highlight(bold(m.t.accent, "▌ ")+box+" "+bold(m.t.accent, pad(j.asks(), 24))+" "+what, 66)
			}
			out = append(out, line)
		}
		out = append(out, "")
	}
	tail := []string{"", bold(m.t.accent, tr("intro")) + fg(m.t.dim, tr(" empezar   ")) + bold(m.t.accent, "esc") + fg(m.t.dim, tr(" cancelar"))}
	if len(asks) > 0 {
		tail[1] = bold(m.t.accent, tr("espacio")) + fg(m.t.dim, tr(" marcar   ")) + tail[1]
	}
	if most := h - len(tail) - 1; len(out) > most { // muchas abiertas: se sigue al cursor
		from := max(1, min(m.planCur+3-most, len(out)-most+1))
		out = append(out[:1:1], out[from:from+most-1]...)
	}
	room := h - len(out) - len(tail)
	for i, j := range m.plan {
		if i == room-1 && len(m.plan) > room {
			out = append(out, fg(m.t.dim, fmt.Sprintf(tr("  … y %d más"), len(m.plan)-i)))
			break
		}
		extra := ""
		switch {
		case j.host:
			extra = fg(m.t.warn, tr("se salta: es tu terminal"))
		case j.err != "":
			extra = fg(m.t.bad, tr("se salta: ")+j.err)
		case j.asks() != "" && !j.close:
			extra = fg(m.t.warn, tr("abierta: se salta"))
		case j.admin && !biometricSudo():
			extra = fg(m.t.warn, tr("pide contraseña: usa macupdate"))
		case j.admin:
			extra = fg(m.t.accent2, tr("puede pedir autorización"))
		case j.comp == "codex":
			extra = fg(m.t.warn, tr("corta tareas de Codex"))
		case slices.ContainsFunc(j.apps, func(a appState) bool { return a.kind == "UIElement" }):
			extra = fg(m.t.dim, tr("se recarga sola"))
		}
		out = append(out, fg(m.t.accent, "• ")+pad(fg(m.t.text, pad(j.name, 20))+" "+m.versions(j.item), 38)+" "+extra)
	}
	return append(out, tail...)
}

func (m *model) resultLines(h int) []string {
	d := m.result
	var rows []string
	for _, i := range m.jobRow {
		r := m.rows[i]
		icon, tail := bold(m.t.ok, "✔ "), m.versions(r.item)
		switch r.phase {
		case phWait:
			icon, tail = fg(m.t.dim, "○ "), fg(m.t.dim, tr("sin empezar"))
		case phSkipped:
			icon, tail = bold(m.t.warn, "⚠ "), fg(m.t.warn, r.text)
		case phFailed:
			icon, tail = bold(m.t.bad, "✘ "), fg(m.t.bad, r.text)
		}
		rows = append(rows, icon+pad(r.name, 22)+" "+tail)
	}
	tail := []string{"", fmt.Sprintf(tr("%d de %s · %s"), d.ok, plural(len(m.jobRow), tr("actualizado"), tr("actualizados")), clock(d.dur))}
	if d.stopped {
		tail = append(tail, fg(m.t.warn, tr("Parada a petición tuya")))
	}
	if len(d.restart) > 0 {
		tail = append(tail, fg(m.t.warn, tr("Reinicia: ")+strings.Join(d.restart, ", ")))
	}
	if d.fails+d.warns > 0 {
		tail = append(tail, fg(m.t.accent2, tr("El motivo está en la pestaña Última (2)")))
	}
	if m.planning {
		tail = append(tail, "", fg(m.t.accent2, m.spinner()+" "+m.planText))
	} else {
		tail = append(tail, "", bold(m.t.accent, "c")+fg(m.t.dim, tr(" limpiar · otra tecla: cerrar y volver a consultar")))
	}
	if room := h - len(tail); len(rows) > room && room > 0 {
		rows = append(rows[:room-1], fg(m.t.dim, fmt.Sprintf(tr("… y %d más"), len(rows)-room+1)))
	}
	return append(rows, tail...)
}
