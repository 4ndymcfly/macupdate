package main

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Alto: cabecera 1 o 3 + pestañas 1 + cuerpo + progreso 1 + ayuda 1.
func (m *model) headH() int {
	if m.h >= 36 {
		return 3
	}
	return 1
}
func (m *model) bodyH() int { return max(1, m.h-3-m.headH()) }
func (m *model) wide() bool { return m.w >= 96 }
func (m *model) cardsH() int {
	if m.wide() && m.bodyH() >= 18 {
		return 8
	}
	return 3
}
func (m *model) pendH() int { return max(1, m.bodyH()-m.cardsH()-2) }
func (m *model) instH() int { return max(1, m.bodyH()-3) }

func (m *model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "macupdate"
	if m.running {
		_, f, _ := m.progress()
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarDefault, int(f*100))
	}
	return v
}

func (f frame) scroll(top, n int) frame { f.top, f.n = top, n; return f }

func (m *model) render() string {
	m.zones = nil
	if m.w == 0 {
		return ""
	}
	if m.w < minW || m.h < minH {
		return ansi.Truncate(fmt.Sprintf(tr("Amplía la ventana a %d×%d (ahora %d×%d) · q salir"), minW, minH, m.w, m.h), m.w, "…")
	}
	var body []string
	switch {
	case m.help:
		body = m.overlay(tr("Ayuda"), m.helpLines())
	case m.clean != nil:
		title, lines := m.cleanLines(m.bodyH() - 2)
		body = m.overlay(title, lines)
		if m.result != nil && m.result.fails+m.result.warns == 0 && m.result.ok > 0 {
			body = m.confetti(body)
		}
	case m.plan != nil:
		body = m.overlay(tr("Actualizar ")+plural(len(m.plan), tr("paquete"), tr("paquetes")), m.planLines(m.bodyH()-2))
	case m.summary && m.result != nil:
		title := tr("Todo actualizado")
		if m.result.fails+m.result.warns > 0 || m.result.stopped {
			title = tr("Terminado con incidencias")
		}
		body = m.overlay(title, m.resultLines(m.bodyH()-2))
		if m.result.fails+m.result.warns == 0 && m.result.ok > 0 {
			body = m.confetti(body)
		}
	case m.summary:
		body = m.confetti(m.overlay(tr("Simulación terminada"), m.summaryLines()))
	default:
		body = []func() []string{m.viewPanel, m.viewRun, m.viewInstalled, m.viewHistory, m.viewSpace, m.viewLog}[m.tab]()
	}
	lines := append(append(m.header(), m.tabs()), body...)
	return strings.Join(append(lines, m.total(), m.footer()), "\n")
}

var logo = []string{
	"╔╦╗╔═╗╔═╗╦ ╦╔═╗╔╦╗╔═╗╔╦╗╔═╗",
	"║║║╠═╣║  ║ ║╠═╝ ║║╠═╣ ║ ║╣ ",
	"╩ ╩╩ ╩╚═╝╚═╝╩  ═╩╝╩ ╩ ╩ ╚═╝",
}

// diskColor avisa de lo lleno que está el disco.
func (m *model) diskColor() color.Color {
	switch used := float64(m.sp.total-m.sp.free) / float64(m.sp.total); {
	case used > 0.9:
		return m.t.bad
	case used > 0.75:
		return m.t.warn
	}
	return m.t.ok
}

// diskTag es el espacio libre en la cabecera; con sitio, lleva barra y total.
func (m *model) diskTag() string {
	c := m.diskColor()
	tag := m.t.pill(c, size(m.sp.free)+tr(" libres")) + " "
	if m.headH() == 1 || m.w < 132 { // que quepa junto al estado más largo
		return bold(m.t.text, tr("Disco ")) + tag
	}
	used := float64(m.sp.total-m.sp.free) / float64(m.sp.total)
	return bold(m.t.text, tr("Disco ")) + m.t.bar(14, used, m.t.accent2, c) + fg(m.t.dim, fmt.Sprintf(" %.0f%%  ", used*100)) + tag
}

func (m *model) header() []string {
	mode := m.t.pill(m.t.accent2, tr("LISTO"))
	switch {
	case m.running && m.clean != nil:
		mode = m.t.pill(m.t.warn, tr("LIMPIANDO"))
	case m.running:
		mode = m.t.pill(m.t.warn, tr("ACTUALIZANDO"))
	case m.updating:
		mode = m.t.pill(m.t.accent2, tr("BUSCANDO NOVEDADES"))
	case !m.queried():
		mode = m.t.pill(m.t.accent2, tr("CONSULTANDO"))
	}
	if m.demo {
		mode = m.t.pill(m.t.warn, tr("DEMO · DATOS INVENTADOS"))
	}
	right := ""
	if m.sp != nil && m.sp.total > 0 {
		right = m.diskTag()
	}
	if m.headH() == 1 {
		return []string{between(" "+bold(m.t.accent, "◆ ")+m.t.gradient("macupdate")+"  "+mode, right, m.w)}
	}
	tags := []string{"", fg(m.t.dim, tr("tu Mac, al día y a la vista")) + "     " + mode, ""}
	rights := []string{"", right, ""}
	out := make([]string, 3)
	for i, l := range logo {
		out[i] = between("  "+m.t.gradient(l)+"   "+tags[i], rights[i], m.w)
	}
	return out
}

