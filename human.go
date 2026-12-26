package main

import (
	"fmt"
	"image/color"
	"path"
	"regexp"
	"strings"
	"time"
)

// Registro legible: lo mismo que el técnico, contado para personas.

// story es un hecho de esta sesión, anotado cuando ocurre.
type story struct {
	at   time.Time
	icon string // ✔ ⚠ ✘ ↻ ↺ ·
	text string
	sub  []string
}

func (m *model) tell(icon, text string, sub ...string) {
	m.stories = append(m.stories, story{time.Now(), icon, text, sub})
	if m.logIdx == 0 && !m.raw {
		m.showLog()
	}
}

func (m *model) iconColor(icon string) color.Color {
	switch icon {
	case "✔":
		return m.t.ok
	case "⚠":
		return m.t.warn
	case "✘":
		return m.t.bad
	case "↻", "↺":
		return m.t.accent2
	}
	return m.t.dim
}

func (m *model) sessionLines(w int) (out []string) {
	for _, s := range m.stories {
		if s.icon == "" { // título de un bloque
			if len(out) > 0 {
				out = append(out, "")
			}
			out = append(out, bold(m.t.accent, s.text)+fg(m.t.dim, "  "+s.at.Format("15:04")))
			continue
		}
		for i, l := range wrap(s.text, w-4) {
			lead := "    "
			if i == 0 {
				lead = "  " + bold(m.iconColor(s.icon), s.icon) + " "
			}
			out = append(out, lead+fg(m.t.text, l))
		}
		for _, x := range s.sub {
			for _, l := range wrap(x, w-6) {
				out = append(out, "      "+fg(m.t.dim, l))
			}
		}
	}
	return
}

// tellResult cuenta lo que ha respondido un componente.
func (m *model) tellResult(r result) {
	name := r.comp
	for _, c := range components {
		if c.id == r.comp {
			name = c.label
		}
	}
	var sub []string
	for _, it := range r.items {
		sub = append(sub, shortName(it.name)+"  "+shortVer(it.old)+" → "+shortVer(it.new))
	}
	switch {
	case r.st == stFail:
		m.tell("✘", name+": "+r.text, tr("Pulsa r para volver a consultar."))
	case r.st == stWarn:
		m.tell("⚠", name+": "+r.text)
	case len(sub) > 0:
		m.tell("↻", name+": "+plural(len(sub), tr("novedad"), tr("novedades")), sub...)
	case r.st == stPending:
		m.tell("↻", name+": "+r.text+tr(" (pulsa c para limpiar)"))
	default:
		m.tell("✔", name+": "+r.text)
	}
}

// tellEnd cuenta cómo ha acabado una actualización o una limpieza.
func (m *model) tellEnd(d evDone, what string) {
	if m.run != nil {
		for _, e := range m.run.entries {
			switch {
			case e.lv >= lvWarn && !e.summary():
				m.tell(e.icon, tr("Por qué ")+shortName(e.label())+tr(" necesita atención:"), explained(e)...)
			case e.icon == "↺":
				m.tell("↺", shortName(e.label())+": "+e.msg)
			}
		}
	}
	end := what + tr(" terminada en ") + spoken(d.dur)
	icon := "✔"
	switch {
	case d.fails > 0:
		icon, end = "✘", end+tr(", con ")+plural(d.fails, tr("error"), tr("errores"))
	case d.warns > 0:
		icon, end = "⚠", end+tr(", con ")+plural(d.warns, tr("aviso"), tr("avisos"))
	}
	if d.stopped {
		end += tr("; la paraste tú")
	}
	var sub []string
	if d.freed > 0 {
		sub = append(sub, tr("Espacio recuperado: ")+size(d.freed))
	}
	if len(d.restart) > 0 {
		sub = append(sub, tr("Conviene reiniciar: ")+strings.Join(d.restart, ", "))
	}
	m.tell(icon, end, sub...)
}

// --- Logs guardados ---------------------------------------------------------

func (e entry) label() string {
	if e.name != "" {
		return e.name
	}
	return map[string]string{"claude": "Claude", "codex": "Codex"}[e.comp] + map[bool]string{true: tr(e.comp)}[e.comp != "claude" && e.comp != "codex"]
}

