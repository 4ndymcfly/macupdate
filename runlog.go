package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Lectura de un log de macupdate. El script escribe primero las órdenes, con su
// código y su salida, y después la línea con el resultado: por eso cada orden se
// asigna a la siguiente línea ✔/⚠/✘.

type level int

const (
	lvOK        level = iota
	lvInfo            // omitido o repetido: no es un fallo
	lvRecovered       // algo falló por el camino, pero acabó bien
	lvWarn
	lvFail
)

type cmdRec struct {
	cmd   string
	code  int
	query bool
	out   []string
}

type entry struct {
	comp, name, msg string // name vacío: línea del componente
	icon            string
	lv              level
	cmds            []cmdRec
	extra           []string // detalle que el script escribió debajo
	why, hints      []string
}

type runLog struct {
	title, dur, restart string
	freed, disk         string
	stopped             string // por qué no se empezó todo
	verdict             string
	finished            bool
	entries             []entry
}

const subW = 22 // SUB_W de macupdate.sh

var (
	cmdLine  = regexp.MustCompile(`^--- (salida de|consulta|output of|query): (.*) \((?:código|code) (-?\d+)\) ---$`)
	compLine = regexp.MustCompile(`^(✔|⚠|✘|↻|⏭|↑) (Permisos|Permissions|Homebrew|App Store|claude|codex|macOS|Verificación|Verification|Limpieza|Cleanup|Time Machine|Logs) +(.*)$`)
	subLine  = regexp.MustCompile(`^   (✔|⚠|✘|↺|⏭|⏹) (\S.*)$`)
	timeLine = regexp.MustCompile(`^(Permisos|Permissions|Homebrew|App Store|claude|codex|macOS|Verificación|Verification|Limpieza|Cleanup|Time Machine) — \d+ s$`)
	secsTail = regexp.MustCompile(` +\d+ s$`)
	masNoise = regexp.MustCompile(`not indexed in Spotlight|Indexing now; will likely complete|MAS_NO_AUTO_INDEX`)
)

func parseRunLog(text string) runLog {
	var r runLog
	var cmds []cmdRec
	comp, inBlock, inBox := "", false, false
	add := func(e entry) {
		e.cmds, cmds, inBlock = cmds, nil, false
		e.msg = strings.TrimSpace(secsTail.ReplaceAllString(e.msg, ""))
		r.entries = append(r.entries, e)
	}
	for i, raw := range strings.Split(text, "\n") {
		l := strings.TrimRight(clean(raw), " ")
		switch {
		case i == 0:
			r.title = strings.TrimSpace(l)
			continue
		case strings.HasPrefix(l, "╭─ Resumen"), strings.HasPrefix(l, "╭─ Summary"):
			inBox, inBlock = true, false
			continue
		case strings.HasPrefix(l, "╰"):
			inBox = false
			continue
		}
		if inBox {
			l = strings.Trim(l, "│ ")
			if v, ok := cutAny(l, "Duración"); ok {
				r.dur, r.finished = strings.TrimSpace(v), true
			} else if v, ok := cutAny(l, "Reinicia"); ok {
				r.restart = strings.TrimSpace(v)
			} else if v, ok := cutAny(l, "Liberado"); ok {
				r.freed = strings.TrimSpace(v)
			} else if v, ok := cutAny(l, "Disco libre"); ok {
				r.disk = strings.TrimSpace(v)
			}
			continue
		}
		if r.finished { // tras el resumen solo queda el veredicto
			if r.verdict == "" && l != "" {
				r.verdict = l
			}
			continue
		}
		if m := cmdLine.FindStringSubmatch(l); m != nil {
			code, _ := strconv.Atoi(m[3])
			cmds = append(cmds, cmdRec{cmd: m[2], code: code, query: m[1] == "consulta" || m[1] == "query"})
			inBlock = true
		} else if m := compLine.FindStringSubmatch(l); m != nil {
			comp = canonComp(m[2])
			add(entry{comp: comp, icon: m[1], msg: m[3]})
		} else if m := subLine.FindStringSubmatch(l); m != nil {
			name, msg := splitName(m[2])
			add(entry{comp: comp, name: name, icon: m[1], msg: msg})
		} else if timeLine.MatchString(l) || startsAny(l, "Espacio libre APFS") {
			inBlock = false
		} else if l == "" || masNoise.MatchString(l) || strings.HasPrefix(l, "   │") {
			continue // el script repite con │ la salida que ya está arriba
		} else if t := strings.TrimSpace(l); startsAny(t, "parada a petición tuya") || startsAny(t, "se cerró la ventana") {
			r.stopped = t
		} else if inBlock {
			c := &cmds[len(cmds)-1]
			c.out = append(c.out, l)
		} else if n := len(r.entries); n > 0 && strings.HasPrefix(l, "   ") {
			r.entries[n-1].extra = append(r.entries[n-1].extra, strings.TrimSpace(l))
		}
	}
	if len(cmds) > 0 { // se cortó antes de escribir el resultado
		add(entry{comp: comp, icon: "✘", msg: tr("la ejecución se cortó aquí")})
	}
	for i := range r.entries {
		r.entries[i].explain()
	}
	return r
}