// Iconos de Nerd Font (Font Awesome)
var (
	tabIcons  = []string{"\uf0e4", "\uf0f1", "\uf1b2", "\uf080", "\uf0a0", "\uf120"}
	compIcons = map[string]string{"brew": "\uf0fc", "mas": "\uf179", "claude": "\uf069", "codex": "\uf121", "macos": "\uf108", "tm": "\uf1da"}
)

func (m *model) tabs() string {
	s, x := " ", 1
	for i, n := range tabNames {
		n = tr(n)
		if m.nerd {
			n = tabIcons[i] + " " + n
		} else {
			n = itoa(i+1) + " " + n
		}
		if i == tabPanel && len(m.rows) > 0 {
			n += fmt.Sprintf(" (%d)", len(m.rows))
		}
		cell := fg(m.t.dim, " "+n+" ")
		if i == m.tab {
			cell = m.t.pill(m.t.accent, n)
		}
		w := ansi.StringWidth(cell)
		m.zones = append(m.zones, zone{x, x + w, m.headH(), true, i})
		s, x = s+cell+" ", x+w+1
	}
	return pad(s, m.w)
}

func (m *model) footer() string {
	busy := ""
	switch {
	case m.updating:
		busy = tr("brew update: descargando la lista de versiones…")
	case m.planning:
		busy = m.planText
	}
	if busy != "" {
		return pad(" "+fg(m.t.accent2, m.spinner()+" "+busy), m.w)
	}
	if m.note != "" {
		return pad(" "+bold(m.t.warn, m.note), m.w)
	}
	keys := [][]string{
		{"↑↓", tr("mover"), tr("espacio"), tr("marcar"), "a", tr("todos"), tr("intro"), tr("actualizar"), "u", tr("novedades"), "c", tr("limpiar")},
		{"↑↓", tr("mover"), tr("RePág/AvPág"), tr("detalle"), "f", tr("todo/fallos"), "y", tr("copiar"), "[ ]", tr("otra ejecución")},
		{"↑↓", tr("mover"), "/", tr("buscar"), "esc", tr("quitar filtro")},
		{"r", tr("repetir")},
		{"c", tr("limpiar"), "r", tr("repetir")},
		{"↑↓", tr("desplazar"), "[ ]", tr("cambiar de log"), "g/G", tr("inicio/final")},
	}[m.tab]
	if m.tab == tabLog {
		keys = append([]string{"y", tr("copiar"), "t", map[bool]string{true: tr("versión legible"), false: tr("versión técnica")}[m.raw]}, keys...)
	}
	if m.running && !m.demo {
		if m.stop.Load() {
			return pad(" "+bold(m.t.warn, tr("Parará cuando termine lo que está en marcha")), m.w)
		}
		keys = []string{"s", tr("parar tras lo actual")}
	}
	if m.typing {
		keys = []string{tr("intro"), tr("aceptar"), "esc", tr("cancelar")}
	}
	keys = append(keys, "tab", tr("pestaña"), "?", tr("ayuda"), "q", tr("salir"))
	s := ""
	for i := 0; i < len(keys); i += 2 {
		s += " " + bold(m.t.accent, keys[i]) + " " + fg(m.t.dim, keys[i+1]) + " "
	}
	return pad(s, m.w)
}

// progress resume lo que está en marcha: la simulación o las consultas.
func (m *model) progress() (label string, frac float64, count string) {
	if m.clean != nil && (m.running || m.result != nil) {
		frac, count = m.cleanProgress()
		return tr("Limpiando"), frac, count
	}
	var sum float64
	var n, done int
	for _, r := range m.rows {
		if r.on {
			n++
			sum += r.done
			if r.done >= 1 {
				done++
			}
		}
	}
	if sum > 0 {
		label, frac, count = tr("Actualizando"), sum/float64(n), fmt.Sprintf("%d/%d", done, n)
		if m.running && !m.demo {
			count += " · " + clock(m.elapsed)
		} else if m.running && frac > 0.05 {
			left := time.Duration(float64(m.elapsed) * (1 - frac) / frac)
			count += tr(" · quedan ") + clock(left)
		}
		return
	}
	return tr("Consultas"), float64(len(m.res)) / float64(len(components)), fmt.Sprintf("%d/%d", len(m.res), len(components))
}

// glint es el fotograma del destello, o -1 si no hay nada en marcha.
func (m *model) glint() int {
	if m.running || !m.queried() {
		return m.frame
	}
	return -1
}