var (
	buildRe  = regexp.MustCompile(`,\d{6,}\b`)
	titleRe  = regexp.MustCompile(`^macupdate (.*) — (\d\d/\d\d/\d{4} \d\d:\d\d|\d{4}-\d\d-\d\d \d\d:\d\d)`)
	failedRe = regexp.MustCompile(`^(?:Falló «(?:.*)» \(código|“(?:.*)” failed \(code) -?\d+\)(?:: (.*))?$`)
	durRe    = regexp.MustCompile(`^(\d+)m (\d+)s$`)
)

func shortVer(s string) string { return buildRe.ReplaceAllString(s, "") } // sin número interno de compilación

func shortName(s string) string { // author/tap/ttl → ttl
	if strings.Count(s, "/") == 2 && !strings.Contains(s, " ") {
		return path.Base(s)
	}
	return s
}

// explained cuenta por qué ha pasado algo y qué se puede hacer.
func explained(e entry) (out []string) {
	for _, w := range e.why {
		if f := failedRe.FindStringSubmatch(w); f != nil {
			w = tr("Un paso no se completó.")
			if f[1] != "" {
				w = fmt.Sprintf(tr("El mensaje original fue: «%s»"), strings.TrimPrefix(f[1], "Error: "))
			}
		}
		out = append(out, tr("Qué pasó: ")+w)
	}
	for _, h := range e.hints {
		out = append(out, tr("Qué hacer: ")+h)
	}
	return
}

func spoken(d time.Duration) string {
	s := int(d.Seconds() + 0.5)
	if s < 60 {
		return plural(max(1, s), tr("segundo"), tr("segundos"))
	}
	return fmt.Sprintf("%d min %d s", s/60, s%60)
}

func longDate(t time.Time) string {
	if inEnglish {
		return t.Format("Monday, January 2, 2006 · 15:04")
	}
	days := []string{"Domingo", "Lunes", "Martes", "Miércoles", "Jueves", "Viernes", "Sábado"}
	months := []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	return fmt.Sprintf("%s, %d de %s de %d · %s", days[t.Weekday()], t.Day(), months[t.Month()-1], t.Year(), t.Format("15:04"))
}

