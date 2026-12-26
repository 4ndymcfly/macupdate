package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type reply struct {
	out, err string
	code     int
}

func fake(t *testing.T, replies map[string]reply) *runner {
	t.Helper()
	config := filepath.Join(t.TempDir(), "config.zsh")
	os.WriteFile(config, []byte("GREEDY_CASKS=(copilot-cli agy\n  notes-x)\nMANUAL_CASKS=(handmade)\n"), 0o600)
	return &runner{ctx: context.Background(), config: config, home: t.TempDir(),
		exec: func(_ context.Context, args []string) (string, string, int, error) {
			r, ok := replies[strings.Join(args, " ")]
			if !ok {
				t.Errorf("orden inesperada: %v", args)
			}
			return r.out, r.err, r.code, nil
		}}
}

func TestReadOnly(t *testing.T) {
	for _, bad := range []string{"brew upgrade x", "brew update", "brew cleanup", "brew cleanup --prune=all", "brew autoremove", "npm cache verify", "mas upgrade 1", "sudo -n mas upgrade",
		"claude update", "codex update", "softwareupdate -i -a", "tmutil deletelocalsnapshots /", "npm install -g x", "rm --version", "pgrep x", "brew uninstall x", "mas uninstall 1"} {
		r := &runner{exec: func(context.Context, []string) (string, string, int, error) {
			t.Errorf("se ha ejecutado: %s", bad)
			return "", "", 0, nil
		}}
		if _, _, err := r.run(strings.Fields(bad)...); err != errNotReadOnly {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func brewReplies() map[string]reply {
	return map[string]reply{
		"brew outdated --verbose --formula":                                {out: "author/tap/ttl (0.27.2) < 0.28.0\nnotes-x (1) < 2\n"},
		"brew outdated --verbose --cask":                                   {out: "notes-x (26.1) != 26.2\nhandmade (1.9.2) != 1.9.3\n"},
		"brew list --cask -1":                                              {out: "notes-x\nagy\nother\n"},
		"brew outdated --verbose --cask --greedy-auto-updates notes-x agy": {out: "notes-x (26.1) != 26.2\nagy (1.6.1,58) != 1.6.2,57\n", code: 1},
	}
}

func TestBrew(t *testing.T) {
	res := queryBrew(fake(t, brewReplies()))
	var got []string
	for _, i := range res.items {
		s := i.name + " " + i.old + ">" + i.new
		if i.manual {
			s += " manual"
		}
		got = append(got, s)
	}
	want := "author/tap/ttl 0.27.2>0.28.0|notes-x 1>2|notes-x 26.1>26.2|handmade 1.9.2>1.9.3 manual|agy 1.6.1,58>1.6.2,57"
	if strings.Join(got, "|") != want || res.st != stPending {
		t.Errorf("%v %v", res.st, got)
	}
}

func TestBrewErrors(t *testing.T) {
	for _, bad := range []reply{{code: 1}, {out: "algo raro"}} {
		rs := brewReplies()
		rs["brew outdated --verbose --cask"] = bad
		if res := queryBrew(fake(t, rs)); res.st != stFail {
			t.Errorf("%+v: %+v", bad, res)
		}
	}
}

func TestMas(t *testing.T) {
	cmd := "mas outdated"
	res := queryMas(fake(t, map[string]reply{cmd: {out: "1295203466  Windows App  (11.4.5 -> 11.4.6)\n"}}))
	if len(res.items) != 1 || res.items[0].name != "Windows App" || res.items[0].new != "11.4.6" {
		t.Errorf("%+v", res)
	}
	if res := queryMas(fake(t, map[string]reply{cmd: {err: "Warning: not indexed"}})); res.st != stOK {
		t.Errorf("%+v", res)
	}
	if res := queryMas(fake(t, map[string]reply{cmd: {code: 1}})); res.st != stFail {
		t.Errorf("%+v", res)
	}
}

func TestMacOS(t *testing.T) {
	for _, c := range []struct {
		r  reply
		st status
	}{
		{reply{err: "No new software available."}, stOK},
		{reply{out: "* Label: x\n\tTitle: macOS 27.4, Version: 27.4, Size: 1K,\n"}, stPending},
		{reply{out: "otra cosa"}, stFail},
	} {
		res := queryMacOS(fake(t, map[string]reply{"sw_vers -productVersion": {out: "27.3.1"}, "softwareupdate -l": c.r}))
		if res.st != c.st {
			t.Errorf("%+v: %+v", c.r, res)
		}
	}
}

func TestCLI(t *testing.T) {
	res := queryClaude(fake(t, map[string]reply{"claude --version": {out: "2.1.355 (Claude Code)"}, "npm view @anthropic-ai/claude-code version": {out: "2.1.357\n"}}))
	if res.st != stPending || res.items[0].old != "2.1.355" || res.items[0].new != "2.1.357" {
		t.Errorf("%+v", res)
	}
	res = queryClaude(fake(t, map[string]reply{"claude --version": {out: "2.1.355"}, "npm view @anthropic-ai/claude-code version": {code: 1}}))
	if res.st != stWarn {
		t.Errorf("%+v", res)
	}
}

func loaded(w, h int) *model {
	m := newModel(context.Background(), "", true)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	for i := len(components) - 1; i >= 0; i-- { // llegan desordenados
		m.Update(resultMsg{m.gen, demoResult(components[i].id, 0)})
	}
	m.Update(inventoryMsg{m.gen, demoInventory()})
	m.Update(spaceMsg{m.gen, demoSpace()})
	return m
}

// Cada pantalla debe llenar la ventana exacta, en cualquier tamaño y momento.
func TestLayout(t *testing.T) {
	check := func(m *model, what string) {
		t.Helper()
		lines := strings.Split(m.render(), "\n")
		if len(lines) != m.h {
			t.Errorf("%s %d×%d: %d líneas", what, m.w, m.h, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > m.w {
				t.Errorf("%s %d×%d: línea de %d: %q", what, m.w, m.h, w, ansi.Strip(l))
			}
		}
	}
	for _, s := range [][2]int{{72, 20}, {80, 24}, {95, 22}, {96, 22}, {100, 28}, {130, 40}, {220, 65}} {
		for _, when := range []string{"vacío", "cargado", "en marcha", "terminado"} {
			m := loaded(s[0], s[1])
			switch when {
			case "vacío":
				m.reset()
				m.runs = nil
			case "en marcha":
				m.key("enter")
				for range 20 {
					m.advance()
				}
			case "terminado":
				m.key("enter")
				for m.running {
					m.advance()
				}
				check(m, "resumen")
				m.key("x")
			}
			for tab := range tabNames {
				m.goTab(tab)
				check(m, when+" "+tabNames[tab])
			}
			m.key("?")
			check(m, "ayuda")
			m.key("x")
			for i := 0; m.ticking || i == 0; i++ { // cargado y quieto: el reloj se para
				m.Update(frameMsg{})
				if when == "vacío" || when == "en marcha" {
					break
				}
				if i > 100 {
					t.Fatalf("%s: la animación no se detiene", when)
				}
			}
		}
	}
	m := loaded(30, 8)
	if r := m.render(); strings.Contains(r, "\n") || ansi.StringWidth(r) > 30 {
		t.Errorf("ventana pequeña: %q", r)
	}
}

func TestDemo(t *testing.T) {
	m := loaded(100, 30)
	if on, total := m.selected(); on != 7 || total != 7 || m.pend.cursor != 0 || m.rows[0].comp != "brew" {
		t.Fatalf("%d/%d %+v", on, total, m.rows)
	}
	m.key("space")
	m.key("enter")
	for i := 0; m.running && i < 5000; i++ {
		m.advance()
	}
	if m.running || !m.summary || m.rows[0].done != 0 || m.rows[1].done != 1 || m.rows[6].done != 1 {
		t.Errorf("%+v", m.rows)
	}
	old := m.gen
	m.key("x")
	m.key("r")
	m.Update(resultMsg{old, demoResult("brew", 0)})
	if len(m.res) != 0 {
		t.Error("acepta respuestas de una consulta anterior")
	}
}

func TestFilterAndMouse(t *testing.T) {
	m := loaded(120, 30)
	m.key("/")
	for _, r := range "mas-q" { // la q se escribe, no cierra
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if m.filter != "mas-q" || len(m.filtered()) != 0 {
		t.Errorf("%q %d", m.filter, len(m.filtered()))
	}
	m.render()
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if n := len(m.filtered()); n == 0 || n >= 40 {
		t.Errorf("%q %d", m.filter, n)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	// Un clic en cada fila visible debe caer en la fila que se ve ahí
	for _, tab := range []int{tabPanel, tabInstalled} { // la pestaña Última comparte mecanismo
		m.goTab(tab)
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		n := 0
		for _, z := range m.zones {
			if z.tab {
				continue
			}
			n++
			name := ""
			if tab == tabPanel {
				name = m.rows[z.idx].name
			} else {
				name = m.filtered()[z.idx].name
			}
			if !strings.Contains(lines[z.y], name) {
				t.Errorf("fila %d: %q no está en %q", z.y, name, lines[z.y])
			}
		}
		if n < 7 {
			t.Errorf("solo %d filas con ratón", n)
		}
	}
	for _, z := range m.zones {
		if z.tab && z.idx == tabHistory {
			m.Update(tea.MouseClickMsg{X: z.x0, Y: z.y, Button: tea.MouseLeft})
		}
	}
	if m.tab != tabHistory {
		t.Error("el clic no cambia de pestaña")
	}
}

func TestHistoryAndSizes(t *testing.T) {
	runs, bad := parseHistory("2026-12-23T11:17:31\t1.7.1\t113\t15\t1791320064\tavisos\nrota\n")
	if len(runs) != 1 || bad != 1 || runs[0].updates != 15 || runs[0].dur != 113*time.Second || runs[0].status != "avisos" {
		t.Errorf("%+v %d", runs, bad)
	}
	// Mismos valores que el resumen de macupdate de ese día
	if a, b := size(73671651328), clock(113*time.Second); a != "68,6G" || b != "1m 53s" {
		t.Error(a, b)
	}
}

func TestInventoryAndDetail(t *testing.T) {
	inv := queryInventory(fake(t, map[string]reply{
		"brew list --cask --versions":    {out: "notes-x 26.2\nhandmade 1.9\nother 1\n"},
		"brew list --formula --versions": {out: "deno 2.9.9 2.9.10\n"},
		"mas list":                       {code: 1},
	}))
	if len(inv.pkgs) != 4 || inv.pkgs[0].note != "forzada" || inv.pkgs[1].note != "solo aviso" || inv.pkgs[2].note != "" || len(inv.errs) != 1 {
		t.Errorf("%+v", inv)
	}
	d := queryDetail(fake(t, map[string]reply{
		"brew info --json=v2 --cask foo":                  {out: `{"formulae":[],"casks":[{"desc":"Una app","homepage":"https://x","auto_updates":true,"artifacts":[{"uninstall":[{"quit":"x"}]},{"app":["Foo.app"]}]}]}`},
		`pgrep -f /Applications/Foo\.app/Contents/MacOS/`: {out: "12"},
	}), "cask", "foo")
	if d.err != "" || d.desc != "Una app" || !d.auto || d.open != "Foo" {
		t.Errorf("%+v", d)
	}
}

func TestClean(t *testing.T) {
	if s := clean("a\x1b[31mb\x1b[2Jc\rd\x07\te"); s != "abcd  e" {
		t.Errorf("%q", s)
	}
}

func find(r runLog, name string) entry {
	for _, e := range r.entries {
		if e.name == name || e.name == "" && e.comp == name && e.icon != "↻" {
			return e
		}
	}
	return entry{}
}

func TestRunLog(t *testing.T) {
	r := parseRunLog(demoLog)
	if f, w, rec := r.counts(); f != 1 || w != 2 || rec != 1 || !r.finished || r.dur != "1m 02s" || r.restart != "sesiones de codex" {
		t.Errorf("%d %d %d %+v", f, w, rec, r)
	}
	for name, want := range map[string]struct {
		lv   level
		text string
	}{
		"app-ejemplo-uno": {lvOK, ""},
		"app-ejemplo-dos": {lvFail, "Could not resolve host"},
		"editor-cuatro":   {lvWarn, "no se autorizó cerrarla"},
		"App de la Store": {lvWarn, "dejó la 5.1"},
		"codex":           {lvRecovered, "(código 1): No route to host (os error 65)"},
	} {
		if e := find(r, name); e.lv != want.lv || !strings.Contains(strings.Join(e.why, "|"), want.text) {
			t.Errorf("%s: %+v", name, e)
		}
	}
	// brew outdated con código 1 y lista es normal; sin lista, un fallo
	if (cmdRec{cmd: "brew outdated --cask x", code: 1, out: []string{"x (1) != 2"}}).failed() {
		t.Error("pendientes tomados por fallo")
	}
	if !(cmdRec{cmd: "brew outdated --cask x", code: 1, out: []string{"(sin salida)"}}).failed() {
		t.Error("fallo tomado por normal")
	}
	cut := parseRunLog(" macupdate\n↻ Homebrew      1 pendiente\n--- salida de: brew upgrade x (código 0) ---\n")
	if cut.finished || cut.entries[len(cut.entries)-1].lv != lvFail {
		t.Errorf("%+v", cut)
	}
}

func TestRunTab(t *testing.T) {
	m := loaded(120, 30)
	m.key("2")
	if n := len(m.runEntries()); n != 4 { // sin los recuentos «1 de 3»
		t.Errorf("%d incidencias", n)
	}
	first := ansi.Strip(m.render())
	if !strings.Contains(first, "Could not resolve host") || !strings.Contains(first, "DNS") {
		t.Error(first)
	}
	codex := ansi.Strip(strings.Join(m.runDetail(find(*m.run, "codex"), 80), "\n"))
	if i, j := strings.Index(codex, "✘ codex update"), strings.Index(codex, "✔ retry_codex_daemon"); i < 0 || j < i {
		t.Error("la orden que falló debe ir delante: " + codex)
	}
	m.key("f")
	if len(m.runEntries()) != len(m.run.entries) {
		t.Error("f no enseña todos los pasos")
	}
}

func TestCardOrder(t *testing.T) {
	for _, w := range []int{80, 120} {
		lines := strings.Split(ansi.Strip(loaded(w, 30).render()), "\n")
		at := func(s string) (x, y int) {
			for y, l := range lines {
				if i := strings.Index(l, s); i >= 0 {
					return ansi.StringWidth(l[:i]), y
				}
			}
			return -1, -1
		}
		for _, p := range [][2]string{{"Homebrew", "Time Machine"}, {"Claude", "Codex"}} {
			x1, y1 := at(p[0])
			x2, y2 := at(p[1])
			if x1 != x2 || y2 <= y1 {
				t.Errorf("ancho %d: %s (%d,%d), %s (%d,%d)", w, p[0], x1, y1, p[1], x2, y2)
			}
		}
	}
}