func (m *model) total() string {
	label, frac, count := m.progress()
	right := fmt.Sprintf(" %3.0f%%  %s ", frac*100, count)
	w := m.w - 15 - ansi.StringWidth(right)
	return " " + bold(m.t.text, pad(label, 13)) + " " + m.t.thin(w, frac, m.t.accent, m.t.accent2, m.glint()) + fg(m.t.dim, right)
}

func (m *model) overlay(title string, lines []string) []string {
	w, h := min(m.w-4, 70), min(m.bodyH(), len(lines)+2)
	p := m.t.panel(bold(m.t.accent, title), "", w, h, m.t.glow(), lines)
	out := make([]string, m.bodyH())
	for i := range out {
		if j := i - (len(out)-h)/2; j >= 0 && j < len(p) {
			out[i] = pad(strings.Repeat(" ", (m.w-w)/2)+p[j], m.w)
		}
	}
	return out
}

// confetti llena de papelitos los márgenes, que en overlay están vacíos.
func (m *model) confetti(body []string) []string {
	side := (m.w - min(m.w-4, 70)) / 2
	cols := []color.Color{m.t.accent, m.t.accent2, m.t.ok, m.t.warn, m.t.bad}
	bit := func(x, y int) string {
		// Cada columna cae a su ritmo, y cada papelito sale de un sorteo fijo
		h := uint32(x)*2654435761 + 12345
		h ^= h >> 15
		p := uint32(y - m.frame/(2+int(h%3)) + 1<<20)
		s := (p*374761393 + h) * 668265263
		s ^= s >> 13
		if s%100 >= 7 {
			return " "
		}
		return fg(cols[s/100%5], string([]rune("•✦▪◆")[s/500%4]))
	}
	for y, l := range body {
		var b, c strings.Builder
		for x := range side {
			b.WriteString(bit(x, y))
			c.WriteString(bit(m.w-side+x, y))
		}
		body[y] = b.String() + pad(ansi.Cut(l, side, m.w-side), m.w-2*side) + c.String()
	}
	return body
}

func (m *model) helpLines() []string {
	out := []string{""}
	for _, k := range [][2]string{
		{tr("1-6, tab, ←→"), tr("cambiar de pestaña")}, {tr("↑↓ RePág AvPág g G"), tr("moverse")},
		{tr("espacio / a"), tr("marcar una / todas")}, {tr("intro"), tr("actualizar lo marcado (pide confirmación)")},
		{"u", tr("buscar novedades (brew update)")}, {"c", tr("limpieza y Time Machine")},
		{"s", tr("parar tras lo que esté en curso")},
		{"/", tr("buscar en lo instalado")}, {"f", tr("en Última: solo fallos / todos los pasos")},
		{"[ ] / t", tr("otro log / registro legible o técnico")},
		{"y", tr("copiar el registro entero (en Última y Registro)")},
		{"r", tr("volver a consultar")}, {tr("ratón"), tr("pestañas, filas y rueda")},
		{tr("mayús + ratón"), tr("seleccionar texto (según el terminal)")}, {"q", tr("salir")},
	} {
		out = append(out, bold(m.t.accent2, pad(k[0], 21))+fg(m.t.text, k[1]))
	}
	return append(out, "", fg(m.t.dim, tr("Pulsa una tecla para cerrar")))
}

func (m *model) summaryLines() []string {
	var mb float64
	out := []string{""}
	for _, r := range m.rows {
		if r.done >= 1 {
			mb += r.mb
			out = append(out, bold(m.t.ok, "✔ ")+pad(r.name, 24)+" "+m.versions(r.item))
		}
	}
	return append(out, "",
		fmt.Sprintf(tr("%d actualizaciones · %.0f MB · %s"), len(out)-1, mb, clock(m.elapsed)),
		bold(m.t.warn, tr("Era una simulación: no se ha instalado nada")), "",
		fg(m.t.dim, tr("Pulsa una tecla para cerrar")))
}

func (m *model) versions(it item) string {
	return fg(m.t.dim, it.old) + " → " + bold(m.t.ok, it.new)
}

// --- Panel ------------------------------------------------------------------

