package main

import (
	"context"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

const minW, minH = 72, 20

const (
	tabPanel = iota
	tabRun
	tabInstalled
	tabHistory
	tabSpace
	tabLog
)

var tabNames = []string{"Panel", "Última", "Instalado", "Historial", "Espacio", "Registro"}

var icons = map[status]string{stRunning: "…", stOK: "✔", stPending: "↻", stWarn: "⚠", stFail: "✘", stOff: "–"}

type (
	resultMsg struct {
		gen int
		res result
	}
	inventoryMsg struct {
		gen int
		inv inventory
	}
	spaceMsg struct {
		gen int
		sp  space
	}
	detailTick struct {
		gen int
		key string
	}
	detailMsg struct {
		gen int
		key string
		d   detail
	}
	demoTick struct{ gen int }
	planMsg  struct {
		gen  int
		jobs []job
	}
	eventMsg struct{ ev any }
	liveTick struct{}
	indexMsg struct {
		auto bool
		out  string
		code int
		err  error
	}
	frameMsg struct{}
)

type row struct {
	item
	on   bool
	done float64 // 0..1; hasta 0,8 es descarga
	mb   float64 // tamaño de la descarga

	phase phase  // instalación real
	text  string // qué está haciendo, o por qué no se actualizó
}

// list es la posición dentro de una lista que se desplaza.
type list struct {
	cursor, top int
	moved       bool
}

func (l *list) move(d, n, h int) {
	l.cursor = max(0, min(l.cursor+d, n-1))
	if l.cursor < l.top {
		l.top = l.cursor
	} else if l.cursor >= l.top+h {
		l.top = l.cursor - h + 1
	}
	l.top = max(0, min(l.top, n-h))
}

// zone es una zona de la pantalla que responde al ratón.
type zone struct {
	x0, x1, y int
	tab       bool
	idx       int
}

type model struct {
	parent, ctx  context.Context
	cancel       context.CancelFunc // consultas en curso
	config, home string
	demo         bool
	gen          int // descarta respuestas de una consulta anterior
	w, h, tab    int
	t            theme
	nerd         bool
	frame        int     // fotogramas dibujados
	ticking      bool    // hay un fotograma pedido
	enter        float64 // 0..1, animación de entrada de la pestaña

	res     map[string]result
	rows    []row
	pend    list
	inv     *inventory
	inst    list
	filter  string
	typing  bool
	details map[string]detail
	sp      *space
	runs    []runRec
	badRuns int

	run     *runLog // log abierto en la pestaña Última
	runErr  string
	runIdx  int
	runAll  bool // todos los pasos o solo incidencias
	runList list
	runOff  int // desplazamiento del detalle

	session []string
	logs    []string // ficheros de log
	logIdx  int      // 0 = esta sesión
	stories []story  // lo mismo, contado para personas; no se borra al repetir
	raw     bool     // Registro en versión técnica
	vp      viewport.Model

	running, summary, help bool
	elapsed                time.Duration
	speed                  []float64 // MB/s simulados
	note                   string

	planning bool  // preparando la confirmación
	plan     []job // confirmación abierta si no es nil
	planCur  int
	events   chan any
	jobRow   []int // fila de cada trabajo
	stop     *atomic.Bool
	started  time.Time
	lastGot  float64
	result   *evDone
	updating bool      // brew update en marcha
	indexAt  time.Time // de cuándo es la lista de versiones de Homebrew
	bg       *background

	planText string      // qué se está preparando
	clean    []cleanTask // ventana de limpieza abierta si no es nil
	cleanCur int
	cleanAsk string          // qué hay que cerrar antes de limpiar
	after    []string        // resultado de la actualización que ha abierto la limpieza
	trouble  map[string]bool // componentes con incidencias en la última actualización
	zones    []zone
}

func newModel(ctx context.Context, config string, demo bool) *model {
	home, _ := os.UserHomeDir()
	m := &model{bg: newBackground(), parent: ctx, config: config, home: home, demo: demo, nerd: nerdFont(),
		vp: viewport.New()}
	m.t = newTheme(true, m.nerd)
	m.reset()
	return m
}

func (m *model) reset() {
	if m.cancel != nil {
		m.cancel()
	}
	m.ctx, m.cancel = context.WithCancel(m.parent)
	m.gen++
	m.res, m.details = map[string]result{}, map[string]detail{}
	m.rows, m.inv, m.sp, m.session = nil, nil, nil, nil
	m.pend, m.inst = list{}, list{}
	m.planning, m.plan, m.result, m.clean, m.after = false, nil, nil, nil, nil
	m.running, m.summary, m.note, m.logIdx, m.elapsed, m.enter = false, false, "", 0, 0, 0
	if m.demo {
		m.runs = demoHistory()
	} else {
		data, _ := os.ReadFile(m.home + "/Library/Logs/macupdate/history.tsv")
		m.runs, m.badRuns = parseHistory(string(data))
		m.logs = logFiles(m.home)
	}
	m.loadRun(0)
	m.showLog()
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.start(), m.nextFrame())
}