// canonComp da el nombre con el que se compara un componente, sea cual sea el
// idioma del log; en pantalla se enseña con tr.
func canonComp(s string) string {
	for _, c := range []string{"Permisos", "Verificación", "Limpieza"} {
		if s == english[c] {
			return c
		}
	}
	return s
}

func splitName(s string) (name, msg string) {
	if r := []rune(s); len(r) > subW && r[subW] == ' ' {
		return strings.TrimSpace(string(r[:subW])), strings.TrimSpace(string(r[subW:]))
	}
	name, msg, _ = strings.Cut(s, " ")
	return name, strings.TrimSpace(msg)
}

// failed dice si una orden falló de verdad: brew outdated devuelve 1 cuando hay
// pendientes entre los paquetes nombrados, y eso es normal.
func (c cmdRec) failed() bool {
	pending := c.code == 1 && strings.HasPrefix(c.cmd, "brew outdated") && len(c.out) > 0 && !startsAny(c.out[0], "(sin salida)")
	return c.code != 0 && !pending
}

// cause es el motivo tal cual lo dio el programa: el último eslabón de
// «Caused by», la última línea de error o, si no hay, la última línea.
func (c cmdRec) cause() string {
	last, inChain := "", false
	for _, l := range c.out {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "Caused by"):
			inChain = true
		case inChain && regexp.MustCompile(`^\d+: `).MatchString(t):
			_, last, _ = strings.Cut(t, ": ")
		case !inChain && regexp.MustCompile(`(?i)^(error|fatal|npm error)|Tiempo máximo agotado|Time limit reached`).MatchString(t):
			last = t
		}
	}
	if last == "" && len(c.out) > 0 && !startsAny(c.out[len(c.out)-1], "(sin salida)") {
		last = strings.TrimSpace(c.out[len(c.out)-1])
	}
	return last
}

var hintRules = []struct {
	re   *regexp.Regexp
	hint string
}{
	{regexp.MustCompile(`(?i)no route to host|network is unreachable|connection refused`), "No se llegó al servidor: es un problema de red, no del paquete. Suele bastar con repetir."},
	{regexp.MustCompile(`(?i)could not resolve|EAI_AGAIN|name or service not known`), "No se pudo resolver el nombre del servidor (DNS). Revisa la conexión y repite."},
	{regexp.MustCompile(`(?i)timed out|ETIMEDOUT|connection reset`), "La conexión se cortó o tardó demasiado. Suele bastar con repetir."},
	{regexp.MustCompile(`Tiempo máximo agotado|Time limit reached`), "La orden superó el tiempo máximo que le da macupdate y se detuvo."},
	{regexp.MustCompile(`(?i)no space left`), "No queda espacio en el disco."},
	{regexp.MustCompile(`(?i)a terminal is required|no password was provided|askpass`), "No llegó la autorización del Apple Watch o de Touch ID. Repite, o usa macupdate, que admite contraseña."},
	{regexp.MustCompile(`(?i)a password is required|autorización de administrador|administrator approval`), "Faltó la autorización de administrador (Apple Watch, Touch ID o contraseña)."},
	{regexp.MustCompile(`(?i)permission denied|operation not permitted`), "macOS denegó el permiso para tocar algún archivo."},
	{regexp.MustCompile(`(?i)sha-?256 mismatch|checksum`), "Lo descargado no coincide con lo que esperaba Homebrew. Suele arreglarse cuando actualizan el cask."},
	{regexp.MustCompile(`(?i)already an App at`), "Ya hay una app con ese nombre que Homebrew no instaló."},
}