func (m *model) viewPanel() []string {
	out := m.cards()
	h := m.bodyH() - m.cardsH()
	lw := m.w
	if m.wide() {
		lw = m.w * 3 / 5
	}
	on, total := m.selected()
	right := ""
	if total > 0 {
		right = fg(m.t.dim, fmt.Sprintf(tr("%d de %d marcados"), on, total))
	}
	left := m.t.panel(bold(m.t.text, tr("Pendientes")), right, lw, h, m.t.glow().scroll(m.pend.top, len(m.rows)), m.pending(lw-4, m.headH()+2+len(out)))
	if !m.wide() {
		return append(out, left...)
	}
	var lines []string
	title := tr("Ficha")
	if m.running {
		title = tr("Descarga")
		if m.demo {
			title = tr("Descarga simulada")
		}
		lines = m.liveSpeed(m.w-lw-4, h-2)
	} else if m.pend.cursor < len(m.rows) {
		r := m.rows[m.pend.cursor]
		title = r.name
		lines = append(lines, m.versions(r.item), "")
		lines = append(lines, m.detail(r.kind, r.name, m.w-lw-4)...)
		if r.manual {
			lines = append(lines, "", bold(m.t.warn, tr("Se instala a mano: solo aviso")))
		}
		if m.demo {
			lines = append(lines, "", fg(m.t.dim, tr("Descarga simulada")), fmt.Sprintf(tr("%.0f de %.0f MB"), min(1, r.done/0.8)*r.mb, r.mb))
		}
	} else {
		lines = m.lastRun()
		title = tr("Última ejecución")
	}
	return append(out, beside(left, m.t.panel(bold(m.t.text, title), "", m.w-lw, h, flat(m.t.border), lines))...)
}

// liveSpeed es la curva de velocidad mientras se descarga.
func (m *model) liveSpeed(w, h int) []string {
	var got, all, now float64
	for _, r := range m.rows {
		if r.on {
			got, all = got+min(1, r.done/0.8)*r.mb, all+r.mb
		}
	}
	if len(m.speed) > 0 {
		now = m.speed[len(m.speed)-1]
	}
	out := []string{between(bold(m.t.accent2, fmt.Sprintf("%.0f MB/s", now)), fg(m.t.dim, fmt.Sprintf(tr("%.0f de %.0f MB"), got, all)), w)}
	return append(out, m.t.area(m.speed, w, max(1, h-1))...)
}

func (m *model) card(c component) (icon, text, dur string, col color.Color) {
	r, ok := m.res[c.id]
	if !ok {
		if c.id == "brew" && m.updating {
			return fg(m.t.accent2, m.spinner()), tr("descargando la lista…"), "", m.t.border
		}
		return fg(m.t.accent2, m.spinner()), tr("consultando…"), "", m.t.border
	}
	col = m.t.status(r.st)
	return bold(col, icons[r.st]), r.text, dec(fmt.Sprintf("%.1f s", r.dur.Seconds())), col
}

// compProgress es el avance simulado de un componente (-1 si no hay).
func (m *model) compProgress(id string) float64 {
	var sum, n float64
	for _, r := range m.rows {
		if r.comp == id && r.on {
			sum, n = sum+r.done, n+1
		}
	}
	if n == 0 || sum == 0 {
		return -1
	}
	return sum / n
}

func (m *model) cards() []string {
	var out []string
	if m.cardsH() == 3 { // compacto: dos por línea
		// Time Machine bajo Homebrew y Codex bajo Claude, también en estrecho
		for _, pair := range [][2]int{{0, 2}, {3, 5}, {1, 4}} {
			l := ""
			for _, i := range pair {
				c := components[i]
				icon, text, _, _ := m.card(c)
				l += pad(" "+icon+" "+bold(m.t.text, pad(c.label, 13))+fg(m.t.dim, text), m.w/2)
			}
			out = append(out, l)
		}
		return out
	}
	for i := 0; i < len(components); i += 3 {
		var blocks [][]string
		for j, c := range components[i : i+3] {
			w := m.w / 3
			if j == 2 {
				w = m.w - 2*w
			}
			icon, text, dur, col := m.card(c)
			line := fg(m.t.text, text)
			if p := m.compProgress(c.id); p >= 0 {
				line = m.t.shine(w-4-5, p, m.t.accent, m.t.accent2, m.glint()) + fmt.Sprintf(" %3.0f%%", p*100)
				if p >= 1 {
					icon, col, line = m.doneCard(c.id)
				}
			}
			name := c.label
			if m.nerd {
				name = compIcons[c.id] + "  " + name
			}
			blocks = append(blocks, m.t.panel(icon+" "+bold(m.t.text, name), fg(m.t.dim, dur), w, 4, flat(col), []string{line, m.names(c.id)}))
		}
		out = append(out, beside(blocks...)...)
	}
	return out
}

// doneCard es la tarjeta de un componente cuando ha acabado todo lo marcado.
func (m *model) doneCard(comp string) (icon string, col color.Color, line string) {
	if m.demo {
		return bold(m.t.ok, "✔"), m.t.ok, fg(m.t.ok, tr("actualizado (simulado)"))
	}
	for _, r := range m.rows {
		if r.comp == comp && (r.phase == phFailed || r.phase == phSkipped) {
			return bold(m.t.warn, "⚠"), m.t.warn, fg(m.t.warn, tr("terminado con incidencias"))
		}
	}
	return bold(m.t.ok, "✔"), m.t.ok, fg(m.t.ok, tr("actualizado"))
}