// nerdFont dice si se pueden usar iconos: kitty los trae de serie; en otro
// terminal, MACUPDATE_ICONS=1 los activa y =0 los quita.
func nerdFont() bool {
	if v := os.Getenv("MACUPDATE_ICONS"); v != "" {
		return v != "0"
	}
	return os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(os.Getenv("TERM"), "kitty")
}

// --- Animación: un solo reloj, parado cuando nada se mueve ------------------

func (m *model) animating() bool {
	return m.enter < 1 || m.running || m.planning || m.updating || m.summary || (m.clean != nil && m.result != nil) || !m.queried() || m.inv == nil || m.sp == nil || m.loadingDetail()
}

func (m *model) loadingDetail() bool {
	kind, name := m.current()
	_, ok := m.details[kind+" "+name]
	return !ok && !m.demo && (kind == "cask" || kind == "formula")
}

func (m *model) nextFrame() tea.Cmd {
	if m.ticking || !m.animating() {
		return nil
	}
	m.ticking = true
	return tea.Tick(50*time.Millisecond, func(time.Time) tea.Msg { return frameMsg{} })
}

// grow es la animación de entrada con frenada suave.
func (m *model) grow() float64 { return 1 - math.Pow(1-min(1, m.enter), 3) }

func (m *model) spinner() string {
	return string([]rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")[m.frame/2%10])
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(frameMsg); ok {
		m.ticking = false
		m.frame++
		m.enter = min(1, m.enter+0.07)
		return m, m.nextFrame()
	}
	_, cmd := m.handle(msg)
	return m, tea.Batch(cmd, m.nextFrame())
}

func (m *model) start() tea.Cmd {
	m.tell("", tr("Buscando novedades"))
	gen, ctx, config, home := m.gen, m.ctx, m.config, m.home
	var cmds []tea.Cmd
	if m.demo {
		for i, c := range components {
			d := time.Duration(i+1) * 250 * time.Millisecond
			cmds = append(cmds, tea.Tick(d, func(time.Time) tea.Msg { return resultMsg{gen, demoResult(c.id, d)} }))
		}
		return tea.Batch(append(cmds,
			func() tea.Msg { return inventoryMsg{gen, demoInventory()} },
			func() tea.Msg { return spaceMsg{gen, demoSpace()} })...)
	}
	old := stale(indexTime(home))
	if old {
		cmds = append(cmds, m.updateIndex(true)) // con una lista vieja, «al día» no significaría nada
	}
	for _, c := range components {
		if c.id == "brew" && old {
			continue // se consulta cuando llegue la lista
		}
		cmds = append(cmds, func() tea.Msg { return resultMsg{gen, query(ctx, c, config)} })
	}
	return tea.Batch(append(cmds,
		func() tea.Msg { return inventoryMsg{gen, queryInventory(newRunner(ctx, config))} },
		func() tea.Msg { return spaceMsg{gen, querySpace(ctx, home)} })...)
}

func (m *model) handle(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.pend.move(0, len(m.rows), m.pendH())
		m.inst.move(0, len(m.filtered()), m.instH())
		m.runMove(0)
		m.showLog()
	case tea.BackgroundColorMsg:
		m.t = newTheme(msg.IsDark(), m.nerd)
		m.showLog()
	case resultMsg:
		if msg.gen == m.gen {
			m.addResult(msg.res)
			return m, m.wantDetail()
		}
	case inventoryMsg:
		if msg.gen == m.gen {
			m.inv = &msg.inv
			m.addLogs(msg.inv.logs)
			return m, m.wantDetail()
		}
	case spaceMsg:
		if msg.gen == m.gen {
			m.sp = &msg.sp
		}
	case detailTick:
		// Solo se consulta si el cursor sigue en el mismo sitio.
		if kind, name := m.current(); msg.gen == m.gen && msg.key == kind+" "+name {
			if _, ok := m.details[msg.key]; !ok {
				gen, ctx, config := m.gen, m.ctx, m.config
				return m, func() tea.Msg {
					return detailMsg{gen, msg.key, queryDetail(newRunner(ctx, config), kind, name)}
				}
			}
		}
	case detailMsg:
		if msg.gen == m.gen {
			m.details[msg.key] = msg.d
			m.addLogs(msg.d.logs)
		}
	case copiedMsg:
		m.note = plural(msg.lines, tr("línea copiada"), tr("líneas copiadas")) + tr(": pega con ⌘V donde quieras")
		if msg.err != nil {
			m.note = tr("No se pudo copiar: ") + msg.err.Error()
		}
	case planMsg, cleanMsg, eventMsg, liveTick, indexMsg:
		return m, m.handleInstall(msg)
	case demoTick:
		if msg.gen == m.gen && m.running {
			return m, m.advance()
		}
	case tea.MouseWheelMsg:
		if m.tab == tabRun && m.overDetail(msg.X, msg.Y) {
			m.runOff += map[bool]int{true: -3, false: 3}[msg.Button == tea.MouseWheelUp]
			return m, nil
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			return m, m.scroll(-1)
		case tea.MouseWheelDown:
			return m, m.scroll(1)
		}
	case tea.MouseClickMsg:
		return m, m.click(msg.X, msg.Y)
	case tea.KeyPressMsg:
		if m.typing {
			return m, m.typeFilter(msg)
		}
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *model) addResult(r result) {
	if r.comp == "brew" && !m.demo {
		m.indexAt = indexTime(m.home)
	}
	m.res[r.comp] = r
	// Las filas siguen el orden de los componentes, no el de llegada; lo ya
	// marcado se conserva, y el cursor también si el usuario lo ha movido.
	old, current := map[string]row{}, ""
	for i, x := range m.rows {
		old[x.kind+x.comp+x.name] = x
		if m.pend.moved && i == m.pend.cursor {
			current = x.kind + x.comp + x.name
		}
	}
	m.rows = nil
	for _, c := range components {
		for _, it := range m.res[c.id].items {
			key := it.kind + it.comp + it.name
			x, ok := old[key]
			if !ok {
				x = row{item: it}
				x.on = m.can(x)
			}
			if m.demo {
				x.mb = demoMB[len(m.rows)%len(demoMB)]
			}
			if key == current {
				m.pend.cursor = len(m.rows)
			}
			m.rows = append(m.rows, x)
		}
	}
	m.pend.move(0, len(m.rows), m.pendH())
	m.addLogs(r.logs)
	m.tellResult(r)
}

// --- Registro ---------------------------------------------------------------

func (m *model) addLogs(l []string) {
	m.session = append(m.session, l...)
	if m.logIdx == 0 {
		m.showLog()
	}
}

func (m *model) showLog() {
	bottom := m.logIdx == 0 && m.vp.AtBottom()
	m.vp.SetWidth(max(1, m.w-4))
	m.vp.SetHeight(max(1, m.bodyH()-2))
	lines := m.logSource()
	var out []string
	switch w := max(20, m.w-4); {
	case m.raw:
		for _, l := range lines {
			out = append(out, m.paint(pad(clean(l), w)))
		}
	case m.logIdx == 0:
		out = m.sessionLines(w)
	default:
		out = m.humanRun(parseRunLog(strings.Join(lines, "\n")), w)
	}
	m.vp.SetContentLines(out)
	if bottom {
		m.vp.GotoBottom()
	}
}

// logSource son las líneas originales del registro elegido.
func (m *model) logSource() []string {
	if m.logIdx == 0 {
		return m.session
	}
	data, err := os.ReadFile(m.logs[m.logIdx-1])
	if err != nil {
		data = []byte(tr("✘ no se puede leer: ") + err.Error())
	}
	return strings.Split(string(data), "\n")
}

// paint colorea una línea del registro según lo que cuenta.
func (m *model) paint(l string) string {
	has := func(subs ...string) bool {
		return slices.ContainsFunc(subs, func(s string) bool { return strings.Contains(l, s) })
	}
	switch {
	case strings.HasPrefix(l, "$ "), strings.HasPrefix(l, "--- "):
		return bold(m.t.accent2, l)
	case has("✘", "Error"):
		return fg(m.t.bad, l)
	case has("⚠", "Warning"):
		return fg(m.t.warn, l)
	case has("✔", "🍺"):
		return fg(m.t.ok, l)
	case strings.HasPrefix(l, "==>"):
		return fg(m.t.info, l)
	}
	return fg(m.t.text, l)
}

// --- Teclado y ratón --------------------------------------------------------

func (m *model) queried() bool { return len(m.res) == len(components) }

func (m *model) goTab(i int) tea.Cmd {
	m.tab, m.help, m.note, m.enter = (i+len(tabNames))%len(tabNames), false, "", 0
	return m.wantDetail()
}

func (m *model) scroll(d int) tea.Cmd {
	switch m.tab {
	case tabPanel:
		m.pend.moved = true
		m.pend.move(d, len(m.rows), m.pendH())
	case tabRun:
		m.runMove(d)
	case tabInstalled:
		m.inst.move(d, len(m.filtered()), m.instH())
	case tabLog:
		if d < 0 {
			m.vp.ScrollUp(-d)
		} else {
			m.vp.ScrollDown(d)
		}
	}
	return m.wantDetail()
}

func (m *model) click(x, y int) tea.Cmd {
	for _, z := range m.zones {
		if y != z.y || x < z.x0 || x >= z.x1 {
			continue
		}
		if z.idx == copyZone {
			return m.copyLog()
		}
		if z.tab {
			return m.goTab(z.idx)
		}
		if m.tab == tabRun {
			m.runMove(z.idx - m.runList.cursor)
		} else if m.tab == tabInstalled {
			m.inst.cursor = z.idx
		} else if m.pend.cursor == z.idx {
			m.toggle() // segundo clic en la misma fila
		} else {
			m.pend.cursor, m.pend.moved = z.idx, true
		}
		return m.wantDetail()
	}
	return nil
}

// overDetail dice si el ratón está sobre el detalle de la pestaña Última.
func (m *model) overDetail(x, y int) bool {
	if m.wide() {
		return x >= m.w*2/5
	}
	return y >= m.headH()+1+runHeadH+m.runListH()
}

func (m *model) toggle() {
	if !m.running && m.pend.cursor < len(m.rows) && m.can(m.rows[m.pend.cursor]) {
		m.rows[m.pend.cursor].on = !m.rows[m.pend.cursor].on
	}
}

func (m *model) typeFilter(msg tea.KeyPressMsg) tea.Cmd {
	switch k := msg.String(); k {
	case "ctrl+c":
		return m.key(k)
	case "enter":
		m.typing = false
	case "esc":
		m.typing, m.filter = false, ""
	case "up":
		return m.scroll(-1)
	case "down":
		return m.scroll(1)
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	default:
		m.filter += clean(msg.Key().Text)
	}
	m.inst.move(0, len(m.filtered()), m.instH())
	return m.wantDetail()
}

func (m *model) key(k string) tea.Cmd {
	if m.running && !m.demo && (k == "ctrl+c" || k == "q") {
		m.note = tr("Hay trabajo en marcha: pulsa s para parar cuando termine lo actual")
		return nil
	}
	if m.plan != nil && k != "ctrl+c" {
		return m.planKey(k)
	}
	if m.clean != nil && k != "ctrl+c" {
		return m.cleanKey(k)
	}
	if k == "ctrl+c" || k == "q" {
		m.cancel()
		return tea.Quit
	}
	if m.summary && !m.demo && (m.planning || k == "c") { // el resultado sigue a la vista mientras se mira qué limpiar
		return m.openClean()
	}
	if m.help || m.summary { // cualquier otra tecla cierra la ventana superpuesta
		again := m.summary && !m.demo // tras actualizar, se vuelve a consultar
		m.help, m.summary = false, false
		if again {
			m.reset()
			return m.start()
		}
		return nil
	}
	m.note = ""
	page := max(1, m.bodyH()-4)
	switch k {
	case "?":
		m.help = true
	case "1", "2", "3", "4", "5", "6":
		return m.goTab(int(k[0] - '1'))
	case "tab", "right", "l":
		return m.goTab(m.tab + 1)
	case "shift+tab", "left", "h":
		return m.goTab(m.tab - 1)
	case "up", "k":
		return m.scroll(-1)
	case "down", "j":
		return m.scroll(1)
	case "pgup":
		if m.tab == tabRun {
			m.runOff -= max(1, page-runHeadH)
			return nil
		}
		return m.scroll(-page)
	case "pgdown":
		if m.tab == tabRun {
			m.runOff += max(1, page-runHeadH)
			return nil
		}
		return m.scroll(page)
	case "home", "g":
		return m.scroll(-1 << 20)
	case "end", "G":
		return m.scroll(1 << 20)
	case "esc":
		m.filter = ""
		m.inst.move(0, len(m.filtered()), m.instH())
	case "/":
		cmd := m.goTab(tabInstalled)
		m.typing = true
		return cmd
	case "f":
		if m.tab == tabRun {
			m.runAll = !m.runAll
			m.runList = list{}
			m.runMove(0)
		}
	case "[", "]":
		if m.tab == tabRun && len(m.logs) > 0 {
			d := 1 // ] va hacia atrás en el tiempo, como en Registro
			if k == "[" {
				d = -1
			}
			m.loadRun((m.runIdx + d + len(m.logs)) % len(m.logs))
		}
		if m.tab == tabLog {
			d := 1
			if k == "[" {
				d = -1
			}
			m.logIdx = (m.logIdx + d + len(m.logs) + 1) % (len(m.logs) + 1)
			m.showLog()
			m.vp.GotoTop()
		}
	case "space":
		if m.tab == tabPanel {
			m.toggle()
		}
	case "a":
		if m.tab == tabPanel && !m.running {
			on, total := m.selected()
			for i := range m.rows {
				m.rows[i].on = m.can(m.rows[i]) && on < total
			}
		}
	case "r":
		if m.busy() {
			m.note = tr("Espera a que termine lo que está en marcha")
			return nil
		}
		m.reset()
		return m.start()
	case "c":
		return m.openClean()
	case "y":
		return m.copyLog()
	case "t":
		if m.tab == tabLog {
			m.raw = !m.raw
			m.showLog()
			if m.logIdx == 0 {
				m.vp.GotoBottom()
			} else {
				m.vp.GotoTop()
			}
		}
	case "u":
		return m.updateIndex(false)
	case "s":
		if m.running && !m.demo {
			m.stop.Store(true)
		}
	case "enter":
		return m.launch()
	}
	return nil
}

func (m *model) launch() tea.Cmd {
	on, _ := m.selected()
	switch {
	case m.tab != tabPanel || m.busy():
	case !m.queried():
		m.note = tr("Espera a que terminen las consultas")
	case on == 0:
		m.note = tr("No hay nada marcado para actualizar desde aquí")
	case !m.demo:
		return m.openPlan()
	default:
		for i := range m.rows {
			m.rows[i].done = 0
		}
		m.running, m.elapsed, m.speed = true, 0, nil
		return m.tick()
	}
	return nil
}

func (m *model) selected() (on, total int) {
	for _, r := range m.rows {
		if m.can(r) {
			total++
			if r.on {
				on++
			}
		}
	}
	return
}

func (m *model) filtered() []pkg {
	if m.inv == nil {
		return nil
	}
	if m.filter == "" {
		return m.inv.pkgs
	}
	f := strings.ToLower(m.filter)
	var out []pkg
	for _, p := range m.inv.pkgs {
		if strings.Contains(strings.ToLower(p.name+" "+kindName(p.kind)+" "+tr(p.note)), f) {
			out = append(out, p)
		}
	}
	return out
}

// current es el paquete bajo el cursor, si tiene ficha de Homebrew.
func (m *model) current() (kind, name string) {
	switch m.tab {
	case tabPanel:
		if m.pend.cursor < len(m.rows) {
			kind, name = m.rows[m.pend.cursor].kind, m.rows[m.pend.cursor].name
		}
	case tabInstalled:
		if ps := m.filtered(); m.inst.cursor < len(ps) {
			kind, name = ps[m.inst.cursor].kind, ps[m.inst.cursor].name
		}
	}
	return
}

// wantDetail pide la ficha cuando el cursor lleva un momento parado.
func (m *model) wantDetail() tea.Cmd {
	kind, name := m.current()
	key, gen := kind+" "+name, m.gen
	if _, ok := m.details[key]; ok || m.demo || (kind != "cask" && kind != "formula") {
		return nil
	}
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return detailTick{gen, key} })
}