var masUpdated = regexp.MustCompile(`==> Updated .* \(([^()]*)\) in /`)

// explain decide la gravedad y redacta el porqué, solo con lo que dice el log.
func (e *entry) explain() {
	e.lv = map[string]level{"✘": lvFail, "⚠": lvWarn, "⏭": lvInfo}[e.icon]
	why := func(s string) {
		if !slices.Contains(e.why, s) {
			e.why = append(e.why, s)
		}
	}
	hint := func(s string) {
		if !slices.Contains(e.hints, s) {
			e.hints = append(e.hints, s)
		}
	}
	for _, c := range e.cmds {
		if c.failed() {
			if e.lv < lvRecovered {
				e.lv = lvRecovered
			}
			s := fmt.Sprintf(tr("Falló «%s» (código %d)"), c.cmd, c.code)
			if x := c.cause(); x != "" {
				s += ": " + x
			}
			why(s)
			for _, r := range hintRules {
				if r.re.MatchString(strings.Join(c.out, "\n")) {
					hint(tr(r.hint))
				}
			}
		}
		for _, l := range c.out {
			if again, ok := cutAny(l, "Reintentando "); ok {
				e.lv = max(e.lv, lvRecovered)
				why(tr("La primera vez falló por la red y se repitió: ") + again)
			}
			if strings.HasPrefix(l, "Warning: Not upgrading") && e.lv == lvOK {
				e.lv = lvInfo
				why(tr("Repetida: ya estaba actualizada y no se instaló nada. ") + l)
			}
		}
	}
	has := func(s string) bool { return saysAny(e.msg, s) }
	switch {
	case has("versión sin confirmar"):
		done := ""
		for _, c := range e.cmds {
			if m := masUpdated.FindStringSubmatch(strings.Join(c.out, "\n")); m != nil && c.code == 0 {
				done = m[1]
			}
		}
		if done != "" {
			why(tr("La instalación terminó bien (mas dice que dejó la ") + done + tr("), pero «mas list» no mostraba esa versión al comprobarlo justo después."))
			hint(tr("Suele ser un falso aviso: Spotlight aún no había indexado la app. Desde macupdate 1.7.2 se comprueba también en la propia app."))
		} else {
			why(tr("La orden de actualizar terminó, pero la versión instalada que se leyó después no era la esperada."))
		}
	case has("está abierta"):
		why(tr("La app estaba abierta y no se autorizó cerrarla, así que no se tocó."))
		hint(tr("Ciérrala y vuelve a ejecutar macupdate."))
	case has("no se ha cerrado") && has("omitida"):
		why(tr("Se le pidió que se cerrara y no lo hizo a tiempo. macupdate no fuerza el cierre."))
		hint(tr("Ciérrala a mano y vuelve a ejecutar macupdate."))
	case has("instálala a mano"):
		why(tr("Tiene un instalador manual: macupdate solo avisa de que hay versión nueva."))
	case has("autorización de administrador"):
		hint(tr("Faltó la autorización de administrador (Apple Watch, Touch ID o contraseña)."))
	case has("se cortó aquí"):
		why(tr("El log acaba sin resultado: la ejecución se interrumpió o todavía está en marcha."))
	}
	if e.summary() {
		why(tr("Es el recuento del componente: el motivo está en las líneas anteriores."))
	}
	if e.lv >= lvWarn && len(e.why) == 0 {
		why(tr("El script lo marcó así, pero el log no guarda una orden fallida que lo explique."))
	}
}

var tally = regexp.MustCompile(`^\d+ (?:de|of) \d+ (actualizad[oa]s|hechas|updated|done)$`)

// summary dice si la línea («0 de 1 actualizadas») solo resume avisos ya listados.
func (e entry) summary() bool { return e.name == "" && tally.MatchString(e.msg) }

// counts cuenta avisos, errores y tropiezos recuperados.
func (r runLog) counts() (fails, warns, recovered int) {
	for _, e := range r.entries {
		switch e.lv {
		case lvFail:
			fails++
		case lvWarn:
			if !e.summary() {
				warns++
			}
		case lvRecovered:
			recovered++
		}
	}
	return
}