func (m *model) names(id string) string {
	var ns []string
	for _, it := range m.res[id].items {
		ns = append(ns, it.name)
	}
	if len(ns) == 0 && id == "brew" && !m.indexAt.IsZero() {
		return fg(m.t.dim, tr("lista ")+ago(m.indexAt))
	}
	return fg(m.t.dim, strings.Join(ns, ", "))
}

func (m *model) pending(w, y int) []string {
	if len(m.rows) == 0 {
		if !m.queried() {
			return []string{"", fg(m.t.accent2, m.spinner()) + fg(m.t.dim, tr(" Buscando actualizaciones…"))}
		}
		for _, r := range m.res {
			if r.st == stFail || r.st == stWarn {
				return []string{"", bold(m.t.warn, tr("⚠ Sin pendientes conocidos, pero alguna consulta falló"))}
			}
		}
		return m.allGood(w)
	}
	var out []string
	for i := m.pend.top; i < len(m.rows) && i < m.pend.top+m.pendH(); i++ {
		r := m.rows[i]
		cur, name := "  ", fg(m.t.text, pad(r.name, 24))
		if i == m.pend.cursor {
			cur, name = bold(m.t.accent, "▌ "), bold(m.t.accent, pad(r.name, 24))
		}
		box := fg(m.t.dim, "○")
		switch {
		case r.phase == phFailed:
			box = bold(m.t.bad, "✘")
		case r.phase == phSkipped:
			box = bold(m.t.warn, "⚠")
		case r.done >= 1:
			box = bold(m.t.ok, "✔")
		case r.manual:
			box = bold(m.t.warn, "!")
		case r.done > 0:
			box = fg(m.t.accent2, m.spinner())
		case r.on:
			box = fg(m.t.accent, "●")
		}
		tail := m.versions(r.item)
		if r.manual {
			tail += fg(m.t.warn, tr(" · a mano"))
		}
		if r.done > 0 && r.done < 1 {
			phase := tr("descarga")
			if r.done >= 0.8 {
				phase = tr("instala ")
			}
			tail = m.t.shine(w-29-15, r.done, m.t.accent, m.t.accent2, m.glint()) + fmt.Sprintf(" %3.0f%% ", r.done*100) + fg(m.t.dim, phase)
		}
		switch {
		case r.phase == phInstall && r.text != "": // brew no da porcentaje al instalar
			tail = fg(m.t.accent2, r.text+"…")
		case r.phase == phFailed || r.phase == phSkipped:
			tail = fg(m.t.warn, r.text)
		}
		m.zones = append(m.zones, zone{0, w + 4, y + len(out), false, i})
		line := cur + box + " " + name + " " + tail
		if i == m.pend.cursor {
			line = m.t.highlight(line, w)
		}
		out = append(out, line)
	}
	return out
}

// allGood es la pantalla de «no hay nada pendiente».
func (m *model) allGood(w int) []string {
	watched := ""
	if m.inv != nil {
		watched = fmt.Sprintf(tr("%d paquetes instalados · u novedades · c limpiar"), len(m.inv.pkgs))
	}
	text := []string{bold(m.t.ok, center(tr("Todo al día"), w)), fg(m.t.dim, center(watched, w))}
	h := min(m.pendH()-3, 11)
	if h < 5 {
		return append([]string{""}, text...)
	}
	c := m.t.ring(h*2, h, m.grow(), m.t.accent2, m.t.ok)
	c.check(m.t.ok, max(0, m.grow()*2-1))
	out := make([]string, max(0, (m.pendH()-h-3)/2))
	for _, l := range c.lines() {
		out = append(out, strings.Repeat(" ", max(0, (w-h*2)/2))+l)
	}
	return append(append(out, ""), text...)
}

func kindName(k string) string {
	return tr(map[string]string{"cask": "App (cask)", "formula": "Fórmula", "mas": "App Store"}[k])
}

func (m *model) detail(kind, name string, w int) []string {
	field := func(k, v string) string { return fg(m.t.dim, pad(k, 10)) + fg(m.t.text, v) }
	var out []string
	if kind != "" {
		out = append(out, field(tr("Origen"), kindName(kind)))
	}
	if m.demo {
		return append(out, field(tr("Datos"), tr("inventados para la demo")))
	}
	if kind != "cask" && kind != "formula" {
		return out
	}
	d, ok := m.details[kind+" "+name]
	if !ok {
		return append(out, fg(m.t.accent2, m.spinner())+fg(m.t.dim, tr(" cargando ficha…")))
	}
	if d.err != "" {
		return append(out, bold(m.t.warn, "⚠ "+d.err))
	}
	if d.license != "" {
		out = append(out, field(tr("Licencia"), d.license))
	}
	if kind == "formula" {
		out = append(out, field(tr("Depende de"), fmt.Sprintf(tr("%d fórmulas"), d.deps)))
	} else {
		auto := "no"
		if d.auto {
			auto = tr("sí")
		}
		out = append(out, field(tr("Se act."), auto+fg(m.t.dim, tr(" (por sí sola)"))))
	}
	if d.open != "" {
		out = append(out, field(tr("Abierta"), bold(m.t.warn, tr("sí, en uso ahora"))))
	}
	out = append(out, "")
	for _, l := range wrap(d.desc, w) {
		out = append(out, fg(m.t.text, l))
	}
	return append(out, "", fg(m.t.info, d.home))
}