// humanRun cuenta un log guardado: primero lo que necesita atención.
func (m *model) humanRun(r runLog, w int) []string {
	var out []string
	head := func(s string) { out = append(out, "", bold(m.t.accent, s)) }
	para := func(indent int, c color.Color, s string) {
		for _, l := range wrap(s, w-indent) {
			out = append(out, strings.Repeat(" ", indent)+fg(c, l))
		}
	}
	item := func(icon, name, msg string) {
		const col = 24
		for i, l := range wrap(msg, max(10, w-4-col)) {
			lead := strings.Repeat(" ", 4+col)
			if i == 0 {
				lead = "  " + bold(m.iconColor(icon), icon) + " " + bold(m.t.text, pad(name, col-1)) + " "
			}
			out = append(out, lead+fg(m.t.text, l))
		}
	}

	date, with := r.title, ""
	if f := titleRe.FindStringSubmatch(r.title); f != nil {
		for _, layout := range []string{tr("02/01/2006 15:04"), english["02/01/2006 15:04"]} {
			if t, err := time.Parse(layout, f[2]); err == nil {
				date = longDate(t)
			}
		}
		with = tr("con macupdate")
		if strings.HasPrefix(f[1], "panel") {
			with = tr("desde el panel")
		}
	}
	out = append(out, bold(m.t.text, date)+fg(m.t.dim, "  "+with))
	fails, warns, _ := r.counts()
	icon, verdict := "✔", tr("Todo fue bien")
	switch {
	case !r.finished:
		icon, verdict = "✘", tr("Se interrumpió antes de terminar, o todavía está en marcha")
	case fails > 0:
		icon, verdict = "✘", tr("Terminó con ")+plural(fails, tr("error"), tr("errores"))
		if warns > 0 {
			verdict += tr(" y ") + plural(warns, tr("aviso"), tr("avisos"))
		}
	case warns > 0:
		icon, verdict = "⚠", tr("Terminó con ")+plural(warns, tr("aviso"), tr("avisos"))
	}
	if f := durRe.FindStringSubmatch(r.dur); f != nil {
		d, _ := time.ParseDuration(f[1] + "m" + f[2] + "s")
		verdict += tr(" · duró ") + spoken(d)
	}
	out = append(out, bold(m.iconColor(icon), icon+" "+verdict))

	if r.stopped != "" {
		para(0, m.t.warn, tr("Se paró antes de acabar: ")+r.stopped)
	}

	// Cada línea del log va a un solo apartado
	var attention, updated, solved, fine, cleaned, other []entry
	seen := map[string]bool{}
	for _, e := range r.entries {
		key := e.comp + "|" + e.name + "|" + e.msg
		switch {
		case e.lv >= lvWarn:
			if !e.summary() {
				attention = append(attention, e)
			}
		case e.icon == "↻", e.comp == "Permisos", e.comp == "Verificación":
		case e.name == "" && regexp.MustCompile(`^\d+ (actualizad|hecha|updated|done)`).MatchString(e.msg): // recuentos
		case e.comp == "Limpieza" || e.comp == "Time Machine" || e.comp == "Logs":
			cleaned = append(cleaned, e)
		default:
			if strings.Contains(e.msg, " → ") && e.icon == "✔" {
				if seen[key] {
					continue // versiones anteriores del script repetían algún paquete
				}
				seen[key] = true
				updated = append(updated, e)
			} else if saysAny(e.msg, "al día") {
				fine = append(fine, e)
			} else {
				other = append(other, e)
			}
			if e.lv == lvRecovered {
				solved = append(solved, e)
			}
		}
	}
	if len(attention) > 0 {
		head(tr("Necesita tu atención"))
		for _, e := range attention {
			item(e.icon, shortName(e.label()), e.msg)
			for _, l := range explained(e) {
				para(6, m.t.dim, l)
			}
		}
	}
	if len(updated) > 0 {
		head(fmt.Sprintf(tr("Se actualizó (%d)"), len(updated)))
		for _, e := range updated {
			msg, _, _ := strings.Cut(e.msg, " · ")
			item("✔", shortName(e.label()), shortVer(msg))
		}
	}
	if len(solved) > 0 {
		head(tr("Falló al principio, pero se resolvió solo"))
		for _, e := range solved {
			item("↺", shortName(e.label()), tr("acabó bien"))
			for _, l := range explained(e) {
				if startsAny(l, "Qué pasó: ") { // ya está resuelto: no hay nada que hacer
					para(6, m.t.dim, l)
				}
			}
		}
	}
	if len(fine) > 0 {
		head(tr("Ya estaba al día"))
		var names []string
		for _, e := range fine {
			names = append(names, shortName(e.label()))
		}
		para(4, m.t.text, strings.Join(names, ", "))
	}
	if len(cleaned) > 0 {
		head(tr("Limpieza"))
		for _, e := range cleaned {
			if e.name != "" || e.comp != "Limpieza" {
				item(e.icon, e.label(), e.msg)
				continue
			}
			for _, p := range strings.Split(e.msg, " · ") { // macupdate lo junta en una línea
				name, msg, _ := strings.Cut(p, " ")
				item("✔", name, msg)
			}
		}
	}
	if len(other) > 0 {
		head(tr("Además"))
		for _, e := range other {
			item(e.icon, shortName(e.label()), e.msg)
		}
	}
	if r.restart != "" {
		head(tr("Conviene reiniciar"))
		para(4, m.t.warn, strings.ReplaceAll(strings.ReplaceAll(r.restart, ", sesiones de ", " sesiones de "), " sesiones de ", ", sesiones de "))
	}
	if r.freed != "" || r.disk != "" {
		head(tr("Espacio en disco"))
		if r.freed != "" {
			para(4, m.t.text, tr("Recuperado: ")+r.freed)
		}
		if r.disk != "" {
			para(4, m.t.text, tr("Libre: ")+r.disk)
		}
	}
	return out
}