func (m *model) lastRun() []string {
	if len(m.runs) == 0 {
		return []string{"", fg(m.t.dim, tr("Todavía no hay historial"))}
	}
	r := m.runs[len(m.runs)-1]
	f := func(k, v string) string { return fg(m.t.dim, pad(k, 14)) + v }
	return []string{"",
		f(tr("Fecha"), r.at.Format(tr("02/01/2006 15:04"))), f(tr("Resultado"), m.runStatus(r)),
		f(tr("Actualizadas"), itoa(r.updates)), f(tr("Liberado"), size(r.freed)), f(tr("Duración"), clock(r.dur)), "", fg(m.t.accent2, tr("Pulsa 2 para ver qué pasó"))}
}

func (m *model) runStatus(r runRec) string {
	switch r.status {
	case "ok":
		return bold(m.t.ok, "✔ ok")
	case "avisos":
		return bold(m.t.warn, tr("⚠ avisos"))
	}
	return bold(m.t.bad, "✘ "+tr(r.status))
}

// --- Instalado --------------------------------------------------------------

func (m *model) viewInstalled() []string {
	h, lw := m.bodyH(), m.w
	if m.wide() {
		lw = m.w * 3 / 5
	}
	ps := m.filtered()
	search := fg(m.t.dim, tr("/ para buscar"))
	if m.typing || m.filter != "" {
		search = bold(m.t.accent2, "/ ") + fg(m.t.text, m.filter)
		if m.typing {
			search += fg(m.t.accent2, "█")
		}
	}
	lines, right := []string{search}, ""
	if m.inv == nil {
		lines = append(lines, fg(m.t.accent2, m.spinner())+fg(m.t.dim, tr(" Leyendo lo instalado…")))
	} else {
		right = fg(m.t.dim, fmt.Sprintf(tr("%d de %d"), len(ps), len(m.inv.pkgs)))
		n := map[string]int{}
		for _, p := range ps {
			n[p.kind]++
		}
		lines[0] = between(search, fg(m.t.accent, fmt.Sprintf("● %d apps  ", n["cask"]))+
			fg(m.t.accent2, fmt.Sprintf(tr("● %d fórmulas  "), n["formula"]))+fg(m.t.info, fmt.Sprintf("● %d Store", n["mas"])), lw-4)
		if len(m.inv.errs) > 0 {
			lines[0] = bold(m.t.warn, tr("⚠ Lista incompleta: falló ")+strings.Join(m.inv.errs, ", "))
		}
		if len(ps) == 0 {
			lines = append(lines, fg(m.t.dim, tr("Sin resultados")))
		}
	}
	colors := map[string]color.Color{"cask": m.t.accent, "formula": m.t.accent2, "mas": m.t.info}
	for i := m.inst.top; i < len(ps) && i < m.inst.top+m.instH(); i++ {
		p := ps[i]
		cur, name := "  ", fg(m.t.text, pad(p.name, lw-4-2-12-20))
		if i == m.inst.cursor {
			cur, name = bold(m.t.accent, "▌ "), bold(m.t.accent, pad(p.name, lw-4-2-12-20))
		}
		m.zones = append(m.zones, zone{0, lw, m.headH() + 2 + len(lines), false, i})
		line := cur + fg(colors[p.kind], pad(kindName(p.kind), 12)) + name + fg(m.t.dim, pad(p.version, 20))
		if i == m.inst.cursor {
			line = m.t.highlight(line, lw-4)
		}
		lines = append(lines, line)
	}
	left := m.t.panel(bold(m.t.text, tr("Instalado")), right, lw, h, m.t.glow().scroll(m.inst.top, len(ps)), lines)
	if !m.wide() {
		return left
	}
	var info []string
	title := tr("Ficha")
	if m.inst.cursor < len(ps) {
		p := ps[m.inst.cursor]
		title = p.name
		info = append([]string{bold(m.t.ok, p.version), ""}, m.detail(p.kind, p.name, m.w-lw-4)...)
		switch p.note {
		case "forzada":
			info = append(info, "", fg(m.t.accent2, tr("En GREEDY_CASKS: macupdate la actualiza")), fg(m.t.accent2, tr("aunque se actualice por sí sola")))
		case "solo aviso":
			info = append(info, "", bold(m.t.warn, tr("En MANUAL_CASKS: macupdate solo avisa")))
		}
	}
	return beside(left, m.t.panel(bold(m.t.text, title), "", m.w-lw, h, flat(m.t.border), info))
}

// --- Historial --------------------------------------------------------------

func (m *model) viewHistory() []string {
	h := m.bodyH()
	if len(m.runs) == 0 {
		return m.t.panel(bold(m.t.text, tr("Historial")), "", m.w, h, flat(m.t.border), []string{"", fg(m.t.dim, tr("Todavía no hay ejecuciones guardadas"))})
	}
	var n, ups int
	var freed int64
	var dur time.Duration
	now := time.Now()
	for _, r := range m.runs {
		if r.at.Year() == now.Year() && r.at.Month() == now.Month() {
			n, ups, freed, dur = n+1, ups+r.updates, freed+r.freed, dur+r.dur
		}
	}
	avg := "—"
	if n > 0 {
		avg = clock(dur / time.Duration(n))
	}
	var blocks [][]string
	stats := [][2]string{{tr("Ejecuciones"), itoa(n)}, {tr("Actualizadas"), itoa(ups)}, {tr("Liberado"), size(freed)}, {tr("Media"), avg}}
	for i, s := range stats {
		w := m.w / 4
		if i == 3 {
			w = m.w - 3*w
		}
		blocks = append(blocks, m.t.panel(fg(m.t.dim, s[0]), "", w, 3, flat(m.t.border), []string{bold(m.t.accent2, s[1]) + fg(m.t.dim, tr(" este mes"))}))
	}
	out := beside(blocks...)
	ch := max(6, (h-3)/2)
	var cs []column
	for _, r := range m.runs {
		col := m.t.accent2
		if r.status == "avisos" {
			col = m.t.warn
		} else if r.status != "ok" {
			col = m.t.bad
		}
		cs = append(cs, column{r.updates, r.at.Format(tr("02/01")), col})
	}
	// Calendario de actividad: 7 filas de días, si cabe
	const calW = 38
	cw := m.w
	withCal := m.wide() && ch >= 9
	if withCal {
		cw -= calW
	}
	chart := m.t.panel(bold(m.t.text, tr("Actualizaciones por ejecución")), fg(m.t.warn, "■")+fg(m.t.dim, tr(" con avisos")), cw, ch, m.t.glow(), m.t.columns(cs, cw-4, ch-2, m.grow()))
	if withCal {
		chart = beside(chart, m.t.panel(bold(m.t.text, tr("Actividad")), fg(m.t.dim, tr("menos "))+m.legend()+fg(m.t.dim, tr(" más")), calW, ch, flat(m.t.border), m.calendar(calW-4, now)))
	}
	out = append(out, chart...)
	var slow time.Duration = 1
	for _, r := range m.runs {
		slow = max(slow, r.dur)
	}
	var lines []string
	for i := len(m.runs) - 1; i >= 0; i-- {
		r := m.runs[i]
		lines = append(lines, fg(m.t.text, r.at.Format(tr("02/01/06 15:04")))+"  "+pad(m.runStatus(r), 10)+
			fg(m.t.dim, fmt.Sprintf(tr("%3d act. "), r.updates))+pad(size(r.freed), 8)+
			m.t.thin(max(4, m.w-4-55), m.grow()*float64(r.dur)/float64(slow), m.t.accent, m.t.accent2, -1)+" "+pad(clock(r.dur), 8))
	}
	right := ""
	if m.badRuns > 0 {
		right = fg(m.t.warn, fmt.Sprintf(tr("%d líneas no reconocidas"), m.badRuns))
	}
	return append(out, m.t.panel(bold(m.t.text, tr("Ejecuciones y duración")), right, m.w, h-3-ch, flat(m.t.border), lines)...)
}

func (m *model) heat(n int) color.Color {
	switch {
	case n < 0:
		return m.t.track
	case n == 0:
		return mix(m.t.track, m.t.accent, 0.35)
	case n < 5:
		return mix(m.t.track, m.t.accent, 0.65)
	case n < 10:
		return m.t.accent
	}
	return m.t.accent2
}

func (m *model) legend() string {
	s := ""
	for _, n := range []int{-1, 0, 1, 5, 10} {
		s += fg(m.heat(n), "■")
	}
	return s
}

// calendar pinta las últimas semanas: una columna por semana, de lunes a domingo.
func (m *model) calendar(w int, now time.Time) []string {
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	count := map[string]int{}
	for _, r := range m.runs {
		count[day(r.at)] += r.updates
	}
	weeks := (w - 2) / 2
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	out := make([]string, 7)
	for d := range 7 {
		out[d] = fg(m.t.dim, string([]rune(tr("LMXJVSD"))[d])) + " "
		for k := range weeks {
			t := monday.AddDate(0, 0, (k-weeks+1)*7+d)
			n, ran := count[day(t)]
			switch {
			case t.After(today):
				out[d] += "  "
			case !ran:
				out[d] += fg(m.heat(-1), "■ ")
			default:
				out[d] += fg(m.heat(n), "■ ")
			}
		}
	}
	return out
}

// --- Espacio ----------------------------------------------------------------

func (m *model) viewSpace() []string {
	h := m.bodyH()
	if m.sp == nil {
		return m.t.panel(bold(m.t.text, tr("Espacio")), "", m.w, h, flat(m.t.border), []string{"", fg(m.t.accent2, m.spinner()) + fg(m.t.dim, tr(" Midiendo…"))})
	}
	var disk []string
	if m.sp.total > 0 {
		used := float64(m.sp.total-m.sp.free) / float64(m.sp.total)
		to := m.diskColor()
		bar := m.t.bar(m.w-4, used*m.grow(), m.t.accent2, to)
		disk = []string{between(bold(m.t.text, fmt.Sprintf(tr("%.0f%% ocupado"), used*100)), fg(m.t.dim, size(m.sp.free)+tr(" libres de ")+size(m.sp.total)), m.w-4), bar, bar}
	} else {
		disk = []string{bold(m.t.warn, tr("⚠ No se ha podido medir el disco"))}
	}
	ringed := m.wide() && h >= 16 && m.sp.total > 0
	lw, lh := m.w, h-5
	const rw = 38
	if ringed {
		lw, lh = m.w-rw, h
	}
	var top int64 = 1
	for _, e := range m.sp.entries {
		top = max(top, e.size)
	}
	var lines []string
	roomy := lh-2 >= len(m.sp.entries)*2
	for _, e := range m.sp.entries {
		s := size(e.size)
		if e.err {
			s = "≥" + s
		}
		lines = append(lines, fg(m.t.text, pad(e.label, 25))+m.t.bar(lw-4-25-10, m.grow()*float64(e.size)/float64(top), m.t.accent, m.t.accent2)+bold(m.t.text, fmt.Sprintf("%10s", s)))
		if roomy {
			lines = append(lines, fg(m.t.dim, "  "+e.note))
		}
	}
	list := m.t.panel(bold(m.t.text, tr("Lo que ocupa cada cosa")), "", lw, lh, m.t.glow(), lines)
	if ringed {
		return beside(m.t.panel(bold(m.t.text, tr("Disco del sistema")), "", rw, h, m.t.glow(), m.diskRing(rw-4, h-2)), list)
	}
	return append(m.t.panel(bold(m.t.text, tr("Disco del sistema")), "", m.w, 5, m.t.glow(), disk), list...)
}

func (m *model) diskRing(w, h int) []string {
	used := float64(m.sp.total-m.sp.free) / float64(m.sp.total)
	to := m.t.ok
	if used > 0.9 {
		to = m.t.bad
	} else if used > 0.75 {
		to = m.t.warn
	}
	d := min(w, (h-5)*2) // diámetro en columnas
	lines := m.t.ring(d, d/2, used*m.grow(), m.t.accent, to).lines()
	mid := len(lines) / 2
	label := " " + fmt.Sprintf("%.0f%%", used*m.grow()*100) + " "
	at := (d - len(label)) / 2
	lines[mid] = ansi.Cut(lines[mid], 0, at) + bold(m.t.text, label) + ansi.Cut(lines[mid], at+len(label), d)
	out := make([]string, max(0, (h-len(lines)-4)/2))
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", (w-d)/2)+l)
	}
	return append(out, "",
		center(bold(m.t.accent, "● ")+fg(m.t.dim, tr("ocupado "))+bold(m.t.text, size(m.sp.total-m.sp.free)), w),
		center(fg(m.t.border, "● ")+fg(m.t.dim, tr("libre "))+bold(m.t.ok, size(m.sp.free)), w),
		center(fg(m.t.dim, tr("de ")+size(m.sp.total)), w))
}

// --- Registro ---------------------------------------------------------------

func (m *model) viewLog() []string {
	title := tr("Esta sesión")
	if m.logIdx > 0 {
		title = filepath.Base(m.logs[m.logIdx-1])
	}
	if m.raw {
		title += fg(m.t.dim, tr(" · versión técnica"))
	}
	right := fg(m.t.dim, fmt.Sprintf(tr("log %d de %d · %3.0f%%"), m.logIdx+1, len(m.logs)+1, m.vp.ScrollPercent()*100))
	out := m.t.panel(bold(m.t.text, title), m.t.pill(m.t.accent, tr("copiar"))+" "+right, m.w, m.bodyH(), m.t.glow().scroll(m.vp.YOffset(), m.vp.TotalLineCount()), strings.Split(m.vp.View(), "\n"))
	if before, _, ok := strings.Cut(ansi.Strip(out[0]), "copiar"); ok { // botón para el ratón
		x := ansi.StringWidth(before)
		m.zones = append(m.zones, zone{x - 1, x + 7, m.headH() + 1, false, copyZone})
	}
	return out
}
